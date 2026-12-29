package editor

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestResolveDraftPathPrefersDriftDraftAndManualEditDetection(t *testing.T) {
	projDir := t.TempDir()
	cacheDir := filepath.Join(projDir, "cache")
	versionsDir := filepath.Join(projDir, "versions")
	_ = os.MkdirAll(cacheDir, 0o755)
	_ = os.MkdirAll(versionsDir, 0o755)

	driftPath := DriftVersionFile(projDir, 1)
	notesPath := filepath.Join(projDir, "notes.json")
	draftOld := filepath.Join(cacheDir, "v1_drift_draft_1000.mp4")
	draftLegacy := filepath.Join(cacheDir, "v1_hf_draft_9000.mp4")

	_ = os.WriteFile(notesPath, []byte(`[]`), 0o644)
	_ = os.WriteFile(driftPath, []byte(`{"version":1}`), 0o644)
	_ = os.WriteFile(draftOld, []byte("DRIFT_OLD"), 0o644)
	_ = os.WriteFile(draftLegacy, []byte("LEGACY_HF"), 0o644)

	tOld := time.Now().Add(-10 * time.Minute)
	tMid := time.Now().Add(-5 * time.Minute)
	tNew := time.Now().Add(-1 * time.Minute)
	_ = os.Chtimes(notesPath, tOld, tOld)
	_ = os.Chtimes(draftOld, tMid, tMid)
	_ = os.Chtimes(driftPath, tNew, tNew)

	if got := ResolveDraftPath(projDir, 1); filepath.Clean(got) != filepath.Clean(draftOld) {
		t.Fatalf("ResolveDraftPath must prefer Drift draft over legacy HF draft, got %q", got)
	}

	st := InspectDraftStatus(projDir, 1)
	if !st.Stale || !st.EditedManually {
		t.Fatalf("expected Stale=true and EditedManually=true when .drift is newer than both notes.json and draft MP4, got %+v", st)
	}

	// Render fresh Drift draft after editing -> Stale clears while EditedManually stays true
	draftFresh := DriftDraftOutPath(projDir, 1, 2000)
	_ = os.WriteFile(draftFresh, []byte("DRIFT_FRESH"), 0o644)
	_ = os.Chtimes(driftPath, tMid, tMid)
	_ = os.Chtimes(draftFresh, tNew, tNew)
	PruneOldDriftDrafts(projDir, 1, draftFresh)
	if _, err := os.Stat(draftOld); !os.IsNotExist(err) {
		t.Fatalf("expected old Drift draft pruned, err=%v", err)
	}
	st2 := InspectDraftStatus(projDir, 1)
	if st2.Stale || filepath.Clean(st2.DraftPath) != filepath.Clean(draftFresh) {
		t.Fatalf("expected fresh non-stale Drift draft, got %+v", st2)
	}

	// Updating notes.json AFTER .drift -> Stale=true and EditedManually=false (Blueprint is ahead!)
	tNewest := time.Now().Add(-10 * time.Second)
	_ = os.Chtimes(notesPath, tNewest, tNewest)
	st3 := InspectDraftStatus(projDir, 1)
	if !st3.Stale || st3.EditedManually {
		t.Fatalf("expected Stale=true and EditedManually=false when notes.json is newer than .drift, got %+v", st3)
	}
}
