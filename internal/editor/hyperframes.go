package editor

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// HyperFramesStatus describes local HyperFrames CLI & Studio preview server readiness.
type HyperFramesStatus struct {
	Installed    bool   `json:"installed"`
	Command      string `json:"command,omitempty"`
	WorkspaceDir string `json:"workspaceDir,omitempty"`
	PreviewURL   string `json:"previewUrl,omitempty"`
	Running      bool   `json:"running"`
	Detail       string `json:"detail,omitempty"`
}

var hfURLRegex = regexp.MustCompile(`https?://(?:127\.0\.0\.1|localhost):\d+[^\s"'<>]*`)

// HyperFramesDir returns the local-only HyperFrames workspace directory (<projectDir>/cache/hf).
// Kept strictly under cache/ so hundreds of HTML/JS/font files are never synced to Google Drive.
func HyperFramesDir(projectDir string) string {
	return filepath.Join(projectDir, "cache", "hf")
}

func resolveHyperFramesBinary() (string, []string, error) {
	if p, err := exec.LookPath("hyperframes"); err == nil {
		return p, nil, nil
	}
	if p, err := exec.LookPath("npx"); err == nil {
		return p, []string{"--yes", "hyperframes"}, nil
	}
	return "", nil, fmt.Errorf("hyperframes CLI not found: install Node.js (npx) or run `npm install -g hyperframes`")
}

// CheckHyperFrames verifies whether `hyperframes` or `npx hyperframes` is available.
func CheckHyperFrames(ctx context.Context, projectDir string) HyperFramesStatus {
	wsDir := ""
	if projectDir != "" {
		wsDir = HyperFramesDir(projectDir)
	}
	bin, baseArgs, err := resolveHyperFramesBinary()
	if err != nil {
		return HyperFramesStatus{
			Installed:    false,
			WorkspaceDir: wsDir,
			Detail:       err.Error(),
		}
	}
	cmdLabel := bin
	if len(baseArgs) > 0 {
		cmdLabel = bin + " " + strings.Join(baseArgs, " ")
	}
	out, runErr := runHidden(ctx, "", bin, append(baseArgs, "doctor")...)
	st := HyperFramesStatus{
		Installed:    runErr == nil,
		Command:      cmdLabel,
		WorkspaceDir: wsDir,
		Detail:       strings.TrimSpace(out),
	}
	if st.Installed && wsDir != "" {
		if url := queryHyperFramesPreviewURL(ctx, wsDir, bin, baseArgs); url != "" {
			st.PreviewURL = url
			st.Running = true
		}
	}
	return st
}

// EnsureHyperFramesWorkspace initializes <projectDir>/cache/hf via `hyperframes init` if index.html is missing.
func EnsureHyperFramesWorkspace(ctx context.Context, projectDir string) (string, error) {
	wsDir := HyperFramesDir(projectDir)
	if err := os.MkdirAll(wsDir, 0o755); err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(wsDir, "index.html")); err == nil {
		return wsDir, nil
	}
	bin, baseArgs, err := resolveHyperFramesBinary()
	if err != nil {
		return "", err
	}
	out, runErr := runHidden(ctx, projectDir, bin, append(baseArgs, "init", wsDir)...)
	if runErr != nil {
		return "", fmt.Errorf("hyperframes init failed: %v (%s)", runErr, strings.TrimSpace(out))
	}
	return wsDir, nil
}

