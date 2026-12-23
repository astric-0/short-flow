package editor

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

const KinocutVersion = "2.4.0"

// CheckKinocut verifies whether `kino` or `uvx` is available on PATH.
func CheckKinocut(ctx context.Context) KinocutStatus {
	if path, err := exec.LookPath("kino"); err == nil {
		out, runErr := runHidden(ctx, "", path, "doctor")
		return KinocutStatus{
			Installed: runErr == nil,
			Command:   path,
			Version:   KinocutVersion,
			Detail:    strings.TrimSpace(out),
		}
	}
	if path, err := exec.LookPath("uvx"); err == nil {
		out, runErr := runHidden(ctx, "", path, "--from", "kinocut=="+KinocutVersion, "kino", "doctor")
		return KinocutStatus{
			Installed: runErr == nil,
			Command:   "uvx --from kinocut==" + KinocutVersion + " kino",
			Version:   KinocutVersion,
			Detail:    strings.TrimSpace(out),
		}
	}
	return KinocutStatus{
		Installed: false,
		Detail:    "Neither `kino` nor `uvx` was found on PATH. Install uv or run `pip install kinocut==" + KinocutVersion + "`.",
	}
}

// MCPServerConfig returns the compact 18-tool default MCP launch spec for AI CLIs.
func MCPServerConfig() map[string]any {
	return map[string]any{
		"command": "uvx",
		"args":    []string{"--from", "kinocut==" + KinocutVersion, "kino", "--mcp"},
	}
}

// RunWorkflowRender executes a Kinocut declarative workflow JSON file inside workspaceDir.
// Set resume=true to reuse kept intermediates from receiptPath after a failed run.
func RunWorkflowRender(ctx context.Context, workspaceDir, specPath, receiptPath string, resume bool) (string, error) {
	bin, baseArgs, err := resolveKinoBinary()
	if err != nil {
		return "", err
	}

	args := append(baseArgs, "--overwrite", "workflow-render", "--spec", filepath.Base(specPath))
	if receiptPath != "" {
		args = append(args, "--save-receipt", receiptPath)
	}
	if resume && receiptPath != "" {
		args = append(args, "--resume", receiptPath)
	}

	return runHidden(ctx, workspaceDir, bin, args...)
}

func resolveKinoBinary() (string, []string, error) {
	if p, err := exec.LookPath("kino"); err == nil {
		return p, nil, nil
	}
	if p, err := exec.LookPath("uvx"); err == nil {
		return p, []string{"--from", "kinocut==" + KinocutVersion, "kino"}, nil
	}
	return "", nil, fmt.Errorf("kinocut CLI not found: install `uv` or `pip install kinocut==%s`", KinocutVersion)
}

func runHidden(ctx context.Context, dir, bin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	applyHideWindow(cmd)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	return buf.String(), err
}
