package studio

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/logs"
	"short-flow/internal/media"
	"short-flow/internal/store"
	"short-flow/internal/sync2way"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Manager orchestrates interactive multi-phase AI Studio sessions, checkpoints, and real-time UI state.
type Manager struct {
	baseDir       string
	sessionsDir   string
	turnsDir      string
	runner        ai.Runner
	skills        *store.SkillStore
	media         *media.Server
	logger        *logs.Logger
	now           func() time.Time
	onEmit        func(Session)
	trashLocalFn  func(string) error
	photopea      *PhotopeaManager
	mu            sync.Mutex
	activeCancels map[string]context.CancelFunc
}

// SetPhotopeaManager attaches the persistent Photopea daemon manager for thumbnail workflows.
func (m *Manager) SetPhotopeaManager(pm *PhotopeaManager) {
	m.mu.Lock()
	m.photopea = pm
	m.mu.Unlock()
}

// NewManager initializes the Studio session store and turn runtime under baseDir/studio.
func NewManager(
	baseDir string,
	runner ai.Runner,
	skills *store.SkillStore,
	mediaSrv *media.Server,
	logger *logs.Logger,
	onEmit func(Session),
) (*Manager, error) {
	if strings.TrimSpace(baseDir) == "" {
		return nil, errors.New("studio baseDir cannot be empty")
	}
	sessionsDir := filepath.Join(baseDir, "studio", "sessions")
	turnsDir := filepath.Join(baseDir, "studio", "turns")
	if err := os.MkdirAll(sessionsDir, 0o755); err != nil {
		return nil, fmt.Errorf("create studio sessions dir: %w", err)
	}
	if err := os.MkdirAll(turnsDir, 0o755); err != nil {
		return nil, fmt.Errorf("create studio turns dir: %w", err)
	}
	return &Manager{
		baseDir:       baseDir,
		sessionsDir:   sessionsDir,
		turnsDir:      turnsDir,
		runner:        runner,
		skills:        skills,
		media:         mediaSrv,
		logger:        logger,
		now:           time.Now,
		onEmit:        onEmit,
		trashLocalFn:  sync2way.MoveToRecycleBin,
		activeCancels: make(map[string]context.CancelFunc),
	}, nil
}

// ListBlueprints returns built-in starter composition archetypes for the Two-Way Blueprint Builder.
func (m *Manager) ListBlueprints() []BlueprintArchetype {
	return ListStudioBlueprints()
}

// UpdateBlueprint persists the user's optional BlueprintInput and CreativeBrief on a Studio session.
func (m *Manager) UpdateBlueprint(sessionID string, bp *BlueprintInput, brief *CreativeBrief) (Session, error) {
	sess, err := m.GetSession(sessionID)
	if err != nil {
		return Session{}, err
	}
	prevBP := cloneBlueprintInput(sess.Blueprint)
	nextBP := mergeBlueprintUpdate(sess.Blueprint, bp)

	// Record tombstones for removed AI items (and Clear Board) so next turn / projection doesn't resurrect them.
	if prevBP != nil {
		keptIDs := map[string]bool{}
		if nextBP != nil {
			for _, it := range nextBP.Items {
				keptIDs[it.ID] = true
			}
		}
		removedPaths := map[string]bool{}
		for _, oldIt := range prevBP.Items {
			if keptIDs[oldIt.ID] {
				continue
			}
			if oldIt.Origin == "ai" || nextBP == nil {
				resPath := ""
				if oldIt.Result != nil {
					resPath = oldIt.Result.ResultPath
				}
				if oldIt.Origin == "ai" {
					sess.ExcludedAssets = appendUniqueExcluded(sess.ExcludedAssets, oldIt.ID, oldIt.SourcePath, resPath)
				} else if nextBP == nil {
					sess.ExcludedAssets = appendUniqueExcluded(sess.ExcludedAssets, oldIt.SourcePath, resPath)
				}
				if k := normalizeCleanPathKey(oldIt.SourcePath); k != "" {
					removedPaths[k] = true
				}
				if k := normalizeCleanPathKey(resPath); k != "" {
					removedPaths[k] = true
				}
			}
		}
		if len(removedPaths) > 0 && len(sess.RightPane.SelectedAssets) > 0 {
			keptAssets := make([]SelectedAssetItem, 0, len(sess.RightPane.SelectedAssets))
			for _, a := range sess.RightPane.SelectedAssets {
				if k := normalizeCleanPathKey(a.LocalPath); k != "" && removedPaths[k] {
					continue
				}
				keptAssets = append(keptAssets, a)
			}
			sess.RightPane.SelectedAssets = keptAssets
		}
	}

	sess.Blueprint = nextBP
	sess.Brief = normalizeCreativeBrief(brief)
	sess.UpdatedAt = m.now().UTC().Format(time.RFC3339)
	m.refreshSessionPreviews(&sess)
	if err := m.saveSessionLocked(&sess); err != nil {
		return sess, err
	}
	m.emit(sess)
	return sess, nil
}

// ListWorkflows returns built-in Studio starter templates plus custom Skill Studio workflows targeting studio-3pane.
func (m *Manager) ListWorkflows() []WorkflowPreset {
	out := []WorkflowPreset{
		{
			ID:          "adhoc",
			Name:        "Brainstorm",
			Description: "Start with any goal. The agent spins up phases dynamically and updates the right canvas live.",
			Badge:       "Dynamic",
		},
		{
			ID:           "go-live-prep",
			Name:         "Go-Live Prep",
			Description:  "Full 3-phase stream prep: Packaging copy + Photopea/AI thumbnail blueprint + Promo & Notes save.",
			DefaultSkill: "shortflow-go-live-prep",
			Badge:        "3-Phase",
		},
		{
			ID:           "thumbnail-only",
			Name:         "Thumbnail Only",
			Description:  "Dedicated thumbnail studio: pick assets, design layered blueprint, and export PNG/PSD via Photopea or AI.",
			DefaultSkill: "shortflow-thumbnail-only",
			Badge:        "Thumb",
		},
		{
			ID:           "packaging-only",
			Name:         "Title & Copy",
			Description:  "Full packaging session: Title, Thumbnail Concept, Description, Tags, Pinned Comment, Promo & Notes save.",
			DefaultSkill: "shortflow-packaging-only",
			Badge:        "Copy+",
		},
	}
	if m.skills != nil {
		for _, cwf := range m.skills.ListCustomWorkflows() {
			if cwf.LayoutID != "" && cwf.LayoutID != "studio-3pane" {
				continue
			}
			out = append(out, WorkflowPreset{
				ID:           cwf.ID,
				Name:         cwf.Name,
				Description:  nonEmptyOr(cwf.Description, "Custom workflow created in Skill Studio"),
				DefaultSkill: cwf.Slug,
				Badge:        nonEmptyOr(cwf.Badge, "Custom"),
			})
		}
	}
	return out
}

// ListSessions returns saved Studio sessions ordered newest-updated first.
func (m *Manager) ListSessions() []Session {
	entries, err := os.ReadDir(m.sessionsDir)
	if err != nil {
		return nil
	}
	out := make([]Session, 0, len(entries))
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(strings.ToLower(ent.Name()), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(m.sessionsDir, ent.Name()))
		if err != nil {
			continue
		}
		var sess Session
		if json.Unmarshal(raw, &sess) != nil || sess.ID == "" {
			continue
		}
		m.recoverStaleRunningState(&sess)
		projectSelectedAssetsIntoBlueprint(&sess)
		m.refreshSessionPreviews(&sess)
		out = append(out, sess)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].UpdatedAt > out[j].UpdatedAt
	})
	return out
}

// GetSession loads one persisted session by ID and refreshes local loopback media URLs.
func (m *Manager) GetSession(sessionID string) (Session, error) {
	id := strings.TrimSpace(sessionID)
	if id == "" {
		return Session{}, errors.New("session ID is required")
	}
	raw, err := os.ReadFile(m.sessionPath(id))
	if err != nil {
		return Session{}, fmt.Errorf("load studio session %s: %w", id, err)
	}
	var sess Session
	if err := json.Unmarshal(raw, &sess); err != nil {
		return Session{}, fmt.Errorf("decode studio session %s: %w", id, err)
	}
	m.recoverStaleRunningState(&sess)
	projectSelectedAssetsIntoBlueprint(&sess)
	m.refreshSessionPreviews(&sess)
	return sess, nil
}

