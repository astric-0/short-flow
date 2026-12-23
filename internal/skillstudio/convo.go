package skillstudio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/store"
	"short-flow/internal/studio"
	"strings"
)

func safeThreadKey(raw string) string {
	cleaned := sanitizeSlug(strings.ReplaceAll(strings.TrimSpace(raw), ":", "-"))
	if cleaned == "" {
		return "new"
	}
	return cleaned
}

func (m *Manager) threadPath(threadKey string) string {
	return filepath.Join(m.threadsDir, safeThreadKey(threadKey)+".json")
}

func (m *Manager) loadThreadLocked(threadKey string) ConvoThread {
	tk := nonEmpty(strings.TrimSpace(threadKey), "new")
	p := m.threadPath(tk)
	raw, err := os.ReadFile(p)
	if err == nil {
		var th ConvoThread
		if json.Unmarshal(raw, &th) == nil && len(th.Messages) > 0 {
			if th.ThreadKey == "" {
				th.ThreadKey = tk
			}
			return th
		}
	}
	return ConvoThread{
		ThreadKey: tk,
		Messages:  []ConvoMessage{},
	}
}

func (m *Manager) saveThreadLocked(th ConvoThread) error {
	if strings.TrimSpace(th.ThreadKey) == "" {
		th.ThreadKey = "new"
	}
	raw, err := json.MarshalIndent(th, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteAtomic(m.threadPath(th.ThreadKey), append(raw, '\n'))
}

func (m *Manager) loadAllThreads() map[string]ConvoThread {
	out := make(map[string]ConvoThread)
	entries, err := os.ReadDir(m.threadsDir)
	if err != nil {
		return out
	}
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(strings.ToLower(ent.Name()), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(m.threadsDir, ent.Name()))
		if err != nil {
			continue
		}
		var th ConvoThread
		if json.Unmarshal(raw, &th) != nil || th.ThreadKey == "" {
			continue
		}
		out[th.ThreadKey] = th
	}
	return out
}

// ClearThread resets a Skill Studio conversation thread (moves file to Recycle Bin when trashFn is set).
func (m *Manager) ClearThread(threadKey string) (StudioState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.threadPath(threadKey)
	if _, err := os.Stat(p); err == nil {
		if m.trashFn != nil {
			if err := m.trashFn(p); err != nil && !errors.Is(err, os.ErrNotExist) {
				return m.ListState(), err
			}
		}
	}
	return m.ListState(), nil
}

// MarkDraftApplied marks a proposed draft message in a convo thread as applied to the editor.
func (m *Manager) MarkDraftApplied(threadKey, messageID string) (StudioState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	th := m.loadThreadLocked(threadKey)
	changed := false
	for i := range th.Messages {
		if th.Messages[i].ID == messageID && th.Messages[i].Draft != nil {
			th.Messages[i].DraftApplied = true
			changed = true
			break
		}
	}
	if changed {
		th.UpdatedAt = m.now().UTC().Format("2006-01-02T15:04:05Z07:00")
		if err := m.saveThreadLocked(th); err != nil {
			return StudioState{}, err
		}
	}
	return m.ListState(), nil
}

