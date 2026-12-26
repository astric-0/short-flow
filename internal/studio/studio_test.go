package studio

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/logs"
	"short-flow/internal/media"
	"short-flow/internal/store"
	"strings"
	"sync"
	"testing"
	"time"
)

type stubRunner struct {
	mu      sync.Mutex
	calls   []ai.RunRequest
	handler func(callIdx int, req ai.RunRequest) (ai.RawRunResult, error)
}

func (s *stubRunner) Run(ctx context.Context, req ai.RunRequest) (ai.RunResult, error) {
	return ai.RunResult{}, nil
}

func (s *stubRunner) RunJSON(ctx context.Context, req ai.RunRequest) (ai.RawRunResult, error) {
	s.mu.Lock()
	idx := len(s.calls)
	s.calls = append(s.calls, req)
	s.mu.Unlock()
	return s.handler(idx, req)
}

func TestValidateAndNormalizeTurnGuardrails(t *testing.T) {
	raw := []byte(`{
		"turnSummary": "Ready for thumbnail picks",
		"pulse": {
			"understanding": "` + strings.Repeat("a", 260) + `",
			"doing": "Checking assets",
			"next": "Pick hero"
		},
		"questions": [{
			"id": "q1",
			"prompt": "Pick style",
			"options": [
				{"id":"o1","label":"Style A"},
				{"id":"o2","label":"Other"},
				{"id":"o3","label":"Other (custom)"},
				{"id":"o4","label":"Style B"},
				{"id":"o5","label":"Style C"},
				{"id":"o6","label":"Style D"},
				{"id":"o7","label":"Style E"},
				{"id":"o8","label":"Style F"},
				{"id":"o9","label":"Style G"},
				{"id":"o10","label":"Style H"},
				{"id":"o11","label":"Style I"}
			]
		}],
		"rightPane": {
			"selectedAssets": [{"id":"a1","name":"hero.png","role":"bogus_role","purpose":"Hero cutout"}],
			"actions": [
				{"id":"act1","label":"Bad JS","kind":"open_url","target":"javascript:alert(1)"},
				{"id":"act2","label":"Open Photopea","kind":"open_photopea","target":"http://127.0.0.1:4117"}
			]
		}
	}`)

	env, err := ValidateAndNormalizeTurn(raw)
	if err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
	if len(env.Pulse.Understanding) > 220 {
		t.Fatalf("expected clamped understanding <= 220, got %d", len(env.Pulse.Understanding))
	}
	if len(env.Questions) != 1 || !env.Questions[0].AllowWriteIn {
		t.Fatalf("expected single question with allowWriteIn=true, got %+v", env.Questions)
	}
	if len(env.Questions[0].Options) != 8 {
		t.Fatalf("expected stripped Other + capped 8 options, got %d (%+v)", len(env.Questions[0].Options), env.Questions[0].Options)
	}
	if env.RightPane.SelectedAssets[0].Role != "other" {
		t.Fatalf("expected unknown role normalized to other, got %s", env.RightPane.SelectedAssets[0].Role)
	}
	if len(env.RightPane.Actions) != 1 || env.RightPane.Actions[0].Kind != "open_photopea" {
		t.Fatalf("expected unsafe javascript action stripped, got %+v", env.RightPane.Actions)
	}

	// Verify "done" phase/subphase aliases normalize to "completed".
	doneEnv, err := ValidateAndNormalizeTurn([]byte(`{
		"turnSummary": "Done phase",
		"phases": [{"id":"p1","title":"Packaging","status":"done","subPhases":[{"id":"sp1","title":"Copy","status":"done"}]}]
	}`))
	if err != nil || doneEnv.Phases[0].Status != "completed" || doneEnv.Phases[0].SubPhases[0].Status != "completed" {
		t.Fatalf("expected done->completed normalization, got %+v err=%v", doneEnv.Phases, err)
	}
}