// CreateSession initializes a new persisted Studio session (idle or ready for initial prompt turn).
func (m *Manager) CreateSession(workflowID, title, initialPrompt string) (Session, error) {
	wf := strings.ToLower(strings.TrimSpace(workflowID))
	if wf == "" {
		wf = "adhoc"
	}
	now := m.now().UTC().Format(time.RFC3339)
	id := fmt.Sprintf("sess-%d", m.now().UnixMilli())
	var customSpec *store.CustomWorkflowSpec
	if m.skills != nil {
		if cwf, _, ok := m.skills.GetCustomWorkflow(wf); ok {
			wf = cwf.ID
			customSpec = &cwf
		}
	}

	baseTitle := "Ad-Hoc Brainstorm"
	switch wf {
	case "go-live-prep":
		baseTitle = "Go-Live Prep"
	case "thumbnail-only":
		baseTitle = "Thumbnail Studio"
	case "packaging-only":
		baseTitle = "Title & Copy"
	default:
		if customSpec != nil && strings.TrimSpace(customSpec.Name) != "" {
			baseTitle = customSpec.Name
		}
	}
	if strings.TrimSpace(title) != "" {
		baseTitle = strings.TrimSpace(title)
	}
	defaultTitle := standardizeSessionTitle(baseTitle, m.now())

	var phases []PhaseNode
	activePhaseID := ""
	rightTitle := "Dynamic Blueprint & Outputs"
	switch wf {
	case "go-live-prep":
		phases = []PhaseNode{
			{ID: "phase-1", Title: "Packaging & Hooks", Status: "active"},
			{ID: "phase-2", Title: "Thumbnail Studio", Status: "pending"},
			{ID: "phase-3", Title: "Promo & Save to Notes", Status: "pending"},
		}
		activePhaseID = "phase-1"
		rightTitle = "Stream Package & Thumbnail Blueprint"
	case "thumbnail-only":
		phases = []PhaseNode{
			{ID: "phase-1", Title: "Direction & Assets", Status: "active"},
			{ID: "phase-2", Title: "Blueprint & Build", Status: "pending"},
		}
		activePhaseID = "phase-1"
		rightTitle = "Thumbnail Blueprint & Exports"
	case "packaging-only":
		phases = []PhaseNode{
			{ID: "phase-1", Title: "Discovery & Angles", Status: "active"},
			{ID: "phase-2", Title: "Final Copy", Status: "pending"},
			{ID: "phase-3", Title: "Promo & Save to Notes", Status: "pending"},
		}
		activePhaseID = "phase-1"
		rightTitle = "Title, Copy, Promo & Notes"
	default:
		if customSpec != nil && len(customSpec.Phases) > 0 {
			for idx, ph := range customSpec.Phases {
				st := "pending"
				if idx == 0 {
					st = "active"
				}
				pid := nonEmptyOr(ph.ID, fmt.Sprintf("phase-%d", idx+1))
				phases = append(phases, PhaseNode{ID: pid, Title: nonEmptyOr(ph.Title, pid), Status: st})
			}
			activePhaseID = phases[0].ID
			rightTitle = nonEmptyOr(customSpec.Name, "Dynamic Blueprint & Outputs")
		} else {
			phases = []PhaseNode{
				{ID: "phase-1", Title: "Framing & Discovery", Status: "active"},
			}
			activePhaseID = "phase-1"
			if customSpec != nil && strings.TrimSpace(customSpec.Name) != "" {
				rightTitle = customSpec.Name
			}
		}
	}

	promptHint := strings.TrimSpace(initialPrompt)
	var pending []QuestionItem
	if promptHint == "" {
		qPrompt := "What are we creating or figuring out today?"
		qPlaceholder := "Describe your stream, Short, thumbnail idea, or pick a starter direction..."
		var opts []QuestionOption
		switch wf {
		case "go-live-prep":
			qPrompt = "What are you streaming tonight?"
			qPlaceholder = "Game, vibe, Day # if ongoing series, or paste a quick note..."
			opts = []QuestionOption{
				{ID: "bgmi", Label: "BGMI Live", Hint: "1v1s, custom rooms, event squads, or ranked"},
				{ID: "valorant", Label: "Valorant Live", Hint: "Mumbai ranked, swiftplay, or agent focus"},
				{ID: "other-game", Label: "Another Game / Just Chatting", Hint: "Specify game or theme below"},
			}
		case "thumbnail-only":
			qPrompt = "Which production mode should we use for this thumbnail?"
			qPlaceholder = "Optional: share video/stream title, hook text idea, or attach assets from Left Explorer..."
			opts = []QuestionOption{
				{ID: "photopea-mix", Label: "Photopea Layered Mix (.PSD + .PNG)", Hint: "Editable layers, custom fonts, strokes & glows", Recommended: true},
				{ID: "ai-blend", Label: "AI Full-Blend (.PNG)", Hint: "Cohesive full-scene blend anchored to your kept assets"},
			}
		case "packaging-only":
			qPrompt = "What video or stream are we packaging copy & promo for?"
			qPlaceholder = "Topic, game, vibes, Day # if ongoing series, or paste rough notes..."
			opts = []QuestionOption{
				{ID: "live-stream", Label: "YouTube Livestream", Hint: "Title, Description, Studio Tags, Pinned Chat, Promo & Save to Notes", Recommended: true},
				{ID: "yt-short", Label: "YouTube Short", Hint: "Retention/loop critique, Hook, Caption, Tags & Promo"},
			}
		default:
			if customSpec != nil {
				if strings.TrimSpace(customSpec.StarterPrompt) != "" {
					qPrompt = customSpec.StarterPrompt
				}
				if strings.TrimSpace(customSpec.StarterPlaceholder) != "" {
					qPlaceholder = customSpec.StarterPlaceholder
				}
				for idx, co := range customSpec.StarterOptions {
					if strings.TrimSpace(co.Label) == "" {
						continue
					}
					opts = append(opts, QuestionOption{
						ID:          nonEmptyOr(co.ID, fmt.Sprintf("opt-%d", idx+1)),
						Label:       co.Label,
						Hint:        co.Hint,
						Recommended: co.Recommended,
					})
				}
			}
		}
		pending = []QuestionItem{
			{
				ID:           "q-start",
				Prompt:       qPrompt,
				Kind:         "single",
				AllowWriteIn: true,
				Placeholder:  qPlaceholder,
				Options:      opts,
			},
		}
	}

	sess := Session{
		ID:             id,
		Title:          defaultTitle,
		WorkflowID:     wf,
		CreatedAt:      now,
		UpdatedAt:      now,
		Status:         StatusIdle,
		ActiveBranchID: "branch-1",
		Phases:         phases,
		ActivePhaseID:  activePhaseID,
		Pulse: PulseState{
			Understanding: "Session ready — waiting for your starting direction.",
			Doing:         "Idle",
			Next:          "Reply or attach assets from the Left Explorer to begin.",
			UpdatedAt:     now,
		},
		PendingQuestions: pending,
		RightPane: RightPaneState{
			Title: rightTitle,
		},
		Context: map[string]any{},
	}

	if err := m.saveSessionLocked(&sess); err != nil {
		return Session{}, err
	}
	m.emit(sess)
	return sess, nil
}