// SendConvoTurn runs one conversational Skill Architect turn using ShortFlow-adapted `skill-author` rules
// and, strictly ONLY when req.Mode is "session_audit" or "discover_sessions", forensic digests of past Studio sessions.
func (m *Manager) SendConvoTurn(
	ctx context.Context,
	req ConvoRequest,
	ag store.AgentConfig,
	model, effort, notesRootDir, assetsRootDir string,
) (StudioState, ConvoThread, error) {
	if m.runner == nil {
		return StudioState{}, ConvoThread{}, errors.New("AI runner unavailable")
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "chat"
	}
	userText := strings.TrimSpace(req.Message)
	switch mode {
	case "session_audit":
		if userText == "" {
			userText = "Analyze past AI Studio sessions for this skill to uncover frustration points, flow rewinds, removed items, or friction, and recommend improvements before drafting."
		}
	case "discover_sessions":
		if userText == "" {
			userText = "Analyze past AI Studio sessions using skill-author's 3 Harvest Gates (Repeats, Portable, Non-obvious) and recommend repeatable skills or built-in tweaks along with the best AI layouts."
		}
	default:
		if userText == "" {
			return StudioState{}, ConvoThread{}, errors.New("message cannot be empty")
		}
	}

	threadKey := nonEmpty(strings.TrimSpace(req.ThreadKey), nonEmpty(strings.TrimSpace(req.SkillKey), "new"))

	m.mu.Lock()
	th := m.loadThreadLocked(threadKey)
	if th.SkillKey == "" && strings.TrimSpace(req.SkillKey) != "" {
		th.SkillKey = strings.TrimSpace(req.SkillKey)
	}
	prevConvID := th.HeadConversationID
	m.mu.Unlock()

	nowISO := m.now().UTC().Format("2006-01-02T15:04:05Z07:00")
	userMsg := ConvoMessage{
		ID:        fmt.Sprintf("msg-u-%d", m.now().UnixNano()),
		Role:      "user",
		Mode:      mode,
		Text:      userText,
		Timestamp: nowISO,
	}

	st := m.ListState()
	var activeRec *SkillRecord
	if sk := strings.TrimSpace(req.SkillKey); sk != "" {
		rec := findRecordByKey(st.Skills, sk)
		if rec.Key != "" {
			activeRec = &rec
		}
	}

	// Compact skill catalog for `skill-author`'s >=70% overlap check.
	type catalogEntry struct {
		Key         string `json:"key"`
		Kind        string `json:"kind"`
		Slug        string `json:"slug"`
		Name        string `json:"name"`
		LayoutID    string `json:"layoutId"`
		Description string `json:"description"`
	}
	catalog := make([]catalogEntry, 0, len(st.Skills))
	for _, s := range st.Skills {
		lid := "none"
		if s.Workflow != nil && s.Workflow.LayoutID != "" {
			lid = s.Workflow.LayoutID
		}
		catalog = append(catalog, catalogEntry{
			Key:         s.Key,
			Kind:        string(s.Kind),
			Slug:        s.Slug,
			Name:        s.Name,
			LayoutID:    lid,
			Description: clipStr(s.Description, 140),
		})
	}

	// STRICT OPT-IN: Past Studio session digests are ONLY compiled & included when user requests session analysis.
	var sessionDigests []SessionDigest
	if mode == "session_audit" || mode == "discover_sessions" {
		var sessions []studio.Session
		if m.sessionsFn != nil {
			sessions = m.sessionsFn()
		}
		var filterRec *SkillRecord
		if mode == "session_audit" && activeRec != nil {
			filterRec = activeRec
		}
		sessionDigests = buildSessionDigests(sessions, filterRec, 12)
	}

	turnDir := filepath.Join(m.draftDir, fmt.Sprintf("convo-%d", m.now().UnixNano()))
	if err := os.MkdirAll(turnDir, 0o755); err != nil {
		return StudioState{}, th, err
	}
	inputPath := filepath.Join(turnDir, "input.json")
	outputPath := filepath.Join(turnDir, "output.json")

	studioProtocolPath, _ := m.skills.EffectiveSkillPath("shortflow-studio")
	envelope := map[string]any{
		"mode":               mode,
		"threadKey":          threadKey,
		"skillKey":           strings.TrimSpace(req.SkillKey),
		"userMessage":        userText,
		"preferredLayoutId":  strings.TrimSpace(req.PreferredLayoutID),
		"currentMarkdown":    req.CurrentMarkdown,
		"existingSkills":     catalog,
		"availableLayouts":   st.Layouts,
		"studioProtocolPath":   studioProtocolPath,
		"shortflowConstraints": shortflowProjectConstraints(),
		"notesRootDir":         notesRootDir,
		"assetsRootDir":      assetsRootDir,
		"recentThreadTurns":  tailMessages(th.Messages, 6),
		"outputPath":         outputPath,
	}
	if len(sessionDigests) > 0 {
		envelope["sessionDigests"] = sessionDigests
	} else if mode == "session_audit" || mode == "discover_sessions" {
		envelope["sessionDigests"] = []SessionDigest{}
	}

	rawIn, _ := json.MarshalIndent(envelope, "", "  ")
	if err := store.WriteAtomic(inputPath, append(rawIn, '\n')); err != nil {
		return StudioState{}, th, err
	}

	prompt := buildArchitectConvoPrompt(mode, inputPath, studioProtocolPath, outputPath)

	extraDirs := []string{}
	if m.skills != nil {
		extraDirs = append(extraDirs, m.skills.BaseDir())
		if r := m.skills.AgentSkillsRoot(); r != "" {
			extraDirs = append(extraDirs, r)
		}
	}

	rawRes, err := m.runner.RunJSON(ctx, ai.RunRequest{
		Agent:          ag,
		Model:          model,
		Effort:         effort,
		ConversationID: prevConvID,
		BundleDir:      turnDir,
		SkillDir:       filepath.Dir(studioProtocolPath),
		ExtraDirs:      extraDirs,
		ContextPath:    inputPath,
		OutputPath:     outputPath,
		ShortID:        "skill-studio-convo",
		Prompt:         prompt,
	})
	if err != nil {
		return StudioState{}, th, err
	}

	var parsed ArchitectTurnResponse
	if err := json.Unmarshal(rawRes.JSON, &parsed); err != nil {
		return StudioState{}, th, fmt.Errorf("parse Skill Architect JSON: %w", err)
	}
	if strings.TrimSpace(parsed.Reply) == "" && parsed.ProposedDraft == nil && len(parsed.Recommendations) == 0 && len(parsed.SessionFindings) == 0 {
		return StudioState{}, th, errors.New("Skill Architect returned an empty response")
	}

	if parsed.ProposedDraft != nil {
		d := parsed.ProposedDraft
		d.Slug = sanitizeSlug(nonEmpty(d.Slug, d.Name))
		if d.Slug == "" {
			d.Slug = "custom-skill"
		}
		d.Name = nonEmpty(strings.TrimSpace(d.Name), d.Slug)
		d.Badge = nonEmpty(strings.TrimSpace(d.Badge), "Custom")
		if !isValidLayoutID(d.RecommendedLayoutID) {
			d.RecommendedLayoutID = "studio-3pane"
		}
		d.StarterOptions = cleanOptions(d.StarterOptions)
		d.Phases = cleanPhases(d.Phases)
		if strings.TrimSpace(d.Markdown) == "" {
			parsed.ProposedDraft = nil
		}
	}

	replyText := strings.TrimSpace(parsed.Reply)
	if replyText == "" && parsed.ProposedDraft != nil {
		replyText = nonEmpty(parsed.ProposedDraft.Summary, fmt.Sprintf("Prepared draft for **%s** (`%s`).", parsed.ProposedDraft.Name, parsed.ProposedDraft.RecommendedLayoutID))
	}

	assistantMsg := ConvoMessage{
		ID:              fmt.Sprintf("msg-a-%d", m.now().UnixNano()),
		Role:            "assistant",
		Mode:            mode,
		Text:            replyText,
		Timestamp:       m.now().UTC().Format("2006-01-02T15:04:05Z07:00"),
		Recommendations: cleanRecommendations(parsed.Recommendations),
		SessionFindings: parsed.SessionFindings,
		Draft:           parsed.ProposedDraft,
	}

	m.mu.Lock()
	th = m.loadThreadLocked(threadKey)
	if th.SkillKey == "" && strings.TrimSpace(req.SkillKey) != "" {
		th.SkillKey = strings.TrimSpace(req.SkillKey)
	}
	if strings.TrimSpace(rawRes.ConversationID) != "" {
		th.HeadConversationID = strings.TrimSpace(rawRes.ConversationID)
	}
	th.Messages = append(th.Messages, userMsg, assistantMsg)
	if len(th.Messages) > 40 {
		th.Messages = th.Messages[len(th.Messages)-40:]
	}
	th.UpdatedAt = assistantMsg.Timestamp
	if err := m.saveThreadLocked(th); err != nil {
		m.mu.Unlock()
		return StudioState{}, th, err
	}
	m.mu.Unlock()

	return m.ListState(), th, nil
}

