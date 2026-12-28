package studio

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"short-flow/internal/store"
	studioserver "short-flow/studio-server"
	"strconv"
	"strings"
	"sync"
	"time"
)

// PhotopeaStatus describes the persistent Photopea MCP + WebSocket daemon state.
type PhotopeaStatus struct {
	Running        bool   `json:"running"`
	CanvasReady    bool   `json:"canvasReady"`
	Port           int    `json:"port,omitempty"`
	URL            string `json:"url,omitempty"`
	WSURL          string `json:"wsUrl,omitempty"`
	ShimConfigured bool   `json:"shimConfigured"`
	ShimPath       string `json:"shimPath,omitempty"`
	Error          string `json:"error,omitempty"`
}

type photopeaHealthResp struct {
	OK    bool `json:"ok"`
	Ready bool `json:"ready"`
	Port  int  `json:"port"`
}

type photopeaDaemonInfo struct {
	Port  int    `json:"port"`
	URL   string `json:"url"`
	WSURL string `json:"wsUrl"`
	PID   int    `json:"pid"`
}

// PhotopeaManager supervises the persistent studio-server/photopea.mjs daemon across AI Studio turns.
type PhotopeaManager struct {
	mu             sync.Mutex
	baseDir        string
	serverScript   string
	daemonInfoPath string
	cmd            *exec.Cmd
	waitDone       chan struct{}
	activePort     int
	onWake         func()
}

// NewPhotopeaManager creates a PhotopeaManager writing discovery metadata into baseDir.
func NewPhotopeaManager(baseDir, serverScript string, onWake func()) *PhotopeaManager {
	infoPath := ""
	cleanBase := strings.TrimSpace(baseDir)
	if cleanBase != "" {
		infoPath = filepath.Join(cleanBase, "photopea-daemon.json")
	}
	return &PhotopeaManager{
		baseDir:        cleanBase,
		serverScript:   serverScript,
		daemonInfoPath: infoPath,
		onWake:         onWake,
	}
}

func (m *PhotopeaManager) findScript(name string) string {
	if m.serverScript != "" && name == "photopea.mjs" {
		if _, err := os.Stat(m.serverScript); err == nil {
			return m.serverScript
		}
	}
	candidates := []string{
		filepath.Join("studio-server", name),
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "studio-server", name),
			filepath.Join(exeDir, "..", "..", "studio-server", name),
		)
	}
	for _, c := range candidates {
		if abs, err := filepath.Abs(c); err == nil {
			if _, stErr := os.Stat(abs); stErr == nil {
				return abs
			}
		}
	}
	if m.baseDir != "" {
		if dir, err := studioserver.EnsureExtracted(m.baseDir); err == nil {
			p := filepath.Join(dir, name)
			if _, stErr := os.Stat(p); stErr == nil {
				return p
			}
		}
	}
	return ""
}

func probePhotopeaHealth(port int) (photopeaHealthResp, bool) {
	if port <= 0 {
		return photopeaHealthResp{}, false
	}
	client := http.Client{Timeout: 900 * time.Millisecond}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/health", port))
	if err != nil {
		return photopeaHealthResp{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, resp.Body)
		return photopeaHealthResp{}, false
	}
	var out photopeaHealthResp
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || !out.OK {
		return photopeaHealthResp{}, false
	}
	return out, true
}

func defaultMCPConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".gemini", "config", "mcp_config.json")
}

// Status probes the live daemon health and checks whether mcp_config.json points to photopea-shim.mjs.
func (m *PhotopeaManager) Status() PhotopeaStatus {
	m.mu.Lock()
	port := m.activePort
	cmd := m.cmd
	m.mu.Unlock()

	shimPath := m.findScript("photopea-shim.mjs")
	st := PhotopeaStatus{
		ShimPath:       shimPath,
		ShimConfigured: isMCPConfigUsingShim(defaultMCPConfigPath(), shimPath),
	}
	if cmd != nil && port > 0 {
		if h, ok := probePhotopeaHealth(port); ok {
			st.Running = true
			st.CanvasReady = h.Ready
			st.Port = port
			st.URL = fmt.Sprintf("http://127.0.0.1:%d", port)
			st.WSURL = fmt.Sprintf("ws://127.0.0.1:%d", port)
		}
	}
	return st
}