// SubmitTurn validates user answers + attachments, runs the agent turn with real-time streaming, and snapshots a checkpoint.
func (m *Manager) SubmitTurn(ctx context.Context, req SubmitTurnRequest, params AgentRunParams) (Session, error) {
	id := strings.TrimSpace(req.SessionID)
	if id == "" {
		return Session{}, errors.New("session ID is required")
	}

	sess, err := m.GetSession(id)
	if err != nil {
		return Session{}, err
	}

	runCtx, cancel := context.WithCancel(ctx)
	m.mu.Lock()
	if _, busy := m.activeCancels[id]; busy {
		m.mu.Unlock()
		cancel()
		return sess, errors.New("this Studio session already has an active run")
	}
	m.activeCancels[id] = cancel
	m.mu.Unlock()

	defer func() {
		cancel()
		m.mu.Lock()
		delete(m.activeCancels, id)
		m.mu.Unlock()
	}()

	// Hydrate any drive_only attachments locally before building the prompt envelope.
	resolvedAtts := make([]TurnAttachment, 0, len(req.Attachments))
	for _, att := range req.Attachments {
		resolved := att
		if resolved.LocalPath == "" && resolved.Key != "" && params.HydrateAsset != nil {
			m.updatePulse(&sess, "Downloading Drive asset "+resolved.Name+" locally...", "Preparing attachment")
			hydrated, hErr := params.HydrateAsset(runCtx, resolved.Key)
			if hErr != nil {
				m.markStoppedOrErr(&sess, fmt.Errorf("download %s: %w", resolved.Name, hErr), false)
				return sess, hErr
			}
			resolved = hydrated
		}
		if resolved.PreviewURL == "" && resolved.LocalPath != "" {
			resolved.PreviewURL = m.ResolvePreviewURL(resolved.LocalPath)
		}
		resolvedAtts = append(resolvedAtts, resolved)
	}

	if req.Blueprint != nil {
		sess.Blueprint = mergeBlueprintUpdate(sess.Blueprint, req.Blueprint)
	}
	if req.Brief != nil {
		sess.Brief = normalizeCreativeBrief(req.Brief)
	}
	explicitAtts := cloneAttachments(resolvedAtts)
	m.refreshSessionPreviews(&sess)

	// Auto-promote any non-excluded asset dropped onto the Blueprint Board into resolvedAtts with its mapped role.
	if sess.Blueprint != nil {
		existingPaths := map[string]bool{}
		for _, a := range resolvedAtts {
			if a.LocalPath != "" {
				existingPaths[normalizeCleanPathKey(a.LocalPath)] = true
			}
		}
		for _, it := range sess.Blueprint.Items {
			sp := strings.TrimSpace(it.SourcePath)
			if sp == "" {
				continue
			}
			clean := normalizeCleanPathKey(sp)
			if existingPaths[clean] {
				continue
			}
			existingPaths[clean] = true
			attRole := mapBlueprintItemToAttachmentRole(it.Role, it.Mode)
			resolvedAtts = append(resolvedAtts, TurnAttachment{
				Name:       nonEmptyOr(it.SourceName, filepath.Base(sp)),
				LocalPath:  filepath.Clean(sp),
				Source:     "local",
				Role:       attRole,
				Category:   it.Role,
				PreviewURL: m.ResolvePreviewURL(sp),
			})
		}
	}

	// Mark running and record user reply on current step telemetry.
	now := m.now().UTC().Format(time.RFC3339)
	reqCopy := req
	reqCopy.Attachments = cloneAttachments(resolvedAtts)
	sess.LastTurnInput = &reqCopy
	sess.Status = StatusRunning
	sess.LastError = ""
	sess.UpdatedAt = now
	sess.Pulse.Doing = fmt.Sprintf("Consulting %s...", nonEmptyOr(params.Agent.Name, "agent"))
	sess.Pulse.Next = "Streaming phases, questions, and live blueprint updates"
	sess.Pulse.CurrentTool = ""
	sess.Pulse.UpdatedAt = now
	appendPulseEvent(&sess.Pulse, PulseEvent{
		Kind:      "info",
		Detail:    summarizeUserTurnInput(req.WriteIn, req.Answers, len(resolvedAtts)),
		Timestamp: now,
	})
	_ = m.saveSessionLocked(&sess)
	m.emit(sess)

	turnNumber := len(sess.Checkpoints) + 1
	turnDir := filepath.Join(m.turnsDir, sess.ID, fmt.Sprintf("turn-%03d-%d", turnNumber, m.now().UnixMilli()))
	if err := os.MkdirAll(turnDir, 0o755); err != nil {
		return sess, fmt.Errorf("create turn dir: %w", err)
	}
	inputPath := filepath.Join(turnDir, "input.json")
	livePath := filepath.Join(turnDir, "live.jsonl")
	outputPath := filepath.Join(turnDir, "output.json")
	_ = os.WriteFile(livePath, []byte{}, 0o644)

	studioSkillPath, workflowSkillPath := m.resolveSkillPaths(sess.WorkflowID)

	// Only EXPLICIT user attachments may clear removals / exclusions — never auto-promoted Blueprint items.
	if len(explicitAtts) > 0 && len(sess.UserRemovals) > 0 {
		sess.UserRemovals = filterOutReattachedRemovals(sess.UserRemovals, explicitAtts)
	}
	if len(explicitAtts) > 0 && len(sess.ExcludedAssets) > 0 {
		sess.ExcludedAssets = filterOutExplicitlyReattachedExcluded(sess.ExcludedAssets, explicitAtts)
	}

	qaGridEndpoint := ""
	if m.media != nil {
		qaGridEndpoint = m.media.QAGridURL()
	}

	var ppStatus *PhotopeaStatus
	if m.photopea != nil && !strings.EqualFold(sess.WorkflowID, "packaging-only") {
		_, _ = m.photopea.EnsureDefaultMCPConfig()
		if st, ppErr := m.photopea.Start(runCtx); ppErr == nil && st.Running {
			ppStatus = &st
		}
	}

	inEnv := TurnInputEnvelope{
		SchemaVersion:      1,
		SessionID:          sess.ID,
		WorkflowID:         sess.WorkflowID,
		TurnNumber:         turnNumber,
		AssetsRootDir:      params.AssetsRootDir,
		NotesRootDir:       params.NotesRootDir,
		RecentNotes:        params.RecentNotes,
		ChannelProfilePath: params.ChannelProfilePath,
		StudioSkillPath:    studioSkillPath,
		WorkflowSkillPath:  workflowSkillPath,
		LiveEventsPath:     livePath,
		OutputPath:         outputPath,
		UserMessage:        strings.TrimSpace(req.WriteIn),
		Answers:            req.Answers,
		Attachments:        resolvedAtts,
		DecisionLog:        buildDecisionLog(sess.Checkpoints, 10),
		CurrentPhases:      sess.Phases,
		ActivePhaseID:      sess.ActivePhaseID,
		ActiveSubPhaseID:   sess.ActiveSubPhaseID,
		CurrentRightPane:   compactRightPaneForInput(sess.RightPane, sess.Phases, sess.ActivePhaseID),
		LockedContext:      sess.Context,
		UserLockedItems:    buildUserLockedSummary(sess.RightPane, sess.Blueprint),
		UserRemovals:       append([]string(nil), sess.UserRemovals...),
		BlueprintInput:     compactBlueprintForInput(sess.Blueprint),
		CreativeBrief:      cloneCreativeBrief(sess.Brief),
		PhotopeaStatus:     ppStatus,
		QAGridEndpoint:     qaGridEndpoint,
		UICapabilities:     buildUICapabilities(),
	}
	rawIn, err := json.MarshalIndent(inEnv, "", "  ")
	if err != nil {
		return sess, err
	}
	if err := store.WriteAtomic(inputPath, append(rawIn, '\n')); err != nil {
		return sess, fmt.Errorf("write turn input: %w", err)
	}

	// Start real-time live.jsonl watcher feeding Left Bottom + Center + Right panes mid-turn.
	var stateMu sync.Mutex
	stopTail := make(chan struct{})
	tailDone := make(chan struct{})
	var stopTailOnce sync.Once
	finishTail := func() {
		stopTailOnce.Do(func() {
			close(stopTail)
			<-tailDone
		})
	}
	defer finishTail()
	go m.tailLiveEvents(livePath, stopTail, tailDone, func(ev LivePatchEvent) {
		stateMu.Lock()
		defer stateMu.Unlock()
		if ApplyLiveEvent(&sess, ev, m.ResolvePreviewURL, m.now()) {
			m.emit(sess)
		}
	})

	extraDirs := append([]string(nil), params.ExtraDirs...)
	if studioSkillPath != "" {
		extraDirs = append(extraDirs, filepath.Dir(studioSkillPath))
	}
	if workflowSkillPath != "" {
		extraDirs = append(extraDirs, filepath.Dir(workflowSkillPath))
	}
	if params.AssetsRootDir != "" {
		extraDirs = append(extraDirs, params.AssetsRootDir)
	}
	if params.NotesRootDir != "" {
		extraDirs = append(extraDirs, params.NotesRootDir)
	}
	if params.ChannelProfilePath != "" {
		extraDirs = append(extraDirs, filepath.Dir(params.ChannelProfilePath))
	}

	settingsPath := m.writeTurnSettingsFile(turnDir, sess.AllowedPermissions)
	prompt := buildStudioTurnPrompt(inEnv)
	rawRes, runErr := m.runner.RunJSON(runCtx, ai.RunRequest{
		Agent:          params.Agent,
		Model:          params.Model,
		Effort:         params.Effort,
		ConversationID: "",
		BundleDir:      turnDir,
		SkillDir:       filepath.Dir(studioSkillPath),
		ExtraDirs:      extraDirs,
		ContextPath:    inputPath,
		OutputPath:     outputPath,
		ShortID:        sess.ID,
		Prompt:         prompt,
		SettingsPath:   settingsPath,
		OnProgress: func(ev ai.ProgressEvent) {
			stateMu.Lock()
			defer stateMu.Unlock()
			ts := m.now().UTC().Format(time.RFC3339)
			sess.Pulse.CurrentTool = ev.ToolName
			if ev.DeniedRule != "" {
				upsertPendingPermission(&sess.PendingPermissions, PermissionRequest{
					Rule:        ev.DeniedRule,
					ToolName:    ev.ToolName,
					ServerName:  ev.ServerName,
					MCPToolName: ev.MCPToolName,
					Reason:      nonEmptyOr(ev.DeniedReason, "Permission required for tool execution"),
					Status:      "pending",
					RequestedAt: ts,
				})
				appendPulseEvent(&sess.Pulse, PulseEvent{
					Kind:      "warn",
					ToolName:  ev.ToolName,
					Detail:    "Permission needed: " + ev.DeniedRule,
					Timestamp: ts,
				})
			} else if ev.Detail != "" {
				sess.Pulse.Doing = clampText(ev.Detail, 140)
				appendPulseEvent(&sess.Pulse, PulseEvent{
					Kind:      "tool",
					ToolName:  ev.ToolName,
					Detail:    clampText(ev.Detail, 140),
					Timestamp: ts,
				})
			}
			sess.Pulse.UpdatedAt = ts
			sess.UpdatedAt = ts
			m.emit(sess)
		},
	})

	if runErr != nil {
		isCanceled := errors.Is(runCtx.Err(), context.Canceled)
		isMissingJSON := !isCanceled && strings.Contains(runErr.Error(), "without valid JSON output")
		if !isMissingJSON {
			finishTail()
			stateMu.Lock()
			m.markStoppedOrErr(&sess, runErr, isCanceled)
			stateMu.Unlock()
			return sess, runErr
		}
		// Fall through to one automatic repair retry when the agent exited without writing output.json.
		rawRes.JSON = nil
	}

	var env TurnOutputEnvelope
	var valErr error
	if runErr != nil {
		valErr = runErr
	} else {
		env, valErr = ValidateAndNormalizeTurn(rawRes.JSON)
	}
	if valErr != nil {
		// One silent automatic schema-repair retry using only this turn's conversation ID (discarded afterward).
		contextHint := ""
		if repairConvID := rawRes.ConversationID; repairConvID == "" {
			contextHint = fmt.Sprintf("Read input.json at %q first if you need context.\n", inputPath)
		}
		repairPrompt := fmt.Sprintf(
			"Your previous Studio turn failed to produce valid JSON (%v).\n%s"+
				"Do NOT spawn background tasks. Write ONLY a valid JSON object matching the shortflow-studio turn envelope directly to %q (with turnSummary, concise pulse, phases, questions, and rightPane). Do not ask in terminal chat.",
			valErr, contextHint, outputPath,
		)
		repairRes, repairErr := m.runner.RunJSON(runCtx, ai.RunRequest{
			Agent:          params.Agent,
			Model:          params.Model,
			Effort:         params.Effort,
			ConversationID: rawRes.ConversationID,
			BundleDir:      turnDir,
			SkillDir:       filepath.Dir(studioSkillPath),
			ExtraDirs:      extraDirs,
			ContextPath:    inputPath,
			OutputPath:     outputPath,
			ShortID:        sess.ID,
			Prompt:         repairPrompt,
			SettingsPath:   settingsPath,
		})
		if repairErr == nil {
			env, valErr = ValidateAndNormalizeTurn(repairRes.JSON)
		} else {
			valErr = repairErr
		}
		if valErr != nil {
			finishTail()
			stateMu.Lock()
			m.markStoppedOrErr(&sess, fmt.Errorf("agent output validation failed: %w", valErr), false)
			stateMu.Unlock()
			return sess, valErr
		}
	}

	finishTail()

	stateMu.Lock()
	defer stateMu.Unlock()

	doneAt := m.now().UTC().Format(time.RFC3339)
	if env.SessionTitle != "" {
		sess.Title = standardizeSessionTitle(env.SessionTitle, m.now())
	}
	if len(env.Phases) > 0 {
		sess.Phases = env.Phases
	}
	if env.ActivePhaseID != "" {
		sess.ActivePhaseID = env.ActivePhaseID
	}
	if env.ActiveSubPhaseID != "" {
		sess.ActiveSubPhaseID = env.ActiveSubPhaseID
	}
	sess.TurnSummary = env.TurnSummary
	if env.Pulse != nil {
		if env.Pulse.Understanding != "" {
			sess.Pulse.Understanding = env.Pulse.Understanding
		}
		if env.Pulse.Doing != "" {
			sess.Pulse.Doing = env.Pulse.Doing
		}
		if env.Pulse.Next != "" {
			sess.Pulse.Next = env.Pulse.Next
		}
		sess.Pulse.CurrentTool = ""
		sess.Pulse.UpdatedAt = doneAt
	}
	if env.RightPane != nil {
		ApplyRightPanePatch(&sess.RightPane, env.RightPane, sess.ActivePhaseID, m.ResolvePreviewURL)
		composites := collectCompositeOutputPaths(sess.RightPane.Outputs, env.RightPane.Outputs)
		if len(env.RightPane.BlueprintResults) > 0 && sess.Blueprint == nil {
			sess.Blueprint = &BlueprintInput{CompositionStyle: "auto"}
		}
		if sess.Blueprint != nil {
			sanitizeBlueprintBoardResults(sess.Blueprint, composites)
			if len(env.RightPane.BlueprintResults) > 0 {
				applyBlueprintResults(sess.Blueprint, env.RightPane.BlueprintResults, m.ResolvePreviewURL, composites, sess.ExcludedAssets, turnNumber)
			}
		}
		projectSelectedAssetsIntoBlueprint(&sess)
	}
	m.refreshSessionPreviews(&sess)
	for k, v := range env.ContextPatch {
		if sess.Context == nil {
			sess.Context = map[string]any{}
		}
		sess.Context[k] = v
	}

	sess.PendingQuestions = env.Questions
	if env.Status == "completed" && len(env.Questions) == 0 {
		sess.Status = StatusCompleted
	} else {
		sess.Status = StatusWaitingInput
	}
	sess.UpdatedAt = doneAt
	sess.LastError = ""

	cp := Checkpoint{
		ID:                fmt.Sprintf("cp-%03d-%d", turnNumber, m.now().UnixMilli()),
		BranchID:          sess.ActiveBranchID,
		Index:             turnNumber,
		CreatedAt:         doneAt,
		PhaseID:           sess.ActivePhaseID,
		SubPhaseID:        sess.ActiveSubPhaseID,
		TurnSummary:       sess.TurnSummary,
		UserWriteIn:       strings.TrimSpace(req.WriteIn),
		SubmittedAnswers:  cloneAnswers(req.Answers),
		Attachments:       cloneAttachments(resolvedAtts),
		PulseSnapshot:     clonePulse(sess.Pulse),
		PhasesSnapshot:    clonePhases(sess.Phases),
		QuestionsSnapshot: cloneQuestions(sess.PendingQuestions),
		RightPaneSnapshot: cloneRightPane(sess.RightPane),
		ContextSnapshot:   cloneContextMap(sess.Context),
	}
	sess.Checkpoints = append(sess.Checkpoints, cp)

	if err := m.saveSessionLocked(&sess); err != nil {
		return sess, err
	}
	m.emit(sess)
	return sess, nil
}