func buildArchitectConvoPrompt(mode, inputPath, studioProtocolPath, outputPath string) string {
	modeDirective := ""
	switch mode {
	case "chat":
		modeDirective = `MODE = "chat" (Conversational Discussion — Discuss BEFORE Editing):
- The user wants to discuss, ask questions, check overlap, explore tradeoffs, or refine ideas BEFORE touching SKILL.md.
- Keep "proposedDraft": null UNLESS the user explicitly asked you to produce/write the updated SKILL.md right now.
- Apply skill-author's >=70% overlap check against existingSkills[]: tell the user honestly if extending an existing skill beats creating a duplicate.
- Ask concise clarifying questions when workflow triggers, phases, or UI layout fit are still ambiguous.`
	case "draft":
		modeDirective = `MODE = "draft" (Produce Concrete Skill / Edit Draft):
- Produce a complete "proposedDraft" object ready to apply to the Skill Studio editor.
- Choose the BEST layout from availableLayouts[] and justify it in "layoutRationale".
- If editing a built-in ShortFlow skill or custom "studio-3pane" skill, strictly preserve shortflow-studio protocol contracts (questions[] without "Other", live.jsonl pulse/updates, rightPane layers/outputs, Save to ShortFlow Notes — never terminal ask_question or Notion). Whenever a skill writes to ShortFlow Notes, ALWAYS instruct it to split deliverables into dedicated "## Heading" sections (including separate sections per promo platform such as "## YouTube Community Post", "## Discord Going-Live Promo", "## Instagram Story Promo") and wrap every copyable block inside fenced code blocks (triple-backtick text blocks) so users can copy effortlessly.
- Follow skill-author standards: valid YAML frontmatter (name matching slug, third-person description with trigger phrases), concise SKILL.md under ~200 lines, PowerShell-accurate commands, zero secrets or personal paths.`
	case "session_audit":
		modeDirective = `MODE = "session_audit" (Opt-In Past Session Forensics for This Skill):
- Analyze sessionDigests[] (which contains real user rewinds/branch restarts, Right Pane item removals, manual stops, errors, denied permissions, and write-in corrections).
- Pinpoint concrete frustration points, missing questions, wrong assumptions, or flow ordering mismatches in "sessionFindings[]", citing exact sessionTitle & evidence from sessionDigests[].
- Provide actionable tweaks in "recommendations[]" (with ready-to-run "draftPrompt" strings so the user can 1-click generate edits).
- Set "proposedDraft": null unless the user also explicitly asked you to rewrite SKILL.md in the same turn.`
	case "discover_sessions":
		modeDirective = `MODE = "discover_sessions" (Opt-In New Skill Discovery from Past Sessions via skill-author):
- Scan sessionDigests[] across workflows & Brainstorm ("adhoc") sessions using skill-author's 3 Harvest Gates:
  1. Repeats (happens repeatedly), 2. Portable (works across topics/videos/streams), 3. Non-obvious (required multiple user corrections, write-ins, or specific steps).
- Check existingSkills[] for >=70% overlap: label candidates "create_skill" or "extend_existing" (naming targetSkillKey) accordingly.
- Recommend which registered AI Layout from availableLayouts[] fits each candidate best.
- Populate "sessionFindings[]" with observed patterns and "recommendations[]" with clear clickable proposals ("draftPrompt" filled cleanly). Set "proposedDraft": null unless user specifically asked to draft one right now.`
	}

	return fmt.Sprintf(`You are ShortFlow's Skill Architect inside Skill Studio, combining ShortFlow's AI Layout awareness with adapted skill-author standards.
1. Read the full turn context JSON at: %s (pay close attention to "shortflowConstraints[]" and "availableLayouts[]").
2. Optionally inspect ShortFlow's 3-Pane AI Studio protocol at: %s
3. %s
4. CRITICAL UI COMPATIBILITY & HONESTY RULES:
   - Never author instructions that conflict with "shortflowConstraints[]" or break ShortFlow's UI (e.g., never call terminal ask_question, never add an "Other" option, never reference Notion, never emit raw HTML/JS in Right Pane, never move/delete Assets or Notes files directly when ShortFlow's 2-way Local+Drive UI owns those actions, never encourage deep single-file subfolder sprawl in Assets, and never close Photopea before approval).
   - Only cite facts, sessions, turn counts, or skills actually observed in input.json / currentMarkdown / studioProtocolPath. If sessionDigests[] is empty or omitted, say so honestly rather than guessing.
5. Write ONLY one valid JSON object to %q matching:
{
  "reply": "Clear Markdown response for the user (concise, honest, tradeoffs noted)",
  "recommendations": [
    {
      "id": "rec-1",
      "title": "Concise actionable suggestion title",
      "rationale": "Why this helps + overlap / layout note",
      "suggestedAction": "update_skill | create_skill | extend_existing",
      "targetSkillKey": "optional key if extending/updating existing skill",
      "draftPrompt": "Self-contained prompt the UI can send to draft this change"
    }
  ],
  "sessionFindings": [
    {
      "sessionId": "real sessionId from sessionDigests",
      "sessionTitle": "real sessionTitle",
      "signalType": "frustration | flow_change | removal | stop | error | repeat_pattern",
      "evidence": "Observed signal from turns/removals/branches",
      "recommendation": "What skill tweak prevents this"
    }
  ],
  "proposedDraft": null OR {
    "slug": "lowercase-kebab-slug",
    "name": "Human Workflow Name",
    "description": "Concise 1-sentence description",
    "recommendedLayoutId": "studio-3pane | none",
    "layoutRationale": "Why this registered AI Layout fits best",
    "badge": "Custom",
    "starterPrompt": "Opening question if using studio-3pane",
    "starterPlaceholder": "Placeholder for write-in",
    "starterOptions": [{"id": "opt-1", "label": "Quick option", "hint": "Why choose", "recommended": true}],
    "phases": [{"id": "phase-1", "title": "Phase Title"}],
    "markdown": "---\nname: ...\ndescription: >-\n  ...\n---\n\n# ...\n",
    "summary": "Brief summary of proposed changes"
  }
}`, inputPath, studioProtocolPath, modeDirective, outputPath)
}