// Start launches (or reuses) the persistent Photopea MCP + WebSocket daemon.
func (m *PhotopeaManager) Start(ctx context.Context) (PhotopeaStatus, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	shimPath := m.findScript("photopea-shim.mjs")
	shimCfg := isMCPConfigUsingShim(defaultMCPConfigPath(), shimPath)

	if m.cmd != nil && m.activePort > 0 {
		if h, ok := probePhotopeaHealth(m.activePort); ok {
			return PhotopeaStatus{
				Running:        true,
				CanvasReady:    h.Ready,
				Port:           m.activePort,
				URL:            fmt.Sprintf("http://127.0.0.1:%d", m.activePort),
				WSURL:          fmt.Sprintf("ws://127.0.0.1:%d", m.activePort),
				ShimConfigured: shimCfg,
				ShimPath:       shimPath,
			}, nil
		}
	}

	m.stopLocked()

	nodeBin, err := exec.LookPath("node")
	if err != nil {
		return PhotopeaStatus{ShimConfigured: shimCfg, ShimPath: shimPath, Error: "Node.js not found on PATH"}, err
	}
	script := m.findScript("photopea.mjs")
	if script == "" {
		return PhotopeaStatus{ShimConfigured: shimCfg, ShimPath: shimPath, Error: "studio-server/photopea.mjs not found"}, fmt.Errorf("studio-server/photopea.mjs not found")
	}

	cmd := exec.Command(nodeBin, script)
	cmd.Dir = filepath.Dir(script)
	cmd.Env = append(os.Environ(),
		"PHOTOPEA_EMBEDDED_MODE=1",
		"PHOTOPEA_PORT=4117",
	)
	applyHideWindow(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return PhotopeaStatus{ShimConfigured: shimCfg, ShimPath: shimPath, Error: err.Error()}, err
	}
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return PhotopeaStatus{ShimConfigured: shimCfg, ShimPath: shimPath, Error: err.Error()}, err
	}

	waitDone := make(chan struct{})
	go func() {
		defer close(waitDone)
		_ = cmd.Wait()
		m.mu.Lock()
		if m.cmd == cmd {
			m.cmd = nil
			m.waitDone = nil
			m.activePort = 0
		}
		m.mu.Unlock()
	}()

	portCh := make(chan int, 1)
	go func() {
		sent := false
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(line, "PHOTOPEA_EVENT:") {
				var ev struct {
					Type string `json:"type"`
				}
				if json.Unmarshal([]byte(strings.TrimPrefix(line, "PHOTOPEA_EVENT:")), &ev) == nil && ev.Type == "wake_canvas" {
					if m.onWake != nil {
						go m.onWake()
					}
				}
				continue
			}
			if !sent && strings.HasPrefix(line, "PHOTOPEA_STUDIO_PORT=") {
				if p, pErr := strconv.Atoi(strings.TrimPrefix(line, "PHOTOPEA_STUDIO_PORT=")); pErr == nil && p > 0 {
					portCh <- p
					sent = true
				}
			}
		}
		if !sent {
			close(portCh)
		}
	}()

	deadline := time.NewTimer(12 * time.Second)
	defer deadline.Stop()

	var port int
	select {
	case p, ok := <-portCh:
		if !ok || p <= 0 {
			_ = cmd.Process.Kill()
			<-waitDone
			return PhotopeaStatus{ShimConfigured: shimCfg, ShimPath: shimPath, Error: "photopea daemon exited before reporting a port"}, fmt.Errorf("photopea daemon exited before reporting a port")
		}
		port = p
	case <-waitDone:
		return PhotopeaStatus{ShimConfigured: shimCfg, ShimPath: shimPath, Error: "photopea daemon exited unexpectedly"}, fmt.Errorf("photopea daemon exited unexpectedly")
	case <-deadline.C:
		_ = cmd.Process.Kill()
		<-waitDone
		return PhotopeaStatus{ShimConfigured: shimCfg, ShimPath: shimPath, Error: "Timed out waiting for photopea daemon"}, fmt.Errorf("photopea daemon startup timed out")
	case <-ctx.Done():
		_ = cmd.Process.Kill()
		<-waitDone
		return PhotopeaStatus{ShimConfigured: shimCfg, ShimPath: shimPath, Error: ctx.Err().Error()}, ctx.Err()
	}

	ticker := time.NewTicker(120 * time.Millisecond)
	defer ticker.Stop()
	h, ready := probePhotopeaHealth(port)
	for !ready {
		select {
		case <-waitDone:
			return PhotopeaStatus{ShimConfigured: shimCfg, ShimPath: shimPath, Error: "photopea daemon exited before health check"}, fmt.Errorf("photopea daemon exited before health check")
		case <-deadline.C:
			_ = cmd.Process.Kill()
			<-waitDone
			return PhotopeaStatus{ShimConfigured: shimCfg, ShimPath: shimPath, Error: "Timed out waiting for photopea /health"}, fmt.Errorf("photopea health check timed out")
		case <-ctx.Done():
			_ = cmd.Process.Kill()
			<-waitDone
			return PhotopeaStatus{ShimConfigured: shimCfg, ShimPath: shimPath, Error: ctx.Err().Error()}, ctx.Err()
		case <-ticker.C:
			h, ready = probePhotopeaHealth(port)
		}
	}

	m.cmd = cmd
	m.waitDone = waitDone
	m.activePort = port

	if m.daemonInfoPath != "" && cmd.Process != nil {
		info := photopeaDaemonInfo{
			Port:  port,
			URL:   fmt.Sprintf("http://127.0.0.1:%d", port),
			WSURL: fmt.Sprintf("ws://127.0.0.1:%d", port),
			PID:   cmd.Process.Pid,
		}
		if raw, mErr := json.MarshalIndent(info, "", "  "); mErr == nil {
			_ = store.WriteAtomic(m.daemonInfoPath, append(raw, '\n'))
		}
	}

	return PhotopeaStatus{
		Running:        true,
		CanvasReady:    h.Ready,
		Port:           port,
		URL:            fmt.Sprintf("http://127.0.0.1:%d", port),
		WSURL:          fmt.Sprintf("ws://127.0.0.1:%d", port),
		ShimConfigured: shimCfg,
		ShimPath:       shimPath,
	}, nil
}

