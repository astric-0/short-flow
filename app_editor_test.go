package main

import (
	"os"
	"path/filepath"
	"short-flow/internal/editor"
	"strings"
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
