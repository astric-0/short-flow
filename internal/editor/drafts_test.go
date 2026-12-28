package editor

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestResolveDraftPathPrefersHFDraftOverNewerRawAndStatus(t *testing.T) {
	projDir := t.TempDir()
	cacheDir := filepath.Join(projDir, "cache")
	versionsOut := filepath.Join(projDir, "versions", "out")
	sourcesDir := filepath.Join(projDir, "versions", "sources")
	_ = os.MkdirAll(cacheDir, 0o755)
	_ = os.MkdirAll(versionsOut, 0o755)
	_ = os.MkdirAll(sourcesDir, 0o755)

	srcFile := filepath.Join(sourcesDir, "v1_base.mp4")
	specFile := filepath.Join(projDir, "versions", "v1.workflow.json")
	_ = os.WriteFile(srcFile, []byte("SRC"), 0o644)
	_ = os.WriteFile(specFile, []byte(`{"schema_version":1,"sources":{"base":{"path":"sources/v1_base.mp4"}}}`), 0o644)

	rawPath := filepath.Join(cacheDir, "v1_raw.mp4")
	hfOld := filepath.Join(cacheDir, "v1_hf_draft_1000.mp4")
	_ = os.WriteFile(hfOld, []byte("HF_OLD"), 0o644)
	_ = os.WriteFile(rawPath, []byte("RAW"), 0o644)

	// Explicitly make raw newer than hfOld (simulating partial/failed HF rename after Kinocut run)
	tOld := time.Now().Add(-10 * time.Minute)
	tNew := time.Now().Add(-1 * time.Minute)
	_ = os.Chtimes(hfOld, tOld, tOld)
	_ = os.Chtimes(rawPath, tNew, tNew)

	if got := ResolveDraftPath(projDir, 1); filepath.Clean(got) != filepath.Clean(hfOld) {
		t.Fatalf("ResolveDraftPath must prefer HF draft even when raw is newer, got %q", got)
	}
	if got := ResolveRawDraftPath(projDir, 1); filepath.Clean(got) != filepath.Clean(rawPath) {
		t.Fatalf("expected ResolveRawDraftPath=%q, got %q", rawPath, got)
	}
	st := InspectDraftStatus(projDir, 1)
	if !st.HFStale || st.IsRawFallback {
		t.Fatalf("expected HFStale=true and IsRawFallback=false when older HF draft exists, got %+v", st)
	}

	// Render a fresh HF draft -> staleness clears and pruning keeps the fresh draft
	hfFresh := filepath.Join(cacheDir, "v1_hf_draft_2000.mp4")
	_ = os.WriteFile(hfFresh, []byte("HF_FRESH"), 0o644)
	PruneOldHFDrafts(projDir, 1, hfFresh)
	if _, err := os.Stat(hfOld); !os.IsNotExist(err) {
		t.Fatalf("expected old HF draft pruned, err=%v", err)
	}
	st2 := InspectDraftStatus(projDir, 1)
	if st2.HFStale || filepath.Clean(st2.HFDraftPath) != filepath.Clean(hfFresh) {
		t.Fatalf("expected fresh non-stale HF draft, got %+v", st2)
	}

	// Workflow hash determinism for Kinocut skip logic
	h1 := ComputeRawWorkflowHash(projDir, 1)
	h2 := ComputeRawWorkflowHash(projDir, 1)
	if h1 == "" || h1 != h2 {
		t.Fatalf("expected deterministic workflow hash, got %q vs %q", h1, h2)
	}
	_ = os.WriteFile(specFile, []byte(`{"schema_version":1,"sources":{"base":{"path":"sources/v1_base.mp4"}},"name":"changed"}`), 0o644)
	h3 := ComputeRawWorkflowHash(projDir, 1)
	if h3 == "" || h3 == h1 {
		t.Fatalf("expected workflow hash to change when spec edits, got %q", h3)
	}
}

func TestInspectDraftStatus_HFIndexNewerMarksStale(t *testing.T) {
	projDir := t.TempDir()
	cacheDir := filepath.Join(projDir, "cache")
	hfDir := HyperFramesDir(projDir)
	_ = os.MkdirAll(cacheDir, 0o755)
	_ = os.MkdirAll(hfDir, 0o755)

	hfDraft := filepath.Join(cacheDir, "v1_hf_draft_1000.mp4")
	hfIndex := filepath.Join(hfDir, "index.html")
	projJSON := filepath.Join(projDir, "project.json")
	_ = os.WriteFile(hfDraft, []byte("HF_MP4"), 0o644)
	_ = os.WriteFile(hfIndex, []byte("<html>old</html>"), 0o644)
	_ = os.WriteFile(projJSON, []byte(`{"id":"p1"}`), 0o644)

	tOld := time.Now().Add(-10 * time.Minute)
	tMid := time.Now().Add(-5 * time.Minute)
	tNew := time.Now().Add(-1 * time.Minute)
	_ = os.Chtimes(hfIndex, tOld, tOld)
	_ = os.Chtimes(hfDraft, tMid, tMid)
	// Newer project.json alone (e.g. chat save) must NOT cause false staleness.
	_ = os.Chtimes(projJSON, tNew, tNew)

	stFresh := InspectDraftStatus(projDir, 1)
	if stFresh.HFStale {
		t.Fatalf("expected non-stale when index.html older than HF draft (even if project.json newer), got %+v", stFresh)
	}

	// Updating index.html (e.g. scope toggle re-sync) MUST mark HFStale=true.
	_ = os.Chtimes(hfIndex, tNew, tNew)
	stStale := InspectDraftStatus(projDir, 1)
	if !stStale.HFStale {
		t.Fatalf("expected HFStale=true when cache/hf/index.html newer than HF draft, got %+v", stStale)
	}
}
