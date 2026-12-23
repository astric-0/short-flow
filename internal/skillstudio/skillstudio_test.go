package skillstudio

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/logs"
	"short-flow/internal/store"
	"short-flow/internal/studio"
	"strings"
	"sync"
	"testing"
)

type stubRunner struct {
	mu      sync.Mutex
	calls   []ai.RunRequest
	handler func(req ai.RunRequest) (ai.RawRunResult, error)
}

func (s *stubRunner) Run(ctx context.Context, req ai.RunRequest) (ai.RunResult, error) {
	return ai.RunResult{}, nil
}

func (s *stubRunner) RunJSON(ctx context.Context, req ai.RunRequest) (ai.RawRunResult, error) {
	s.mu.Lock()
	s.calls = append(s.calls, req)
	s.mu.Unlock()
	return s.handler(req)
}

func TestSkillStudioBuiltinOverrideResetAndSurvivesEnsureFiles(t *testing.T) {
	root := t.TempDir()
	skillDir := filepath.Join(root, "skill")
	agentSkillsRoot := filepath.Join(root, "agent-skills")
	agentShortFlowDir := filepath.Join(agentSkillsRoot, "short-flow")

	skillStore := store.NewSkillStore(skillDir, agentShortFlowDir)
	if _, err := skillStore.EnsureFiles(); err != nil {
		t.Fatal(err)
	}

	mgr, err := NewManager(root, skillStore, nil, logs.New(filepath.Join(root, "logs")))
	if err != nil {
		t.Fatal(err)
	}
	mgr.trashFn = os.RemoveAll

	state := mgr.ListState()
	if len(state.Layouts) < 2 {
		t.Fatalf("expected at least 2 layouts (studio-3pane, none), got %+v", state.Layouts)
	}
	var foundGoLive bool
	for _, s := range state.Skills {
		if s.Key == "shortflow-go-live-prep" {
			foundGoLive = true
			if s.IsCustomized {
				t.Fatal("expected go-live-prep not customized initially")
			}
		}
	}
	if !foundGoLive {
		t.Fatal("expected built-in shortflow-go-live-prep in SkillStudio ListState")
	}

	// Save a built-in override and sync to agent dir.
	customMD := "---\nname: shortflow-go-live-prep\ndescription: Customized\n---\n# Custom Go Live Rules\nUse hype CTA."
	afterSave, _, err := mgr.SaveSkill(SaveSkillRequest{
		Key:         "shortflow-go-live-prep",
		Kind:        KindBuiltin,
		Markdown:    customMD,
		SyncToAgent: true,
	})
	if err != nil {
		t.Fatalf("SaveSkill builtin failed: %v", err)
	}

	var rec *SkillRecord
	for i := range afterSave.Skills {
		if afterSave.Skills[i].Key == "shortflow-go-live-prep" {
			rec = &afterSave.Skills[i]
			break
		}
	}
	if rec == nil || !rec.IsCustomized || !rec.AgentSynced {
		t.Fatalf("expected customized & synced built-in record, got %+v", rec)
	}
	if !strings.Contains(filepath.ToSlash(rec.FilePath), "/overrides/shortflow-go-live-prep/SKILL.md") {
		t.Fatalf("expected override path, got %q", rec.FilePath)
	}

	// App update / EnsureFiles + InstallCoreToAgentDir must preserve override!
	if _, err := skillStore.EnsureFiles(); err != nil {
		t.Fatal(err)
	}
	if _, err := skillStore.InstallCoreToAgentDir(); err != nil {
		t.Fatal(err)
	}
	effContent, isCustom := skillStore.EffectiveSkillContent("shortflow-go-live-prep")
	if !isCustom || strings.TrimSpace(effContent) != strings.TrimSpace(customMD) {
		t.Fatalf("expected override preserved after EnsureFiles, isCustom=%v content=%q", isCustom, effContent)
	}
	agentRaw, err := os.ReadFile(filepath.Join(agentSkillsRoot, "shortflow-go-live-prep", "SKILL.md"))
	if err != nil || strings.TrimSpace(string(agentRaw)) != strings.TrimSpace(customMD) {
		t.Fatalf("expected agent synced skill preserved after InstallCoreToAgentDir, err=%v raw=%q", err, string(agentRaw))
	}

	// Reset built-in restores embedded default.
	afterReset, err := mgr.ResetBuiltinSkill("shortflow-go-live-prep", true)
	if err != nil {
		t.Fatalf("ResetBuiltinSkill failed: %v", err)
	}
	for _, s := range afterReset.Skills {
		if s.Key == "shortflow-go-live-prep" {
			if s.IsCustomized {
				t.Fatal("expected IsCustomized=false after ResetBuiltinSkill")
			}
			if !s.AgentSynced {
				t.Fatal("expected AgentSynced=true after ResetBuiltinSkill with syncToAgent=true")
			}
		}
	}
}

