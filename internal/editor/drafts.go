package editor

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DraftStatus reports the ground-truth state of raw Kinocut prep vs. HyperFrames composited draft.
type DraftStatus struct {
	RawPath        string    `json:"rawPath,omitempty"`
	RawModTime     time.Time `json:"rawModTime,omitempty"`
	HFDraftPath    string    `json:"hfDraftPath,omitempty"`
	HFDraftModTime time.Time `json:"hfDraftModTime,omitempty"`
	HFStale        bool      `json:"hfStale"`
	IsRawFallback  bool      `json:"isRawFallback"`
	Reason         string    `json:"reason,omitempty"`
}

// ResolveHFDraftPath returns the newest non-empty HyperFrames composited draft MP4
// (matching cache/v<N>_hf_draft_*.mp4 or legacy cache/v<N>_hf_draft.mp4).
func ResolveHFDraftPath(projectDir string, version int) string {
	cacheDir := filepath.Join(projectDir, "cache")
	var candidates []string
	if globbed, err := filepath.Glob(filepath.Join(cacheDir, fmt.Sprintf("v%d_hf_draft_*.mp4", version))); err == nil {
		for _, g := range globbed {
			if strings.HasSuffix(strings.ToLower(g), ".part.mp4") {
				continue
			}
			candidates = append(candidates, g)
		}
	}
	candidates = append(candidates, filepath.Join(cacheDir, fmt.Sprintf("v%d_hf_draft.mp4", version)))
	var bestPath string
	var bestMod time.Time
	for _, c := range candidates {
		info, err := os.Stat(c)
		if err != nil || info.IsDir() || info.Size() == 0 {
			continue
		}
		if bestPath == "" || info.ModTime().After(bestMod) {
			bestPath = c
			bestMod = info.ModTime()
		}
	}
	return bestPath
}

// ResolveRawDraftPath locates the newest raw-prep Kinocut MP4 for Track 0 (never *_hf_draft*).
func ResolveRawDraftPath(projectDir string, version int) string {
	candidates := []string{
		filepath.Join(projectDir, "cache", fmt.Sprintf("v%d_raw.mp4", version)),
		filepath.Join(projectDir, "cache", fmt.Sprintf("v%d_draft.mp4", version)),
		filepath.Join(projectDir, "versions", "out", fmt.Sprintf("v%d_final_1080.mp4", version)),
		filepath.Join(projectDir, "versions", "out", fmt.Sprintf("v%d_draft.mp4", version)),
	}
	return newestExistingRawPath(projectDir, version, candidates)
}

// ResolveDraftPath ALWAYS prefers the newest HyperFrames composited draft over raw Kinocut prep,
// never silently replacing a stale/older HF draft with raw uncomposited video just because raw is newer.
func ResolveDraftPath(projectDir string, version int) string {
	if hf := ResolveHFDraftPath(projectDir, version); hf != "" {
		return hf
	}
	return ResolveRawDraftPath(projectDir, version)
}

// PruneOldHFDrafts removes older timestamped/legacy HF drafts best-effort, ignoring Windows locked-file errors.
func PruneOldHFDrafts(projectDir string, version int, keepPath string) {
	cacheDir := filepath.Join(projectDir, "cache")
	keepClean := filepath.Clean(keepPath)
	if globbed, err := filepath.Glob(filepath.Join(cacheDir, fmt.Sprintf("v%d_hf_draft_*.mp4", version))); err == nil {
		for _, g := range globbed {
			if strings.HasSuffix(strings.ToLower(g), ".part.mp4") || strings.EqualFold(filepath.Clean(g), keepClean) {
				continue
			}
			_ = os.Remove(g)
		}
	}
	legacy := filepath.Join(cacheDir, fmt.Sprintf("v%d_hf_draft.mp4", version))
	if !strings.EqualFold(filepath.Clean(legacy), keepClean) {
		_ = os.Remove(legacy)
	}
}