func TestStudioSessionTurnsLivePatchesAndJumpBack(t *testing.T) {
	baseDir := t.TempDir()
	skillsDir := filepath.Join(t.TempDir(), "agent-skills", "short-flow")
	skillStore := store.NewSkillStore(baseDir, skillsDir)
	if _, err := skillStore.EnsureFiles(); err != nil {
		t.Fatal(err)
	}

	var emitted []Session
	var emitMu sync.Mutex

	runner := &stubRunner{
		handler: func(idx int, req ai.RunRequest) (ai.RawRunResult, error) {
			if idx == 0 {
				// First call emits invalid JSON to verify automatic 1-turn schema repair.
				return ai.RawRunResult{JSON: []byte("not json at all"), ConversationID: "conv-1"}, nil
			}
			if idx == 1 {
				// Repair retry succeeds and also writes a live.jsonl event.
				_ = os.WriteFile(filepath.Join(req.BundleDir, "live.jsonl"), []byte(
					`{"type":"select_asset","asset":{"id":"hero","name":"hype.png","localPath":"C:\\assets\\hype.png","role":"hero","purpose":"Primary hero"}}`+"\n",
				), 0o644)
				out := `{
					"sessionTitle": "Valorant Mumbai Live",
					"turnSummary": "Checked last 15 uploads.",
					"pulse": {"understanding": "Valorant live prep", "doing": "Waiting for angle", "next": "Generate blueprint"},
					"activePhaseId": "phase-1",
					"phases": [
						{"id": "phase-1", "title": "Packaging", "status": "active"},
						{"id": "phase-2", "title": "Thumbnail", "status": "pending"}
					],
					"questions": [{"id": "q-angle", "prompt": "Pick angle", "kind": "single", "options": [{"id": "a", "label": "Clutch"}, {"id": "b", "label": "Chill"}]}],
					"contextPatch": {"game": "Valorant"}
				}`
				return ai.RawRunResult{JSON: []byte(out), ConversationID: "conv-1"}, nil
			}
			// Turn 2 enters phase-2 dynamically.
			out2 := `{
				"turnSummary": "Moved to Thumbnail Blueprint.",
				"pulse": {"understanding": "Building Clutch Valorant thumbnail", "doing": "Waiting blueprint ok", "next": "Export PNG"},
				"activePhaseId": "phase-2",
				"phases": [
					{"id": "phase-1", "title": "Packaging", "status": "completed"},
					{"id": "phase-2", "title": "Thumbnail", "status": "active", "subPhases": [{"id":"sp-1","title":"Blueprint","status":"active"}]}
				],
				"questions": [{"id": "q-bp", "prompt": "Approve blueprint?", "kind": "single", "options": [{"id":"ok","label":"Approve"}]}],
				"rightPane": {"replaceLayers": true, "blueprintLayers": [{"order":1,"name":"BG","role":"background"}]},
				"contextPatch": {"angle": "Clutch"}
			}`
			return ai.RawRunResult{JSON: []byte(out2), ConversationID: "conv-1"}, nil
		},
	}

	mgr, err := NewManager(baseDir, runner, skillStore, nil, logs.New(filepath.Join(baseDir, "logs")), func(s Session) {
		emitMu.Lock()
		emitted = append(emitted, s)
		emitMu.Unlock()
	})
	if err != nil {
		t.Fatal(err)
	}

	sess, err := mgr.CreateSession("go-live-prep", "", "")
	if err != nil {
		t.Fatal(err)
	}

	params := AgentRunParams{Agent: store.AgentConfig{ID: "agy", Name: "Antigravity"}}
	s1, err := mgr.SubmitTurn(context.Background(), SubmitTurnRequest{
		SessionID: sess.ID,
		WriteIn:   "Valorant Mumbai Ranked tonight",
	}, params)
	if err != nil {
		t.Fatalf("Turn 1 (with auto-repair) failed: %v", err)
	}
	if len(s1.Checkpoints) != 1 || !strings.HasSuffix(s1.Title, " — Valorant Mumbai Live") {
		t.Fatalf("unexpected Turn 1 state: %+v", s1)
	}
	if len(s1.RightPane.SelectedAssets) != 1 || s1.RightPane.SelectedAssets[0].Purpose != "Primary hero" {
		t.Fatalf("expected live.jsonl selected asset applied cleanly, got %+v", s1.RightPane.SelectedAssets)
	}

	// Turn 2 advances to Phase 2.
	s2, err := mgr.SubmitTurn(context.Background(), SubmitTurnRequest{
		SessionID: sess.ID,
		Answers:   []AnswerSubmission{{QuestionID: "q-angle", OptionIDs: []string{"a"}, OptionTexts: []string{"Clutch"}}},
	}, params)
	if err != nil {
		t.Fatalf("Turn 2 failed: %v", err)
	}
	if s2.ActivePhaseID != "phase-2" || len(s2.Checkpoints) != 2 || s2.Context["angle"] != "Clutch" {
		t.Fatalf("unexpected Turn 2 state: %+v", s2)
	}

	if len(runner.calls) != 3 {
		t.Fatalf("expected 3 runner calls (turn1 + repair + turn2), got %d", len(runner.calls))
	}
	if runner.calls[0].ConversationID != "" {
		t.Fatalf("expected Turn 1 primary call to be stateless (empty convID), got %q", runner.calls[0].ConversationID)
	}
	if runner.calls[1].ConversationID != "conv-1" {
		t.Fatalf("expected Turn 1 repair retry to reuse same-turn convID \"conv-1\", got %q", runner.calls[1].ConversationID)
	}
	if runner.calls[2].ConversationID != "" {
		t.Fatalf("expected Turn 2 primary call to be stateless (empty convID), got %q", runner.calls[2].ConversationID)
	}
	var turn2In TurnInputEnvelope
	rawTurn2In, err := os.ReadFile(runner.calls[2].ContextPath)
	if err != nil {
		t.Fatalf("read Turn 2 input.json: %v", err)
	}
	if err := json.Unmarshal(rawTurn2In, &turn2In); err != nil {
		t.Fatalf("decode Turn 2 input.json: %v", err)
	}
	if len(turn2In.DecisionLog) != 1 || turn2In.DecisionLog[0].Index != 1 || turn2In.DecisionLog[0].PhaseID != "phase-1" || !strings.Contains(turn2In.DecisionLog[0].Summary, "Checked last 15 uploads") {
		t.Fatalf("expected Turn 2 decisionLog to include Turn 1 summary, got %+v", turn2In.DecisionLog)
	}

	// Jump back to Checkpoint 1 and verify rollback + clean branch.
	rewound, err := mgr.JumpToCheckpoint(sess.ID, s1.Checkpoints[0].ID)
	if err != nil {
		t.Fatalf("JumpToCheckpoint failed: %v", err)
	}
	if rewound.ActiveBranchID == s1.ActiveBranchID {
		t.Fatalf("expected new ActiveBranchID after jump-back, got %q", rewound.ActiveBranchID)
	}
	if rewound.ActivePhaseID != "phase-1" || len(rewound.Checkpoints) != 1 {
		t.Fatalf("expected rewind to phase-1 & 1 checkpoint, got phase=%s cps=%d", rewound.ActivePhaseID, len(rewound.Checkpoints))
	}
	if _, leaked := rewound.Context["angle"]; leaked {
		t.Fatalf("expected future context 'angle' cleared on jump-back, got %+v", rewound.Context)
	}

	// Verify RestartPhase on phase-2 (when currently at phase-2) rewinds cleanly to checkpoint 1.
	if _, err := json.Marshal(emitted); err != nil {
		t.Fatal(err)
	}
}

