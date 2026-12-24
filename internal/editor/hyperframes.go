package editor

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// HyperFramesStatus describes the native embedded HyperFrames Studio server readiness.
type HyperFramesStatus struct {
	Installed    bool   `json:"installed"`
	Command      string `json:"command,omitempty"`
	WorkspaceDir string `json:"workspaceDir,omitempty"`
	PreviewURL   string `json:"previewUrl,omitempty"`
	Running      bool   `json:"running"`
	Detail       string `json:"detail,omitempty"`
}

// HyperFramesDir returns the local-only HyperFrames workspace directory (<projectDir>/cache/hf).
// Kept strictly under cache/ so hundreds of HTML/JS/font files are never synced to Google Drive.
func HyperFramesDir(projectDir string) string {
	return filepath.Join(projectDir, "cache", "hf")
}

// StudioManager manages a single local @hyperframes/studio-server Node sidecar process
// and proxies /api/* requests from Wails' AssetServer to it (same-origin, zero CORS/cookie issues).
type StudioManager struct {
	mu           sync.Mutex
	serverScript string
	cmd          *exec.Cmd
	activeDir    string
	activePort   int
}

// NewStudioManager creates a StudioManager pointing at studio-server/server.mjs.
func NewStudioManager(serverScript string) *StudioManager {
	return &StudioManager{serverScript: serverScript}
}

func (m *StudioManager) findServerScript() string {
	if m.serverScript != "" {
		if _, err := os.Stat(m.serverScript); err == nil {
			return m.serverScript
		}
	}
	candidates := []string{
		filepath.Join("studio-server", "server.mjs"),
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "studio-server", "server.mjs"),
			filepath.Join(exeDir, "..", "..", "studio-server", "server.mjs"),
		)
	}
	for _, c := range candidates {
		if abs, err := filepath.Abs(c); err == nil {
			if _, stErr := os.Stat(abs); stErr == nil {
				return abs
			}
		}
	}
	return ""
}

// Status returns the current readiness of the native HyperFrames Studio sidecar.
func (m *StudioManager) Status(projectDir string) HyperFramesStatus {
	m.mu.Lock()
	defer m.mu.Unlock()

	wsDir := ""
	if projectDir != "" {
		wsDir = HyperFramesDir(projectDir)
	}
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		return HyperFramesStatus{
			Installed:    false,
			WorkspaceDir: wsDir,
			Detail:       "Node.js not found on PATH. Install Node.js 22+ to use embedded HyperFrames Studio.",
		}
	}
	script := m.findServerScript()
	if script == "" {
		return HyperFramesStatus{
			Installed:    false,
			Command:      nodeBin,
			WorkspaceDir: wsDir,
			Detail:       "studio-server/server.mjs not found. Run `npm install` inside studio-server/.",
		}
	}
	running := m.cmd != nil && m.cmd.Process != nil && m.activePort > 0 && (wsDir == "" || m.activeDir == wsDir)
	st := HyperFramesStatus{
		Installed:    true,
		Command:      nodeBin,
		WorkspaceDir: wsDir,
		Running:      running,
	}
	if running {
		st.PreviewURL = "/api"
		st.Detail = fmt.Sprintf("Native Studio server running on 127.0.0.1:%d", m.activePort)
	} else {
		st.Detail = "Ready to start native HyperFrames Studio server."
	}
	return st
}

// Start launches (or reuses) the local @hyperframes/studio-server sidecar for projectDir.
func (m *StudioManager) Start(ctx context.Context, projectID, projectDir string) (HyperFramesStatus, error) {
	wsDir, err := EnsureHyperFramesWorkspace(ctx, projectDir)
	if err != nil {
		return HyperFramesStatus{WorkspaceDir: HyperFramesDir(projectDir), Detail: err.Error()}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.cmd != nil && m.cmd.Process != nil && m.activeDir == wsDir && m.activePort > 0 {
		return HyperFramesStatus{
			Installed:    true,
			Command:      "node",
			WorkspaceDir: wsDir,
			PreviewURL:   "/api",
			Running:      true,
			Detail:       fmt.Sprintf("Native Studio server running on 127.0.0.1:%d", m.activePort),
		}, nil
	}

	// Stop previous project's sidecar if switching projects
	m.stopLocked()

	nodeBin, err := exec.LookPath("node")
	if err != nil {
		return HyperFramesStatus{WorkspaceDir: wsDir, Detail: "Node.js not found on PATH"}, err
	}
	script := m.findServerScript()
	if script == "" {
		return HyperFramesStatus{WorkspaceDir: wsDir, Detail: "studio-server/server.mjs not found"}, fmt.Errorf("studio-server/server.mjs not found")
	}

	cmd := exec.Command(nodeBin, script)
	cmd.Dir = filepath.Dir(script)
	cmd.Env = append(os.Environ(),
		"HF_PROJECT_DIR="+wsDir,
		"HF_PROJECT_ID="+strings.TrimSpace(projectID),
		"HF_PORT=0",
	)
	applyHideWindow(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return HyperFramesStatus{WorkspaceDir: wsDir, Detail: err.Error()}, err
	}
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return HyperFramesStatus{WorkspaceDir: wsDir, Detail: err.Error()}, err
	}

	portCh := make(chan int, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(line, "HF_STUDIO_PORT=") {
				if p, pErr := strconv.Atoi(strings.TrimPrefix(line, "HF_STUDIO_PORT=")); pErr == nil && p > 0 {
					portCh <- p
					return
				}
			}
		}
	}()

	select {
	case port := <-portCh:
		m.cmd = cmd
		m.activeDir = wsDir
		m.activePort = port
		return HyperFramesStatus{
			Installed:    true,
			Command:      nodeBin,
			WorkspaceDir: wsDir,
			PreviewURL:   "/api",
			Running:      true,
			Detail:       fmt.Sprintf("Native Studio server running on 127.0.0.1:%d", port),
		}, nil
	case <-time.After(12 * time.Second):
		_ = cmd.Process.Kill()
		return HyperFramesStatus{WorkspaceDir: wsDir, Detail: "Timed out waiting for studio-server to start"}, fmt.Errorf("studio-server startup timed out")
	case <-ctx.Done():
		_ = cmd.Process.Kill()
		return HyperFramesStatus{WorkspaceDir: wsDir, Detail: ctx.Err().Error()}, ctx.Err()
	}
}

// Stop terminates the running @hyperframes/studio-server sidecar cleanly.
func (m *StudioManager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopLocked()
}

func (m *StudioManager) stopLocked() {
	if m.cmd != nil && m.cmd.Process != nil {
		_ = m.cmd.Process.Kill()
		_ = m.cmd.Wait()
	}
	m.cmd = nil
	m.activeDir = ""
	m.activePort = 0
}

// ProxyHandler returns an http.Handler for Wails' AssetServer.Handler that forwards /api/*
// to the active local @hyperframes/studio-server sidecar.
func (m *StudioManager) ProxyHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api") {
			http.NotFound(w, r)
			return
		}
		m.mu.Lock()
		port := m.activePort
		m.mu.Unlock()
		if port <= 0 {
			http.Error(w, `{"error":"HyperFrames Studio server is not running"}`, http.StatusServiceUnavailable)
			return
		}
		target, err := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		proxy := httputil.NewSingleHostReverseProxy(target)
		proxy.ServeHTTP(w, r)
	})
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
