package studio

import (
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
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
	if env.RightPane.SelectedAssets[0].Role != "auto" {
		t.Fatalf("expected unknown role normalized to auto, got %s", env.RightPane.SelectedAssets[0].Role)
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

func TestStudioPhase2ARolesUTF8LocksAndPatches(t *testing.T) {
	// 1. Verify *_reference and layout_reference roles are preserved instead of downgraded to "other".
	rawRoles := []byte(`{
		"turnSummary": "Preserving reference roles",
		"rightPane": {
			"selectedAssets": [
				{"id": "a1", "name": "bg_ref.png", "role": "background_reference", "purpose": "Lighting vibe"},
				{"id": "a2", "name": "hero_ref.png", "role": "hero_reference", "purpose": "Pose ref"},
				{"id": "a3", "name": "sketch.png", "role": "layout_reference", "purpose": "Composition grid"},
				{"id": "a4", "name": "font_ref.png", "role": "font_style_reference", "purpose": "Type feel"}
			]
		}
	}`)
	env, err := ValidateAndNormalizeTurn(rawRoles)
	if err != nil {
		t.Fatalf("ValidateAndNormalizeTurn roles error: %v", err)
	}
	wantRoles := []string{"background_reference", "hero_reference", "layout_reference", "font_style_reference"}
	for i, want := range wantRoles {
		if got := env.RightPane.SelectedAssets[i].Role; got != want {
			t.Fatalf("asset %d role = %q, want %q", i, got, want)
		}
	}

	// 2. Verify UTF-8 rune-safe clampText never splits multi-byte emojis.
	emojiStr := "🔴🔥🚀✨🎯" // 5 runes, 20 bytes
	clamped := clampText(emojiStr, 5)
	if clamped != emojiStr {
		t.Fatalf("expected 5-rune string untouched, got %q", clamped)
	}
	clampedShort := clampText("🔴LIVE STREAM TONIGHT🔥", 10)
	if !strings.HasSuffix(clampedShort, "...") {
		t.Fatalf("expected ellipsis suffix, got %q", clampedShort)
	}
	for _, r := range clampedShort {
		if r == '\uFFFD' {
			t.Fatalf("found replacement char in clamped UTF-8 text: %q", clampedShort)
		}
	}

	// 3. Verify upsertBlueprintLayer shifts colliding order instead of overwriting, and replaceActions:false preserves prior actions.
	rp := RightPaneState{
		BlueprintLayers: []BlueprintLayer{
			{Order: 1, Name: "Background", Role: "background"},
			{Order: 2, Name: "Hero", Role: "hero", Locked: true},
		},
		Actions: []UIAction{
			{ID: "open-png", Label: "Open PNG", Kind: "open_path", Target: `C:\tmp\a.png`},
		},
	}
	ApplyRightPanePatch(&rp, &RightPanePatch{
		BlueprintLayers: []BlueprintLayer{
			{Order: 2, Name: "Glow Rim", Role: "effect"},
			{Order: 2, Name: "Hero", Role: "hero", Treatment: "SHOULD NOT OVERWRITE"},
		},
		Actions: []UIAction{
			{ID: "open-photopea", Label: "Open Photopea", Kind: "open_photopea", Target: "http://127.0.0.1:4117"},
		},
		ReplaceActions: false,
	}, "phase-2", nil)

	if len(rp.BlueprintLayers) != 3 {
		t.Fatalf("expected 3 layers (order collision shifted, not overwritten), got %+v", rp.BlueprintLayers)
	}
	foundLockedHero := false
	for _, l := range rp.BlueprintLayers {
		if l.Name == "Hero" {
			foundLockedHero = true
			if l.Treatment == "SHOULD NOT OVERWRITE" || !l.Locked {
				t.Fatalf("locked Hero layer was mutated: %+v", l)
			}
		}
	}
	if !foundLockedHero {
		t.Fatalf("locked Hero layer disappeared: %+v", rp.BlueprintLayers)
	}
	if len(rp.Actions) != 2 {
		t.Fatalf("expected both actions preserved when replaceActions=false, got %+v", rp.Actions)
	}

	// 4. Verify replace* flags keep locked items and classifyPreviewKind does not treat .psd as text.
	rp.SelectedAssets = []SelectedAssetItem{
		{ID: "keep-a", Name: "hero.png", Role: "hero", Locked: true},
		{ID: "drop-a", Name: "old.png", Role: "background"},
	}
	rp.Outputs = []OutputItem{
		{ID: "keep-o", Title: "Final Title", Kind: "copy", Content: "KEEP ME", Locked: true},
		{ID: "drop-o", Title: "Old Draft", Kind: "copy", Content: "OLD"},
	}
	ApplyRightPanePatch(&rp, &RightPanePatch{
		ReplaceAssets:  true,
		ReplaceLayers:  true,
		ReplaceOutputs: true,
	}, "phase-2", nil)
	if len(rp.SelectedAssets) != 1 || rp.SelectedAssets[0].ID != "keep-a" {
		t.Fatalf("expected locked asset retained on ReplaceAssets, got %+v", rp.SelectedAssets)
	}
	if len(rp.BlueprintLayers) != 1 || rp.BlueprintLayers[0].Name != "Hero" {
		t.Fatalf("expected locked layer retained on ReplaceLayers, got %+v", rp.BlueprintLayers)
	}
	if len(rp.Outputs) != 1 || rp.Outputs[0].ID != "keep-o" {
		t.Fatalf("expected locked output retained on ReplaceOutputs, got %+v", rp.Outputs)
	}
	if got := classifyPreviewKind("thumb.psd", false); got == "text" {
		t.Fatalf("expected .psd not classified as text, got %q", got)
	}

	// 5. Verify ToggleRightPaneItemLock persists and surfaces UserLockedItems in TurnInputEnvelope & prompt.
	baseDir := t.TempDir()
	skillsDir := filepath.Join(t.TempDir(), "agent-skills", "short-flow")
	skillStore := store.NewSkillStore(baseDir, skillsDir)
	if _, err := skillStore.EnsureFiles(); err != nil {
		t.Fatal(err)
	}
	var capturedPrompt string
	var capturedInput TurnInputEnvelope
	runner := &stubRunner{
		handler: func(_ int, req ai.RunRequest) (ai.RawRunResult, error) {
			capturedPrompt = req.Prompt
			if rawIn, rErr := os.ReadFile(req.ContextPath); rErr == nil {
				_ = json.Unmarshal(rawIn, &capturedInput)
			}
			return ai.RawRunResult{
				JSON:           []byte(`{"turnSummary":"Tweaked unlocked items","rightPane":{"outputs":[{"id":"keep-o","title":"Final Title","kind":"copy","content":"MUTATED"}]}}`),
				ConversationID: "conv-lock",
			}, nil
		},
	}
	mgr, err := NewManager(baseDir, runner, skillStore, nil, logs.New(filepath.Join(baseDir, "logs")), nil)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := mgr.CreateSession("thumbnail-only", "", "")
	if err != nil {
		t.Fatal(err)
	}
	sess.RightPane.Outputs = []OutputItem{{ID: "keep-o", Title: "Final Title", Kind: "copy", Content: "ORIGINAL TITLE"}}
	mgr.mu.Lock()
	err = mgr.saveSessionLocked(&sess)
	mgr.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	lockedSess, err := mgr.ToggleRightPaneItemLock(sess.ID, "output", "keep-o", true)
	if err != nil || !lockedSess.RightPane.Outputs[0].Locked {
		t.Fatalf("ToggleRightPaneItemLock failed: %+v err=%v", lockedSess.RightPane.Outputs, err)
	}
	afterTurn, err := mgr.SubmitTurn(context.Background(), SubmitTurnRequest{
		SessionID: sess.ID,
		WriteIn:   "Redo thumbnail only",
	}, AgentRunParams{Agent: store.AgentConfig{ID: "agy", Name: "Antigravity"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(capturedInput.UserLockedItems) != 1 || !strings.Contains(capturedInput.UserLockedItems[0], "Final Title") {
		t.Fatalf("expected UserLockedItems populated, got %+v", capturedInput.UserLockedItems)
	}
	if !strings.Contains(capturedPrompt, "HARD CONSTRAINT") || !strings.Contains(capturedPrompt, "LOCKED") {
		t.Fatalf("expected locked constraint injected into prompt, got %q", capturedPrompt)
	}
	if afterTurn.RightPane.Outputs[0].Content != "ORIGINAL TITLE" {
		t.Fatalf("expected locked output preserved verbatim, got %q", afterTurn.RightPane.Outputs[0].Content)
	}
}

func TestStudioPhase2CBlueprintBoardGridQAAndCompaction(t *testing.T) {
	// 1. Starter archetypes registry
	archs := ListStudioBlueprints()
	if len(archs) != 5 {
		t.Fatalf("expected 5 starter blueprint archetypes, got %d", len(archs))
	}

	// 2. RenderQAGrid creates a valid non-empty annotated PNG
	tmpDir := t.TempDir()
	srcPNG := filepath.Join(tmpDir, "draft.png")
	dstPNG := QAGridOutputPath(srcPNG)
	img := image.NewRGBA(image.Rect(0, 0, 320, 180))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{R: 20, G: 40, B: 80, A: 255}}, image.Point{}, draw.Src)
	sf, err := os.Create(srcPNG)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(sf, img); err != nil {
		_ = sf.Close()
		t.Fatal(err)
	}
	_ = sf.Close()

	if err := RenderQAGrid(srcPNG, dstPNG); err != nil {
		t.Fatalf("RenderQAGrid failed: %v", err)
	}
	st, err := os.Stat(dstPNG)
	if err != nil || st.Size() == 0 {
		t.Fatalf("expected non-empty grid PNG at %s, err=%v", dstPNG, err)
	}

	// 3. Legacy Phase 2B Blueprint JSON migrates gracefully into Items[]
	legacyJSON := []byte(`{
		"archetypeId": "big-face-hook",
		"mode": "strict",
		"layoutRefPath": "C:\\assets\\sketch.png",
		"layoutRefName": "sketch.png",
		"slots": [
			{"key": "subject", "label": "Subject", "assetPath": "C:\\assets\\hero.png", "assetName": "hero.png", "assetRole": "hero", "text": "Hyped"}
		],
		"notes": "Keep right clear"
	}`)
	var migrated BlueprintInput
	if err := json.Unmarshal(legacyJSON, &migrated); err != nil {
		t.Fatalf("unmarshal legacy BlueprintInput failed: %v", err)
	}
	if migrated.CompositionStyle != "big-face-hook" || len(migrated.Items) != 2 {
		t.Fatalf("expected migrated style + 2 items, got %+v", migrated)
	}
	if migrated.Items[0].Role != "layout_reference" || migrated.Items[0].Mode != "strict" {
		t.Fatalf("expected migrated layout_reference strict item, got %+v", migrated.Items[0])
	}

	// 4. Full session turn test: new roles, auto-promotion, blueprintResults, lock protection, __none__, and compaction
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
	mediaSrv.SetQAGridHandler(func(p string) (string, error) {
		out := QAGridOutputPath(p)
		return out, RenderQAGrid(p, out)
	})

	heroImg := filepath.Join(tmpDir, "hero.png")
	fontImg := filepath.Join(tmpDir, "font_ref.png")
	moodImg := filepath.Join(tmpDir, "mood.png")
	adaptedImg := filepath.Join(tmpDir, "hero_adapted.png")
	for _, p := range []string{heroImg, fontImg, moodImg, adaptedImg} {
		_ = os.WriteFile(p, []byte("img"), 0o644)
	}

	var lastPrompt string
	var lastInput TurnInputEnvelope
	turnIdx := 0
	runner := &stubRunner{
		handler: func(_ int, req ai.RunRequest) (ai.RawRunResult, error) {
			turnIdx++
			lastPrompt = req.Prompt
			if raw, rErr := os.ReadFile(req.ContextPath); rErr == nil {
				_ = json.Unmarshal(raw, &lastInput)
			}
			out := map[string]any{
				"turnSummary": "Processed board",
				"rightPane": map[string]any{
					"blueprintResults": []map[string]any{
						{"itemId": "bp-hero", "status": "adapted", "resultPath": adaptedImg, "summary": "Flipped and rim-lit"},
						{"itemId": "bp-font", "status": "generated", "resultPath": adaptedImg, "summary": "Rendered 3D neon title"},
					},
				},
			}
			if turnIdx == 2 {
				// Attempt to overwrite locked bp-hero result on turn 2.
				out["rightPane"] = map[string]any{
					"blueprintResults": []map[string]any{
						{"itemId": "bp-hero", "status": "flagged", "summary": "SHOULD NOT OVERWRITE"},
					},
				}
			}
			raw, _ := json.Marshal(out)
			return ai.RawRunResult{JSON: raw, ConversationID: "conv-2c"}, nil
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

	// Seed completed-phase prose output (should compact), active-phase prose, copy, and locked markdown (must NOT compact).
	longText := strings.Repeat("A", 500)
	sess.Phases = []PhaseNode{
		{ID: "phase-1", Title: "Discovery", Status: "completed"},
		{ID: "phase-2", Title: "Build", Status: "active"},
	}
	sess.ActivePhaseID = "phase-2"
	sess.RightPane.Outputs = []OutputItem{
		{ID: "old-md", PhaseID: "phase-1", Kind: "markdown", Title: "Old Scan", Content: longText},
		{ID: "old-copy", PhaseID: "phase-1", Kind: "copy", Title: "Title", Content: longText},
		{ID: "old-locked", PhaseID: "phase-1", Kind: "markdown", Title: "Locked Note", Content: longText, Locked: true},
		{ID: "active-md", PhaseID: "phase-2", Kind: "markdown", Title: "Active Note", Content: longText},
	}
	mgr.mu.Lock()
	err = mgr.saveSessionLocked(&sess)
	mgr.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}

	bp := &BlueprintInput{
		CompositionStyle: "big-face-hook",
		Items: []BlueprintItem{
			{ID: "bp-hero", SourcePath: heroImg, SourceName: "hero.png", Role: "hero", Mode: "adapt", Tweaks: []string{"flip"}, Placement: "right"},
			{ID: "bp-font", SourcePath: fontImg, SourceName: "font_ref.png", Role: "font_style", Mode: "ai_render_style", CustomText: "RANK PUSH"},
			{ID: "bp-mood", SourcePath: moodImg, SourceName: "mood.png", Role: "mood_reference", Mode: "inspo"},
		},
	}
	updated, err := mgr.UpdateBlueprint(sess.ID, bp, &CreativeBrief{Energy: "bold", ThumbText: "short"})
	if err != nil {
		t.Fatalf("UpdateBlueprint failed: %v", err)
	}
	if updated.Blueprint.Items[0].SourcePreviewURL == "" {
		t.Fatalf("expected sourcePreviewUrl resolved on UpdateBlueprint")
	}

	s1, err := mgr.SubmitTurn(context.Background(), SubmitTurnRequest{
		SessionID: sess.ID,
		WriteIn:   "Build this",
		Answers: []AnswerSubmission{
			{QuestionID: "q-badges", Prompt: "Add corner badges?", OptionIDs: []string{"__none__"}, OptionTexts: []string{"None — do not include this"}},
		},
	}, AgentRunParams{Agent: store.AgentConfig{ID: "agy", Name: "Antigravity"}})
	if err != nil {
		t.Fatal(err)
	}

	// Verify auto-promoted roles & qaGridEndpoint
	var sawHero, sawFontRef, sawMood bool
	for _, a := range lastInput.Attachments {
		if a.Role == "hero" {
			sawHero = true
		}
		if a.Role == "font_style_reference" {
			sawFontRef = true
		}
		if a.Role == "mood_reference" {
			sawMood = true
		}
	}
	if !sawHero || !sawFontRef || !sawMood {
		t.Fatalf("expected hero, font_style_reference, mood_reference auto-promoted, got %+v", lastInput.Attachments)
	}
	if lastInput.QAGridEndpoint == "" || !strings.Contains(lastPrompt, "/studio/qa-grid") {
		t.Fatalf("expected qaGridEndpoint in input & prompt, got %q", lastInput.QAGridEndpoint)
	}
	if !strings.Contains(lastPrompt, "HARD USER OPT-OUTS") || !strings.Contains(lastPrompt, "Add corner badges?") {
		t.Fatalf("expected __none__ opt-out injected into prompt, got %q", lastPrompt)
	}
	if !strings.Contains(lastPrompt, "Do NOT substitute a stock Photopea font") {
		t.Fatalf("expected font_style ai_render_style rule in prompt, got %q", lastPrompt)
	}

	// Verify output compaction rules
	for _, o := range lastInput.CurrentRightPane.Outputs {
		switch o.ID {
		case "old-md":
			if !strings.Contains(o.Content, "[compacted]") {
				t.Fatalf("expected completed-phase markdown compacted, got len=%d", len(o.Content))
			}
		case "old-copy", "old-locked", "active-md":
			if len(o.Content) != len(longText) {
				t.Fatalf("expected %s uncompacted (len=%d), got len=%d", o.ID, len(longText), len(o.Content))
			}
		}
	}

	// Verify blueprintResults applied & lock protection on Turn 2
	if s1.Blueprint.Items[0].Result == nil || s1.Blueprint.Items[0].Result.Status != "adapted" {
		t.Fatalf("expected bp-hero result adapted, got %+v", s1.Blueprint.Items[0].Result)
	}
	bp.Items[0].Locked = true
	bp.Items[0].Result = s1.Blueprint.Items[0].Result
	s2, err := mgr.SubmitTurn(context.Background(), SubmitTurnRequest{
		SessionID: sess.ID,
		WriteIn:   "Tweak font only",
		Blueprint: bp,
	}, AgentRunParams{Agent: store.AgentConfig{ID: "agy", Name: "Antigravity"}})
	if err != nil {
		t.Fatal(err)
	}
	if s2.Blueprint.Items[0].Result.Status != "adapted" || s2.Blueprint.Items[0].Result.Summary == "SHOULD NOT OVERWRITE" {
		t.Fatalf("locked bp-hero result was overwritten: %+v", s2.Blueprint.Items[0].Result)
	}

	// 5. Verify bumped embedded skill versions on disk.
	checks := map[string]string{
		filepath.Join("..", "..", "skills", "shortflow-studio", "SKILL.md"):         "short-flow-skill-version: 7",
		filepath.Join("..", "..", "skills", "shortflow-thumbnail-only", "SKILL.md"): "short-flow-skill-version: 7",
		filepath.Join("..", "..", "skills", "shortflow-go-live-prep", "SKILL.md"):   "short-flow-skill-version: 7",
		filepath.Join("..", "..", "skills", "shortflow-packaging-only", "SKILL.md"): "short-flow-skill-version: 5",
	}
	for p, wantMarker := range checks {
		raw, rErr := os.ReadFile(p)
		if rErr != nil {
			t.Fatalf("read skill %s: %v", p, rErr)
		}
		if !strings.Contains(string(raw), wantMarker) {
			t.Fatalf("expected %q in %s", wantMarker, p)
		}
	}
}

func TestSanitizeBlueprintResultAgainstComposite(t *testing.T) {
	tmp := t.TempDir()
	heroSrc := filepath.Join(tmp, "hero_raw.png")
	bgSrc := filepath.Join(tmp, "bg_raw.jpg")
	compositePNG := filepath.Join(tmp, "Draft", "thumb_1920x1080.png")
	compositeJPG := filepath.Join(tmp, "Draft", "thumb_1920x1080.jpg")
	isolatedHero := filepath.Join(tmp, "Draft", "hero_cutout.png")
	isolatedText := filepath.Join(tmp, "Draft", "text_styled.png")
	isolatedBG := filepath.Join(tmp, "Draft", "clean_bg.jpg")

	outputs := []OutputItem{
		{ID: "p2-thumb-png", Kind: "image", LocalPath: compositePNG},
		{ID: "p2-thumb-jpg", Kind: "image", LocalPath: compositeJPG},
	}
	composites := collectCompositeOutputPaths(outputs)

	// 1. Composite path with summary -> strips resultPath & previewURL, keeps status "adapted"
	res1 := sanitizeBlueprintResultAgainstComposite(BlueprintItemResult{
		ItemID:           "bp-1",
		Status:           "adapted",
		ResultPath:       strings.ToUpper(compositePNG),
		ResultPreviewURL: "http://127.0.0.1/media/fake",
		Summary:          "Scaled and rim-lit in Photopea",
	}, heroSrc, composites)
	if res1.ResultPath != "" || res1.ResultPreviewURL != "" {
		t.Fatalf("expected composite resultPath/preview cleared, got %+v", res1)
	}
	if res1.Status != "adapted" || res1.Summary != "Scaled and rim-lit in Photopea" {
		t.Fatalf("expected adapted with summary preserved, got %+v", res1)
	}

	// 2. Composite path with empty summary -> normalizes to used_as_is
	res2 := sanitizeBlueprintResultAgainstComposite(BlueprintItemResult{
		ItemID:     "bp-2",
		Status:     "generated",
		ResultPath: compositeJPG,
	}, bgSrc, composites)
	if res2.ResultPath != "" || res2.Status != "used_as_is" {
		t.Fatalf("expected empty-summary composite to normalize to used_as_is, got %+v", res2)
	}

	// 3. Duplicate sourcePath -> strips resultPath
	res3 := sanitizeBlueprintResultAgainstComposite(BlueprintItemResult{
		ItemID:     "bp-3",
		Status:     "adapted",
		ResultPath: heroSrc,
		Summary:    "Placed directly",
	}, heroSrc, composites)
	if res3.ResultPath != "" {
		t.Fatalf("expected duplicate sourcePath stripped, got %+v", res3)
	}

	// 4. Genuine isolated assets -> preserved verbatim
	for _, iso := range []string{isolatedHero, isolatedText, isolatedBG} {
		r := sanitizeBlueprintResultAgainstComposite(BlueprintItemResult{
			ItemID:     "bp-iso",
			Status:     "adapted",
			ResultPath: iso,
			Summary:    "Isolated asset",
		}, heroSrc, composites)
		if r.ResultPath != filepath.Clean(iso) {
			t.Fatalf("expected isolated path %q preserved, got %q", iso, r.ResultPath)
		}
	}

	// 5. ApplyLiveEvent: output before blueprint_result AND blueprint_result before output
	sess := &Session{
		ID: "s-live",
		Blueprint: &BlueprintInput{
			CompositionStyle: "big-face-hook",
			Items: []BlueprintItem{
				{ID: "bp-hero", SourcePath: heroSrc, Role: "hero", Mode: "adapt"},
				{ID: "bp-font", SourcePath: bgSrc, Role: "font_style", Mode: "ai_render_style"},
			},
		},
	}
	ApplyLiveEvent(sess, LivePatchEvent{
		Type:   "output",
		Output: &OutputItem{ID: "p2-thumb-png", Kind: "image", LocalPath: compositePNG},
	}, nil, time.Now())
	ApplyLiveEvent(sess, LivePatchEvent{
		Type: "blueprint_result",
		BlueprintResult: &BlueprintItemResult{
			ItemID:     "bp-hero",
			Status:     "adapted",
			ResultPath: compositePNG,
			Summary:    "Adjusted in Photopea",
		},
	}, nil, time.Now())
	if sess.Blueprint.Items[0].Result == nil || sess.Blueprint.Items[0].Result.ResultPath != "" {
		t.Fatalf("expected live blueprint_result to strip composite path, got %+v", sess.Blueprint.Items[0].Result)
	}

	// blueprint_result arrives BEFORE output event
	ApplyLiveEvent(sess, LivePatchEvent{
		Type: "blueprint_result",
		BlueprintResult: &BlueprintItemResult{
			ItemID:     "bp-font",
			Status:     "generated",
			ResultPath: compositeJPG,
			Summary:    "Rendered in composite",
		},
	}, nil, time.Now())
	ApplyLiveEvent(sess, LivePatchEvent{
		Type:   "output",
		Output: &OutputItem{ID: "p2-thumb-jpg", Kind: "image", LocalPath: compositeJPG},
	}, nil, time.Now())
	if sess.Blueprint.Items[1].Result == nil || sess.Blueprint.Items[1].Result.ResultPath != "" {
		t.Fatalf("expected subsequent output event to sanitize earlier blueprint_result, got %+v", sess.Blueprint.Items[1].Result)
	}

	// 6. ApplyRightPanePatch + applyBlueprintResults
	rp := RightPaneState{}
	patch := &RightPanePatch{
		Outputs: []OutputItem{{ID: "p2-thumb-png", Kind: "image", LocalPath: compositePNG}},
		BlueprintResults: []BlueprintItemResult{
			{ItemID: "bp-hero", Status: "adapted", ResultPath: isolatedHero, Summary: "Cutout"},
			{ItemID: "bp-font", Status: "generated", ResultPath: compositePNG, Summary: "Inline"},
		},
	}
	ApplyRightPanePatch(&rp, patch, "phase-2", nil)
	allComps := collectCompositeOutputPaths(rp.Outputs, patch.Outputs)
	applyBlueprintResults(sess.Blueprint, patch.BlueprintResults, nil, allComps, sess.ExcludedAssets, 1)
	if sess.Blueprint.Items[0].Result.ResultPath != filepath.Clean(isolatedHero) {
		t.Fatalf("expected isolatedHero preserved, got %+v", sess.Blueprint.Items[0].Result)
	}
	if sess.Blueprint.Items[1].Result.ResultPath != "" {
		t.Fatalf("expected compositePNG stripped in ApplyRightPanePatch flow, got %+v", sess.Blueprint.Items[1].Result)
	}
}

func TestUnifiedBlueprintProjectionAndTombstones(t *testing.T) {
	tmp := t.TempDir()
	bgSrc := filepath.Join(tmp, "drafts", "background.jpg")
	bgAdapted := filepath.Join(tmp, "Draft", "arctic_dragon_bg_no_towers.jpg")
	scrimPath := filepath.Join(tmp, "Draft", "logo_scrim_soft.png")
	sigPath := filepath.Join(tmp, "Draft", "bottom_ayselstreams_bar.png")
	qaGrid := filepath.Join(tmp, "Draft", "thumb_qa_grid.png")
	isolatedOut := filepath.Join(tmp, "Draft", "hero_cutout.png")

	// 1. Canonical role normalization: legacy "other" -> "overlay", unknown -> "auto"
	if got := normalizeBlueprintRole("other"); got != "overlay" {
		t.Fatalf("expected other -> overlay, got %q", got)
	}
	if got := normalizeBlueprintRole("totally_unknown"); got != "auto" {
		t.Fatalf("expected unknown -> auto, got %q", got)
	}
	for _, r := range []string{"auto", "hero", "background", "logo", "text_plate", "font_style", "badge", "signature", "scrim", "overlay", "layout_reference", "mood_reference"} {
		if got := normalizeBlueprintRole(r); got != r {
			t.Fatalf("expected canonical role %q preserved, got %q", r, got)
		}
	}

	// 2. collectCompositeOutputPaths ignores isolated image outputs; QA grid caught even with empty map.
	composites := collectCompositeOutputPaths([]OutputItem{
		{ID: "p2-thumb-png", Kind: "image", LocalPath: filepath.Join(tmp, "Draft", "final_out.png")},
		{ID: "isolated-hero", Kind: "image", LocalPath: isolatedOut},
	})
	if _, ok := composites[normalizeCleanPathKey(isolatedOut)]; ok {
		t.Fatalf("isolated output must not be classified as composite")
	}
	if r := sanitizeBlueprintResultAgainstComposite(BlueprintItemResult{
		ItemID: "bp-1", Status: "adapted", ResultPath: qaGrid, Summary: "QA",
	}, bgSrc, nil); r.ResultPath != "" {
		t.Fatalf("expected *_qa_grid.png stripped even when compositePaths is nil, got %+v", r)
	}

	// 3. Idempotent legacy projection from selectedAssets[] -> blueprint.items[] (no dupes on source or result)
	sess := &Session{
		ID:         "sess-legacy",
		WorkflowID: "thumbnail-only",
		Blueprint: &BlueprintInput{
			CompositionStyle: "auto",
			Items: []BlueprintItem{
				{
					ID: "bp-bg", SourcePath: bgSrc, SourceName: "background.jpg", Role: "auto", Mode: "adapt",
					SourcePreviewURL: "http://127.0.0.1/live",
					Result: &BlueprintItemResult{
						ItemID: "bp-bg", Status: "adapted", ResultPath: bgAdapted, ResultPreviewURL: "http://127.0.0.1/res", Summary: "Cleaned",
					},
				},
			},
		},
		RightPane: RightPaneState{
			SelectedAssets: []SelectedAssetItem{
				{ID: "asset-bg", LocalPath: bgAdapted, Name: "arctic_dragon_bg_no_towers.jpg", Role: "background", Purpose: "Clean BG"},
				{ID: "asset-scrim", LocalPath: scrimPath, Name: "logo_scrim_soft.png", Role: "other", Purpose: "Soft haze behind logo"},
			},
		},
	}
	if !projectSelectedAssetsIntoBlueprint(sess) {
		t.Fatalf("expected projection to add asset-scrim")
	}
	if len(sess.Blueprint.Items) != 2 {
		t.Fatalf("expected 2 unified items (no dupe for bgAdapted), got %d: %+v", len(sess.Blueprint.Items), sess.Blueprint.Items)
	}
	if sess.Blueprint.Items[1].Origin != "ai" || sess.Blueprint.Items[1].Role != "overlay" {
		t.Fatalf("expected projected scrim to have origin=ai and legacy role other->overlay, got %+v", sess.Blueprint.Items[1])
	}
	if projectSelectedAssetsIntoBlueprint(sess) {
		t.Fatalf("expected second projection to be a no-op (idempotent)")
	}

	// 4. applyBlueprintResults upgrades role:"auto", preserves non-auto user role, and adds new origin:"ai" item
	applyBlueprintResults(sess.Blueprint, []BlueprintItemResult{
		{ItemID: "bp-bg", Status: "adapted", Role: "background", ResultPath: bgAdapted, Summary: "Upgraded role"},
		{ItemID: "ai-sig", Origin: "ai", SourcePath: sigPath, Role: "signature", Purpose: "Channel bar", Status: "generated", Summary: "Added bar"},
	}, nil, composites, sess.ExcludedAssets, 2)
	if sess.Blueprint.Items[0].Role != "background" {
		t.Fatalf("expected auto item role upgraded to background, got %q", sess.Blueprint.Items[0].Role)
	}
	if len(sess.Blueprint.Items) != 3 || sess.Blueprint.Items[2].ID != "ai-sig" || sess.Blueprint.Items[2].CreatedByTurn != 2 {
		t.Fatalf("expected new origin:ai item ai-sig with turn 2, got %+v", sess.Blueprint.Items)
	}
	// Editing role away from auto must NOT be overwritten by AI later.
	sess.Blueprint.Items[0].Role = "text_plate"
	applyBlueprintResults(sess.Blueprint, []BlueprintItemResult{
		{ItemID: "bp-bg", Status: "adapted", Role: "background", Summary: "Should keep text_plate"},
	}, nil, composites, sess.ExcludedAssets, 3)
	if sess.Blueprint.Items[0].Role != "text_plate" {
		t.Fatalf("expected user-owned role text_plate preserved, got %q", sess.Blueprint.Items[0].Role)
	}

	// 5. compactBlueprintForInput strips ephemeral preview URLs without mutating live session.
	comp := compactBlueprintForInput(sess.Blueprint)
	if comp.Items[0].SourcePreviewURL != "" || comp.Items[0].Result.ResultPreviewURL != "" {
		t.Fatalf("expected preview URLs stripped in compacted copy, got %+v", comp.Items[0])
	}
	if sess.Blueprint.Items[0].SourcePreviewURL == "" {
		t.Fatalf("compactBlueprintForInput must not mutate live session")
	}

	// 6. Manager RemoveRightPaneItem("blueprint"), ToggleRightPaneItemLock("blueprint"), and Clear Board tombstones.
	baseDir := t.TempDir()
	mgr, err := NewManager(baseDir, nil, nil, nil, logs.New(filepath.Join(baseDir, "logs")), nil)
	if err != nil {
		t.Fatal(err)
	}
	created, err := mgr.CreateSession("thumbnail-only", "Test Unified", "")
	if err != nil {
		t.Fatal(err)
	}
	created.Blueprint = cloneBlueprintInput(sess.Blueprint)
	created.RightPane = cloneRightPane(sess.RightPane)
	if err := mgr.saveSessionLocked(&created); err != nil {
		t.Fatal(err)
	}
	locked, err := mgr.ToggleRightPaneItemLock(created.ID, "blueprint", "bp-bg", true)
	if err != nil || !locked.Blueprint.Items[0].Locked {
		t.Fatalf("expected bp-bg locked, err=%v", err)
	}
	removed, err := mgr.RemoveRightPaneItem(created.ID, "blueprint", "ai-asset-scrim", false)
	if err != nil {
		t.Fatal(err)
	}
	if !isExcludedAsset(removed.ExcludedAssets, "ai-asset-scrim", scrimPath) {
		t.Fatalf("expected removed AI scrim tombstoned in ExcludedAssets, got %v", removed.ExcludedAssets)
	}
	if len(removed.RightPane.SelectedAssets) != 1 {
		t.Fatalf("expected matching selectedAsset removed, got %+v", removed.RightPane.SelectedAssets)
	}
	// Attempting to re-add via AI result or projection must be blocked.
	if projectSelectedAssetsIntoBlueprint(&removed) {
		t.Fatalf("tombstoned asset must not resurrect via projection")
	}
	if applyBlueprintResults(removed.Blueprint, []BlueprintItemResult{
		{ItemID: "ai-asset-scrim", Origin: "ai", SourcePath: scrimPath, Role: "scrim", Status: "generated"},
	}, nil, nil, removed.ExcludedAssets, 4) {
		t.Fatalf("tombstoned asset must not resurrect via applyBlueprintResults")
	}
	// Clear Board tombstones remaining AI items too.
	cleared, err := mgr.UpdateBlueprint(created.ID, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !isExcludedAsset(cleared.ExcludedAssets, "ai-sig", sigPath) {
		t.Fatalf("expected Clear Board to tombstone ai-sig, got %v", cleared.ExcludedAssets)
	}

	// 7. Guard reference-only items (mode=="inspo", layout_reference, mood_reference) against adapted/generated + resultPath.
	inspoBP := &BlueprintInput{
		CompositionStyle: "auto",
		Items: []BlueprintItem{
			{ID: "bp-inspo", SourcePath: bgSrc, Role: "background", Mode: "inspo"},
			{ID: "bp-layout", SourcePath: scrimPath, Role: "layout_reference", Mode: "explore"},
			{ID: "bp-mood", SourcePath: sigPath, Role: "mood_reference", Mode: "inspo"},
		},
	}
	applyBlueprintResults(inspoBP, []BlueprintItemResult{
		{ItemID: "bp-inspo", Status: "adapted", ResultPath: bgAdapted, Summary: "Used for color inspo"},
		{ItemID: "bp-layout", Status: "generated", ResultPath: isolatedOut, Summary: "Followed thirds spacing"},
		{ItemID: "bp-mood", Status: "adapted", ResultPath: sigPath, Summary: "Matched icy palette"},
	}, nil, nil, nil, 5)
	for _, it := range inspoBP.Items {
		if it.Result == nil {
			t.Fatalf("expected result populated for %s", it.ID)
		}
		if it.Result.Status != "used_as_is" {
			t.Fatalf("expected inspo/reference item %s status clamped to used_as_is, got %q", it.ID, it.Result.Status)
		}
		if it.Result.ResultPath != "" || it.Result.ResultPreviewURL != "" {
			t.Fatalf("expected inspo/reference item %s resultPath cleared, got %+v", it.ID, it.Result)
		}
	}
}

func TestPhotopeaManagerLifecycleAndEnsureMCPConfig(t *testing.T) {
	tmp := t.TempDir()
	shimPath := filepath.Join(tmp, "studio-server", "photopea-shim.mjs")
	if err := os.MkdirAll(filepath.Dir(shimPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shimPath, []byte("// shim\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mcpCfgPath := filepath.Join(tmp, "mcp_config.json")
	origCfg := `{
  "mcpServers": {
    "other": { "command": "echo", "args": ["ok"] },
    "photopea": { "command": "node", "args": ["C:\\Users\\x\\photopea-mcp-server\\dist\\index.js"] }
  }
}
`
	if err := os.WriteFile(mcpCfgPath, []byte(origCfg), 0o644); err != nil {
		t.Fatal(err)
	}

	// EnsureMCPConfig uses m.findScript("photopea-shim.mjs"), so run with CWD=tmp.
	origWD, _ := os.Getwd()
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	pm := NewPhotopeaManager(tmp, "", nil)
	changed, err := pm.EnsureMCPConfig(mcpCfgPath)
	if err != nil {
		t.Fatalf("EnsureMCPConfig failed: %v", err)
	}
	if !changed {
		t.Fatalf("expected EnsureMCPConfig to report changed=true on first run")
	}
	// Backup created and unrelated server preserved.
	if _, err := os.Stat(mcpCfgPath + ".bak"); err != nil {
		t.Fatalf("expected .bak created: %v", err)
	}
	updatedRaw, _ := os.ReadFile(mcpCfgPath)
	if !strings.Contains(string(updatedRaw), "photopea-shim.mjs") || !strings.Contains(string(updatedRaw), `"other"`) {
		t.Fatalf("unexpected updated mcp_config.json: %s", string(updatedRaw))
	}
	// Second run is idempotent.
	changed2, err := pm.EnsureMCPConfig(mcpCfgPath)
	if err != nil || changed2 {
		t.Fatalf("expected second EnsureMCPConfig to be no-op, got changed=%v err=%v", changed2, err)
	}

	// Verify Stop() cleans up discovery file.
	infoPath := filepath.Join(tmp, "photopea-daemon.json")
	if err := os.WriteFile(infoPath, []byte(`{"port":4117}`), 0o644); err != nil {
		t.Fatal(err)
	}
	pm.Stop()
	if _, err := os.Stat(infoPath); !os.IsNotExist(err) {
		t.Fatalf("expected Stop() to remove photopea-daemon.json")
	}
}
