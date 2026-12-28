package studioserver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var bundledFiles = []string{
	"server.mjs",
	"package.json",
	"package-lock.json",
	"photopea.mjs",
	"photopea-shim.mjs",
}

var (
	extractMu sync.Mutex
	installMu sync.Mutex
)

// EnsureExtracted materializes embedded studio-server scripts into <baseDir>/studio-server
// atomically whenever missing or out of sync with the bundled executable assets.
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

func packageLockSHA256(scriptDir string) string {
	raw, err := os.ReadFile(filepath.Join(scriptDir, "package-lock.json"))
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// DepsInstalled reports whether core Node dependencies exist inside <scriptDir>/node_modules.
func DepsInstalled(scriptDir string) bool {
	if strings.TrimSpace(scriptDir) == "" {
		return false
	}
	required := [][]string{
		{"node_modules", "@hyperframes", "studio-server", "package.json"},
		{"node_modules", "@hyperframes", "core", "package.json"},
		{"node_modules", "@hono", "node-server", "package.json"},
		{"node_modules", "hono", "package.json"},
	}
	for _, rel := range required {
		p := filepath.Join(append([]string{scriptDir}, rel...)...)
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			return false
		}
	}
	markerPath := filepath.Join(scriptDir, "node_modules", ".sf-lock.sha256")
	if marker, err := os.ReadFile(markerPath); err == nil {
		want := packageLockSHA256(scriptDir)
		if want != "" && strings.TrimSpace(string(marker)) != want {
			return false
		}
	}
	return true
}

func findNPMBinary() (string, error) {
	for _, candidate := range []string{"npm.cmd", "npm"} {
		if p, err := exec.LookPath(candidate); err == nil && p != "" {
			return p, nil
		}
	}
	return "", errors.New("npm not found on PATH; install Node.js LTS from https://nodejs.org to run HyperFrames Studio")
}

// EnsureInstalled ensures studio-server npm dependencies are installed inside scriptDir.
// Runs at most once per version lockfile hash using `npm ci --omit=dev` (falling back to `npm install`).
func EnsureInstalled(ctx context.Context, scriptDir string, applyHide func(*exec.Cmd)) error {
	cleanDir := strings.TrimSpace(scriptDir)
	if cleanDir == "" {
		return errors.New("studio-server directory is required")
	}
	installMu.Lock()
	defer installMu.Unlock()

	if DepsInstalled(cleanDir) {
		return nil
	}
	npmBin, err := findNPMBinary()
	if err != nil {
		return err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()

	runNPM := func(args ...string) (string, error) {
		cmd := exec.CommandContext(runCtx, npmBin, args...)
		cmd.Dir = cleanDir
		if applyHide != nil {
			applyHide(cmd)
		}
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		err := cmd.Run()
		return strings.TrimSpace(out.String()), err
	}

	out, err := runNPM("ci", "--omit=dev", "--no-audit", "--no-fund")
	if err != nil && runCtx.Err() == nil {
		outInstall, errInstall := runNPM("install", "--omit=dev", "--no-audit", "--no-fund")
		if errInstall != nil {
			msg := outInstall
			if msg == "" {
				msg = out
			}
			if len(msg) > 400 {
				msg = msg[len(msg)-400:]
			}
			return fmt.Errorf("install HyperFrames Studio dependencies failed: %v (%s)", errInstall, msg)
		}
	} else if err != nil {
		return fmt.Errorf("install HyperFrames Studio dependencies failed: %w", err)
	}

	if lockHash := packageLockSHA256(cleanDir); lockHash != "" {
		_ = os.WriteFile(filepath.Join(cleanDir, "node_modules", ".sf-lock.sha256"), []byte(lockHash+"\n"), 0o644)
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