// Stop terminates the persistent Photopea daemon cleanly and removes its discovery file.
func (m *PhotopeaManager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopLocked()
}

func (m *PhotopeaManager) stopLocked() {
	cmd := m.cmd
	waitDone := m.waitDone
	m.cmd = nil
	m.waitDone = nil
	m.activePort = 0
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
		if waitDone != nil {
			m.mu.Unlock()
			<-waitDone
			m.mu.Lock()
		}
	}
	if m.daemonInfoPath != "" {
		_ = os.Remove(m.daemonInfoPath)
	}
}

// EnsureDefaultMCPConfig updates ~/.gemini/config/mcp_config.json safely if photopea is configured.
func (m *PhotopeaManager) EnsureDefaultMCPConfig() (bool, error) {
	return m.EnsureMCPConfig(defaultMCPConfigPath())
}

// EnsureMCPConfig updates the given mcp_config.json so mcpServers.photopea points to photopea-shim.mjs,
// creating a one-time .bak backup and preserving all other MCP servers/settings.
func (m *PhotopeaManager) EnsureMCPConfig(mcpConfigPath string) (bool, error) {
	if strings.TrimSpace(mcpConfigPath) == "" {
		return false, nil
	}
	shimPath := m.findScript("photopea-shim.mjs")
	if shimPath == "" {
		return false, fmt.Errorf("studio-server/photopea-shim.mjs not found")
	}
	raw, err := os.ReadFile(mcpConfigPath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return false, err
	}
	servers, ok := root["mcpServers"].(map[string]any)
	if !ok {
		return false, nil
	}
	pp, ok := servers["photopea"].(map[string]any)
	if !ok {
		return false, nil
	}
	if isMCPServerEntryUsingShim(pp, shimPath) {
		return false, nil
	}
	// Only migrate entries that currently invoke photopea-mcp-server.
	if !isMCPServerEntryPhotopea(pp) {
		return false, nil
	}

	bakPath := mcpConfigPath + ".bak"
	if _, statErr := os.Stat(bakPath); os.IsNotExist(statErr) {
		_ = store.WriteAtomic(bakPath, raw)
	}

	servers["photopea"] = map[string]any{
		"command": "node",
		"args":    []string{shimPath},
	}
	root["mcpServers"] = servers
	updated, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return false, err
	}
	if err := store.WriteAtomic(mcpConfigPath, append(updated, '\n')); err != nil {
		return false, err
	}
	return true, nil
}

func isMCPConfigUsingShim(mcpConfigPath, shimPath string) bool {
	if mcpConfigPath == "" || shimPath == "" {
		return false
	}
	raw, err := os.ReadFile(mcpConfigPath)
	if err != nil {
		return false
	}
	var root map[string]any
	if json.Unmarshal(raw, &root) != nil {
		return false
	}
	servers, ok := root["mcpServers"].(map[string]any)
	if !ok {
		return false
	}
	pp, ok := servers["photopea"].(map[string]any)
	if !ok {
		return false
	}
	return isMCPServerEntryUsingShim(pp, shimPath)
}

func isMCPServerEntryUsingShim(pp map[string]any, shimPath string) bool {
	args, ok := pp["args"].([]any)
	if !ok || len(args) == 0 {
		return false
	}
	cleanShim := strings.ToLower(filepath.Clean(shimPath))
	for _, a := range args {
		if s, ok := a.(string); ok && strings.ToLower(filepath.Clean(s)) == cleanShim {
			return true
		}
	}
	return false
}

func isMCPServerEntryPhotopea(pp map[string]any) bool {
	if cmd, ok := pp["command"].(string); ok && strings.Contains(strings.ToLower(cmd), "photopea") {
		return true
	}
	if args, ok := pp["args"].([]any); ok {
		for _, a := range args {
			if s, ok := a.(string); ok && strings.Contains(strings.ToLower(s), "photopea") {
				return true
			}
		}
	}
	return false
}