// StopRun immediately terminates an active Studio agent turn and leaves the session recoverable.
func (m *Manager) StopRun(sessionID string) (Session, error) {
	id := strings.TrimSpace(sessionID)
	m.mu.Lock()
	cancel, ok := m.activeCancels[id]
	m.mu.Unlock()
	if ok && cancel != nil {
		cancel()
	}
	sess, err := m.GetSession(id)
	if err != nil {
		return Session{}, err
	}
	if sess.Status == StatusRunning {
		now := m.now().UTC().Format(time.RFC3339)
		if len(sess.Checkpoints) > 0 {
			sess.Status = StatusWaitingInput
		} else {
			sess.Status = StatusStopped
		}
		sess.Pulse.Doing = "Stopped by user"
		sess.Pulse.CurrentTool = ""
		sess.Pulse.UpdatedAt = now
		sess.UpdatedAt = now
		appendPulseEvent(&sess.Pulse, PulseEvent{Kind: "warn", Detail: "Stopped by user", Timestamp: now})
		_ = m.saveSessionLocked(&sess)
		m.emit(sess)
	}
	return sess, nil
}

// JumpToCheckpoint rewinds session state cleanly to a prior question checkpoint and starts a fresh branch.
func (m *Manager) JumpToCheckpoint(sessionID, checkpointID string) (Session, error) {
	sess, err := m.GetSession(sessionID)
	if err != nil {
		return Session{}, err
	}
	m.mu.Lock()
	_, busy := m.activeCancels[sess.ID]
	m.mu.Unlock()
	if busy {
		return sess, errors.New("stop the active run before jumping to a previous checkpoint")
	}

	idx := -1
	for i, cp := range sess.Checkpoints {
		if cp.ID == checkpointID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return sess, fmt.Errorf("checkpoint %q not found", checkpointID)
	}

	cp := sess.Checkpoints[idx]
	now := m.now().UTC().Format(time.RFC3339)
	sess.ActiveBranchID = fmt.Sprintf("branch-%d", m.now().UnixMilli())
	sess.ActivePhaseID = cp.PhaseID
	sess.ActiveSubPhaseID = cp.SubPhaseID
	sess.TurnSummary = cp.TurnSummary
	sess.Pulse = clonePulse(cp.PulseSnapshot)
	sess.Pulse.Doing = "Ready to re-answer or refine from checkpoint"
	sess.Pulse.UpdatedAt = now
	sess.Phases = clonePhases(cp.PhasesSnapshot)
	sess.PendingQuestions = cloneQuestions(cp.QuestionsSnapshot)
	sess.RightPane = cloneRightPane(cp.RightPaneSnapshot)
	sess.Context = cloneContextMap(cp.ContextSnapshot)
	sess.UserRemovals = nil
	sess.Checkpoints = append([]Checkpoint(nil), sess.Checkpoints[:idx+1]...)
	sess.Status = StatusWaitingInput
	sess.LastError = ""
	sess.UpdatedAt = now
	appendPulseEvent(&sess.Pulse, PulseEvent{
		Kind:      "info",
		Detail:    fmt.Sprintf("Jumped back to step %d (%s)", cp.Index, nonEmptyOr(cp.PhaseID, "session")),
		Timestamp: now,
	})

	m.refreshSessionPreviews(&sess)
	if err := m.saveSessionLocked(&sess); err != nil {
		return sess, err
	}
	m.emit(sess)
	return sess, nil
}

// RestartPhase rewinds the session back to just before phaseID began (or resets cleanly if it is the initial phase).
func (m *Manager) RestartPhase(sessionID, phaseID string) (Session, error) {
	sess, err := m.GetSession(sessionID)
	if err != nil {
		return Session{}, err
	}
	m.mu.Lock()
	_, busy := m.activeCancels[sess.ID]
	m.mu.Unlock()
	if busy {
		return sess, errors.New("stop the active run before restarting a phase")
	}
	targetPhase := strings.TrimSpace(phaseID)
	if targetPhase == "" {
		return sess, errors.New("phase ID is required")
	}

	// Find earliest checkpoint belonging to targetPhase; rewind to the checkpoint right before it.
	firstIdx := -1
	for i, cp := range sess.Checkpoints {
		if cp.PhaseID == targetPhase {
			firstIdx = i
			break
		}
	}
	if firstIdx > 0 {
		rewound, jErr := m.JumpToCheckpoint(sess.ID, sess.Checkpoints[firstIdx-1].ID)
		if jErr != nil {
			return sess, jErr
		}
		rewound.ActivePhaseID = targetPhase
		rewound.ActiveSubPhaseID = ""
		for i := range rewound.Phases {
			if rewound.Phases[i].ID == targetPhase {
				rewound.Phases[i].Status = "active"
			} else if phaseOrderAfter(rewound.Phases, targetPhase, rewound.Phases[i].ID) {
				rewound.Phases[i].Status = "pending"
			}
		}
		rewound.TurnSummary = fmt.Sprintf("Restarted %s — enter any tweaks or submit to re-run this phase.", targetPhase)
		_ = m.saveSessionLocked(&rewound)
		m.emit(rewound)
		return rewound, nil
	}

	// Rewinding the very first phase creates a fresh clean slate preserving session metadata.
	fresh, err := m.CreateSession(sess.WorkflowID, sess.Title, "")
	if err != nil {
		return sess, err
	}
	fresh.ID = sess.ID
	fresh.CreatedAt = sess.CreatedAt
	fresh.ActiveBranchID = fmt.Sprintf("branch-%d", m.now().UnixMilli())
	if err := m.saveSessionLocked(&fresh); err != nil {
		return sess, err
	}
	m.emit(fresh)
	return fresh, nil
}

