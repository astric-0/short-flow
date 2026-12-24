package editor

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ResolveDraftPath locates the newest playable MP4 for a project version, checking:
// - <projectDir>/cache/v<N>_draft.mp4
// - any output path declared inside <projectDir>/versions/v<N>.workflow.json (resolved relative to versions/)
// - <projectDir>/versions/out/v<N>_final_1080.mp4 and v<N>_draft.mp4
func ResolveDraftPath(projectDir string, version int) string {
	candidates := []string{
		filepath.Join(projectDir, "cache", fmt.Sprintf("v%d_draft.mp4", version)),
		filepath.Join(projectDir, "versions", "out", fmt.Sprintf("v%d_final_1080.mp4", version)),
		filepath.Join(projectDir, "versions", "out", fmt.Sprintf("v%d_draft.mp4", version)),
	}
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