func cleanRecommendations(in []SkillRecommendation) []SkillRecommendation {
	if len(in) == 0 {
		return nil
	}
	out := make([]SkillRecommendation, 0, len(in))
	for i, r := range in {
		title := strings.TrimSpace(r.Title)
		if title == "" {
			continue
		}
		out = append(out, SkillRecommendation{
			ID:              nonEmpty(strings.TrimSpace(r.ID), fmt.Sprintf("rec-%d", i+1)),
			Title:           title,
			Rationale:       strings.TrimSpace(r.Rationale),
			SuggestedAction: nonEmpty(strings.TrimSpace(r.SuggestedAction), "update_skill"),
			TargetSkillKey:  strings.TrimSpace(r.TargetSkillKey),
			DraftPrompt:     nonEmpty(strings.TrimSpace(r.DraftPrompt), title),
		})
	}
	return out
}

func tailMessages(msgs []ConvoMessage, max int) []map[string]string {
	if len(msgs) == 0 {
		return nil
	}
	start := 0
	if len(msgs) > max {
		start = len(msgs) - max
	}
	out := make([]map[string]string, 0, len(msgs)-start)
	for _, m := range msgs[start:] {
		out = append(out, map[string]string{
			"role": m.Role,
			"mode": m.Mode,
			"text": clipStr(m.Text, 500),
		})
	}
	return out
}