// BrowseLocalFolder inspects any local PC directory for the Left Mini Explorer's local-browse mode.
func (m *Manager) BrowseLocalFolder(dirPath string) LocalBrowseResult {
	clean := strings.TrimSpace(dirPath)
	if clean == "" {
		home, _ := os.UserHomeDir()
		clean = home
	}
	clean = filepath.Clean(clean)
	entries, err := os.ReadDir(clean)
	if err != nil {
		return LocalBrowseResult{Dir: clean, Error: err.Error()}
	}
	parent := filepath.Dir(clean)
	if parent == clean {
		parent = ""
	}
	out := make([]LocalFileEntry, 0, len(entries))
	for _, ent := range entries {
		name := ent.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(clean, name)
		info, iErr := ent.Info()
		if iErr != nil {
			continue
		}
		kind := classifyPreviewKind(name, ent.IsDir())
		var previewURL string
		if !ent.IsDir() && kind == "image" && len(out) < 160 {
			previewURL = m.ResolvePreviewURL(full)
		}
		out = append(out, LocalFileEntry{
			Name:        name,
			Path:        full,
			IsDir:       ent.IsDir(),
			SizeBytes:   info.Size(),
			ModifiedAt:  info.ModTime().UTC().Format(time.RFC3339),
			PreviewKind: kind,
			PreviewURL:  previewURL,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return LocalBrowseResult{
		Dir:       clean,
		ParentDir: parent,
		Entries:   out,
	}
}

// ResolvePreviewURL exposes a local image file on ShortFlow's loopback media server for instant <img> previewing.
func (m *Manager) ResolvePreviewURL(localPath string) string {
	if m == nil || m.media == nil || strings.TrimSpace(localPath) == "" {
		return ""
	}
	clean := filepath.Clean(localPath)
	st, err := os.Stat(clean)
	if err != nil || st.IsDir() || !isImageFilePath(clean) {
		return ""
	}
	sum := sha256.Sum256([]byte(strings.ToLower(clean)))
	key := "studio/" + hex.EncodeToString(sum[:8]) + "_" + filepath.Base(clean)
	base := m.media.Register(key, clean)
	if base == "" {
		return ""
	}
	return fmt.Sprintf("%s?v=%d", base, st.ModTime().UTC().UnixNano())
}

// ResolvePreviewURLs resolves loopback image preview URLs for a batch of local file paths (non-destructive, local-only).
func (m *Manager) ResolvePreviewURLs(paths []string) map[string]string {
	out := make(map[string]string, len(paths))
	for i, p := range paths {
		if i >= 250 {
			break
		}
		if u := m.ResolvePreviewURL(p); u != "" {
			out[p] = u
		}
	}
	return out
}

func (m *Manager) refreshSessionPreviews(sess *Session) {
	if sess == nil || m.media == nil {
		return
	}
	for i := range sess.RightPane.SelectedAssets {
		sa := &sess.RightPane.SelectedAssets[i]
		if sa.LocalPath != "" {
			if u := m.ResolvePreviewURL(sa.LocalPath); u != "" {
				sa.PreviewURL = u
			}
		}
	}
	for i := range sess.RightPane.BlueprintLayers {
		l := &sess.RightPane.BlueprintLayers[i]
		if l.SourcePath != "" {
			if u := m.ResolvePreviewURL(l.SourcePath); u != "" {
				l.PreviewURL = u
			}
		}
	}
	for i := range sess.RightPane.Outputs {
		out := &sess.RightPane.Outputs[i]
		if out.LocalPath != "" {
			if u := m.ResolvePreviewURL(out.LocalPath); u != "" {
				out.PreviewURL = u
			}
		}
	}
	if sess.Blueprint != nil {
		for i := range sess.Blueprint.Items {
			it := &sess.Blueprint.Items[i]
			if it.SourcePath != "" {
				if u := m.ResolvePreviewURL(it.SourcePath); u != "" {
					it.SourcePreviewURL = u
				}
			}
			if it.Result != nil && it.Result.ResultPath != "" {
				if u := m.ResolvePreviewURL(it.Result.ResultPath); u != "" {
					it.Result.ResultPreviewURL = u
				}
			}
		}
	}
}

// RenameSession updates a persisted Studio session's title cleanly and notifies listeners.
func (m *Manager) RenameSession(sessionID, newTitle string) (Session, error) {
	sess, err := m.GetSession(sessionID)
	if err != nil {
		return Session{}, err
	}
	clean := clampText(strings.TrimSpace(newTitle), 100)
	if clean == "" {
		return sess, errors.New("session title cannot be empty")
	}
	sess.Title = clean
	sess.UpdatedAt = m.now().UTC().Format(time.RFC3339)
	if err := m.saveSessionLocked(&sess); err != nil {
		return sess, err
	}
	m.emit(sess)
	return sess, nil
}

// ListGlobalPermissions returns persisted Studio-wide tool/MCP allow rules passed via --settings.
func (m *Manager) ListGlobalPermissions() []string {
	type permDoc struct {
		Allow []string `json:"allow"`
	}
	raw, err := os.ReadFile(filepath.Join(m.baseDir, "studio", "permissions.json"))
	if err != nil {
		return nil
	}
	var doc permDoc
	if json.Unmarshal(raw, &doc) != nil {
		return nil
	}
	return normalizeRuleList(doc.Allow)
}

// RevokeGlobalPermission removes a Studio-wide allow rule from permissions.json.
func (m *Manager) RevokeGlobalPermission(rule string) ([]string, error) {
	target := strings.TrimSpace(rule)
	cur := m.ListGlobalPermissions()
	next := make([]string, 0, len(cur))
	for _, r := range cur {
		if r != target {
			next = append(next, r)
		}
	}
	if err := m.saveGlobalPermissions(next); err != nil {
		return nil, err
	}
	return next, nil
}

// GrantPermission approves a pending permission rule either for this session ("session") or globally ("always").
func (m *Manager) GrantPermission(sessionID, rule, scope string) (Session, error) {
	r := strings.TrimSpace(rule)
	if r == "" {
		return Session{}, errors.New("permission rule is required")
	}
	sess, err := m.GetSession(sessionID)
	if err != nil {
		return Session{}, err
	}
	status := "allowed_session"
	if strings.EqualFold(strings.TrimSpace(scope), "always") {
		status = "allowed_always"
		all := append(m.ListGlobalPermissions(), r)
		if err := m.saveGlobalPermissions(normalizeRuleList(all)); err != nil {
			return sess, err
		}
	} else {
		sess.AllowedPermissions = normalizeRuleList(append(sess.AllowedPermissions, r))
	}
	now := m.now().UTC().Format(time.RFC3339)
	found := false
	for i := range sess.PendingPermissions {
		if sess.PendingPermissions[i].Rule == r {
			sess.PendingPermissions[i].Status = status
			found = true
		}
	}
	if !found {
		sess.PendingPermissions = append(sess.PendingPermissions, PermissionRequest{
			Rule:        r,
			Reason:      "Approved by user",
			Status:      status,
			RequestedAt: now,
		})
	}
	appendPulseEvent(&sess.Pulse, PulseEvent{
		Kind:      "info",
		Detail:    fmt.Sprintf("Allowed %s (%s)", r, scope),
		Timestamp: now,
	})
	sess.UpdatedAt = now
	if err := m.saveSessionLocked(&sess); err != nil {
		return sess, err
	}
	m.emit(sess)
	return sess, nil
}

// DenyPermission marks a requested permission rule as denied so the UI stops prompting for it.
func (m *Manager) DenyPermission(sessionID, rule string) (Session, error) {
	r := strings.TrimSpace(rule)
	sess, err := m.GetSession(sessionID)
	if err != nil {
		return Session{}, err
	}
	now := m.now().UTC().Format(time.RFC3339)
	for i := range sess.PendingPermissions {
		if sess.PendingPermissions[i].Rule == r {
			sess.PendingPermissions[i].Status = "denied"
		}
	}
	appendPulseEvent(&sess.Pulse, PulseEvent{
		Kind:      "warn",
		Detail:    "Denied permission: " + r,
		Timestamp: now,
	})
	sess.UpdatedAt = now
	if err := m.saveSessionLocked(&sess); err != nil {
		return sess, err
	}
	m.emit(sess)
	return sess, nil
}

// RemoveRightPaneItem removes an asset, blueprint layer, or output card from the Right Pane
// and optionally moves its backing local file to the Windows Recycle Bin.
func (m *Manager) RemoveRightPaneItem(sessionID, kind, itemID string, deleteLocalFile bool) (Session, error) {
	sess, err := m.GetSession(sessionID)
	if err != nil {
		return Session{}, err
	}
	m.mu.Lock()
	_, busy := m.activeCancels[sess.ID]
	m.mu.Unlock()
	if busy {
		return sess, errors.New("stop the active run before removing blueprint items")
	}

	var localTarget string
	var secondaryResultTarget string
	var removedOrigin string
	label := itemID
	normKind := strings.ToLower(strings.TrimSpace(kind))
	switch normKind {
	case "blueprint":
		if sess.Blueprint != nil {
			next := make([]BlueprintItem, 0, len(sess.Blueprint.Items))
			for _, it := range sess.Blueprint.Items {
				if it.ID == itemID {
					localTarget = it.SourcePath
					if it.Result != nil {
						secondaryResultTarget = it.Result.ResultPath
					}
					removedOrigin = it.Origin
					label = nonEmptyOr(it.SourceName, it.ID)
					continue
				}
				next = append(next, it)
			}
			sess.Blueprint.Items = next
			if sess.Blueprint.CompositionStyle == "auto" && len(sess.Blueprint.Items) == 0 {
				sess.Blueprint = nil
			}
		}
		// Tombstone both source and result paths (and ID for AI-origin items) and drop matching selectedAssets[].
		if removedOrigin == "ai" {
			sess.ExcludedAssets = appendUniqueExcluded(sess.ExcludedAssets, itemID, localTarget, secondaryResultTarget)
		} else {
			sess.ExcludedAssets = appendUniqueExcluded(sess.ExcludedAssets, localTarget, secondaryResultTarget)
		}
		if localTarget != "" || secondaryResultTarget != "" {
			k1 := normalizeCleanPathKey(localTarget)
			k2 := normalizeCleanPathKey(secondaryResultTarget)
			keptAssets := make([]SelectedAssetItem, 0, len(sess.RightPane.SelectedAssets))
			for _, a := range sess.RightPane.SelectedAssets {
				ak := normalizeCleanPathKey(a.LocalPath)
				if ak != "" && (ak == k1 || ak == k2) {
					continue
				}
				keptAssets = append(keptAssets, a)
			}
			sess.RightPane.SelectedAssets = keptAssets
		}
	case "asset":
		next := make([]SelectedAssetItem, 0, len(sess.RightPane.SelectedAssets))
		for _, a := range sess.RightPane.SelectedAssets {
			if a.ID == itemID {
				localTarget = a.LocalPath
				label = a.Name
				continue
			}
			next = append(next, a)
		}
		sess.RightPane.SelectedAssets = next
		sess.ExcludedAssets = appendUniqueExcluded(sess.ExcludedAssets, itemID, localTarget)
		if localTarget != "" {
			cleanAsset := filepath.Clean(localTarget)
			keptLayers := sess.RightPane.BlueprintLayers[:0]
			for _, l := range sess.RightPane.BlueprintLayers {
				if l.SourcePath != "" && strings.EqualFold(filepath.Clean(l.SourcePath), cleanAsset) {
					continue
				}
				keptLayers = append(keptLayers, l)
			}
			sess.RightPane.BlueprintLayers = keptLayers
		}
	case "layer":
		next := make([]BlueprintLayer, 0, len(sess.RightPane.BlueprintLayers))
		for _, l := range sess.RightPane.BlueprintLayers {
			key := fmt.Sprintf("%d-%s", l.Order, l.Name)
			if key == itemID || l.Name == itemID {
				localTarget = l.SourcePath
				label = l.Name
				continue
			}
			next = append(next, l)
		}
		sess.RightPane.BlueprintLayers = next
	case "output":
		next := make([]OutputItem, 0, len(sess.RightPane.Outputs))
		for _, o := range sess.RightPane.Outputs {
			if o.ID == itemID {
				localTarget = o.LocalPath
				label = o.Title
				continue
			}
			next = append(next, o)
		}
		sess.RightPane.Outputs = next
	default:
		return sess, fmt.Errorf("unknown right pane item kind %q", kind)
	}

	now := m.now().UTC().Format(time.RFC3339)
	if deleteLocalFile && strings.TrimSpace(localTarget) != "" {
		trashFn := m.trashLocalFn
		if trashFn == nil {
			trashFn = sync2way.MoveToRecycleBin
		}
		if err := trashFn(filepath.Clean(localTarget)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return sess, fmt.Errorf("delete file %s: %w", filepath.Base(localTarget), err)
		}
		// Clean up any sibling references to the trashed file so stale paths aren't shown.
		cleanDel := filepath.Clean(localTarget)
		keptAssets := sess.RightPane.SelectedAssets[:0]
		for _, a := range sess.RightPane.SelectedAssets {
			if a.LocalPath != "" && strings.EqualFold(filepath.Clean(a.LocalPath), cleanDel) {
				continue
			}
			keptAssets = append(keptAssets, a)
		}
		sess.RightPane.SelectedAssets = keptAssets
		for i := range sess.RightPane.BlueprintLayers {
			if sp := sess.RightPane.BlueprintLayers[i].SourcePath; sp != "" && strings.EqualFold(filepath.Clean(sp), cleanDel) {
				sess.RightPane.BlueprintLayers[i].SourcePath = ""
				sess.RightPane.BlueprintLayers[i].PreviewURL = ""
			}
		}
		appendPulseEvent(&sess.Pulse, PulseEvent{
			Kind:      "warn",
			Detail:    "Moved to Recycle Bin: " + filepath.Base(localTarget),
			Timestamp: now,
		})
	} else {
		appendPulseEvent(&sess.Pulse, PulseEvent{
			Kind:      "info",
			Detail:    "Removed from Blueprint: " + clampText(label, 60),
			Timestamp: now,
		})
	}

	// Track removal explicitly for the agent and clean stale Context references if no longer used anywhere in RightPane.
	removalEntry := fmt.Sprintf("Removed %s %q", normKind, label)
	if strings.TrimSpace(localTarget) != "" {
		cleanTarget := filepath.Clean(localTarget)
		removalEntry = fmt.Sprintf("Removed %s %q (%s)", normKind, label, cleanTarget)
		if !isPathReferencedInRightPane(sess.RightPane, cleanTarget) && sess.Context != nil {
			for k, v := range sess.Context {
				if vs, ok := v.(string); ok && strings.TrimSpace(vs) != "" && strings.EqualFold(filepath.Clean(vs), cleanTarget) {
					delete(sess.Context, k)
				}
			}
		}
	}
	sess.UserRemovals = appendUniqueRemoval(sess.UserRemovals, removalEntry)

	if n := len(sess.Checkpoints); n > 0 {
		sess.Checkpoints[n-1].RightPaneSnapshot = cloneRightPane(sess.RightPane)
		sess.Checkpoints[n-1].ContextSnapshot = cloneContextMap(sess.Context)
	}
	sess.UpdatedAt = now
	if err := m.saveSessionLocked(&sess); err != nil {
		return sess, err
	}
	m.emit(sess)
	return sess, nil
}

// ToggleRightPaneItemLock marks an asset, blueprint layer, or output card as locked/unlocked for future turns.
func (m *Manager) ToggleRightPaneItemLock(sessionID, kind, itemID string, locked bool) (Session, error) {
	sess, err := m.GetSession(sessionID)
	if err != nil {
		return Session{}, err
	}
	m.mu.Lock()
	_, busy := m.activeCancels[sess.ID]
	m.mu.Unlock()
	if busy {
		return sess, errors.New("stop the active run before changing item locks")
	}

	label := itemID
	found := false
	normKind := strings.ToLower(strings.TrimSpace(kind))
	switch normKind {
	case "blueprint":
		if sess.Blueprint != nil {
			for i := range sess.Blueprint.Items {
				if sess.Blueprint.Items[i].ID == itemID {
					sess.Blueprint.Items[i].Locked = locked
					label = nonEmptyOr(sess.Blueprint.Items[i].SourceName, itemID)
					found = true
					break
				}
			}
		}
	case "asset":
		for i := range sess.RightPane.SelectedAssets {
			if sess.RightPane.SelectedAssets[i].ID == itemID {
				sess.RightPane.SelectedAssets[i].Locked = locked
				label = sess.RightPane.SelectedAssets[i].Name
				found = true
				break
			}
		}
	case "layer":
		for i := range sess.RightPane.BlueprintLayers {
			l := &sess.RightPane.BlueprintLayers[i]
			key := fmt.Sprintf("%d-%s", l.Order, l.Name)
			if key == itemID || strings.EqualFold(l.Name, itemID) {
				l.Locked = locked
				label = l.Name
				found = true
				break
			}
		}
	case "output":
		for i := range sess.RightPane.Outputs {
			if sess.RightPane.Outputs[i].ID == itemID {
				sess.RightPane.Outputs[i].Locked = locked
				label = sess.RightPane.Outputs[i].Title
				found = true
				break
			}
		}
	default:
		return sess, fmt.Errorf("unknown right pane item kind %q", kind)
	}
	if !found {
		return sess, fmt.Errorf("%s %q not found in right pane", normKind, itemID)
	}

	now := m.now().UTC().Format(time.RFC3339)
	verb := "Unlocked"
	if locked {
		verb = "Locked"
	}
	appendPulseEvent(&sess.Pulse, PulseEvent{
		Kind:      "info",
		Detail:    fmt.Sprintf("%s %s: %s", verb, normKind, clampText(label, 60)),
		Timestamp: now,
	})
	if n := len(sess.Checkpoints); n > 0 {
		sess.Checkpoints[n-1].RightPaneSnapshot = cloneRightPane(sess.RightPane)
	}
	sess.UpdatedAt = now
	if err := m.saveSessionLocked(&sess); err != nil {
		return sess, err
	}
	m.emit(sess)
	return sess, nil
}

func (m *Manager) recoverStaleRunningState(sess *Session) {
	if sess == nil || sess.Status != StatusRunning {
		return
	}
	m.mu.Lock()
	_, active := m.activeCancels[sess.ID]
	m.mu.Unlock()
	if active {
		return
	}
	if len(sess.Checkpoints) > 0 {
		sess.Status = StatusWaitingInput
	} else {
		sess.Status = StatusStopped
	}
	sess.Pulse.CurrentTool = ""
	sess.Pulse.Doing = "Recovered interrupted run — ready to continue"
	_ = m.saveSessionLocked(sess)
}

func (m *Manager) saveGlobalPermissions(rules []string) error {
	doc := map[string]any{"allow": normalizeRuleList(rules)}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteAtomic(filepath.Join(m.baseDir, "studio", "permissions.json"), append(raw, '\n'))
}

func (m *Manager) writeTurnSettingsFile(turnDir string, sessionRules []string) string {
	merged := normalizeRuleList(append(m.ListGlobalPermissions(), sessionRules...))
	if len(merged) == 0 {
		return ""
	}
	settings := map[string]any{
		"permissions": map[string]any{
			"allow": merged,
		},
	}
	raw, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return ""
	}
	p := filepath.Join(turnDir, "settings.json")
	if store.WriteAtomic(p, append(raw, '\n')) != nil {
		return ""
	}
	return p
}

func normalizeRuleList(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, r := range in {
		trimmed := strings.TrimSpace(r)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		out = append(out, trimmed)
	}
	return out
}

func upsertPendingPermission(list *[]PermissionRequest, req PermissionRequest) {
	for i := range *list {
		if (*list)[i].Rule == req.Rule {
			(*list)[i] = req
			return
		}
	}
	*list = append(*list, req)
}

func standardizeSessionTitle(rawTitle string, now time.Time) string {
	t := strings.TrimSpace(rawTitle)
	if t == "" {
		return now.UTC().Format("2006-01-02") + " — Session"
	}
	if len(t) >= 10 && t[4] == '-' && t[7] == '-' &&
		isDigit(t[0]) && isDigit(t[1]) && isDigit(t[2]) && isDigit(t[3]) &&
		isDigit(t[5]) && isDigit(t[6]) && isDigit(t[8]) && isDigit(t[9]) {
		return clampText(t, 100)
	}
	return clampText(now.Format("2006-01-02")+" — "+t, 100)
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func (m *Manager) tailLiveEvents(livePath string, stop <-chan struct{}, done chan<- struct{}, onEvent func(LivePatchEvent)) {
	defer close(done)
	var offset int64
	ticker := time.NewTicker(160 * time.Millisecond)
	defer ticker.Stop()

	drain := func() {
		f, err := os.Open(livePath)
		if err != nil {
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || info.Size() <= offset {
			return
		}
		if _, err := f.Seek(offset, 0); err != nil {
			return
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 16*1024), 512*1024)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			var ev LivePatchEvent
			if json.Unmarshal([]byte(line), &ev) == nil && ev.Type != "" {
				onEvent(ev)
			}
		}
		offset = info.Size()
	}

	for {
		select {
		case <-stop:
			drain()
			return
		case <-ticker.C:
			drain()
		}
	}
}

func (m *Manager) updatePulse(sess *Session, doing, next string) {
	if sess == nil {
		return
	}
	ts := m.now().UTC().Format(time.RFC3339)
	if doing != "" {
		sess.Pulse.Doing = clampText(doing, 140)
		appendPulseEvent(&sess.Pulse, PulseEvent{Kind: "info", Detail: sess.Pulse.Doing, Timestamp: ts})
	}
	if next != "" {
		sess.Pulse.Next = clampText(next, 140)
	}
	sess.Pulse.UpdatedAt = ts
	sess.UpdatedAt = ts
	m.emit(*sess)
}

func (m *Manager) markStoppedOrErr(sess *Session, err error, canceled bool) {
	ts := m.now().UTC().Format(time.RFC3339)
	sess.Pulse.CurrentTool = ""
	sess.Pulse.UpdatedAt = ts
	sess.UpdatedAt = ts
	if errors.Is(err, ai.ErrPermissionDenied) {
		sess.Status = StatusWaitingInput
		sess.LastError = "Tool/MCP approval required — allow or deny the pending rule in Agent Pulse to continue."
		sess.Pulse.Doing = "Waiting for permission decision in Agent Pulse"
		appendPulseEvent(&sess.Pulse, PulseEvent{Kind: "warn", Detail: clampText(err.Error(), 140), Timestamp: ts})
	} else if canceled {
		if len(sess.Checkpoints) > 0 {
			sess.Status = StatusWaitingInput
		} else {
			sess.Status = StatusStopped
		}
		sess.Pulse.Doing = "Stopped by user"
		appendPulseEvent(&sess.Pulse, PulseEvent{Kind: "warn", Detail: "Stopped by user", Timestamp: ts})
	} else {
		sess.Status = StatusError
		sess.LastError = err.Error()
		sess.Pulse.Doing = "Turn failed — see error banner"
		appendPulseEvent(&sess.Pulse, PulseEvent{Kind: "warn", Detail: clampText(err.Error(), 140), Timestamp: ts})
	}
	_ = m.saveSessionLocked(sess)
	m.emit(*sess)
}

func (m *Manager) resolveSkillPaths(workflowID string) (string, string) {
	studioPath := filepath.Join(m.baseDir, "skill", "studio", "SKILL.md")
	if m.skills != nil {
		if p, _ := m.skills.EffectiveSkillPath("shortflow-studio"); p != "" {
			studioPath = p
		}
	}
	wfPath := ""
	switch workflowID {
	case "go-live-prep":
		if m.skills != nil {
			wfPath, _ = m.skills.EffectiveSkillPath("shortflow-go-live-prep")
		}
		if wfPath == "" {
			wfPath = filepath.Join(m.baseDir, "skill", "go-live-prep", "SKILL.md")
		}
	case "thumbnail-only":
		if m.skills != nil {
			wfPath, _ = m.skills.EffectiveSkillPath("shortflow-thumbnail-only")
		}
		if wfPath == "" {
			wfPath = filepath.Join(m.baseDir, "skill", "thumbnail-only", "SKILL.md")
		}
	case "packaging-only":
		if m.skills != nil {
			wfPath, _ = m.skills.EffectiveSkillPath("shortflow-packaging-only")
		}
		if wfPath == "" {
			wfPath = filepath.Join(m.baseDir, "skill", "packaging-only", "SKILL.md")
		}
	default:
		if m.skills != nil {
			if _, p, ok := m.skills.GetCustomWorkflow(workflowID); ok {
				wfPath = p
			}
		}
	}
	return studioPath, wfPath
}

func (m *Manager) sessionPath(sessionID string) string {
	safe := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, sessionID)
	return filepath.Join(m.sessionsDir, safe+".json")
}

func (m *Manager) saveSessionLocked(sess *Session) error {
	raw, err := json.MarshalIndent(sess, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteAtomic(m.sessionPath(sess.ID), append(raw, '\n'))
}

func (m *Manager) emit(sess Session) {
	if m.onEmit != nil {
		m.onEmit(sess)
	}
}

func buildStudioTurnPrompt(in TurnInputEnvelope) string {
	var b strings.Builder
	b.WriteString("You are running inside ShortFlow AI Studio (interactive 3-pane UI mode — NOT a CLI chat).\n")
	b.WriteString("1. First read your Studio UI Contract skill at: ")
	b.WriteString(in.StudioSkillPath)
	b.WriteByte('\n')
	if in.WorkflowSkillPath != "" {
		b.WriteString("2. Read and follow the active workflow skill at: ")
		b.WriteString(in.WorkflowSkillPath)
		b.WriteByte('\n')
	}
	if in.ChannelProfilePath != "" {
		b.WriteString("   (Channel profile / brand brain at: ")
		b.WriteString(in.ChannelProfilePath)
		b.WriteString(")\n")
	}
	b.WriteString("3. Read this turn's complete context & user reply at: ")
	b.WriteString(filepath.Join(filepath.Dir(in.OutputPath), "input.json"))
	b.WriteByte('\n')
	b.WriteString("4. As you inspect files or pick assets, append compact real-time NDJSON lines to: ")
	b.WriteString(in.LiveEventsPath)
	b.WriteByte('\n')
	b.WriteString("5. Do NOT call ask_question (no terminal prompt exists) and do NOT leave background tasks running. Always finish all exports and write one valid JSON TurnOutputEnvelope object to: ")
	b.WriteString(in.OutputPath)
	b.WriteByte('\n')
	if len(in.UserRemovals) > 0 {
		b.WriteString("6. IMPORTANT — User explicitly REMOVED these items from the Right Pane Blueprint; DO NOT use, place in Photopea/AI, or re-add them unless re-attached in attachments[]:\n")
		for _, r := range in.UserRemovals {
			b.WriteString("   - ")
			b.WriteString(r)
			b.WriteByte('\n')
		}
	}
	if len(in.UserLockedItems) > 0 {
		b.WriteString("7. HARD CONSTRAINT — User explicitly LOCKED these Right Pane items; DO NOT alter, remove, rename, or overwrite them (keep them verbatim in both output.json and generated artifacts):\n")
		for _, item := range in.UserLockedItems {
			b.WriteString("   - ")
			b.WriteString(item)
			b.WriteByte('\n')
		}
	}
	if in.CreativeBrief != nil && (in.CreativeBrief.Energy != "" || in.CreativeBrief.ThumbText != "") {
		b.WriteString("8. USER CREATIVE BRIEF — Honor without re-asking:\n")
		if in.CreativeBrief.Energy != "" {
			b.WriteString("   - Energy / Tone: ")
			b.WriteString(in.CreativeBrief.Energy)
			b.WriteByte('\n')
		}
		if in.CreativeBrief.ThumbText != "" {
			b.WriteString("   - Thumbnail Text Policy: ")
			if in.CreativeBrief.ThumbText == "none" {
				b.WriteString("NO text on thumbnail\n")
			} else {
				b.WriteString("short (2-4 bold words)\n")
			}
		}
	}
	if in.BlueprintInput != nil && (in.BlueprintInput.CompositionStyle != "" || len(in.BlueprintInput.Items) > 0) {
		style := nonEmptyOr(in.BlueprintInput.CompositionStyle, "auto")
		b.WriteString("9. UNIFIED BLUEPRINT BOARD (Composition Style: " + style + ") — Single source of truth for BOTH user-supplied and AI-created assets. Emit updates via `live.jsonl` (`blueprint_result`) and `output.json` (`rightPane.blueprintResults[]`) — do NOT duplicate entries in `rightPane.selectedAssets[]`:\n")
		var activeComposites []string
		for _, o := range in.CurrentRightPane.Outputs {
			if isCompositeOutputItem(o) && strings.TrimSpace(o.LocalPath) != "" {
				activeComposites = append(activeComposites, o.LocalPath)
			}
		}
		if len(activeComposites) > 0 {
			b.WriteString("   NEVER set `blueprintResults[].resultPath` to any final composite thumbnail or QA grid (" + strings.Join(activeComposites, ", ") + ", `*_qa_grid.png`).")
		} else {
			b.WriteString("   NEVER set `blueprintResults[].resultPath` to the final composite thumbnail (`*_1920x1080.png`/`.jpg`, `*_1080x1920.png`/`.jpg`, `*_qa_grid.png`).")
		}
		b.WriteString(" Only populate `resultPath` when you saved a genuinely isolated adapted/extracted/rendered asset file (e.g., `hero_cutout.png`, `bg_clean.jpg`, `text_styled.png`). For in-canvas Photopea edits without a standalone file, leave `resultPath` empty and summarize in `summary`. For brand-new standalone AI-created assets (e.g., scrim, signature bar, extracted badge), emit a new `blueprintResults[]` item with `origin: \"ai\"`, unique `itemId`, `sourcePath`, canonical `role`, `purpose`, and `summary`.\n")
		b.WriteString("   Canonical roles: `auto`, `hero`, `background`, `logo`, `text_plate`, `font_style`, `badge`, `signature`, `scrim`, `overlay`, `layout_reference`, `mood_reference`. If an item has `role=auto`, assign the real canonical role in `blueprintResults[].role`.\n")
		for _, it := range in.BlueprintInput.Items {
			lockTag := ""
			if it.Locked {
				lockTag = " [LOCKED — DO NOT ALTER OR OVERWRITE]"
			}
			originTag := ""
			if it.Origin == "ai" {
				originTag = " [AI]"
			}
			b.WriteString(fmt.Sprintf("   - [%s]%s %s (%s) | role=%s | mode=%s%s\n", it.ID, originTag, it.SourceName, it.SourcePath, it.Role, it.Mode, lockTag))
			if it.Role == "font_style" && it.Mode == "ai_render_style" {
				b.WriteString("     -> FONT RULE: Do NOT substitute a stock Photopea font; use image generation to render this exact typography style/texture/bevel with customText (or chosen hook).\n")
			}
			if it.CustomText != "" {
				b.WriteString("     -> customText: " + it.CustomText + "\n")
			}
			if it.Placement != "" && it.Placement != "auto" {
				b.WriteString("     -> placement: " + it.Placement + "\n")
			}
			if len(it.Tweaks) > 0 {
				b.WriteString("     -> tweaks: " + strings.Join(it.Tweaks, ", ") + "\n")
			}
			if it.Note != "" {
				b.WriteString("     -> note: " + it.Note + "\n")
			}
		}
	}
	var optOuts []string
	for _, a := range in.Answers {
		for _, oid := range a.OptionIDs {
			if oid == "__none__" {
				label := nonEmptyOr(a.Prompt, a.QuestionID)
				optOuts = append(optOuts, label)
				break
			}
		}
	}
	if len(optOuts) > 0 {
		b.WriteString("10. HARD USER OPT-OUTS — User explicitly chose NONE / DO NOT INCLUDE; omit completely and do NOT re-ask:\n")
		for _, o := range optOuts {
			b.WriteString("   - " + o + "\n")
		}
	}
	if in.QAGridEndpoint != "" {
		b.WriteString("11. VISUAL GRID QA ENDPOINT — After exporting a draft PNG, call GET " + in.QAGridEndpoint + "?path=<url-encoded-png-path> to render a 10% coordinate grid + YouTube safe zone overlay (<stem>_qa_grid.png), inspect it visually, and fix any collision in 1 pass.\n")
	}
	if in.PhotopeaStatus != nil && in.PhotopeaStatus.Running {
		psdHint := ""
		if p, ok := in.LockedContext["psdPath"].(string); ok && strings.TrimSpace(p) != "" {
			psdHint = " Session PSD: " + filepath.Clean(p) + "."
		}
		b.WriteString("12. PERSISTENT PHOTOPEA CANVAS — ShortFlow keeps one embedded Photopea canvas connected across turns (port " + strconv.Itoa(in.PhotopeaStatus.Port) + ")." + psdHint + " Always call `photopea_get_document_info` first: if this session's document is already open, edit the live canvas in-place (do NOT call `photopea_open_file` or re-import assets). If no doc is open and `psdPath` exists, call `photopea_open_file(psdPath)` in 1 step. If a different session's doc is open, close it without overwriting that file before opening/creating this session's doc.\n")
	}
	return b.String()
}

func mapBlueprintItemToAttachmentRole(role, mode string) string {
	switch role {
	case "font_style":
		return "font_style_reference"
	case "layout_reference":
		return "layout_reference"
	case "mood_reference":
		return "mood_reference"
	case "hero", "background", "logo", "text_plate", "badge", "signature", "scrim", "overlay":
		if mode == "inspo" {
			return role + "_reference"
		}
		return role
	default:
		return "auto"
	}
}

func compactRightPaneForInput(rp RightPaneState, phases []PhaseNode, activePhaseID string) RightPaneState {
	out := cloneRightPane(rp)
	for i := range out.SelectedAssets {
		out.SelectedAssets[i].PreviewURL = ""
	}
	for i := range out.BlueprintLayers {
		out.BlueprintLayers[i].PreviewURL = ""
	}
	if len(out.Outputs) == 0 {
		return out
	}
	completed := map[string]bool{}
	for _, ph := range phases {
		if ph.Status == "completed" && ph.ID != activePhaseID {
			completed[ph.ID] = true
		}
	}
	for i := range out.Outputs {
		o := &out.Outputs[i]
		o.PreviewURL = ""
		if o.Locked || o.Kind == "copy" || !completed[o.PhaseID] {
			continue
		}
		if len([]rune(o.Content)) > 240 {
			o.Content = clampText(o.Content, 240) + " [compacted]"
		}
	}
	return out
}

func buildUserLockedSummary(rp RightPaneState, bp *BlueprintInput) []string {
	var out []string
	for _, a := range rp.SelectedAssets {
		if a.Locked {
			entry := fmt.Sprintf("Locked asset %q (role=%s)", a.Name, a.Role)
			if a.LocalPath != "" {
				entry += fmt.Sprintf(" [%s]", a.LocalPath)
			}
			out = append(out, entry)
		}
	}
	for _, l := range rp.BlueprintLayers {
		if l.Locked {
			entry := fmt.Sprintf("Locked layer %d %q (role=%s)", l.Order, l.Name, l.Role)
			if l.Text != "" {
				entry += fmt.Sprintf(" text=%q", l.Text)
			}
			out = append(out, entry)
		}
	}
	for _, o := range rp.Outputs {
		if o.Locked {
			out = append(out, fmt.Sprintf("Locked output %q (id=%s, kind=%s)", o.Title, o.ID, o.Kind))
		}
	}
	if bp != nil {
		for _, it := range bp.Items {
			if it.Locked {
				entry := fmt.Sprintf("Locked blueprint item %s %q (role=%s, mode=%s)", it.ID, it.SourceName, it.Role, it.Mode)
				if it.Result != nil && it.Result.ResultPath != "" {
					entry += fmt.Sprintf(" result=%s", it.Result.ResultPath)
				}
				out = append(out, entry)
			}
		}
	}
	return out
}

func isPathReferencedInRightPane(rp RightPaneState, cleanPath string) bool {
	for _, a := range rp.SelectedAssets {
		if a.LocalPath != "" && strings.EqualFold(filepath.Clean(a.LocalPath), cleanPath) {
			return true
		}
	}
	for _, l := range rp.BlueprintLayers {
		if l.SourcePath != "" && strings.EqualFold(filepath.Clean(l.SourcePath), cleanPath) {
			return true
		}
	}
	return false
}

func appendUniqueRemoval(existing []string, entry string) []string {
	for _, e := range existing {
		if strings.EqualFold(e, entry) {
			return existing
		}
	}
	out := append(existing, entry)
	if len(out) > 25 {
		out = out[len(out)-25:]
	}
	return out
}

func filterOutReattachedRemovals(existing []string, atts []TurnAttachment) []string {
	out := make([]string, 0, len(existing))
	for _, rem := range existing {
		lowerRem := strings.ToLower(rem)
		reattached := false
		for _, a := range atts {
			if a.LocalPath != "" && strings.Contains(lowerRem, strings.ToLower(filepath.Clean(a.LocalPath))) {
				reattached = true
				break
			}
		}
		if !reattached {
			out = append(out, rem)
		}
	}
	return out
}

func buildUICapabilities() map[string]any {
	return map[string]any{
		"maxQuestionsPerTurn":    maxQuestionsPerTurn,
		"maxOptionsPerQuestion":  maxOptionsPerQuestion,
		"centerAlwaysHasWriteIn": true,
		"doNotIncludeOtherOption": true,
		"rightPanePhaseLinked":   true,
		"rightPaneSupportsJoin":  true,
		"rightPaneAssetRoles":    []string{"background", "hero", "font_style", "badge", "signature", "reference", "background_reference", "hero_reference", "font_style_reference", "badge_reference", "signature_reference", "layout_reference", "mood_reference", "other"},
		"rightPaneOutputKinds":   []string{"copy", "markdown", "image", "file"},
		"rightPaneActionKinds":   []string{"open_photopea", "open_path", "open_url", "approve_gate", "restart_phase", "custom"},
		"guardrails": []string{
			"Keep pulse.understanding <= 220 chars and pulse.doing / pulse.next <= 140 chars.",
			"Tag rightPane items with phaseId matching the phase they belong to (defaults to activePhaseId).",
			"Set rightPane.linkedPhaseIds (and optional joinedTabTitle) when a question spans multiple phases.",
			"Always explain WHY each asset in rightPane.selectedAssets is selected via its purpose field.",
			"Respect attachments[].role when the user picks 'Add as' (direct role like 'background'/'hero' means use the exact file; '*_reference' and 'layout_reference' mean inspiration/composition reference only, not direct compositing).",
			"Strictly preserve any Right Pane item with locked: true (and listed in userLockedItems[]) — do not modify, delete, or overwrite it during tweak turns.",
			"Never emit raw HTML/JS or self-approve user approval gates.",
			"Do not call ask_question; express all questions via output.json questions[].",
		},
	}
}

func buildDecisionLog(checkpoints []Checkpoint, maxEntries int) []DecisionLogEntry {
	if len(checkpoints) == 0 || maxEntries <= 0 {
		return nil
	}
	start := 0
	if len(checkpoints) > maxEntries {
		start = len(checkpoints) - maxEntries
	}
	out := make([]DecisionLogEntry, 0, len(checkpoints)-start)
	for _, cp := range checkpoints[start:] {
		user := strings.TrimSpace(cp.UserWriteIn)
		if len(cp.SubmittedAnswers) > 0 {
			ansParts := make([]string, 0, len(cp.SubmittedAnswers))
			for _, a := range cp.SubmittedAnswers {
				part := strings.Join(a.OptionTexts, ", ")
				if w := strings.TrimSpace(a.WriteIn); w != "" {
					if part != "" {
						part += " + " + w
					} else {
						part = w
					}
				}
				if part != "" {
					ansParts = append(ansParts, part)
				}
			}
			if len(ansParts) > 0 {
				joined := strings.Join(ansParts, "; ")
				if user != "" {
					user = joined + " | " + user
				} else {
					user = joined
				}
			}
		}
		out = append(out, DecisionLogEntry{
			Index:   cp.Index,
			PhaseID: cp.PhaseID,
			User:    clampText(user, 160),
			Summary: clampText(strings.TrimSpace(cp.TurnSummary), 180),
		})
	}
	return out
}

func summarizeUserTurnInput(writeIn string, answers []AnswerSubmission, attCount int) string {
	parts := []string{}
	if len(answers) > 0 {
		parts = append(parts, fmt.Sprintf("%d answer(s)", len(answers)))
	}
	if strings.TrimSpace(writeIn) != "" {
		parts = append(parts, "\""+clampText(strings.TrimSpace(writeIn), 60)+"\"")
	}
	if attCount > 0 {
		parts = append(parts, fmt.Sprintf("%d attachment(s)", attCount))
	}
	if len(parts) == 0 {
		return "Submitted turn"
	}
	return "User: " + strings.Join(parts, " · ")
}

func classifyPreviewKind(name string, isDir bool) string {
	if isDir {
		return "dir"
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp":
		return "image"
	case ".mp4", ".mov", ".mkv", ".webm", ".m4v":
		return "video"
	case ".wav", ".mp3", ".ogg", ".aac", ".flac":
		return "audio"
	case ".ttf", ".otf", ".woff", ".woff2":
		return "font"
	case ".md", ".txt", ".json", ".yaml", ".yml", ".ps1":
		return "text"
	default:
		return "file"
	}
}

func phaseOrderAfter(phases []PhaseNode, targetID, candidateID string) bool {
	seenTarget := false
	for _, p := range phases {
		if p.ID == targetID {
			seenTarget = true
			continue
		}
		if seenTarget && p.ID == candidateID {
			return true
		}
	}
	return false
}

func clonePulse(p PulseState) PulseState {
	out := p
	if p.RecentEvents != nil {
		out.RecentEvents = append([]PulseEvent(nil), p.RecentEvents...)
	}
	return out
}

func clonePhases(in []PhaseNode) []PhaseNode {
	if in == nil {
		return nil
	}
	out := make([]PhaseNode, len(in))
	for i, ph := range in {
		out[i] = ph
		if ph.SubPhases != nil {
			out[i].SubPhases = append([]SubPhaseNode(nil), ph.SubPhases...)
		}
	}
	return out
}

func cloneQuestions(in []QuestionItem) []QuestionItem {
	if in == nil {
		return nil
	}
	out := make([]QuestionItem, len(in))
	for i, q := range in {
		out[i] = q
		if q.Options != nil {
			out[i].Options = append([]QuestionOption(nil), q.Options...)
		}
	}
	return out
}

func cloneRightPane(in RightPaneState) RightPaneState {
	out := in
	if in.LinkedPhaseIDs != nil {
		out.LinkedPhaseIDs = append([]string(nil), in.LinkedPhaseIDs...)
	}
	if in.SelectedAssets != nil {
		out.SelectedAssets = append([]SelectedAssetItem(nil), in.SelectedAssets...)
	}
	if in.BlueprintLayers != nil {
		out.BlueprintLayers = append([]BlueprintLayer(nil), in.BlueprintLayers...)
	}
	if in.Outputs != nil {
		out.Outputs = append([]OutputItem(nil), in.Outputs...)
	}
	if in.Actions != nil {
		out.Actions = append([]UIAction(nil), in.Actions...)
	}
	return out
}

func cloneContextMap(in map[string]any) map[string]any {
	if in == nil {
		return map[string]any{}
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return map[string]any{}
	}
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil || out == nil {
		return map[string]any{}
	}
	return out
}

func cloneAnswers(in []AnswerSubmission) []AnswerSubmission {
	if in == nil {
		return nil
	}
	out := make([]AnswerSubmission, len(in))
	for i, a := range in {
		out[i] = a
		if a.OptionIDs != nil {
			out[i].OptionIDs = append([]string(nil), a.OptionIDs...)
		}
		if a.OptionTexts != nil {
			out[i].OptionTexts = append([]string(nil), a.OptionTexts...)
		}
	}
	return out
}

func cloneAttachments(in []TurnAttachment) []TurnAttachment {
	if in == nil {
		return nil
	}
	return append([]TurnAttachment(nil), in...)
}