func TestSkillStudioCustomSkillCreateSyncDeleteAndAIDraft(t *testing.T) {
	root := t.TempDir()
	skillDir := filepath.Join(root, "skill")
	agentSkillsRoot := filepath.Join(root, "agent-skills")
	skillStore := store.NewSkillStore(skillDir, filepath.Join(agentSkillsRoot, "short-flow"))
	if _, err := skillStore.EnsureFiles(); err != nil {
		t.Fatal(err)
	}

	var capturedPrompt string
	runner := &stubRunner{
		handler: func(req ai.RunRequest) (ai.RawRunResult, error) {
			capturedPrompt = req.Prompt
			draft := AuthorDraft{
				Slug:                "clip-hook-architect",
				Name:                "Clip Hook Architect",
				Description:         "Crafts 3-second viral Short hooks and saves cards to Notes.",
				RecommendedLayoutID: "studio-3pane",
				LayoutRationale:     "Needs multi-phase Q&A, asset picking, and live Blueprint hook cards.",
				Badge:               "Custom",
				StarterPrompt:       "Paste clip summary or pick gameplay asset.",
				StarterOptions: []store.CustomWorkflowOption{
					{ID: "hype", Label: "High-energy hype hook", Hint: "Fast punchline", Recommended: true},
				},
				Phases: []store.CustomWorkflowPhase{
					{ID: "phase-1", Title: "Hook & Angle"},
					{ID: "phase-2", Title: "Final Caption & Save"},
				},
				Markdown: "---\nname: clip-hook-architect\ndescription: Crafts viral hooks.\n---\n# Clip Hook Architect\nRun 2 interactive phases.",
				Summary:  "Drafted 2-phase Clip Hook Architect bound to 3-Pane Studio.",
			}
			raw, _ := json.Marshal(draft)
			return ai.RawRunResult{JSON: raw}, nil
		},
	}

	mgr, err := NewManager(root, skillStore, runner, logs.New(filepath.Join(root, "logs")))
	if err != nil {
		t.Fatal(err)
	}
	mgr.trashFn = os.RemoveAll

	draft, err := mgr.DraftWithAI(context.Background(), AuthorRequest{
		GoalPrompt: "Build a skill that helps craft 3-second Short hooks from clips.",
	}, store.AgentConfig{ID: "agy", Name: "Antigravity"}, "", "", "", "")
	if err != nil {
		t.Fatalf("DraftWithAI failed: %v", err)
	}
	if !strings.Contains(capturedPrompt, "studio-3pane") {
		t.Fatalf("expected AI copilot prompt to include registered studio-3pane layout, got %q", capturedPrompt)
	}
	if draft.RecommendedLayoutID != "studio-3pane" || len(draft.Phases) != 2 {
		t.Fatalf("unexpected draft: %+v", draft)
	}

	savedState, _, err := mgr.SaveSkill(SaveSkillRequest{
		Kind:          KindCustom,
		Slug:          draft.Slug,
		Name:          draft.Name,
		Description:   draft.Description,
		Badge:         draft.Badge,
		LayoutID:      draft.RecommendedLayoutID,
		StarterPrompt: draft.StarterPrompt,
		StarterOptions: draft.StarterOptions,
		Phases:        draft.Phases,
		Markdown:      draft.Markdown,
		SyncToAgent:   true,
	})
	if err != nil {
		t.Fatalf("SaveSkill custom failed: %v", err)
	}

	var customRec *SkillRecord
	for i := range savedState.Skills {
		if savedState.Skills[i].Key == "custom:clip-hook-architect" {
			customRec = &savedState.Skills[i]
			break
		}
	}
	if customRec == nil || !customRec.AgentSynced || customRec.Workflow == nil || customRec.Workflow.LayoutID != "studio-3pane" {
		t.Fatalf("expected synced custom studio-3pane skill, got %+v", customRec)
	}
	if _, err := os.Stat(filepath.Join(agentSkillsRoot, "clip-hook-architect", "SKILL.md")); err != nil {
		t.Fatalf("expected synced SKILL.md in agent skills root: %v", err)
	}

	afterDel, err := mgr.DeleteCustomSkill("custom:clip-hook-architect")
	if err != nil {
		t.Fatalf("DeleteCustomSkill failed: %v", err)
	}
	for _, s := range afterDel.Skills {
		if s.Key == "custom:clip-hook-architect" {
			t.Fatal("expected custom skill removed after delete")
		}
	}
}