// shortflowProjectConstraints encodes ShortFlow's real UI boundaries, shortcomings, and platform rules
// so Skill Studio never drafts instructions that break the app or fight 2-way Local/Drive sync.
func shortflowProjectConstraints() []string {
	return []string{
		"No interactive CLI prompts: Headless runs block/reject ask_question. Use studio-3pane output.json questions[] (max 4 questions, max 8 options each, NEVER include an 'Other' option because a write-in input always renders) or return structured JSON for ShortFlow confirmation modals.",
		"No raw HTML/CSS/JS or custom widgets in Right Pane: Only emit allowlisted structured items (selectedAssets[], blueprintLayers[], outputs[] of copy|markdown|image|file, and actions[] of open_photopea|open_path|open_url|approve_gate|restart_phase|custom).",
		"Respect Left Explorer & Assets Library 2-way sync: Honor attachments[].role ('background', 'hero', etc.) vs '*_reference' inspiration roles. Never instruct an agent to directly Move-Item/Remove-Item inside mapped Assets/Notes/OBS folders (ShortFlow handles atomic Local+Drive moves & Recycle Bin trashing via approval UI).",
		"Keep Assets categories shallow & clean: When authoring organizer/triage skills, prefer existing top-level folders (e.g. Wallpaper, Mascot) and avoid deep nested folders or single-file subfolders.",
		"Use ShortFlow Notes instead of Notion: ShortFlow has NO Notion integration. Save Notes under notesRootDir with YAML frontmatter, separate '##' sections per deliverable and per promo channel (e.g. '## YouTube Community Post', '## Discord Going-Live Promo', '## Instagram Story Promo'), and triple-backtick code blocks around copyable text.",
		"Photopea & MCP discipline: Never call photopea_close_document before user approval; call photopea_create_document directly rather than halting on an empty-doc get_document_info timeout; reuse stable output IDs (or replaceOutputs: true) and respect userRemovals[].",
		"No unnecessary shell validation & no hardcoded personal paths or deletes: ShortFlow validates output.json in Go automatically (never spawn PowerShell ConvertFrom-Json just to check JSON), never hardcode C:\\organised-assets or user home usernames, and never emit permanent delete commands (Remove-Item/del/rm).",
	}
}