// InspectDraftStatus inspects raw Kinocut vs. HyperFrames composited draft timestamps and staleness.
func InspectDraftStatus(projectDir string, version int) DraftStatus {
	if version <= 0 {
		version = 1
	}
	var st DraftStatus
	if rawPath := ResolveRawDraftPath(projectDir, version); rawPath != "" {
		if info, err := os.Stat(rawPath); err == nil && !info.IsDir() {
			st.RawPath = rawPath
			st.RawModTime = info.ModTime()
		}
	}
	if hfPath := ResolveHFDraftPath(projectDir, version); hfPath != "" {
		if info, err := os.Stat(hfPath); err == nil && !info.IsDir() {
			st.HFDraftPath = hfPath
			st.HFDraftModTime = info.ModTime()
		}
	}
	if st.HFDraftPath == "" {
		if st.RawPath != "" {
			st.HFStale = true
			st.IsRawFallback = true
			st.Reason = "Raw prep only (HyperFrames composite not rendered yet)"
		}
		return st
	}
	if !st.RawModTime.IsZero() && st.RawModTime.After(st.HFDraftModTime) {
		st.HFStale = true
		st.Reason = "Draft stale (raw cut updated after last HyperFrames render)"
		return st
	}
	watchFiles := []string{
		filepath.Join(projectDir, "notes.json"),
		filepath.Join(projectDir, "bgm.json"),
		filepath.Join(projectDir, "versions", fmt.Sprintf("v%d.workflow.json", version)),
	}
	if capFiles, err := filepath.Glob(filepath.Join(projectDir, "captions", "*.json")); err == nil {
		watchFiles = append(watchFiles, capFiles...)
	}
	for _, wf := range watchFiles {
		if info, err := os.Stat(wf); err == nil && !info.IsDir() && info.ModTime().After(st.HFDraftModTime) {
			st.HFStale = true
			st.Reason = "Draft stale (timeline/captions/BGM edited after last HyperFrames render)"
			return st
		}
	}
	hfIndex := filepath.Join(HyperFramesDir(projectDir), "index.html")
	if info, err := os.Stat(hfIndex); err == nil && !info.IsDir() && info.ModTime().After(st.HFDraftModTime) {
		st.HFStale = true
		st.Reason = "Draft stale (timeline/scope edited after last HyperFrames render)"
		return st
	}
	return st
}

// ComputeRawWorkflowHash hashes v<N>.workflow.json and referenced source file size/mtime metadata
// so unchanged Kinocut prep can be skipped cleanly during re-renders.
func ComputeRawWorkflowHash(projectDir string, version int) string {
	specPath := filepath.Join(projectDir, "versions", fmt.Sprintf("v%d.workflow.json", version))
	raw, err := os.ReadFile(specPath)
	if err != nil {
		return ""
	}
	h := sha256.New()
	h.Write(raw)
	var wf struct {
		Sources map[string]struct {
			Path string `json:"path"`
		} `json:"sources"`
	}
	if json.Unmarshal(raw, &wf) == nil {
		versionsDir := filepath.Join(projectDir, "versions")
		for k, src := range wf.Sources {
			p := strings.TrimSpace(src.Path)
			if p == "" {
				continue
			}
			if !filepath.IsAbs(p) {
				p = filepath.Join(versionsDir, p)
			}
			h.Write([]byte("|" + k + "=" + filepath.Clean(p)))
			if info, stErr := os.Stat(p); stErr == nil {
				fmt.Fprintf(h, "|%d|%d", info.Size(), info.ModTime().UnixNano())
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func newestExistingRawPath(projectDir string, version int, candidates []string) string {
	specPath := filepath.Join(projectDir, "versions", fmt.Sprintf("v%d.workflow.json", version))
	if raw, err := os.ReadFile(specPath); err == nil {
		var wf struct {
			Outputs map[string]struct {
				Path string `json:"path"`
			} `json:"outputs"`
		}
		if json.Unmarshal(raw, &wf) == nil {
			versionsDir := filepath.Join(projectDir, "versions")
			for _, out := range wf.Outputs {
				if p := strings.TrimSpace(out.Path); p != "" {
					if filepath.IsAbs(p) {
						candidates = append(candidates, p)
					} else {
						candidates = append(candidates, filepath.Join(versionsDir, p))
					}
				}
			}
		}
	}
	var bestPath string
	var bestMod time.Time
	for _, c := range candidates {
		if strings.Contains(strings.ToLower(filepath.Base(c)), "_hf_draft") {
			continue
		}
		info, err := os.Stat(c)
		if err != nil || info.IsDir() || info.Size() == 0 {
			continue
		}
		if bestPath == "" || info.ModTime().After(bestMod) {
			bestPath = c
			bestMod = info.ModTime()
		}
	}
	return bestPath
}

// ReadReceiptFailure extracts the first failed step error message from a Kinocut receipt JSON.
func ReadReceiptFailure(receiptPath string) string {
	raw, err := os.ReadFile(receiptPath)
	if err != nil {
		return ""
	}
	var rec struct {
		Steps []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
			Error  *struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		} `json:"steps"`
	}
	if json.Unmarshal(raw, &rec) != nil {
		return ""
	}
	for _, st := range rec.Steps {
		if st.Status == "failed" && st.Error != nil && st.Error.Message != "" {
			if st.Error.Code != "" {
				return fmt.Sprintf("%s (%s): %s", st.ID, st.Error.Code, st.Error.Message)
			}
			return fmt.Sprintf("%s: %s", st.ID, st.Error.Message)
		}
	}
	return ""
}
