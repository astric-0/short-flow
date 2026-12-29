package editor

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// DraftStatus reports the ground-truth state of a Drift version file (.drift) and rendered preview MP4.
type DraftStatus struct {
	DriftPath      string    `json:"driftPath,omitempty"`
	DriftModTime   time.Time `json:"driftModTime,omitempty"`
	DraftPath      string    `json:"draftPath,omitempty"`
	DraftModTime   time.Time `json:"draftModTime,omitempty"`
	Stale          bool      `json:"stale"`
	EditedManually bool      `json:"editedManually"`
	Reason         string    `json:"reason,omitempty"`
}

// ResolveDraftPath returns the newest Drift rendered draft MP4 (`cache/v<N>_drift_draft_*.mp4`).
func ResolveDraftPath(projectDir string, version int) string {
	return ResolveDriftDraftPath(projectDir, version)
}

// InspectDraftStatus checks whether versions/v<N>.drift exists, whether the user edited it manually
// in Drift GUI more recently than ShortFlow JSONs, and whether cache/v<N>_drift_draft_*.mp4 is stale.
func InspectDraftStatus(projectDir string, version int) DraftStatus {
	if version <= 0 {
		version = 1
	}
	var st DraftStatus
	driftFile := DriftVersionFile(projectDir, version)
	if info, err := os.Stat(driftFile); err == nil && !info.IsDir() && info.Size() > 0 {
		st.DriftPath = driftFile
		st.DriftModTime = info.ModTime()
	}
	if draftPath := ResolveDraftPath(projectDir, version); draftPath != "" {
		if info, err := os.Stat(draftPath); err == nil && !info.IsDir() {
			st.DraftPath = draftPath
			st.DraftModTime = info.ModTime()
		}
	}

	var latestJSONTime time.Time
	watchFiles := []string{
		filepath.Join(projectDir, "project.json"),
		filepath.Join(projectDir, "notes.json"),
		filepath.Join(projectDir, "bgm.json"),
	}
	if capFiles, err := filepath.Glob(filepath.Join(projectDir, "captions", "*.json")); err == nil {
		watchFiles = append(watchFiles, capFiles...)
	}
	for _, wf := range watchFiles {
		if info, err := os.Stat(wf); err == nil && !info.IsDir() && info.ModTime().After(latestJSONTime) {
			latestJSONTime = info.ModTime()
		}
	}

	if st.DriftPath != "" && !latestJSONTime.IsZero() && st.DriftModTime.After(latestJSONTime.Add(500*time.Millisecond)) {
		st.EditedManually = true
	}

	if st.DraftPath == "" {
		if st.DriftPath != "" {
			st.Stale = true
			st.Reason = "Draft MP4 not rendered yet for v" + fmt.Sprint(version)
		}
		return st
	}

	if st.DriftPath != "" && st.DriftModTime.After(st.DraftModTime.Add(500*time.Millisecond)) {
		st.Stale = true
		st.Reason = "Draft stale (.drift project modified after last render)"
		return st
	}
	if !latestJSONTime.IsZero() && latestJSONTime.After(st.DraftModTime.Add(500*time.Millisecond)) {
		st.Stale = true
		st.Reason = "Draft stale (timeline/captions/BGM edited after last render)"
		return st
	}
	return st
}