func TestSkillStudioConvoOptInSessionAuditAndOverlapGuard(t *testing.T) {
	root := t.TempDir()
	skillDir := filepath.Join(root, "skill")
	agentSkillsRoot := filepath.Join(root, "agent-skills")
	skillStore := store.NewSkillStore(skillDir, filepath.Join(agentSkillsRoot, "short-flow"))
	if _, err := skillStore.EnsureFiles(); err != nil {
		t.Fatal(err)
	}

	pastSessions := []studio.Session{
		{
			ID:         "sess-thumb-1",
			Title:      "ThumbBGMI Run #1",
			WorkflowID: "thumbnail-only",
			Status:     studio.StatusStopped,
			UpdatedAt:  "2026-12-20T12:00:00Z",
			UserRemovals: []string{
				"Asset: old-bg.png",
			},
			PendingPermissions: []studio.PermissionRequest{
				{Rule: "mcp(photopea/*)", Status: "denied"},
			},
			Checkpoints: []studio.Checkpoint{
				{Index: 1, BranchID: "b1", PhaseID: "p1", UserWriteIn: "Don't use red glow", TurnSummary: "Picked concept"},
				{Index: 2, BranchID: "b2", PhaseID: "p1", UserWriteIn: "Restarting phase 1 — wrong background", TurnSummary: "Re-picked assets"},
			},
		},
		{
			ID:         "sess-adhoc-1",
			Title:      "Sponsor Outreach Prep",
			WorkflowID: "adhoc",
			Status:     studio.StatusCompleted,
			UpdatedAt:  "2026-12-21T08:00:00Z",
			Checkpoints: []studio.Checkpoint{
				{Index: 1, BranchID: "b1", UserWriteIn: "Write sponsor pitch + save to Notes", TurnSummary: "Drafted pitch"},
				{Index: 2, BranchID: "b1", UserWriteIn: "Keep subject under 45 chars", TurnSummary: "Final pitch saved"},
				{Index: 3, BranchID: "b1", UserWriteIn: "Shorten hook line", TurnSummary: "Updated hook"},
			},
		},
	}

	var capturedEnvelopes []map[string]any
	var capturedConvIDs []string
	runner := &stubRunner{
		handler: func(req ai.RunRequest) (ai.RawRunResult, error) {
			capturedConvIDs = append(capturedConvIDs, req.ConversationID)
			rawIn, err := os.ReadFile(req.ContextPath)
			if err != nil {
				return ai.RawRunResult{}, err
			}
			var env map[string]any
			if err := json.Unmarshal(rawIn, &env); err != nil {
				return ai.RawRunResult{}, err
			}
			capturedEnvelopes = append(capturedEnvelopes, env)

			mode, _ := env["mode"].(string)
			switch mode {
			case "chat":
				out := ArchitectTurnResponse{
					Reply: "Let's discuss **thumbnail-only** options first before modifying `SKILL.md`.",
				}
				b, _ := json.Marshal(out)
				return ai.RawRunResult{JSON: b, ConversationID: "conv-th-1"}, nil

			case "session_audit":
				out := ArchitectTurnResponse{
					Reply: "Audited `thumbnail-only` sessions. Found 1 rewind & 1 removal.",
					SessionFindings: []SessionFinding{{
						SessionID:      "sess-thumb-1",
						SessionTitle:   "ThumbBGMI Run #1",
						SignalType:     "flow_change",
						Evidence:       "User restarted across 2 branches and removed old-bg.png",
						Recommendation: "Ask background preference up front before generating blueprint.",
					}},
					Recommendations: []SkillRecommendation{{
						ID:              "rec-bg-first",
						Title:           "Confirm background choice before Photopea",
						Rationale:       "Prevents rework after blueprint build",
						SuggestedAction: "update_skill",
						DraftPrompt:     "Add an explicit background confirmation question before building layers.",
					}},
				}
				b, _ := json.Marshal(out)
				return ai.RawRunResult{JSON: b, ConversationID: "conv-th-2"}, nil

			case "discover_sessions":
				out := ArchitectTurnResponse{
					Reply: "Found repeatable workflow in `Sponsor Outreach Prep`.",
					Recommendations: []SkillRecommendation{{
						ID:              "rec-sponsor",
						Title:           "Sponsor Outreach Helper",
						Rationale:       "Repeated across adhoc sessions with consistent Notes save structure.",
						SuggestedAction: "create_skill",
						DraftPrompt:     "Create a Sponsor Outreach Helper using studio-3pane.",
					}},
				}
				b, _ := json.Marshal(out)
				return ai.RawRunResult{JSON: b, ConversationID: "conv-new-1"}, nil

			default: // "draft"
				out := ArchitectTurnResponse{
					Reply: "Drafted custom update.",
					ProposedDraft: &AuthorDraft{
						Slug:                "thumbnail-tweaked",
						Name:                "Thumbnail Tweaked",
						Description:         "Improved thumbnail skill",
						RecommendedLayoutID: "studio-3pane",
						LayoutRationale:     "Interactive asset & Photopea canvas.",
						Phases:              []store.CustomWorkflowPhase{{ID: "phase-1", Title: "Background First"}},
						Markdown:            "---\nname: thumbnail-tweaked\ndescription: Tweaked.\n---\n# Tweaked\nAsk background first.",
						Summary:             "Added background confirmation.",
					},
				}
				b, _ := json.Marshal(out)
				return ai.RawRunResult{JSON: b, ConversationID: "conv-th-3"}, nil
			}
		},
	}

	mgr, err := NewManager(root, skillStore, runner, logs.New(filepath.Join(root, "logs")))
	if err != nil {
		t.Fatal(err)
	}
	mgr.trashFn = os.RemoveAll
	mgr.SetSessionsFunc(func() []studio.Session { return pastSessions })

	// Guard: custom skill cannot use reserved built-in slug.
	if _, _, err := mgr.SaveSkill(SaveSkillRequest{
		Kind:     KindCustom,
		Slug:     "shortflow-go-live-prep",
		Name:     "Collision",
		LayoutID: "studio-3pane",
		Markdown: "---\nname: shortflow-go-live-prep\ndescription: x\n---\n# X",
	}); err == nil {
		t.Fatal("expected collision error for reserved built-in slug")
	}

	// Verify ListState exposes matching SessionCount (1 for thumbnail-only, 2 total).
	st0 := mgr.ListState()
	if st0.TotalStudioSessions != 2 {
		t.Fatalf("expected TotalStudioSessions=2, got %d", st0.TotalStudioSessions)
	}
	for _, s := range st0.Skills {
		if s.Key == "shortflow-thumbnail-only" && s.SessionCount != 1 {
			t.Fatalf("expected 1 matching session for shortflow-thumbnail-only, got %d", s.SessionCount)
		}
	}

	// Turn 1: Normal "chat" MUST NOT include sessionDigests (strict opt-in).
	st1, th1, err := mgr.SendConvoTurn(context.Background(), ConvoRequest{
		ThreadKey: "shortflow-thumbnail-only",
		SkillKey:  "shortflow-thumbnail-only",
		Mode:      "chat",
		Message:   "How does thumbnail-only decide background first?",
	}, store.AgentConfig{ID: "agy", Name: "Antigravity"}, "", "", "", "")
	if err != nil {
		t.Fatalf("chat turn failed: %v", err)
	}
	if _, leaked := capturedEnvelopes[0]["sessionDigests"]; leaked {
		t.Fatal("normal chat mode must NOT include sessionDigests unless user opted in")
	}
	if _, hasCatalog := capturedEnvelopes[0]["existingSkills"]; !hasCatalog {
		t.Fatal("expected existingSkills catalog passed for overlap check")
	}
	if _, hasConstraints := capturedEnvelopes[0]["shortflowConstraints"]; !hasConstraints {
		t.Fatal("expected shortflowConstraints passed so Skill Studio avoids UI-breaking instructions")
	}
	if len(th1.Messages) != 2 || th1.Messages[1].Draft != nil {
		t.Fatalf("expected discussion-only reply with nil draft, got %+v", th1.Messages)
	}
	_ = st1

	// Turn 2: Explicit opt-in "session_audit" MUST extract digests & continue ConversationID.
	_, th2, err := mgr.SendConvoTurn(context.Background(), ConvoRequest{
		ThreadKey: "shortflow-thumbnail-only",
		SkillKey:  "shortflow-thumbnail-only",
		Mode:      "session_audit",
		Message:   "",
	}, store.AgentConfig{ID: "agy", Name: "Antigravity"}, "", "", "", "")
	if err != nil {
		t.Fatalf("session_audit failed: %v", err)
	}
	if capturedConvIDs[1] != "conv-th-1" {
		t.Fatalf("expected multi-turn ConversationID continuity (conv-th-1), got %q", capturedConvIDs[1])
	}
	rawDigests, hasDigests := capturedEnvelopes[1]["sessionDigests"]
	digestJSON, _ := json.Marshal(rawDigests)
	if !hasDigests || !strings.Contains(string(digestJSON), "old-bg.png") || !strings.Contains(string(digestJSON), `"rewindOrRestart":true`) {
		t.Fatalf("expected forensic removals & rewind signal in opt-in session_audit, got %s", string(digestJSON))
	}
	if len(th2.Messages) != 4 || len(th2.Messages[3].SessionFindings) != 1 || len(th2.Messages[3].Recommendations) != 1 {
		t.Fatalf("expected persisted session findings & recommendations, got %+v", th2.Messages)
	}

	// Turn 3: Draft generation + MarkDraftApplied + ClearThread.
	_, th3, err := mgr.SendConvoTurn(context.Background(), ConvoRequest{
		ThreadKey: "shortflow-thumbnail-only",
		SkillKey:  "shortflow-thumbnail-only",
		Mode:      "draft",
		Message:   "Add background confirmation question before building layers.",
	}, store.AgentConfig{ID: "agy", Name: "Antigravity"}, "", "", "", "")
	if err != nil {
		t.Fatalf("draft turn failed: %v", err)
	}
	draftMsgID := th3.Messages[len(th3.Messages)-1].ID
	stApplied, err := mgr.MarkDraftApplied("shortflow-thumbnail-only", draftMsgID)
	if err != nil {
		t.Fatalf("MarkDraftApplied failed: %v", err)
	}
	appliedThread := stApplied.Threads["shortflow-thumbnail-only"]
	if !appliedThread.Messages[len(appliedThread.Messages)-1].DraftApplied {
		t.Fatal("expected DraftApplied=true after MarkDraftApplied")
	}

	// Opt-in discover_sessions on "new" thread inspects all sessions including adhoc.
	_, thNew, err := mgr.SendConvoTurn(context.Background(), ConvoRequest{
		ThreadKey: "new",
		Mode:      "discover_sessions",
		Message:   "",
	}, store.AgentConfig{ID: "agy", Name: "Antigravity"}, "", "", "", "")
	if err != nil {
		t.Fatalf("discover_sessions failed: %v", err)
	}
	discBytes, _ := json.Marshal(capturedEnvelopes[3]["sessionDigests"])
	if !strings.Contains(string(discBytes), "Sponsor Outreach Prep") {
		t.Fatalf("expected discover_sessions to scan adhoc session, got %s", string(discBytes))
	}
	if len(thNew.Messages) != 2 || len(thNew.Messages[1].Recommendations) != 1 {
		t.Fatalf("expected discovery recommendations, got %+v", thNew.Messages)
	}

	stCleared, err := mgr.ClearThread("shortflow-thumbnail-only")
	if err != nil {
		t.Fatalf("ClearThread failed: %v", err)
	}
	if _, stillExists := stCleared.Threads["shortflow-thumbnail-only"]; stillExists {
		t.Fatal("expected cleared thread removed from Threads map")
	}
}