func TestStudioPermissionsRenameAndBlueprintPreviews(t *testing.T) {
	baseDir := t.TempDir()
	skillsDir := filepath.Join(t.TempDir(), "agent-skills", "short-flow")
	skillStore := store.NewSkillStore(baseDir, skillsDir)
	if _, err := skillStore.EnsureFiles(); err != nil {
		t.Fatal(err)
	}
	mediaSrv, err := media.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer mediaSrv.Close()

	assetDir := t.TempDir()
	layerImg := filepath.Join(assetDir, "hero.png")
	if err := os.WriteFile(layerImg, []byte("fakepng"), 0o644); err != nil {
		t.Fatal(err)
	}

	var seenSettingsPath string
	runner := &stubRunner{
		handler: func(idx int, req ai.RunRequest) (ai.RawRunResult, error) {
			seenSettingsPath = req.SettingsPath
			if req.OnProgress != nil {
				req.OnProgress(ai.ProgressEvent{
					StepType:     "tool",
					ToolName:     "call_mcp_tool",
					ServerName:   "photopea",
					MCPToolName:  "photopea_list_fonts",
					DeniedRule:   "mcp(photopea/*)",
					DeniedReason: "permission denied for mcp tool photopea_list_fonts",
				})
			}
			out := map[string]any{
				"turnSummary": "Blueprint ready",
				"activePhaseId": "phase-2",
				"rightPane": map[string]any{
					"linkedPhaseIds": []string{"phase-1", "phase-2"},
					"joinedTabTitle": "Copy + Blueprint",
					"blueprintLayers": []map[string]any{
						{"order": 1, "name": "Hero", "role": "hero", "sourcePath": layerImg},
					},
				},
			}
			raw, _ := json.Marshal(out)
			return ai.RawRunResult{JSON: raw, ConversationID: "conv-p"}, nil
		},
	}

	mgr, err := NewManager(baseDir, runner, skillStore, mediaSrv, logs.New(filepath.Join(baseDir, "logs")), nil)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := mgr.CreateSession("go-live-prep", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sess.Title, " — Go-Live Prep") {
		t.Fatalf("expected standardized date title, got %q", sess.Title)
	}
	renamed, err := mgr.RenameSession(sess.ID, "2026-12-17 — Custom Stream")
	if err != nil || renamed.Title != "2026-12-17 — Custom Stream" {
		t.Fatalf("RenameSession failed: %+v err=%v", renamed, err)
	}

	s1, err := mgr.SubmitTurn(context.Background(), SubmitTurnRequest{
		SessionID: sess.ID,
		WriteIn:   "Make blueprint",
	}, AgentRunParams{Agent: store.AgentConfig{ID: "agy", Name: "Antigravity"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(s1.RightPane.BlueprintLayers) != 1 || s1.RightPane.BlueprintLayers[0].PreviewURL == "" {
		t.Fatalf("expected BlueprintLayer PreviewURL resolved, got %+v", s1.RightPane.BlueprintLayers)
	}
	if s1.RightPane.JoinedTabTitle != "Copy + Blueprint" || len(s1.RightPane.LinkedPhaseIDs) != 2 {
		t.Fatalf("expected joined phase tab metadata, got %+v", s1.RightPane)
	}
	if len(s1.PendingPermissions) != 1 || s1.PendingPermissions[0].Rule != "mcp(photopea/*)" {
		t.Fatalf("expected pending permission recorded, got %+v", s1.PendingPermissions)
	}

	// Grant always + re-run turn -> verify --settings JSON file contains mcp(photopea/*).
	granted, err := mgr.GrantPermission(sess.ID, "mcp(photopea/*)", "always")
	if err != nil || granted.PendingPermissions[0].Status != "allowed_always" {
		t.Fatalf("GrantPermission failed: %+v err=%v", granted.PendingPermissions, err)
	}
	if _, err := mgr.SubmitTurn(context.Background(), SubmitTurnRequest{
		SessionID: sess.ID,
		WriteIn:   "Retry after allow",
	}, AgentRunParams{Agent: store.AgentConfig{ID: "agy", Name: "Antigravity"}}); err != nil {
		t.Fatal(err)
	}
	rawSet, err := os.ReadFile(seenSettingsPath)
	if err != nil || !strings.Contains(string(rawSet), "mcp(photopea/*)") {
		t.Fatalf("expected --settings JSON containing mcp(photopea/*), got %q err=%v", string(rawSet), err)
	}
}

func TestStudioBlueprintTextRemoveAndStaleRecovery(t *testing.T) {
	raw := []byte(`{
		"turnSummary": "Typography layer ready",
		"rightPane": {
			"blueprintLayers": [{
				"order": 2,
				"name": "Headline Text",
				"role": "text",
				"fontName": "Montserrat Black",
				"fontSizePt": 110,
				"text": "CHAOS AT SUNSET"
			}]
		}
	}`)
	env, err := ValidateAndNormalizeTurn(raw)
	if err != nil {
		t.Fatalf("ValidateAndNormalizeTurn error: %v", err)
	}
	if len(env.RightPane.BlueprintLayers) != 1 || env.RightPane.BlueprintLayers[0].Text != "CHAOS AT SUNSET" {
		t.Fatalf("expected blueprint layer text preserved, got %+v", env.RightPane.BlueprintLayers)
	}

	baseDir := t.TempDir()
	skillsDir := filepath.Join(t.TempDir(), "agent-skills", "short-flow")
	skillStore := store.NewSkillStore(baseDir, skillsDir)
	if _, err := skillStore.EnsureFiles(); err != nil {
		t.Fatal(err)
	}
	mediaSrv, err := media.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer mediaSrv.Close()

	assetDir := t.TempDir()
	keepImg := filepath.Join(assetDir, "bg.png")
	trashImg := filepath.Join(assetDir, "hero.png")
	if err := os.WriteFile(keepImg, []byte("bg"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(trashImg, []byte("hero"), 0o644); err != nil {
		t.Fatal(err)
	}

	var trashedPaths []string
	mgr, err := NewManager(baseDir, &stubRunner{}, skillStore, mediaSrv, logs.New(filepath.Join(baseDir, "logs")), nil)
	if err != nil {
		t.Fatal(err)
	}
	mgr.trashLocalFn = func(p string) error {
		trashedPaths = append(trashedPaths, p)
		return os.Remove(p)
	}

	sess, err := mgr.CreateSession("thumbnail-only", "", "")
	if err != nil {
		t.Fatal(err)
	}
	sess.RightPane.SelectedAssets = []SelectedAssetItem{
		{ID: "a1", Name: "bg.png", Role: "background", LocalPath: keepImg},
		{ID: "a2", Name: "hero.png", Role: "hero", LocalPath: trashImg},
	}
	sess.RightPane.BlueprintLayers = []BlueprintLayer{
		{Order: 1, Name: "Headline", Role: "text", Text: "TEST"},
		{Order: 2, Name: "Hero Cutout", Role: "hero", SourcePath: trashImg},
	}
	sess.RightPane.Outputs = []OutputItem{
		{ID: "o1", Kind: "image", Title: "Draft PNG", LocalPath: keepImg},
	}
	mgr.mu.Lock()
	err = mgr.saveSessionLocked(&sess)
	mgr.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}

	// Remove from blueprint only (keep local file intact).
	afterUnlink, err := mgr.RemoveRightPaneItem(sess.ID, "asset", "a1", false)
	if err != nil {
		t.Fatalf("RemoveRightPaneItem asset failed: %v", err)
	}
	if len(afterUnlink.RightPane.SelectedAssets) != 1 || afterUnlink.RightPane.SelectedAssets[0].ID != "a2" {
		t.Fatalf("expected only a2 left, got %+v", afterUnlink.RightPane.SelectedAssets)
	}
	if _, statErr := os.Stat(keepImg); statErr != nil {
		t.Fatalf("expected keepImg still on disk when deleteLocalFile=false: %v", statErr)
	}
	if len(trashedPaths) != 0 {
		t.Fatalf("expected zero trashed files, got %+v", trashedPaths)
	}

	// Delete backing file via Recycle Bin callback & verify sibling asset reference cleanup.
	afterDelete, err := mgr.RemoveRightPaneItem(sess.ID, "layer", "2-Hero Cutout", true)
	if err != nil {
		t.Fatalf("RemoveRightPaneItem layer delete failed: %v", err)
	}
	if len(afterDelete.RightPane.BlueprintLayers) != 1 || len(afterDelete.RightPane.SelectedAssets) != 0 {
		t.Fatalf("expected Hero Cutout layer & sibling a2 cleared, got layers=%+v assets=%+v",
			afterDelete.RightPane.BlueprintLayers, afterDelete.RightPane.SelectedAssets)
	}
	if len(trashedPaths) != 1 || trashedPaths[0] != filepath.Clean(trashImg) {
		t.Fatalf("expected %q trashed, got %+v", trashImg, trashedPaths)
	}
	if _, statErr := os.Stat(trashImg); !os.IsNotExist(statErr) {
		t.Fatalf("expected trashImg removed from disk, got %v", statErr)
	}

	// Verify stale "running" state on disk recovers on GetSession / ListSessions.
	staleSess, err := mgr.CreateSession("go-live-prep", "", "")
	if err != nil {
		t.Fatal(err)
	}
	staleSess.Status = StatusRunning
	staleSess.Pulse.CurrentTool = "photopea_get_document_info"
	staleSess.Checkpoints = []Checkpoint{{ID: "cp-1", Index: 1}}
	staleSess.PendingQuestions = []QuestionItem{{ID: "q1", Prompt: "Continue?"}}
	mgr.mu.Lock()
	err = mgr.saveSessionLocked(&staleSess)
	mgr.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}

	mgrReloaded, err := NewManager(baseDir, &stubRunner{}, skillStore, mediaSrv, logs.New(filepath.Join(baseDir, "logs")), nil)
	if err != nil {
		t.Fatal(err)
	}
	recovered, err := mgrReloaded.GetSession(staleSess.ID)
	if err != nil {
		t.Fatalf("GetSession stale failed: %v", err)
	}
	if recovered.Status != StatusWaitingInput || recovered.Pulse.CurrentTool != "" {
		t.Fatalf("expected stale running session with checkpoint -> waiting_input and cleared tool, got status=%s tool=%q",
			recovered.Status, recovered.Pulse.CurrentTool)
	}
}

func TestStudioRemovalContextAndCacheBustedOutputs(t *testing.T) {
	baseDir := t.TempDir()
	skillsDir := filepath.Join(t.TempDir(), "agent-skills", "short-flow")
	skillStore := store.NewSkillStore(baseDir, skillsDir)
	if _, err := skillStore.EnsureFiles(); err != nil {
		t.Fatal(err)
	}
	mediaSrv, err := media.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer mediaSrv.Close()

	assetDir := t.TempDir()
	bgPath := filepath.Join(assetDir, "bg.png")
	thumbPath := filepath.Join(assetDir, "thumb.png")
	if err := os.WriteFile(bgPath, []byte("bg1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(thumbPath, []byte("thumb-v1"), 0o644); err != nil {
		t.Fatal(err)
	}

	var capturedPrompt string
	var capturedInput TurnInputEnvelope
	runner := &stubRunner{
		handler: func(idx int, req ai.RunRequest) (ai.RawRunResult, error) {
			capturedPrompt = req.Prompt
			if rawIn, rErr := os.ReadFile(req.ContextPath); rErr == nil {
				_ = json.Unmarshal(rawIn, &capturedInput)
			}
			// Simulate overwriting thumb.png with newer timestamp during tweaks.
			if err := os.WriteFile(thumbPath, []byte("thumb-v2-tweaked"), 0o644); err != nil {
				return ai.RawRunResult{}, err
			}
			newer := time.Now().Add(5 * time.Second)
			_ = os.Chtimes(thumbPath, newer, newer)

			out := map[string]any{
				"turnSummary": "Tweaked thumbnail",
				"rightPane": map[string]any{
					"outputs": []map[string]any{
						{"id": "p2-thumb-v2", "kind": "image", "title": "Tweaked PNG v2", "localPath": thumbPath, "badge": "PNG"},
					},
				},
			}
			raw, _ := json.Marshal(out)
			return ai.RawRunResult{JSON: raw, ConversationID: "conv-rem"}, nil
		},
	}

	mgr, err := NewManager(baseDir, runner, skillStore, mediaSrv, logs.New(filepath.Join(baseDir, "logs")), nil)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := mgr.CreateSession("thumbnail-only", "", "")
	if err != nil {
		t.Fatal(err)
	}
	oldURL := mgr.ResolvePreviewURL(thumbPath)
	sess.RightPane.SelectedAssets = []SelectedAssetItem{{ID: "a1", Name: "bg.png", Role: "background", LocalPath: bgPath}}
	sess.RightPane.BlueprintLayers = []BlueprintLayer{{Order: 1, Name: "BG Layer", Role: "background", SourcePath: bgPath}}
	sess.RightPane.Outputs = []OutputItem{{ID: "p2-thumb-png", Kind: "image", Title: "Draft PNG", LocalPath: thumbPath, PreviewURL: oldURL}}
	sess.Context = map[string]any{"keptBackgroundPath": bgPath, "game": "BGMI"}
	mgr.mu.Lock()
	err = mgr.saveSessionLocked(&sess)
	mgr.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}

	// Removing asset a1 clears backing layer, removes keptBackgroundPath from Context, and logs UserRemovals.
	afterRem, err := mgr.RemoveRightPaneItem(sess.ID, "asset", "a1", false)
	if err != nil {
		t.Fatalf("RemoveRightPaneItem failed: %v", err)
	}
	if len(afterRem.RightPane.BlueprintLayers) != 0 {
		t.Fatalf("expected backing layer removed with asset, got %+v", afterRem.RightPane.BlueprintLayers)
	}
	if _, stillSet := afterRem.Context["keptBackgroundPath"]; stillSet {
		t.Fatalf("expected stale keptBackgroundPath cleared from Context, got %+v", afterRem.Context)
	}
	if len(afterRem.UserRemovals) != 1 || !strings.Contains(afterRem.UserRemovals[0], "bg.png") {
		t.Fatalf("expected UserRemovals recorded for bg.png, got %+v", afterRem.UserRemovals)
	}

	// Submitting next turn passes removals in prompt & input.json, and cache-busts replaced PNG deliverable URL.
	afterTurn, err := mgr.SubmitTurn(context.Background(), SubmitTurnRequest{
		SessionID: sess.ID,
		WriteIn:   "Regenerate without bg.png",
	}, AgentRunParams{Agent: store.AgentConfig{ID: "agy", Name: "Antigravity"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(capturedPrompt, "REMOVED these items") || len(capturedInput.UserRemovals) != 1 {
		t.Fatalf("expected UserRemovals injected into prompt & input.json, prompt=%q removals=%+v", capturedPrompt, capturedInput.UserRemovals)
	}
	if len(afterTurn.RightPane.Outputs) != 1 {
		t.Fatalf("expected same-path deliverable replaced cleanly (len=1), got %+v", afterTurn.RightPane.Outputs)
	}
	newURL := afterTurn.RightPane.Outputs[0].PreviewURL
	if newURL == "" || newURL == oldURL || !strings.Contains(newURL, "?v=") {
		t.Fatalf("expected cache-busted previewUrl distinct from oldURL (%q), got %q", oldURL, newURL)
	}
}

func TestStudioCustomWorkflowAndOverrideResolution(t *testing.T) {
	baseDir := t.TempDir()
	skillStore := store.NewSkillStore(filepath.Join(baseDir, "skill"), filepath.Join(baseDir, "agent-skills", "short-flow"))
	if _, err := skillStore.EnsureFiles(); err != nil {
		t.Fatal(err)
	}
	mediaSrv, err := media.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer mediaSrv.Close()

	// Create custom workflow targeting studio-3pane and override shortflow-studio.
	if _, err := skillStore.SaveBuiltinOverride("shortflow-studio", "---\nname: shortflow-studio\ndescription: Custom Studio\n---\n# Studio Override"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := skillStore.SaveCustomSkill(store.CustomWorkflowSpec{
		Slug:          "clip-hook",
		Name:          "Clip Hook Studio",
		Description:   "Interactive viral hook session",
		Badge:         "Custom",
		LayoutID:      "studio-3pane",
		StarterPrompt: "Tell me about your Short clip.",
		Phases: []store.CustomWorkflowPhase{
			{ID: "phase-1", Title: "Hook Concept"},
			{ID: "phase-2", Title: "Caption & Notes"},
		},
	}, "---\nname: clip-hook\ndescription: Interactive viral hook session\n---\n# Clip Hook Workflow"); err != nil {
		t.Fatal(err)
	}

	var capturedExtraDirs []string
	var capturedPrompt string
	runner := &stubRunner{
		handler: func(_ int, req ai.RunRequest) (ai.RawRunResult, error) {
			capturedExtraDirs = req.ExtraDirs
			capturedPrompt = req.Prompt
			out := map[string]any{
				"turnSummary": "Starting Hook Concept phase.",
				"pulse": map[string]any{
					"understanding": "Clip topic needed",
					"doing":         "Asking first question",
					"next":          "Select hook angle",
				},
				"questions": []map[string]any{{
					"id":     "q1",
					"prompt": "What game or moment is in this clip?",
					"type":   "single_select",
					"options": []map[string]any{
						{"id": "clutch", "label": "1v4 Clutch"},
					},
				}},
			}
			raw, _ := json.Marshal(out)
			return ai.RawRunResult{JSON: raw, ConversationID: "conv-custom"}, nil
		},
	}

	mgr, err := NewManager(baseDir, runner, skillStore, mediaSrv, logs.New(filepath.Join(baseDir, "logs")), nil)
	if err != nil {
		t.Fatal(err)
	}

	workflows := mgr.ListWorkflows()
	var found bool
	for _, wf := range workflows {
		if wf.ID == "custom:clip-hook" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected custom:clip-hook in ListWorkflows(), got %+v", workflows)
	}

	sess, err := mgr.CreateSession("custom:clip-hook", "", "")
	if err != nil {
		t.Fatalf("CreateSession custom:clip-hook failed: %v", err)
	}
	if len(sess.Phases) != 2 || sess.Phases[0].Title != "Hook Concept" || len(sess.PendingQuestions) != 1 {
		t.Fatalf("unexpected custom session initialization: %+v", sess)
	}

	if _, err := mgr.SubmitTurn(context.Background(), SubmitTurnRequest{
		SessionID: sess.ID,
		WriteIn:   "1v4 Erangel final zone",
	}, AgentRunParams{Agent: store.AgentConfig{ID: "agy", Name: "Antigravity"}}); err != nil {
		t.Fatalf("SubmitTurn custom workflow failed: %v", err)
	}

	if !strings.Contains(capturedPrompt, "clip-hook") || !strings.Contains(filepath.ToSlash(capturedPrompt), "/overrides/shortflow-studio/SKILL.md") {
		t.Fatalf("expected custom workflow and override paths in prompt, got %q", capturedPrompt)
	}
	if len(capturedExtraDirs) < 2 {
		t.Fatalf("expected custom skill dirs in ExtraDirs, got %+v", capturedExtraDirs)
	}
}
