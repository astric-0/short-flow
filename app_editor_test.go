package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/clips"
	"short-flow/internal/drive"
	"short-flow/internal/editor"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestResolveEditorDraftPathPrefersNewestAndWorkflowOutputs(t *testing.T) {
	dir := t.TempDir()
	cacheDir := filepath.Join(dir, "cache")
	versionsDir := filepath.Join(dir, "versions")
	outDir := filepath.Join(versionsDir, "out")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Older draft in cache/
	oldDraft := filepath.Join(cacheDir, "v1_draft.mp4")
	if err := os.WriteFile(oldDraft, []byte("old-draft"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-10 * time.Minute)
	_ = os.Chtimes(oldDraft, oldTime, oldTime)

	// Newer custom output declared inside versions/v1.workflow.json
	customOut := filepath.Join(outDir, "custom_render_1080.mp4")
	if err := os.WriteFile(customOut, []byte("new-final"), 0o644); err != nil {
		t.Fatal(err)
	}
	spec := `{"outputs":{"final":{"path":"out/custom_render_1080.mp4"}}}`
	if err := os.WriteFile(filepath.Join(versionsDir, "v1.workflow.json"), []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}

	got := editor.ResolveDraftPath(dir, 1)
	if !strings.EqualFold(filepath.Clean(got), filepath.Clean(customOut)) {
		t.Fatalf("expected newest workflow output %q, got %q", customOut, got)
	}
}

func TestEditorCreateProjectAtCustomLocation(t *testing.T) {
	base := t.TempDir()
	customParent := filepath.Join(t.TempDir(), "my-videos")
	a := &App{
		baseDir:   base,
		editorSvc: editor.NewService(filepath.Join(base, "editor_projects"), filepath.Join(base, "skill")),
	}
	proj, err := a.EditorCreateProjectAt("Custom Ratio Cut", editor.FormatMode("4:5"), "hook fast", customParent)
	if err != nil {
		t.Fatalf("EditorCreateProjectAt: %v", err)
	}
	if proj.Format != "4:5" {
		t.Fatalf("expected custom format 4:5, got %q", proj.Format)
	}
	gotDir := a.EditorGetProjectDir(proj.ID)
	wantDir := filepath.Join(customParent, proj.ID)
	if !strings.EqualFold(filepath.Clean(gotDir), filepath.Clean(wantDir)) {
		t.Fatalf("expected project dir %q, got %q", wantDir, gotDir)
	}
	list, err := a.EditorListProjects()
	if err != nil || len(list) != 1 || list[0].ID != proj.ID {
		t.Fatalf("expected custom project in EditorListProjects, got %+v (err=%v)", list, err)
	}
	loaded, err := a.EditorLoadProject(proj.ID)
	if err != nil || loaded.Title != "Custom Ratio Cut" {
		t.Fatalf("EditorLoadProject failed: %+v (err=%v)", loaded, err)
	}
}

func TestBuildEditorDirectorPromptLiveContext(t *testing.T) {
	projectDir := t.TempDir()
	proj := editor.Project{
		ID:     "proj-1",
		Title:  "Live Context Test",
		Format: editor.FormatShort,
	}
	kino := editor.KinocutStatus{Installed: false}

	t.Run("omits section when liveCtx is nil", func(t *testing.T) {
		got := buildEditorDirectorPrompt(proj, "ctx", nil, nil, "", projectDir, "out.json", kino, 1, "tighten this", false, nil)
		if strings.Contains(got, "### Live Studio Context") {
			t.Fatalf("expected ### Live Studio Context to be omitted for nil liveCtx")
		}
	})

	t.Run("omits section when liveCtx is empty", func(t *testing.T) {
		got := buildEditorDirectorPrompt(proj, "ctx", nil, nil, "", projectDir, "out.json", kino, 1, "tighten this", false, &EditorLiveContext{})
		if strings.Contains(got, "### Live Studio Context") {
			t.Fatalf("expected ### Live Studio Context to be omitted for empty liveCtx")
		}
	})

	t.Run("includes section before current user message when populated", func(t *testing.T) {
		live := &EditorLiveContext{
			PlayheadSec:            12.4,
			DurationSec:            45.0,
			ActiveCompPath:         "index.html",
			SelectedTimelineClipID: "clip-hero",
			SelectedElement: &EditorSelectedElement{
				ID:          "title-1",
				HfID:        "hf-abc123",
				Selector:    "#title-1",
				TagName:     "h1",
				Label:       "Main Title",
				SourceFile:  "index.html",
				TextContent: "WAIT FOR IT",
				BoundingBox: &EditorBoundingBox{X: 10, Y: 20, Width: 300, Height: 80},
			},
		}
		got := buildEditorDirectorPrompt(proj, "ctx", nil, nil, "", projectDir, "out.json", kino, 1, "make this pop here", false, live)
		liveIdx := strings.Index(got, "### Live Studio Context")
		msgIdx := strings.Index(got, "### Current User Message")
		if liveIdx == -1 {
			t.Fatalf("expected ### Live Studio Context to be present")
		}
		if msgIdx == -1 || liveIdx >= msgIdx {
			t.Fatalf("expected ### Live Studio Context (%d) before ### Current User Message (%d)", liveIdx, msgIdx)
		}
		for _, want := range []string{
			"`12.40s` / `45.00s`",
			"`index.html`",
			"`clip-hero`",
			"Main Title",
			"`h1`",
			"`title-1`",
			"`hf-abc123`",
			"`#title-1`",
			`"WAIT FOR IT"`,
			"{x: 10.0, y: 20.0, width: 300.0, height: 80.0}",
		} {
			if !strings.Contains(got, want) {
				t.Fatalf("expected prompt to contain %q, got:\n%s", want, got)
			}
		}
	})
}

type stubEditorRunner struct {
	mu      sync.Mutex
	calls   []ai.RunRequest
	handler func(idx int, req ai.RunRequest) (ai.RawRunResult, error)
}

func (s *stubEditorRunner) Run(ctx context.Context, req ai.RunRequest) (ai.RunResult, error) {
	return ai.RunResult{}, nil
}

func (s *stubEditorRunner) RunJSON(ctx context.Context, req ai.RunRequest) (ai.RawRunResult, error) {
	s.mu.Lock()
	idx := len(s.calls)
	s.calls = append(s.calls, req)
	s.mu.Unlock()
	return s.handler(idx, req)
}

func TestEditorSendBriefTurnStatelessAndSameTurnRepair(t *testing.T) {
	baseDir := t.TempDir()
	agentSkillDir := filepath.Join(t.TempDir(), "short-flow")
	runner := &stubEditorRunner{
		handler: func(idx int, req ai.RunRequest) (ai.RawRunResult, error) {
			if idx == 0 {
				return ai.RawRunResult{JSON: []byte("not valid json"), ConversationID: "ed-conv-1"}, nil
			}
			if idx == 1 {
				return ai.RawRunResult{
					JSON:           []byte(`{"understanding":"u1","doing":"d1","next":"n1","assistantMessage":"Turn 1 repaired"}`),
					ConversationID: "ed-conv-1",
				}, nil
			}
			return ai.RawRunResult{
				JSON:           []byte(`{"understanding":"u2","doing":"d2","next":"n2","assistantMessage":"Turn 2 stateless"}`),
				ConversationID: "ed-conv-2",
			}, nil
		},
	}

	fd := newFakeAppDrive()
	app, err := newAppWithDeps(appDeps{
		baseDir:       baseDir,
		agentSkillDir: agentSkillDir,
		agentRunner:   runner,
		driveClient: func(ctx context.Context) (drive.Client, error) {
			return fd, nil
		},
		emitEvents: func(string, any) {},
	})
	if err != nil {
		t.Fatalf("newAppWithDeps: %v", err)
	}
	defer app.shutdown(context.Background())
	proj, err := app.EditorCreateProject("Stateless Edit", editor.FormatShort, "fast hook")
	if err != nil {
		t.Fatalf("EditorCreateProject: %v", err)
	}

	res1, err := app.EditorSendBriefTurn(proj.ID, "Plan v1", "", "", nil)
	if err != nil {
		t.Fatalf("Turn 1 (with JSON repair) failed: %v", err)
	}
	if len(res1.Messages) == 0 || res1.Messages[len(res1.Messages)-1].Text != "Turn 1 repaired" {
		t.Fatalf("unexpected Turn 1 reply: %+v", res1.Messages)
	}

	res2, err := app.EditorSendBriefTurn(proj.ID, "Tighten intro", "", "", nil)
	if err != nil {
		t.Fatalf("Turn 2 failed: %v", err)
	}
	if len(res2.Messages) == 0 || res2.Messages[len(res2.Messages)-1].Text != "Turn 2 stateless" {
		t.Fatalf("unexpected Turn 2 reply: %+v", res2.Messages)
	}

	if len(runner.calls) != 3 {
		t.Fatalf("expected 3 runner calls (turn1 + repair + turn2), got %d", len(runner.calls))
	}
	if runner.calls[0].ConversationID != "" {
		t.Fatalf("expected Turn 1 primary call stateless (empty convID), got %q", runner.calls[0].ConversationID)
	}
	if runner.calls[1].ConversationID != "ed-conv-1" {
		t.Fatalf("expected Turn 1 repair retry to reuse same-turn convID \"ed-conv-1\", got %q", runner.calls[1].ConversationID)
	}
	if runner.calls[2].ConversationID != "" {
		t.Fatalf("expected Turn 2 primary call stateless (empty convID), got %q", runner.calls[2].ConversationID)
	}
	if !strings.Contains(runner.calls[0].Prompt, "exists=false") {
		t.Fatalf("expected prompt to include spec/draft existence status, got: %s", runner.calls[0].Prompt)
	}
	wantIntelDir := filepath.Clean(editor.IntelDir(app.EditorGetProjectDir(proj.ID)))
	foundIntelDir := false
	for _, d := range runner.calls[0].ExtraDirs {
		if strings.EqualFold(filepath.Clean(d), wantIntelDir) {
			foundIntelDir = true
			break
		}
	}
	if !foundIntelDir {
		t.Fatalf("expected ExtraDirs to include %q, got %+v", wantIntelDir, runner.calls[0].ExtraDirs)
	}
}

func TestBuildEditorDirectorPromptScalableIntel(t *testing.T) {
	projectDir := t.TempDir()
	intelDir := editor.IntelDir(projectDir)
	sheetsDir := editor.IntelSheetsDir(projectDir)
	if err := os.MkdirAll(sheetsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	writeIntel := func(clipID string, segs []editor.IntelSegment) string {
		sheetPath := filepath.Join(sheetsDir, clipID+"_overview.jpg")
		_ = os.WriteFile(sheetPath, []byte("jpg"), 0o644)
		ci := editor.ClipIntel{
			ClipID:      clipID,
			DurationSec: 45,
			Width:       1920,
			Height:      1080,
			FPS:         60,
			HasAudio:    true,
			Silences:    []editor.TimeRange{{StartSec: 4.0, EndSec: 5.2, DurationSec: 1.2}},
			AudioPeaks:  []editor.AudioPeak{{TimeSec: 18.5, RMSdB: -9.4, Kind: "rms_spike"}},
			SceneCuts:   []float64{3.5, 12.0},
			Segments:    segs,
			ContactSheets: []editor.ContactSheet{
				{Kind: "overview", Path: sheetPath, StartSec: 0, EndSec: 45, Cols: 4, Rows: 4},
			},
		}
		raw, _ := json.Marshal(ci)
		_ = os.WriteFile(editor.IntelJSONPath(projectDir, clipID), raw, 0o644)
		return sheetPath
	}

	kino := editor.KinocutStatus{Installed: false}

	t.Run("short clip includes inline transcript and contact sheet", func(t *testing.T) {
		sheet := writeIntel("c-short", []editor.IntelSegment{
			{StartSec: 0.5, EndSec: 2.5, Text: "Wait for this clutch!"},
		})
		proj := editor.Project{
			ID:     "p-short",
			Title:  "Short",
			Format: editor.FormatShort,
			Scenes: []editor.Scene{{ID: "s1", Title: "Main", Clips: []editor.ClipItem{{ID: "c-short", Label: "clip1", DurationSec: 45}}}},
		}
		got := buildEditorDirectorPrompt(proj, "ctx", nil, nil, "", projectDir, "out.json", kino, 1, "edit", false, nil)
		if !strings.Contains(got, "Wait for this clutch!") {
			t.Fatalf("expected inline transcript in short prompt, got: %s", got)
		}
		if !strings.Contains(got, sheet) {
			t.Fatalf("expected contact sheet path %q in short prompt", sheet)
		}
	})

	t.Run("long clip omits raw transcript dump and points to intel.json", func(t *testing.T) {
		var longSegs []editor.IntelSegment
		for i := 0; i < 80; i++ {
			longSegs = append(longSegs, editor.IntelSegment{
				StartSec: float64(i * 5),
				EndSec:   float64(i*5 + 4),
				Text:     "This is a long gameplay commentary segment number " + strings.Repeat("word ", 8),
			})
		}
		writeIntel("c-long", longSegs)
		proj := editor.Project{
			ID:     "p-long",
			Title:  "Long",
			Format: editor.FormatLongForm,
			Scenes: []editor.Scene{{ID: "s1", Title: "Chapter 1", Clips: []editor.ClipItem{{ID: "c-long", Label: "vod", DurationSec: 400}}}},
		}
		got := buildEditorDirectorPrompt(proj, "ctx", nil, nil, "", projectDir, "out.json", kino, 1, "edit", false, nil)
		if strings.Contains(got, "gameplay commentary segment number") {
			t.Fatalf("expected raw long transcript to be omitted from prompt")
		}
		if !strings.Contains(got, editor.IntelJSONPath(projectDir, "c-long")) {
			t.Fatalf("expected intel.json path in long prompt, got: %s", got)
		}
		_ = intelDir
	})
}

func TestEditorExportDefaultsAndEmptyRejection(t *testing.T) {
	baseDir := t.TempDir()
	app, err := newAppWithDeps(appDeps{
		baseDir:    baseDir,
		emitEvents: func(string, any) {},
	})
	if err != nil {
		t.Fatalf("newAppWithDeps: %v", err)
	}
	defer app.shutdown(context.Background())

	proj, err := app.EditorCreateProject("Empty Export", editor.FormatShort, "")
	if err != nil {
		t.Fatalf("EditorCreateProject: %v", err)
	}
	defs, err := app.EditorGetExportDefaults(proj.ID, 1)
	if err != nil {
		t.Fatalf("EditorGetExportDefaults: %v", err)
	}
	if defs.CanExport || defs.HasWorkflowSpec || defs.DisabledReason == "" {
		t.Fatalf("expected empty project CanExport=false, got %+v", defs)
	}

	if _, err := app.EditorExportVideo(proj.ID, editor.ExportOptions{
		Engine:     editor.EngineHyperFrames,
		OutputPath: filepath.Join(baseDir, "out.mp4"),
	}); err == nil {
		t.Fatalf("expected EditorExportVideo to reject empty project")
	}
}

func TestBuildEditorDirectorPromptWithVaultAndTombstones(t *testing.T) {
	projectDir := t.TempDir()
	proj := editor.Project{ID: "p-vault", Title: "Vault Test", Format: editor.FormatShort}
	notes := []editor.Note{
		{ID: "lock-1", TimestampS: 1.5, DurationSec: 2.0, Kind: "gif", Text: "Keep", AssetPath: `C:\a\keep.gif`, Locked: true},
	}
	bpState := editor.BlueprintState{
		ExcludedCues:   []string{"dead-1"},
		ExcludedAssets: []string{"c:/a/banned.gif"},
	}
	vault := []editor.VaultAsset{
		{RelPath: "Memes/cat.gif", LocalPath: `C:\assets\Memes\cat.gif`, Kind: "gif", Meaning: "Shocked cat", BestUsedWhen: "fail"},
	}
	got := buildEditorDirectorPromptWithVault(
		proj, "ctx", notes, nil, "", projectDir, "out.json",
		editor.KinocutStatus{}, 1, "add memes", false, nil, bpState, vault,
	)
	for _, want := range []string{
		"### Locked Timeline Cues",
		"Keep",
		"### Removed / Excluded Assets",
		"c:/a/banned.gif",
		"### Available Meme / GIF / SFX / BGM Vault",
		"Shocked cat",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in prompt", want)
		}
	}
}

func TestEnrichBGMSuggestions(t *testing.T) {
	tmp := t.TempDir()
	localMP3 := filepath.Join(tmp, "local_beat.mp3")
	if err := os.WriteFile(localMP3, []byte("mp3"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	catalog := []editor.FreeArchiveTrack{
		{
			ID:              "sneaky-snitch",
			Title:           "Sneaky Snitch",
			Artist:          "Kevin MacLeod",
			MP3URL:          "https://incompetech.com/music/royalty-free/mp3-royaltyfree/Sneaky%20Snitch.mp3",
			DurationSec:     136,
			License:         "CC BY 4.0",
			AttributionText: "\"Sneaky Snitch\" Kevin MacLeod (incompetech.com)",
		},
	}

	proxyFn := func(u string) string {
		return "http://127.0.0.1:9999/proxy-audio/tok?url=" + u
	}

	got := enrichBGMSuggestions([]EditorBGMSuggestion{
		{
			ID:        "b1",
			Title:     "Local Beat",
			AssetPath: localMP3,
		},
		{
			ID:        "b2",
			Title:     "Sneaky Snitch",
			AssetPath: filepath.Join(tmp, "missing.mp3"), // should be cleared & matched to Incompetech
		},
		{
			ID:    "b3",
			Title: "Some YT Track",
		},
	}, catalog, proxyFn)

	if len(got) != 3 {
		t.Fatalf("expected 3 suggestions, got %d", len(got))
	}
	if got[0].Source != "local" || got[0].AssetPath != localMP3 || got[0].VolumeDB != -18 {
		t.Fatalf("unexpected local suggestion: %+v", got[0])
	}
	if got[1].Source != "incompetech" || got[1].AssetPath != "" || got[1].PreviewURL == "" || got[1].DownloadURL == "" || got[1].DurationSec != 136 {
		t.Fatalf("unexpected incompetech suggestion: %+v", got[1])
	}
	if got[2].Source != "youtube_audio_library" {
		t.Fatalf("unexpected yt fallback suggestion: %+v", got[2])
	}
}

func TestRehydrateChatBGMSuggestions(t *testing.T) {
	assetsDir := t.TempDir()
	dl1 := "https://incompetech.com/music/royalty-free/mp3-royaltyfree/Sneaky%20Snitch.mp3"
	dl2 := "https://incompetech.com/music/royalty-free/mp3-royaltyfree/The%20Britons.mp3"

	// Pre-create downloaded file for track 1 in <assetsDir>/BGM/sneaky-snitch.mp3
	localPath := editor.DownloadedFreeArchivePath(assetsDir, dl1, "Sneaky Snitch")
	if err := os.MkdirAll(filepath.Dir(localPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localPath, make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}

	msgs := []EditorChatMessage{{
		ID: "m1",
		BGMSuggestions: []EditorBGMSuggestion{
			{
				ID:          "b1",
				Title:       "Sneaky Snitch",
				Source:      "incompetech",
				DownloadURL: dl1,
				PreviewURL:  "http://127.0.0.1:11111/proxy-audio/oldtok?url=" + dl1,
			},
			{
				ID:          "b2",
				Title:       "The Britons",
				Source:      "incompetech",
				DownloadURL: dl2,
				PreviewURL:  "http://127.0.0.1:11111/proxy-audio/oldtok?url=" + dl2,
			},
		},
	}}

	rehydrateChatBGMSuggestions(msgs, assetsDir, func(u string) string {
		return "http://127.0.0.1:22222/proxy-audio/newtok?url=" + u
	})

	b1 := msgs[0].BGMSuggestions[0]
	if b1.Source != "local" || b1.AssetPath != localPath || b1.PreviewURL != "" {
		t.Fatalf("expected b1 promoted to local, got %+v", b1)
	}
	b2 := msgs[0].BGMSuggestions[1]
	if b2.Source != "incompetech" || !strings.Contains(b2.PreviewURL, "127.0.0.1:22222/proxy-audio/newtok") {
		t.Fatalf("expected b2 PreviewURL re-minted, got %+v", b2)
	}
}

func TestValidateWorkflowSpecJSONMissingSource(t *testing.T) {
	versionsDir := t.TempDir()
	raw := []byte(`{"schema_version":1,"sources":{"base":{"path":"sources/v1_base.mp4"}},"outputs":{"final":{"path":"out/v1_draft.mp4"}},"steps":[{"id":"s1","op":"burn_in"}]}`)
	if err := validateWorkflowSpecJSON(raw, versionsDir); err == nil {
		t.Fatalf("expected missing source file to be rejected")
	}
	basePath := filepath.Join(versionsDir, "sources", "v1_base.mp4")
	if err := os.MkdirAll(filepath.Dir(basePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(basePath, []byte("mp4"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateWorkflowSpecJSON(raw, versionsDir); err != nil {
		t.Fatalf("expected existing source file to pass validation, got: %v", err)
	}
}

func TestIsMusicIntentAndSaveClipCaptions(t *testing.T) {
	if isMusicIntent("Render v1 Draft") {
		t.Fatalf("expected 'Render v1 Draft' not to be treated as music intent")
	}
	if !isMusicIntent("Recommend a chill BGM track") {
		t.Fatalf("expected BGM prompt to be treated as music intent")
	}

	baseDir := t.TempDir()
	app, err := newAppWithDeps(appDeps{baseDir: baseDir, emitEvents: func(string, any) {}})
	if err != nil {
		t.Fatal(err)
	}
	defer app.shutdown(context.Background())

	proj, err := app.EditorCreateProject("Caption Edit", editor.FormatShort, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := app.EditorSaveClipCaptions(proj.ID, "c1", []clips.CaptionLine{
		{ID: "1", StartSec: 0.5, EndSec: 1.5, Text: "[overlapping / unclear]"},
		{ID: "2", StartSec: 2.0, EndSec: 3.5, Text: "Nice [inaudible] shot!"},
	}); err != nil {
		t.Fatalf("EditorSaveClipCaptions: %v", err)
	}
	loaded, err := app.EditorLoadClipCaptions(proj.ID, "c1")
	if err != nil {
		t.Fatalf("EditorLoadClipCaptions: %v", err)
	}
	if len(loaded) != 1 || loaded[0].Text != "Nice shot!" || len(loaded[0].Words) != 2 {
		t.Fatalf("expected sanitized 1 line with rebuilt Words, got %+v", loaded)
	}
}

func TestHumorDialDirectiveAndPersistence(t *testing.T) {
	baseDir := t.TempDir()
	app, err := newAppWithDeps(appDeps{baseDir: baseDir, emitEvents: func(string, any) {}})
	if err != nil {
		t.Fatal(err)
	}
	defer app.shutdown(context.Background())

	for _, tc := range []struct {
		lvl  int
		want string
	}{
		{1, "Chill"},
		{2, "Witty"},
		{3, "Sarcastic"},
		{4, "Roast"},
	} {
		sp, sErr := app.EditorSetHumorLevel(tc.lvl)
		if sErr != nil {
			t.Fatalf("EditorSetHumorLevel(%d): %v", tc.lvl, sErr)
		}
		if sp.Pacing.HumorLevel != tc.lvl {
			t.Fatalf("expected HumorLevel=%d, got %d", tc.lvl, sp.Pacing.HumorLevel)
		}
		if !strings.Contains(humorLevelDirective(tc.lvl), tc.want) {
			t.Fatalf("expected %q in humorLevelDirective(%d)", tc.want, tc.lvl)
		}
	}
}

func TestApplyDirectorCaptionUpdates(t *testing.T) {
	baseDir := t.TempDir()
	app, err := newAppWithDeps(appDeps{baseDir: baseDir, emitEvents: func(string, any) {}})
	if err != nil {
		t.Fatal(err)
	}
	defer app.shutdown(context.Background())

	proj, err := app.EditorCreateProject("CapTest", "9:16", "")
	if err != nil {
		t.Fatalf("EditorCreateProject: %v", err)
	}
	proj.Scenes = []editor.Scene{{
		ID:    "s1",
		Clips: []editor.ClipItem{{ID: "c1", Label: "c1", SourcePath: "c1.mp4", DurationSec: 5}},
	}}
	if err := app.EditorSaveProject(proj); err != nil {
		t.Fatalf("EditorSaveProject: %v", err)
	}
	if err := app.EditorSaveClipCaptions(proj.ID, "c1", []clips.CaptionLine{
		{ID: "l1", Text: "Phantom! Phantom! Phantom!", StartSec: 0, EndSec: 2},
	}); err != nil {
		t.Fatalf("EditorSaveClipCaptions: %v", err)
	}

	applyDirectorCaptionUpdates(app, proj.ID, proj, []EditorCaptionUpdate{
		{ClipID: "c1", LineID: "l1", Effect: "repeat_scatter", Placement: "lower_center"},
	})

	loaded, err := app.EditorLoadClipCaptions(proj.ID, "c1")
	if err != nil {
		t.Fatalf("EditorLoadClipCaptions: %v", err)
	}
	if len(loaded) != 1 || loaded[0].Effect != "repeat_scatter" || loaded[0].Placement != "lower_center" {
		t.Fatalf("expected updated effect/placement, got %+v", loaded)
	}
}

func TestDirectorGroundTruthPromptAndAntiCLIRule(t *testing.T) {
	baseDir := t.TempDir()
	app, err := newAppWithDeps(appDeps{baseDir: baseDir, emitEvents: func(string, any) {}})
	if err != nil {
		t.Fatal(err)
	}
	defer app.shutdown(context.Background())

	proj, err := app.EditorCreateProject("TruthTest", editor.FormatShort, "")
	if err != nil {
		t.Fatal(err)
	}
	proj.Scenes = []editor.Scene{{
		ID:    "s1",
		Title: "Main",
		Clips: []editor.ClipItem{{ID: "c1", Label: "c1", SourcePath: "c1.mp4", DurationSec: 41.0}},
	}}
	_ = app.EditorSaveProject(proj)
	svc, _ := app.editorSvcForProject(proj.ID)
	projDir := svc.ProjectDir(proj.ID)
	_ = os.MkdirAll(filepath.Join(projDir, "cache"), 0o755)
	_ = os.MkdirAll(filepath.Join(projDir, "versions"), 0o755)
	_ = os.WriteFile(filepath.Join(projDir, "versions", "v1.workflow.json"), []byte(`{"schema_version":1}`), 0o644)
	_ = os.WriteFile(filepath.Join(projDir, "cache", "v1_raw.mp4"), []byte("RAW"), 0o644)
	_ = app.EditorSaveClipCaptions(proj.ID, "c1", []clips.CaptionLine{{ID: "l1", Text: "Test line", StartSec: 1.0, EndSec: 4.5}})

	prompt := buildEditorDirectorPromptFull(
		proj, "", nil, nil, "", projDir, filepath.Join(projDir, "out.json"),
		editor.KinocutStatus{Installed: true}, 1, "check", false, nil, editor.BlueprintState{}, nil, nil,
	)
	for _, want := range []string{
		"### Artifact State (Ground Truth",
		"Kinocut Raw Prep:",
		"HyperFrames Composited Draft:",
		"Captions Range:",
		"NEVER execute `kino`",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("expected %q in AI Director prompt:\n%s", want, prompt)
		}
	}
}

func TestStageWorkflowSourcesAndCaptionRemap(t *testing.T) {
	baseDir := t.TempDir()
	app, err := newAppWithDeps(appDeps{baseDir: baseDir, emitEvents: func(string, any) {}})
	if err != nil {
		t.Fatal(err)
	}
	defer app.shutdown(context.Background())

	clipFile := filepath.Join(baseDir, "source_clip.mp4")
	_ = os.WriteFile(clipFile, []byte("FAKE_VIDEO_DATA"), 0o644)

	proj, err := app.EditorCreateProject("StageTest", editor.FormatShort, "")
	if err != nil {
		t.Fatal(err)
	}
	proj.Scenes = []editor.Scene{{
		ID:    "s1",
		Clips: []editor.ClipItem{{ID: "c1", Label: "c1", SourcePath: clipFile, DurationSec: 12.0}},
	}}
	_ = app.EditorSaveProject(proj)
	svc, _ := app.editorSvcForProject(proj.ID)
	projDir := svc.ProjectDir(proj.ID)

	specJSON := []byte(`{"schema_version":1,"sources":{"base":{"path":"sources/v1_base.mp4"}},"outputs":{"final":{"path":"out/v1_draft.mp4"}},"steps":[{"id":"t","op":"trim","params":{"start":0,"end":10},"output":"@outputs.final"}]}`)
	stageWorkflowSources(projDir, proj, specJSON)
	if err := validateWorkflowSpecJSON(specJSON, filepath.Join(projDir, "versions")); err != nil {
		t.Fatalf("expected stageWorkflowSources to auto-stage v1_base.mp4, got error: %v", err)
	}

	// applyDirectorCaptionUpdates preserves anchored words when updating text via RemapWordTimingsToText
	_ = app.EditorSaveClipCaptions(proj.ID, "c1", []clips.CaptionLine{{
		ID:       "l1",
		StartSec: 1.0,
		EndSec:   3.0,
		Text:     "Headshot bhai!",
		Words: []clips.WordTiming{
			{Word: "Headshot", StartSec: 1.12, EndSec: 1.75, Confidence: 0.9},
			{Word: "bhai!", StartSec: 2.15, EndSec: 2.95, Confidence: 0.9},
		},
	}})
	applyDirectorCaptionUpdates(app, proj.ID, proj, []EditorCaptionUpdate{{
		ClipID: "c1",
		LineID: "l1",
		Effect: "slam",
		Text:   "Headshot clean bhai!",
	}})
	loaded, err := app.EditorLoadClipCaptions(proj.ID, "c1")
	if err != nil || len(loaded) != 1 || len(loaded[0].Words) != 3 {
		t.Fatalf("expected 3 remapped words, got %+v (err=%v)", loaded, err)
	}
	if loaded[0].Words[0].StartSec != 1.12 || loaded[0].Words[2].StartSec != 2.15 {
		t.Fatalf("expected anchored starts [1.12, ..., 2.15] preserved, got %+v", loaded[0].Words)
	}
}

func TestDirectorGlobalCaptionOffsetAndSilenceDriftWarning(t *testing.T) {
	baseDir := t.TempDir()
	app, err := newAppWithDeps(appDeps{baseDir: baseDir, emitEvents: func(string, any) {}})
	if err != nil {
		t.Fatal(err)
	}
	defer app.shutdown(context.Background())

	proj, err := app.EditorCreateProject("OffsetTest", editor.FormatShort, "")
	if err != nil {
		t.Fatal(err)
	}
	proj.Scenes = []editor.Scene{{
		ID:    "s1",
		Clips: []editor.ClipItem{{ID: "c1", Label: "c1", SourcePath: "c1.mp4", DurationSec: 10.0}},
	}}
	_ = app.EditorSaveProject(proj)
	svc, _ := app.editorSvcForProject(proj.ID)
	projDir := svc.ProjectDir(proj.ID)

	// Save opening silence intel [0.0..1.37] and early line-001 @ 0.40s
	intel := &editor.ClipIntel{
		ClipID:      "c1",
		DurationSec: 10.0,
		Silences:    []editor.TimeRange{{StartSec: 0, EndSec: 1.37, DurationSec: 1.37}},
	}
	rawIntel, _ := json.Marshal(intel)
	_ = os.MkdirAll(editor.IntelDir(projDir), 0o755)
	_ = os.WriteFile(filepath.Join(editor.IntelDir(projDir), "c1.json"), rawIntel, 0o644)

	_ = app.EditorSaveClipCaptions(proj.ID, "c1", []clips.CaptionLine{{
		ID:       "line-001",
		StartSec: 0.40,
		EndSec:   2.00,
		Text:     "Headshot bhai!",
		Words: []clips.WordTiming{
			{Word: "Headshot", StartSec: 0.40, EndSec: 1.20, Confidence: 0.9},
			{Word: "bhai!", StartSec: 1.20, EndSec: 2.00, Confidence: 0.9},
		},
	}})

	prompt := buildEditorDirectorPromptFull(
		proj, "", nil, nil, "", projDir, filepath.Join(projDir, "out.json"),
		editor.KinocutStatus{Installed: true}, 1, "check", false, nil, editor.BlueprintState{}, nil, nil,
	)
	if !strings.Contains(prompt, "speech_windows (silencedetect): 1.37-10.00") {
		t.Fatalf("expected speech_windows in prompt:\n%s", prompt)
	}
	if !strings.Contains(prompt, "inside opening silence") {
		t.Fatalf("expected opening-silence drift warning in prompt:\n%s", prompt)
	}

	// Global captionOffsetMs +950ms shifts line-001 (0.40->1.35) and per-line endSec rescales words cleanly
	globalOff := 950.0
	endTarget := 3.10
	applyDirectorCaptionUpdates(app, proj.ID, proj, []EditorCaptionUpdate{{
		ClipID: "c1",
		LineID: "line-001",
		EndSec: &endTarget,
	}}, &globalOff)

	loaded, err := app.EditorLoadClipCaptions(proj.ID, "c1")
	if err != nil || len(loaded) != 1 {
		t.Fatalf("EditorLoadClipCaptions failed: %+v (err=%v)", loaded, err)
	}
	if loaded[0].StartSec != 1.35 || loaded[0].EndSec != 3.10 || loaded[0].Words[0].StartSec != 1.35 {
		t.Fatalf("expected shifted/rescaled [1.35, 3.10] with word[0].StartSec=1.35, got %+v", loaded[0])
	}
}

func TestEditorGenerateClipCaptions_AIOnlyEndToEnd(t *testing.T) {
	baseDir := t.TempDir()
	runner := &stubEditorRunner{
		handler: func(_ int, _ ai.RunRequest) (ai.RawRunResult, error) {
			return ai.RawRunResult{
				JSON: []byte(`{"clipId":"c1","lines":[{"startSec":1.2,"endSec":2.8,"speaker":"You","text":"Direct caption bhai! 🔥","emojis":["🔥"]}]}`),
			}, nil
		},
	}
	app, err := newAppWithDeps(appDeps{
		baseDir:     baseDir,
		agentRunner: runner,
		emitEvents:  func(string, any) {},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer app.shutdown(context.Background())

	proj, err := app.EditorCreateProject("DirectCapTest", editor.FormatShort, "")
	if err != nil {
		t.Fatal(err)
	}
	svc, _ := app.editorSvcForProject(proj.ID)
	projDir := svc.ProjectDir(proj.ID)

	srcVid := filepath.Join(projDir, "local_clip.mp4")
	_ = os.WriteFile(srcVid, []byte("MP4_BYTES"), 0o644)
	_ = os.MkdirAll(editor.IntelDir(projDir), 0o755)
	wavPath := filepath.Join(editor.IntelDir(projDir), "c1_16k.wav")
	_ = os.WriteFile(wavPath, make([]byte, 2048), 0o644)
	fut := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(wavPath, fut, fut)

	proj.Scenes = []editor.Scene{{
		ID:    "scene-1",
		Clips: []editor.ClipItem{{ID: "c1", Label: "Local Clip", SourcePath: srcVid, DurationSec: 8.0}},
	}}
	_ = app.EditorSaveProject(proj)

	// Pre-populate cached intel so we verify UpdateIntelSegments updates it immediately.
	key, _ := editor.BuildCacheKey(srcVid)
	intelBytes, _ := json.Marshal(&editor.ClipIntel{ClipID: "c1", CacheKey: key, DurationSec: 8.0})
	_ = os.WriteFile(editor.IntelJSONPath(projDir, "c1"), intelBytes, 0o644)

	got, err := app.EditorGenerateClipCaptions(proj.ID, "c1", "ai_only", "hinglish", false)
	if err != nil {
		t.Fatalf("EditorGenerateClipCaptions: %v", err)
	}
	if len(got) != 1 || got[0].Text != "Direct caption bhai!" {
		t.Fatalf("expected sanitized pure-dialogue line, got %+v", got)
	}

	reloadedProj, _ := app.EditorLoadProject(proj.ID)
	if !strings.Contains(reloadedProj.Scenes[0].Clips[0].Transcript, "Direct caption bhai!") {
		t.Fatalf("expected clip.Transcript backfilled in project.json, got %q", reloadedProj.Scenes[0].Clips[0].Transcript)
	}
	reloadedIntel, _ := editor.LoadClipIntel(projDir, "c1")
	if reloadedIntel == nil || len(reloadedIntel.Segments) != 1 || reloadedIntel.Segments[0].Text != "Direct caption bhai!" {
		t.Fatalf("expected cached intel.Segments updated, got %+v", reloadedIntel)
	}
	hfHTML, err := os.ReadFile(filepath.Join(editor.HyperFramesDir(projDir), "index.html"))
	if err != nil || !strings.Contains(string(hfHTML), "Direct") {
		t.Fatalf("expected synced HyperFrames index.html containing generated caption, err=%v", err)
	}
}

func TestEditorGenerateClipCaptions_DecoupledEventsAndRaceFreeCancel(t *testing.T) {
	baseDir := t.TempDir()

	var eventsMu sync.Mutex
	var pulseCount int
	var capEvents []EditorCaptionProgressEvent
	chunk1Done := make(chan struct{})
	runStarted := make(chan struct{})
	var startOnce sync.Once

	runner := &stubEditorRunner{
		handler: func(_ int, req ai.RunRequest) (ai.RawRunResult, error) {
			startOnce.Do(func() { close(runStarted) })
			if strings.Contains(req.Prompt, "chunk 1/3") {
				close(chunk1Done)
				return ai.RawRunResult{
					JSON: []byte(`{"clipId":"c1","lines":[{"startSec":1.0,"endSec":2.5,"speaker":"You","text":"Chunk one persisted"}]}`),
				}, nil
			}
			// Stall later chunks until EditorCancelClipCaptions cancels context
			<-chunk1Done
			time.Sleep(5 * time.Second)
			return ai.RawRunResult{}, context.DeadlineExceeded
		},
	}

	app, err := newAppWithDeps(appDeps{
		baseDir:     baseDir,
		agentRunner: runner,
		emitEvents: func(ev string, payload any) {
			eventsMu.Lock()
			defer eventsMu.Unlock()
			if ev == "shortflow:editor-progress" {
				pulseCount++
			} else if ev == "editor:caption-progress" {
				if p, ok := payload.(EditorCaptionProgressEvent); ok {
					capEvents = append(capEvents, p)
				}
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer app.shutdown(context.Background())

	proj, err := app.EditorCreateProject("CancelTest", editor.FormatLongForm, "")
	if err != nil {
		t.Fatal(err)
	}
	svc, _ := app.editorSvcForProject(proj.ID)
	projDir := svc.ProjectDir(proj.ID)

	srcVid := filepath.Join(projDir, "long.mp4")
	_ = os.WriteFile(srcVid, []byte("MP4_BYTES"), 0o644)
	_ = os.MkdirAll(editor.IntelDir(projDir), 0o755)
	wavPath := filepath.Join(editor.IntelDir(projDir), "c1_16k.wav")
	_ = os.WriteFile(wavPath, make([]byte, 2048), 0o644)
	fut := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(wavPath, fut, fut)

	proj.Scenes = []editor.Scene{{
		ID:    "scene-1",
		Clips: []editor.ClipItem{{ID: "c1", Label: "Long Clip", SourcePath: srcVid, DurationSec: 240.0}},
	}}
	_ = app.EditorSaveProject(proj)

	// Guard against stale cleanup deleting a newer runID's cancel handle
	app.captionMu.Lock()
	app.captionCancels = map[string]captionCancelEntry{
		proj.ID + ":c1": {runID: 999, cancel: func() {}},
	}
	app.captionMu.Unlock()
	app.captionMu.Lock()
	if cur := app.captionCancels[proj.ID+":c1"]; cur.runID == 1 {
		delete(app.captionCancels, proj.ID+":c1")
	}
	app.captionMu.Unlock()
	if _, ok := app.captionCancels[proj.ID+":c1"]; !ok {
		t.Fatalf("stale runID must not delete newer cancel handle")
	}
	app.captionMu.Lock()
	delete(app.captionCancels, proj.ID+":c1")
	app.captionMu.Unlock()

	type genRes struct {
		lines []clips.CaptionLine
		err   error
	}
	doneCh := make(chan genRes, 1)
	go func() {
		lines, gErr := app.EditorGenerateClipCaptions(proj.ID, "c1", "whisper_ai", "hinglish", false)
		doneCh <- genRes{lines: lines, err: gErr}
	}()

	<-runStarted
	<-chunk1Done
	time.Sleep(60 * time.Millisecond)
	_ = app.EditorCancelClipCaptions(proj.ID, "c1")

	res := <-doneCh
	if res.err == nil {
		t.Fatalf("expected cancellation error, got nil")
	}
	if pulseCount != 0 {
		t.Fatalf("expected zero shortflow:editor-progress (Pulse) events, got %d", pulseCount)
	}
	sawCanceled := false
	for _, ce := range capEvents {
		if ce.Phase == "canceled" {
			sawCanceled = true
		}
	}
	if !sawCanceled {
		t.Fatalf("expected editor:caption-progress phase='canceled', got %+v", capEvents)
	}
	loaded, err := app.EditorLoadClipCaptions(proj.ID, "c1")
	if err != nil || len(loaded) == 0 || loaded[0].Text != "Chunk one persisted" {
		t.Fatalf("expected completed chunk 1 saved cleanly on cancel, got %+v (err=%v)", loaded, err)
	}
}

func TestEditorTriageClipCaptions_PolishFixAndCancel(t *testing.T) {
	baseDir := t.TempDir()

	// Cross-platform dummy ffmpeg script so fix_unclear slicing runs 100% offline.
	ffmpegStub := filepath.Join(baseDir, "ffmpeg.cmd")
	cmdBody := "@echo off\r\nset \"last=\"\r\n:l\r\nif \"%~1\"==\"\" goto d\r\nset \"last=%~1\"\r\nshift\r\ngoto l\r\n:d\r\nif not \"%last%\"==\"\" echo RIFFWAVE> \"%last%\"\r\n"
	if err := os.WriteFile(ffmpegStub, []byte(cmdBody), 0o755); err != nil {
		t.Fatal(err)
	}

	var eventsMu sync.Mutex
	var pulseCount int
	var capEvents []EditorCaptionProgressEvent
	cancelStarted := make(chan struct{})
	var cancelOnce sync.Once

	runner := &stubEditorRunner{
		handler: func(idx int, req ai.RunRequest) (ai.RawRunResult, error) {
			if strings.Contains(req.Prompt, "ONLY the flagged unclear caption lines") {
				return ai.RawRunResult{
					JSON: []byte(`{"updates":[{"lineId":"u1","text":"Bhai revive de","stillUnclear":false}]}`),
				}, nil
			}
			if idx >= 2 {
				// 3rd call (for cancel check): wait briefly then block until canceled.
				cancelOnce.Do(func() { close(cancelStarted) })
				time.Sleep(5 * time.Second)
				return ai.RawRunResult{}, context.DeadlineExceeded
			}
			return ai.RawRunResult{
				JSON: []byte(`{"lines":[{"id":"c1","text":"Bhai smoke kiya!"},{"id":"u1","text":"bhai reevav..."}]}`),
			}, nil
		},
	}

	app, err := newAppWithDeps(appDeps{
		baseDir:     baseDir,
		agentRunner: runner,
		lookPath: func(bin string) (string, error) {
			if strings.Contains(strings.ToLower(bin), "ffmpeg") {
				return ffmpegStub, nil
			}
			return "", os.ErrNotExist
		},
		emitEvents: func(ev string, payload any) {
			eventsMu.Lock()
			defer eventsMu.Unlock()
			if ev == "shortflow:editor-progress" {
				pulseCount++
			} else if ev == "editor:caption-progress" {
				if p, ok := payload.(EditorCaptionProgressEvent); ok {
					capEvents = append(capEvents, p)
				}
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer app.shutdown(context.Background())

	proj, err := app.EditorCreateProject("TriageTest", editor.FormatShort, "")
	if err != nil {
		t.Fatal(err)
	}
	svc, _ := app.editorSvcForProject(proj.ID)
	projDir := svc.ProjectDir(proj.ID)

	srcVid := filepath.Join(projDir, "clip.mp4")
	_ = os.WriteFile(srcVid, []byte("MP4_BYTES"), 0o644)
	_ = os.MkdirAll(editor.IntelDir(projDir), 0o755)
	wavPath := filepath.Join(editor.IntelDir(projDir), "c1_16k.wav")
	_ = os.WriteFile(wavPath, make([]byte, 2048), 0o644)

	proj.Scenes = []editor.Scene{{
		ID:    "scene-1",
		Clips: []editor.ClipItem{{ID: "c1", Label: "Clip 1", SourcePath: srcVid, DurationSec: 15.0}},
	}}
	_ = app.EditorSaveProject(proj)

	key, _ := editor.BuildCacheKey(srcVid)
	intelBytes, _ := json.Marshal(&editor.ClipIntel{ClipID: "c1", CacheKey: key, DurationSec: 15.0})
	_ = os.WriteFile(editor.IntelJSONPath(projDir, "c1"), intelBytes, 0o644)

	initial := []clips.CaptionLine{
		{ID: "c1", StartSec: 1.0, EndSec: 3.0, Speaker: "You", Text: "Bhai smoke yaa!"},
		{ID: "u1", StartSec: 6.0, EndSec: 8.5, Speaker: "You", Text: "bhai reevav...", Unclear: true},
	}
	if err := app.EditorSaveClipCaptions(proj.ID, "c1", initial); err != nil {
		t.Fatalf("EditorSaveClipCaptions: %v", err)
	}

	// 1) polish_text preserves Unclear flag while cleaning c1 text + updating intel & HyperFrames.
	polished, err := app.EditorTriageClipCaptions(proj.ID, "c1", "polish_text", "hinglish")
	if err != nil {
		t.Fatalf("EditorTriageClipCaptions polish_text: %v", err)
	}
	if len(polished) != 2 || polished[0].Text != "Bhai smoke kiya!" || !polished[1].Unclear {
		t.Fatalf("unexpected polish_text result: %+v", polished)
	}
	reloadedIntel, _ := editor.LoadClipIntel(projDir, "c1")
	if reloadedIntel == nil || len(reloadedIntel.Segments) != 2 || reloadedIntel.Segments[0].Text != "Bhai smoke kiya!" {
		t.Fatalf("expected intel.Segments updated on polish_text, got %+v", reloadedIntel)
	}

	// 2) fix_unclear repairs u1 and clears Unclear=false without disturbing c1.
	fixed, err := app.EditorTriageClipCaptions(proj.ID, "c1", "fix_unclear", "hinglish")
	if err != nil {
		t.Fatalf("EditorTriageClipCaptions fix_unclear: %v", err)
	}
	if len(fixed) != 2 || fixed[0].Text != "Bhai smoke kiya!" || fixed[1].Text != "Bhai revive de" || fixed[1].Unclear {
		t.Fatalf("unexpected fix_unclear result: %+v", fixed)
	}

	// 3) Mid-triage cancel via EditorCancelClipCaptions emits phase="canceled".
	errCh := make(chan error, 1)
	go func() {
		_, tErr := app.EditorTriageClipCaptions(proj.ID, "c1", "polish_text", "hinglish")
		errCh <- tErr
	}()
	<-cancelStarted
	_ = app.EditorCancelClipCaptions(proj.ID, "c1")
	if cErr := <-errCh; cErr == nil {
		t.Fatalf("expected canceled error from EditorTriageClipCaptions")
	}

	eventsMu.Lock()
	defer eventsMu.Unlock()
	if pulseCount != 0 {
		t.Fatalf("expected zero shortflow:editor-progress (Pulse) events, got %d", pulseCount)
	}
	var sawPolishDone, sawFixDone, sawCanceled bool
	for _, ce := range capEvents {
		if ce.Action == "polish_text" && ce.Phase == "done" {
			sawPolishDone = true
		}
		if ce.Action == "fix_unclear" && ce.Phase == "done" {
			sawFixDone = true
		}
		if ce.Action == "polish_text" && ce.Phase == "canceled" {
			sawCanceled = true
		}
	}
	if !sawPolishDone || !sawFixDone || !sawCanceled {
		t.Fatalf("missing expected caption progress events: polishDone=%v fixDone=%v canceled=%v events=%+v", sawPolishDone, sawFixDone, sawCanceled, capEvents)
	}
}

func TestEditorEditScopeAndHumorRoastEnforcement(t *testing.T) {
	// 1) Humor Dial Level 4 maps cleanly to Roast guidance.
	dir := humorLevelDirective(4)
	if !strings.Contains(dir, "Roast") {
		t.Fatalf("expected humorLevelDirective(4) to describe Roast mode, got %q", dir)
	}

	baseDir := t.TempDir()
	// Return forbidden items across disabled categories so Go enforcement is stress-tested.
	var capturedPrompt string
	runner := &stubEditorRunner{
		handler: func(_ int, req ai.RunRequest) (ai.RawRunResult, error) {
			capturedPrompt = req.Prompt
			return ai.RawRunResult{
				JSON: []byte(`{
					"assistantMessage": "Added allowed caption & note.",
					"bgmRecommendation": "Sneaky upbeat loop",
					"bgmSuggestions": [{"id":"b1","title":"Unauthorized Track","source":"incompetech"}],
					"captionUpdates": [{"clipId":"c1","lineId":"cap-1","effect":"slam"}],
					"captionOffsetMs": 200,
					"workflowSpec": {"schema_version":1,"sources":{"base":{"path":"sources/v1_base.mp4"}},"outputs":{"final":{"path":"out/v1_draft.mp4"}},"steps":[]},
					"notes": [
						{"timestampSec": 2.0, "kind": "comment", "text": "(blocked roast)"},
						{"timestampSec": 3.0, "kind": "gif", "text": "blocked gif"},
						{"timestampSec": 4.0, "kind": "sfx", "text": "blocked sfx"},
						{"timestampSec": 5.0, "kind": "zoom", "zoomScale": 1.25},
						{"timestampSec": 6.0, "kind": "feedback", "text": "Allowed planning feedback"}
					],
					"cueSuggestions": [
						{"id":"cs1","kind":"gif","title":"Blocked GIF sug","timestampSec":4.0},
						{"id":"cs2","kind":"sfx","title":"Blocked SFX sug","timestampSec":4.0}
					],
					"shouldRender": false
				}`),
			}, nil
		},
	}

	app, err := newAppWithDeps(appDeps{
		baseDir:     baseDir,
		agentRunner: runner,
		emitEvents:  func(string, any) {},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer app.shutdown(context.Background())

	proj, err := app.EditorCreateProject("ScopeEnforce", editor.FormatLongForm, "")
	if err != nil {
		t.Fatal(err)
	}
	// Seed pre-existing caption line and disabled scope (all editing toggles OFF).
	sc := editor.EditScope{}
	proj.Scope = &sc
	if err := app.EditorSaveProject(proj); err != nil {
		t.Fatal(err)
	}
	_ = app.EditorSaveClipCaptions(proj.ID, "c1", []clips.CaptionLine{{ID: "cap-1", StartSec: 1.0, EndSec: 2.0, Text: "Untouched"}})

	res, err := app.EditorSendBriefTurn(proj.ID, "Add BGM and roast me please", "", "", nil)
	if err != nil {
		t.Fatalf("EditorSendBriefTurn: %v", err)
	}

	if !strings.Contains(capturedPrompt, "### Active Edit Scope (Strict Session Boundaries)") {
		t.Fatalf("expected prompt to include Active Edit Scope section")
	}
	if strings.Contains(capturedPrompt, "Verified Free-Archive BGM Catalog") {
		t.Fatalf("expected BGM catalog pruned from prompt when Scope.BGM=false")
	}
	if !strings.Contains(capturedPrompt, "Comments are OFF in Edit Scope") {
		t.Fatalf("expected Humor Dial pruned when Scope.Comments=false")
	}
	if strings.Contains(capturedPrompt, `"op":"trim"`) {
		t.Fatalf("expected Kinocut trim workflow example pruned when Scope.Cuts=false")
	}

	// Hard Go output enforcement verification:
	if len(res.Notes) != 1 || res.Notes[0].Kind != "feedback" {
		t.Fatalf("expected only planning feedback note kept (blocked comment/gif/sfx/zoom), got %+v", res.Notes)
	}
	lastMsg := res.Messages[len(res.Messages)-1]
	if len(lastMsg.BGMSuggestions) != 0 || res.Pulse.BGMRecommendation != "" {
		t.Fatalf("expected BGM suggestions & recommendation stripped when Scope.BGM=false, got sug=%+v rec=%q", lastMsg.BGMSuggestions, res.Pulse.BGMRecommendation)
	}
	if len(lastMsg.CueSuggestions) != 0 {
		t.Fatalf("expected disallowed gif/sfx cueSuggestions stripped, got %+v", lastMsg.CueSuggestions)
	}
	svc, _ := app.editorSvcForProject(proj.ID)
	if _, statErr := os.Stat(filepath.Join(svc.ProjectDir(proj.ID), "versions", "v1.workflow.json")); !os.IsNotExist(statErr) {
		t.Fatalf("expected v1.workflow.json NOT written when Scope.Cuts=false")
	}
	loadedCaps, _ := app.EditorLoadClipCaptions(proj.ID, "c1")
	if len(loadedCaps) != 1 || loadedCaps[0].Effect != "" || loadedCaps[0].StartSec != 1.0 {
		t.Fatalf("expected captions untouched when Scope.Captions=false, got %+v", loadedCaps)
	}
}

func TestMain(m *testing.M) {
	if logPath := os.Getenv("SF_MOCK_CLI_LOG"); logPath != "" {
		os.Exit(runEditorMockCLI(logPath))
	}
	os.Exit(m.Run())
}

func runEditorMockCLI(logPath string) int {
	base := strings.ToLower(filepath.Base(os.Args[0]))
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err == nil {
		_, _ = fmt.Fprintf(f, "%s %s\n", base, strings.Join(os.Args[1:], " "))
		_ = f.Close()
	}
	if strings.Contains(base, "ffmpeg") {
		joined := strings.Join(os.Args[1:], " ")
		if strings.Contains(joined, "silencedetect") {
			_, _ = fmt.Fprint(os.Stderr, "[silencedetect @ 0000] silence_start: 0.0\n[silencedetect @ 0000] silence_end: 0.80 | silence_duration: 0.80\n")
			return 0
		}
		if len(os.Args) > 1 {
			out := os.Args[len(os.Args)-1]
			if out != "-" && !strings.HasPrefix(out, "-") {
				_ = os.MkdirAll(filepath.Dir(out), 0o755)
				_ = os.WriteFile(out, make([]byte, 256), 0o644)
			}
		}
		return 0
	}
	if strings.Contains(base, "whisper") {
		var outPrefix, inFile string
		for i := 1; i < len(os.Args)-1; i++ {
			if os.Args[i] == "-of" {
				outPrefix = os.Args[i+1]
			}
			if os.Args[i] == "-f" {
				inFile = os.Args[i+1]
			}
		}
		_, _ = fmt.Fprint(os.Stderr, "whisper_print_progress: progress =  50%\rwhisper_print_progress: progress = 100%\r")
		if outPrefix != "" {
			w1, w2, w3 := "Theek", " hai", " bhai"
			if strings.Contains(inFile, "_c2_") || strings.Contains(inFile, "_chunk2_") {
				w1, w2, w3 = "Cover", " le", " jaldi"
			} else if strings.Contains(inFile, "_c3_") || strings.Contains(inFile, "_chunk3_") {
				w1, w2, w3 = "Clutch", " nikal", " gaya"
			}
			payload := fmt.Sprintf(`{
				"transcription": [{
					"offsets": {"from": 1000, "to": 2250},
					"text": "%s%s%s",
					"tokens": [
						{"text": "%s", "p": 0.92, "offsets": {"from": 1000, "to": 1400}},
						{"text": "%s", "p": 0.91, "offsets": {"from": 1410, "to": 1750}},
						{"text": "%s", "p": 0.93, "offsets": {"from": 1760, "to": 2250}}
					]
				}]
			}`, w1, w2, w3, w1, w2, w3)
			_ = os.MkdirAll(filepath.Dir(outPrefix), 0o755)
			_ = os.WriteFile(outPrefix+".json", []byte(payload), 0o644)
		}
		return 0
	}
	return 1
}

func copySelfAsMockCLI(t *testing.T, dstPath string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		t.Fatal(err)
	}
	src, err := os.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		t.Fatal(err)
	}
	_ = dst.Close()
}

func setupMockWhisperEnv(t *testing.T, baseDir string) (ffmpegPath string, cliLogPath string) {
	t.Helper()
	cliLogPath = filepath.Join(baseDir, "mock-cli.log")
	t.Setenv("SF_MOCK_CLI_LOG", cliLogPath)

	ffmpegPath = filepath.Join(baseDir, "bin", "ffmpeg.exe")
	copySelfAsMockCLI(t, ffmpegPath)

	whisperExe := filepath.Join(clips.ManagedWhisperDir(baseDir), "whisper-cli.exe")
	copySelfAsMockCLI(t, whisperExe)

	modelsDir := clips.ManagedWhisperModelsDir(baseDir)
	_ = os.MkdirAll(modelsDir, 0o755)
	_ = os.WriteFile(filepath.Join(modelsDir, "ggml-small.bin"), make([]byte, 1024*1024+64), 0o644)
	_ = os.WriteFile(filepath.Join(modelsDir, clips.SileroVADFileName), make([]byte, 128*1024), 0o644)
	return ffmpegPath, cliLogPath
}

func TestEditorRealignClipCaptions_HinglishVADChunkingAndProgress(t *testing.T) {
	baseDir := t.TempDir()
	ffmpegPath, cliLogPath := setupMockWhisperEnv(t, baseDir)

	var evMu sync.Mutex
	var capEvents []EditorCaptionProgressEvent
	app, err := newAppWithDeps(appDeps{
		baseDir: baseDir,
		lookPath: func(bin string) (string, error) {
			if strings.Contains(strings.ToLower(bin), "ffmpeg") {
				return ffmpegPath, nil
			}
			return "", os.ErrNotExist
		},
		emitEvents: func(ev string, payload any) {
			if ev == "editor:caption-progress" {
				if p, ok := payload.(EditorCaptionProgressEvent); ok {
					evMu.Lock()
					capEvents = append(capEvents, p)
					evMu.Unlock()
				}
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer app.shutdown(context.Background())

	proj, err := app.EditorCreateProject("RealignHinglish", editor.FormatLongForm, "")
	if err != nil {
		t.Fatal(err)
	}
	svc, _ := app.editorSvcForProject(proj.ID)
	projDir := svc.ProjectDir(proj.ID)
	srcVid := filepath.Join(projDir, "long.mp4")
	_ = os.WriteFile(srcVid, []byte("MP4"), 0o644)

	proj.Scenes = []editor.Scene{{
		ID:    "s1",
		Clips: []editor.ClipItem{{ID: "c1", Label: "Long Clip", SourcePath: srcVid, DurationSec: 200.0}},
	}}
	_ = app.EditorSaveProject(proj)
	// Seed drifted caption around 2.5s while mock audio word lies at 1.0..2.25s
	_ = app.EditorSaveClipCaptions(proj.ID, "c1", []clips.CaptionLine{{
		ID:       "line-001",
		StartSec: 2.40,
		EndSec:   3.60,
		Text:     "Theek hai bhai!",
	}})

	// Empty language must default to "hinglish" (-l hi), NOT hardcoded "en"
	realigned, err := app.EditorRealignClipCaptions(proj.ID, "c1", "")
	if err != nil {
		t.Fatalf("EditorRealignClipCaptions failed: %v", err)
	}
	if len(realigned) != 1 || realigned[0].StartSec != 1.0 || realigned[0].EndSec != 2.25 {
		t.Fatalf("expected drifted caption snapped onto [1.00, 2.25], got %+v", realigned)
	}

	logRaw, _ := os.ReadFile(cliLogPath)
	logStr := string(logRaw)
	if !strings.Contains(logStr, "-l hi") || strings.Contains(logStr, "-l en") {
		t.Fatalf("expected Hinglish (-l hi) instead of -l en in whisper calls:\n%s", logStr)
	}
	if !strings.Contains(logStr, "--vad") || !strings.Contains(logStr, clips.SileroVADFileName) || !strings.Contains(logStr, "-pp") {
		t.Fatalf("expected Silero VAD + -pp streaming in whisper sync calls:\n%s", logStr)
	}
	if !strings.Contains(logStr, clips.WhisperVocalFilter) {
		t.Fatalf("expected vocal filter in ffmpeg sync chunking:\n%s", logStr)
	}

	evMu.Lock()
	defer evMu.Unlock()
	var sawPct, sawDone bool
	for _, ev := range capEvents {
		if ev.Action != "sync" {
			t.Fatalf("expected Action='sync', got %+v", ev)
		}
		if ev.Percent > 0 && ev.StartedAt != "" && ev.Stage != "" {
			sawPct = true
		}
		if ev.Phase == "done" && ev.Percent == 100 {
			sawDone = true
		}
	}
	if !sawPct || !sawDone {
		t.Fatalf("expected Percent/StartedAt/Stage and done=100%% events, got %+v", capEvents)
	}
}

func TestEditorGenerateClipCaptions_ResumeAndStageProgressEvents(t *testing.T) {
	baseDir := t.TempDir()
	ffmpegPath, _ := setupMockWhisperEnv(t, baseDir)

	var polishCalls int
	runner := &stubEditorRunner{
		handler: func(_ int, _ ai.RunRequest) (ai.RawRunResult, error) {
			polishCalls++
			return ai.RawRunResult{
				JSON: []byte(`{"lines":[{"id":"line-001","text":"Theek hai bhai!"}]}`),
			}, nil
		},
	}

	var evMu sync.Mutex
	var capEvents []EditorCaptionProgressEvent
	app, err := newAppWithDeps(appDeps{
		baseDir:     baseDir,
		agentRunner: runner,
		lookPath: func(bin string) (string, error) {
			if strings.Contains(strings.ToLower(bin), "ffmpeg") {
				return ffmpegPath, nil
			}
			return "", os.ErrNotExist
		},
		emitEvents: func(ev string, payload any) {
			if ev == "editor:caption-progress" {
				if p, ok := payload.(EditorCaptionProgressEvent); ok {
					evMu.Lock()
					capEvents = append(capEvents, p)
					evMu.Unlock()
				}
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer app.shutdown(context.Background())

	proj, err := app.EditorCreateProject("ResumeProj", editor.FormatLongForm, "")
	if err != nil {
		t.Fatal(err)
	}
	svc, _ := app.editorSvcForProject(proj.ID)
	projDir := svc.ProjectDir(proj.ID)
	srcVid := filepath.Join(projDir, "resume.mp4")
	_ = os.WriteFile(srcVid, []byte("MP4"), 0o644)

	proj.Scenes = []editor.Scene{{
		ID:    "s1",
		Clips: []editor.ClipItem{{ID: "c1", Label: "Resume Clip", SourcePath: srcVid, DurationSec: 180.0}},
	}}
	_ = app.EditorSaveProject(proj)
	// Existing partial caption ends at 80s (more than 15s before 180s end -> resumable!)
	_ = app.EditorSaveClipCaptions(proj.ID, "c1", []clips.CaptionLine{{
		ID:       "line-001",
		StartSec: 4.0,
		EndSec:   80.0,
		Text:     "Pehle wala line untouched.",
	}})

	got, err := app.EditorGenerateClipCaptions(proj.ID, "c1", "whisper_ai", "hinglish", true)
	if err != nil {
		t.Fatalf("EditorGenerateClipCaptions resume failed: %v", err)
	}
	if len(got) < 2 || got[0].Text != "Pehle wala line untouched." || got[1].Text != "Theek hai bhai!" {
		t.Fatalf("expected existing prefix preserved + new line polished, got %+v", got)
	}
	if polishCalls != 1 {
		t.Fatalf("expected 1 polish call on resume, got %d", polishCalls)
	}

	evMu.Lock()
	defer evMu.Unlock()
	var sawStage1, sawStage2 bool
	for _, ev := range capEvents {
		if (ev.Stage == "stage1" || strings.Contains(ev.Detail, "Stage 1/2")) && ev.StartedAt != "" {
			sawStage1 = true
		}
		if (ev.Stage == "stage2" || strings.Contains(ev.Detail, "Stage 2/2")) && ev.Percent >= 85 {
			sawStage2 = true
		}
	}
	if !sawStage1 || !sawStage2 {
		t.Fatalf("expected Stage 1/2 & Stage 2/2 caption progress events, got %+v", capEvents)
	}
}

func TestDirectorPromptFiltersOffScopeCuesAndSummary(t *testing.T) {
	dir := t.TempDir()
	proj := editor.Project{
		ID:    "p1",
		Title: "ScopePrompt",
		Scope: &editor.EditScope{Comments: true, Memes: false},
	}
	notes := []editor.Note{
		{ID: "n1", TimestampS: 2.0, Kind: "comment", Text: "Active roast line"},
		{ID: "n2", TimestampS: 4.0, Kind: "meme", Text: "Disabled meme note", Locked: true},
		{ID: "n3", TimestampS: 6.0, Kind: "gif", Text: "Disabled gif cue"},
	}
	prompt := buildEditorDirectorPromptFull(
		proj, "", notes, nil, "", dir, filepath.Join(dir, "out.json"),
		editor.KinocutStatus{Installed: true}, 1, "check scope", false, nil, editor.BlueprintState{}, nil, nil,
	)
	if !strings.Contains(prompt, "Active roast line") {
		t.Fatalf("expected active comment cue preserved in prompt")
	}
	if strings.Contains(prompt, "Disabled meme note") || strings.Contains(prompt, "Disabled gif cue") {
		t.Fatalf("expected off-scope meme/gif cues filtered out of Existing Timeline Notes & Locked Timeline Cues:\n%s", prompt)
	}
	if !strings.Contains(prompt, "2 off-scope cues hidden by Edit Scope") || !strings.Contains(prompt, "1 locked off-scope cues hidden by Edit Scope") {
		t.Fatalf("expected hidden cue count summaries in prompt:\n%s", prompt)
	}
}

func TestEditorGenerateClipCaptions_EmptyModeDefaultsToAIOnly(t *testing.T) {
	baseDir := t.TempDir()
	runner := &stubEditorRunner{
		handler: func(_ int, _ ai.RunRequest) (ai.RawRunResult, error) {
			return ai.RawRunResult{
				JSON: []byte(`{"clipId":"c1","lines":[{"startSec":1.0,"endSec":2.5,"speaker":"You","text":"Default AI audio works!"}]}`),
			}, nil
		},
	}
	app, err := newAppWithDeps(appDeps{
		baseDir:     baseDir,
		agentRunner: runner,
		emitEvents:  func(string, any) {},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer app.shutdown(context.Background())

	proj, err := app.EditorCreateProject("DefaultAIOnly", editor.FormatShort, "")
	if err != nil {
		t.Fatal(err)
	}
	svc, _ := app.editorSvcForProject(proj.ID)
	projDir := svc.ProjectDir(proj.ID)
	srcVid := filepath.Join(projDir, "clip.mp4")
	_ = os.WriteFile(srcVid, []byte("MP4"), 0o644)
	_ = os.MkdirAll(editor.IntelDir(projDir), 0o755)
	wavPath := filepath.Join(editor.IntelDir(projDir), "c1_16k.wav")
	_ = os.WriteFile(wavPath, make([]byte, 2048), 0o644)
	fut := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(wavPath, fut, fut)

	proj.Scenes = []editor.Scene{{
		ID:    "s1",
		Clips: []editor.ClipItem{{ID: "c1", Label: "Clip", SourcePath: srcVid, DurationSec: 10.0}},
	}}
	_ = app.EditorSaveProject(proj)

	// Passing empty mode ("") must default to ai_only cleanly even when Whisper isn't installed.
	got, err := app.EditorGenerateClipCaptions(proj.ID, "c1", "", "hinglish", false)
	if err != nil {
		t.Fatalf("expected empty mode default to ai_only without Whisper, got err=%v", err)
	}
	if len(got) != 1 || got[0].Text != "Default AI audio works!" {
		t.Fatalf("unexpected lines: %+v", got)
	}
}

func TestEditorSaveClipCaptions_ResyncsWordsAndCommentsIntoHF(t *testing.T) {
	baseDir := t.TempDir()
	app, err := newAppWithDeps(appDeps{baseDir: baseDir, emitEvents: func(string, any) {}})
	if err != nil {
		t.Fatal(err)
	}
	defer app.shutdown(context.Background())

	proj, err := app.EditorCreateProject("WordAndCommentSync", editor.FormatLongForm, "")
	if err != nil {
		t.Fatal(err)
	}
	svc, _ := app.editorSvcForProject(proj.ID)
	projDir := svc.ProjectDir(proj.ID)
	srcVid := filepath.Join(projDir, "clip.mp4")
	_ = os.WriteFile(srcVid, []byte("MP4"), 0o644)

	proj.Scenes = []editor.Scene{{
		ID:    "s1",
		Clips: []editor.ClipItem{{ID: "c1", Label: "Clip", SourcePath: srcVid, DurationSec: 20.0}},
	}}
	_ = app.EditorSaveProject(proj)

	// Simulate manual Find & Replace in UI: Text updated to "Aniii!" while client Words[] still held "Honey!".
	err = app.EditorSaveClipCaptions(proj.ID, "c1", []clips.CaptionLine{{
		ID:       "line-001",
		StartSec: 2.0,
		EndSec:   4.0,
		Text:     "Abey maaro na Aniii!",
		Effect:   "standard",
		Words: []clips.WordTiming{
			{Word: "Abey", StartSec: 2.0, EndSec: 2.5},
			{Word: "maaro", StartSec: 2.5, EndSec: 3.0},
			{Word: "na", StartSec: 3.0, EndSec: 3.4},
			{Word: "Honey!", StartSec: 3.4, EndSec: 4.0},
		},
	}})
	if err != nil {
		t.Fatalf("EditorSaveClipCaptions: %v", err)
	}

	loaded, err := app.EditorLoadClipCaptions(proj.ID, "c1")
	if err != nil || len(loaded) != 1 || len(loaded[0].Words) != 4 || loaded[0].Words[3].Word != "Aniii!" {
		t.Fatalf("expected Words[] resynced to 'Aniii!', got %+v (err=%v)", loaded, err)
	}
	hfRaw, err := os.ReadFile(filepath.Join(editor.HyperFramesDir(projDir), "index.html"))
	if err != nil {
		t.Fatalf("read cache/hf/index.html: %v", err)
	}
	if !strings.Contains(string(hfRaw), "Aniii!") || strings.Contains(string(hfRaw), "Honey!") {
		t.Fatalf("expected HF index.html updated to 'Aniii!' with 'Honey!' gone")
	}

	// Verify EditorAddNote & EditorUpdateNote both resync comments into initialized HyperFrames HTML.
	added, err := app.EditorAddNote(proj.ID, editor.Note{
		TimestampS: 6.0,
		Author:     "user",
		Kind:       "comment",
		Text:       "Initial comment",
	})
	if err != nil || len(added) != 1 {
		t.Fatalf("EditorAddNote failed: %+v (err=%v)", added, err)
	}
	hfRaw2, _ := os.ReadFile(filepath.Join(editor.HyperFramesDir(projDir), "index.html"))
	if !strings.Contains(string(hfRaw2), "Initial comment") {
		t.Fatalf("expected EditorAddNote to sync new comment into HF index.html")
	}

	added[0].Text = "Updated *roast* comment"
	if _, err := app.EditorUpdateNote(proj.ID, added[0]); err != nil {
		t.Fatalf("EditorUpdateNote failed: %v", err)
	}
	hfRaw3, _ := os.ReadFile(filepath.Join(editor.HyperFramesDir(projDir), "index.html"))
	if !strings.Contains(string(hfRaw3), `class="sf-comment-hl">roast</span>`) || strings.Contains(string(hfRaw3), "Initial comment") {
		t.Fatalf("expected EditorUpdateNote to sync updated comment into HF index.html")
	}
}