// StartHyperFramesPreview ensures the workspace exists, launches `hyperframes preview --background`,
// and returns the live Studio URL (including hf_key when present).
func StartHyperFramesPreview(ctx context.Context, projectDir string) (HyperFramesStatus, error) {
	wsDir, err := EnsureHyperFramesWorkspace(ctx, projectDir)
	if err != nil {
		return HyperFramesStatus{WorkspaceDir: HyperFramesDir(projectDir), Detail: err.Error()}, err
	}
	bin, baseArgs, err := resolveHyperFramesBinary()
	if err != nil {
		return HyperFramesStatus{WorkspaceDir: wsDir, Detail: err.Error()}, err
	}
	cmdLabel := bin
	if len(baseArgs) > 0 {
		cmdLabel = bin + " " + strings.Join(baseArgs, " ")
	}

	if existing := queryHyperFramesPreviewURL(ctx, wsDir, bin, baseArgs); existing != "" {
		return HyperFramesStatus{
			Installed:    true,
			Command:      cmdLabel,
			WorkspaceDir: wsDir,
			PreviewURL:   existing,
			Running:      true,
			Detail:       "HyperFrames Studio preview running.",
		}, nil
	}

	out, runErr := runHidden(ctx, wsDir, bin, append(baseArgs, "preview", "--background", "--no-open", "--json")...)
	url := parseHyperFramesStudioURL(out)
	if url == "" {
		url = queryHyperFramesPreviewURL(ctx, wsDir, bin, baseArgs)
	}
	if runErr != nil && url == "" {
		return HyperFramesStatus{
			Installed:    true,
			Command:      cmdLabel,
			WorkspaceDir: wsDir,
			Detail:       strings.TrimSpace(out),
		}, fmt.Errorf("hyperframes preview failed: %v", runErr)
	}
	return HyperFramesStatus{
		Installed:    true,
		Command:      cmdLabel,
		WorkspaceDir: wsDir,
		PreviewURL:   url,
		Running:      url != "",
		Detail:       strings.TrimSpace(out),
	}, nil
}

// GetHyperFramesSelection queries the active element selected by the user in HyperFrames Studio.
func GetHyperFramesSelection(ctx context.Context, projectDir string) (string, error) {
	wsDir := HyperFramesDir(projectDir)
	bin, baseArgs, err := resolveHyperFramesBinary()
	if err != nil {
		return "", err
	}
	out, runErr := runHidden(ctx, wsDir, bin, append(baseArgs, "preview", "--context", "--json", "--context-fields", "selection")...)
	if runErr != nil {
		return "", fmt.Errorf("hyperframes selection unavailable: %s", strings.TrimSpace(out))
	}
	return strings.TrimSpace(out), nil
}

// RenderHyperFrames renders the HyperFrames composition in <projectDir>/cache/hf to outputPath.
func RenderHyperFrames(ctx context.Context, projectDir, outputPath string) (string, error) {
	wsDir := HyperFramesDir(projectDir)
	if _, err := os.Stat(filepath.Join(wsDir, "index.html")); err != nil {
		return "", fmt.Errorf("HyperFrames workspace not initialized at %s", wsDir)
	}
	bin, baseArgs, err := resolveHyperFramesBinary()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return "", err
	}
	args := append(baseArgs, "render", "--output", outputPath)
	return runHidden(ctx, wsDir, bin, args...)
}

func queryHyperFramesPreviewURL(ctx context.Context, wsDir, bin string, baseArgs []string) string {
	out, _ := runHidden(ctx, wsDir, bin, append(baseArgs, "preview", "--status", "--json")...)
	return parseHyperFramesStudioURL(out)
}

func parseHyperFramesStudioURL(out string) string {
	trimmed := strings.TrimSpace(out)
	var payload map[string]any
	if json.Unmarshal([]byte(trimmed), &payload) == nil {
		// hyperframes preview --status/--background --json wraps fields under "result".
		if nested, ok := payload["result"].(map[string]any); ok {
			for _, key := range []string{"studioUrl", "previewUrl", "url", "serverUrl"} {
				if v, ok := nested[key].(string); ok && strings.TrimSpace(v) != "" {
					return strings.TrimSpace(v)
				}
			}
		}
		for _, key := range []string{"studioUrl", "previewUrl", "url", "serverUrl"} {
			if v, ok := payload[key].(string); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
	}
	return extractHyperFramesURL(trimmed)
}

func extractHyperFramesURL(text string) string {
	matches := hfURLRegex.FindAllString(text, -1)
	if len(matches) == 0 {
		return ""
	}
	for _, m := range matches {
		cleaned := strings.TrimRight(m, ".,;)")
		if strings.Contains(cleaned, "hf_key=") {
			return cleaned
		}
	}
	return strings.TrimRight(matches[0], ".,;)")
}
