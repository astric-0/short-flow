package main

import (
	"os"
	"path/filepath"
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

	got := resolveEditorDraftPath(dir, 1)
	if !strings.EqualFold(filepath.Clean(got), filepath.Clean(customOut)) {
		t.Fatalf("expected newest workflow output %q, got %q", customOut, got)
	}
}
