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
