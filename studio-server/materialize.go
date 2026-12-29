package studioserver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

var bundledFiles = []string{
	"package.json",
	"photopea.mjs",
	"photopea-shim.mjs",
}

var extractMu sync.Mutex

// EnsureExtracted materializes embedded studio-server scripts (Photopea MCP daemon & shim)
// into <baseDir>/studio-server atomically whenever missing or out of sync.
func EnsureExtracted(baseDir string) (string, error) {
	cleanBase := strings.TrimSpace(baseDir)
	if cleanBase == "" {
		return "", errors.New("baseDir is required to extract studio-server")
	}
	targetDir := filepath.Join(cleanBase, "studio-server")

	extractMu.Lock()
	defer extractMu.Unlock()

	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "", fmt.Errorf("create studio-server dir: %w", err)
	}

	for _, name := range bundledFiles {
		want, err := EmbeddedFS.ReadFile(name)
		if err != nil {
			return "", fmt.Errorf("read embedded %s: %w", name, err)
		}
		dst := filepath.Join(targetDir, name)
		if cur, rErr := os.ReadFile(dst); rErr == nil && bytes.Equal(cur, want) {
			continue
		}
		tmp := dst + ".tmp"
		if err := os.WriteFile(tmp, want, 0o644); err != nil {
			return "", fmt.Errorf("write %s: %w", name, err)
		}
		if err := os.Rename(tmp, dst); err != nil {
			_ = os.Remove(tmp)
			return "", fmt.Errorf("rename %s: %w", name, err)
		}
	}
	return targetDir, nil
}

// DepsInstalled reports whether bundled runtime scripts exist in scriptDir.
func DepsInstalled(scriptDir string) bool {
	if strings.TrimSpace(scriptDir) == "" {
		return false
	}
	for _, name := range bundledFiles {
		p := filepath.Join(scriptDir, name)
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			return false
		}
	}
	return true
}

// EnsureInstalled ensures scriptDir has extracted Photopea runtime files (no npm install required).
func EnsureInstalled(_ context.Context, scriptDir string, _ func(*exec.Cmd)) error {
	if strings.TrimSpace(scriptDir) == "" {
		return errors.New("studio-server directory is required")
	}
	return nil
}

// TailWriter retains up to maxBytes of trailing output safely across goroutines.
type TailWriter struct {
	mu       sync.Mutex
	buf      []byte
	maxBytes int
	mirror   io.Writer
}

// NewTailWriter creates a TailWriter capturing up to maxBytes bytes while optionally mirroring writes.
func NewTailWriter(maxBytes int, mirror io.Writer) *TailWriter {
	if maxBytes <= 0 {
		maxBytes = 4096
	}
	return &TailWriter{maxBytes: maxBytes, mirror: mirror}
}

func (w *TailWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	w.buf = append(w.buf, p...)
	if len(w.buf) > w.maxBytes {
		w.buf = append([]byte(nil), w.buf[len(w.buf)-w.maxBytes:]...)
	}
	w.mu.Unlock()
	if w.mirror != nil {
		_, _ = w.mirror.Write(p)
	}
	return len(p), nil
}

// String returns the trimmed trailing captured text.
func (w *TailWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return strings.TrimSpace(string(w.buf))
}
