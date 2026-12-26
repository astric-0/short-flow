package main

import (
	"context"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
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
}
