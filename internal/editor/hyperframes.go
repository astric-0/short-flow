package editor

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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
	waitDone     chan struct{}
	activeDir    string
	activePort   int
}

func probeStudioPort(port int) bool {
	if port <= 0 {
		return false
	}
	client := http.Client{Timeout: 1200 * time.Millisecond}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/projects", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode == http.StatusOK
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
	running := m.cmd != nil && m.activePort > 0 && (wsDir == "" || m.activeDir == wsDir) && probeStudioPort(m.activePort)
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

	if m.cmd != nil && m.activeDir == wsDir && m.activePort > 0 && probeStudioPort(m.activePort) {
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

	waitDone := make(chan struct{})
	go func() {
		defer close(waitDone)
		_ = cmd.Wait()
		m.mu.Lock()
		if m.cmd == cmd {
			m.cmd = nil
			m.waitDone = nil
			m.activeDir = ""
			m.activePort = 0
		}
		m.mu.Unlock()
	}()

	portCh := make(chan int, 1)
	go func() {
		sent := false
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			if sent {
				// Keep draining stdout so the child process pipe can never block.
				continue
			}
			line := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(line, "HF_STUDIO_PORT=") {
				if p, pErr := strconv.Atoi(strings.TrimPrefix(line, "HF_STUDIO_PORT=")); pErr == nil && p > 0 {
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
			return HyperFramesStatus{WorkspaceDir: wsDir, Detail: "studio-server exited before reporting a port"}, fmt.Errorf("studio-server exited before reporting a port")
		}
		port = p
	case <-waitDone:
		return HyperFramesStatus{WorkspaceDir: wsDir, Detail: "studio-server exited unexpectedly"}, fmt.Errorf("studio-server exited unexpectedly")
	case <-deadline.C:
		_ = cmd.Process.Kill()
		<-waitDone
		return HyperFramesStatus{WorkspaceDir: wsDir, Detail: "Timed out waiting for studio-server to start"}, fmt.Errorf("studio-server startup timed out")
	case <-ctx.Done():
		_ = cmd.Process.Kill()
		<-waitDone
		return HyperFramesStatus{WorkspaceDir: wsDir, Detail: ctx.Err().Error()}, ctx.Err()
	}

	// Wait until /api/projects actually responds 200 so <StudioApp /> never gets stuck on its splash screen.
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	ready := probeStudioPort(port)
	for !ready {
		select {
		case <-waitDone:
			return HyperFramesStatus{WorkspaceDir: wsDir, Detail: "studio-server exited before becoming ready"}, fmt.Errorf("studio-server exited before becoming ready")
		case <-deadline.C:
			_ = cmd.Process.Kill()
			<-waitDone
			return HyperFramesStatus{WorkspaceDir: wsDir, Detail: "Timed out waiting for studio-server /api/projects health check"}, fmt.Errorf("studio-server health check timed out")
		case <-ctx.Done():
			_ = cmd.Process.Kill()
			<-waitDone
			return HyperFramesStatus{WorkspaceDir: wsDir, Detail: ctx.Err().Error()}, ctx.Err()
		case <-ticker.C:
			ready = probeStudioPort(port)
		}
	}

	m.cmd = cmd
	m.waitDone = waitDone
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
}

// Stop terminates the running @hyperframes/studio-server sidecar cleanly.
func (m *StudioManager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopLocked()
}

func (m *StudioManager) stopLocked() {
	cmd := m.cmd
	waitDone := m.waitDone
	m.cmd = nil
	m.waitDone = nil
	m.activeDir = ""
	m.activePort = 0
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
		if waitDone != nil {
			m.mu.Unlock()
			<-waitDone
			m.mu.Lock()
		}
	}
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

// HFSyncCaption represents one optional caption overlay synced into HyperFrames index.html.
type HFSyncCaption struct {
	StartSec float64 `json:"startSec"`
	EndSec   float64 `json:"endSec"`
	Text     string  `json:"text"`
}

func resolveCanvasDims(format FormatMode) (int, int) {
	norm := NormalizeAspectRatio(string(format))
	parts := strings.Split(norm, ":")
	if len(parts) == 2 {
		w, errW := strconv.ParseFloat(parts[0], 64)
		h, errH := strconv.ParseFloat(parts[1], 64)
		if errW == nil && errH == nil && w > 0 && h > 0 {
			if w == h {
				return 1080, 1080
			}
			if h > w {
				cw := 1080
				ch := int(float64(cw)*h/w + 0.5)
				if ch%2 != 0 {
					ch++
				}
				return cw, ch
			}
			ch := 1080
			cw := int(float64(ch)*w/h + 0.5)
			if cw%2 != 0 {
				cw++
			}
			return cw, ch
		}
	}
	return 1080, 1920
}

func linkOrCopyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	if err := os.Link(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

// HFSyncOptions carries all deterministic inputs for zero-token Kinocut <-> HyperFrames sync.
type HFSyncOptions struct {
	DraftPath      string
	DraftVersion   int
	AssPath        string
	Notes          []Note
	CaptionsByClip map[string][]HFSyncCaption
}

var (
	assTagRe      = regexp.MustCompile(`\{[^}]*\}`)
	hfNoteDivRe   = regexp.MustCompile(`(?s)<div[^>]*data-sf-kind="note"[^>]*>.*?</div>`)
	hfAttrIDRe    = regexp.MustCompile(`data-sf-id="([^"]+)"`)
	hfAttrStartRe = regexp.MustCompile(`data-start="([^"]+)"`)
	hfInnerTextRe = regexp.MustCompile(`(?s)>([^<]*)</div>$`)
)

func parseASSTimestamp(raw string) (float64, bool) {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 3 {
		return 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	s, err3 := strconv.ParseFloat(parts[2], 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, false
	}
	return float64(h*3600+m*60) + s, true
}

// ParseASSDialogues extracts plain-text caption lines from an ASS/SSA subtitle file (zero tokens).
func ParseASSDialogues(assPath string) []HFSyncCaption {
	if strings.TrimSpace(assPath) == "" {
		return nil
	}
	raw, err := os.ReadFile(assPath)
	if err != nil {
		return nil
	}
	var out []HFSyncCaption
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "Dialogue:") {
			continue
		}
		fields := strings.SplitN(strings.TrimPrefix(line, "Dialogue:"), ",", 10)
		if len(fields) < 10 {
			continue
		}
		start, ok1 := parseASSTimestamp(fields[1])
		end, ok2 := parseASSTimestamp(fields[2])
		if !ok1 || !ok2 || end <= start {
			continue
		}
		text := assTagRe.ReplaceAllString(fields[9], "")
		text = strings.ReplaceAll(text, `\N`, " ")
		text = strings.ReplaceAll(text, `\n`, " ")
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		out = append(out, HFSyncCaption{StartSec: start, EndSec: end, Text: text})
	}
	return out
}

// FindWorkflowASSPath returns the first existing .ass subtitle file referenced by versions/v<N>.workflow.json.
func FindWorkflowASSPath(projectDir string, version int) string {
	if version <= 0 {
		version = 1
	}
	versionsDir := filepath.Join(projectDir, "versions")
	specPath := filepath.Join(versionsDir, fmt.Sprintf("v%d.workflow.json", version))
	raw, err := os.ReadFile(specPath)
	if err != nil {
		return ""
	}
	var spec struct {
		Sources map[string]struct {
			Path string `json:"path"`
		} `json:"sources"`
	}
	if json.Unmarshal(raw, &spec) != nil {
		return ""
	}
	for _, src := range spec.Sources {
		p := strings.TrimSpace(src.Path)
		if p == "" || !strings.EqualFold(filepath.Ext(p), ".ass") {
			continue
		}
		abs := p
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(versionsDir, filepath.FromSlash(p))
		}
		if st, sErr := os.Stat(abs); sErr == nil && !st.IsDir() {
			return abs
		}
	}
	return ""
}

// SyncHyperFramesClips preserves the original helper signature by delegating to SyncHyperFramesHybrid.
func SyncHyperFramesClips(projectDir string, p Project, captionsByClip map[string][]HFSyncCaption) (int, error) {
	return SyncHyperFramesHybrid(projectDir, p, HFSyncOptions{
		CaptionsByClip: captionsByClip,
		DraftVersion:   p.ActiveVersion,
	})
}

// SyncHyperFramesHybrid deterministically builds <projectDir>/cache/hf/index.html from the project's
// latest Kinocut draft (or raw clips), .ass/JSON captions, and timeline notes—using zero LLM tokens.
func SyncHyperFramesHybrid(projectDir string, p Project, opts HFSyncOptions) (int, error) {
	wsDir := HyperFramesDir(projectDir)
	mediaDir := filepath.Join(wsDir, "media")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		return 0, err
	}

	cw, ch := resolveCanvasDims(p.Format)
	var videoTags strings.Builder
	var captionTags strings.Builder
	var noteTags strings.Builder
	cursor := 0.0
	synced := 0

	// Estimate clip-sum duration so draft track has a sane length without spawning ffprobe.
	clipDurSum := 0.0
	for _, sc := range p.Scenes {
		for _, c := range sc.Clips {
			d := c.DurationSec
			if c.TrimEndSec > c.TrimStartSec && c.TrimEndSec > 0 {
				d = c.TrimEndSec - c.TrimStartSec
			}
			if d > 0 {
				clipDurSum += d
			}
		}
	}

	hasDraft := false
	if strings.TrimSpace(opts.DraftPath) != "" {
		if info, err := os.Stat(opts.DraftPath); err == nil && !info.IsDir() {
			ver := opts.DraftVersion
			if ver <= 0 {
				ver = p.ActiveVersion
			}
			if ver <= 0 {
				ver = 1
			}
			safeName := fmt.Sprintf("draft_v%d%s", ver, strings.ToLower(filepath.Ext(opts.DraftPath)))
			dst := filepath.Join(mediaDir, safeName)
			// Refresh hardlink/copy so updated re-renders always show the latest video bytes.
			if _, stErr := os.Stat(dst); stErr == nil {
				_ = os.Truncate(dst, 0)
			}
			in, oErr := os.Open(opts.DraftPath)
			if oErr == nil {
				out, cErr := os.Create(dst)
				if cErr == nil {
					_, _ = io.Copy(out, in)
					_ = out.Close()
					dur := clipDurSum
					if dur <= 0 {
						dur = 30.0
					}
					fmt.Fprintf(&videoTags,
						"      <video id=\"draft-v%d\" data-sf-kind=\"draft\" data-sf-id=\"v%d\" class=\"clip sf-video\" src=\"media/%s\" data-start=\"0.00\" data-duration=\"%.2f\" data-track-index=\"0\" data-has-audio=\"true\" playsinline></video>\n",
						ver, ver, html.EscapeString(safeName), dur,
					)
					cursor = dur
					synced = 1
					hasDraft = true
				}
				_ = in.Close()
			}
		}
	}

	if !hasDraft {
		for _, sc := range p.Scenes {
			for _, c := range sc.Clips {
				src := strings.TrimSpace(c.SourcePath)
				if src == "" {
					continue
				}
				if info, err := os.Stat(src); err != nil || info.IsDir() {
					continue
				}
				ext := filepath.Ext(src)
				if ext == "" {
					ext = ".mp4"
				}
				safeName := fmt.Sprintf("%02d_%s%s", synced+1, slugify(c.Label), strings.ToLower(ext))
				dst := filepath.Join(mediaDir, safeName)
				if err := linkOrCopyFile(src, dst); err != nil {
					return synced, fmt.Errorf("stage clip %q: %w", c.Label, err)
				}
				dur := c.DurationSec
				if c.TrimEndSec > c.TrimStartSec && c.TrimEndSec > 0 {
					dur = c.TrimEndSec - c.TrimStartSec
				}
				if dur <= 0 {
					dur = 5.0
				}
				fmt.Fprintf(&videoTags,
					"      <video id=\"clip-%d\" data-sf-kind=\"clip\" data-sf-id=\"%s\" class=\"clip sf-video\" src=\"media/%s\" data-start=\"%.2f\" data-duration=\"%.2f\" data-track-index=\"0\" data-has-audio=\"true\" playsinline></video>\n",
					synced+1, html.EscapeString(c.ID), html.EscapeString(safeName), cursor, dur,
				)
				for ci, ln := range opts.CaptionsByClip[c.ID] {
					text := strings.TrimSpace(ln.Text)
					if text == "" {
						continue
					}
					cStart := cursor + ln.StartSec
					cDur := ln.EndSec - ln.StartSec
					if cDur <= 0.1 {
						cDur = 1.5
					}
					if cStart < cursor+dur {
						if cStart+cDur > cursor+dur {
							cDur = (cursor + dur) - cStart
						}
						fmt.Fprintf(&captionTags,
							"      <div id=\"cap-%d-%d\" data-sf-kind=\"caption\" data-sf-id=\"%s-%d\" class=\"clip sf-caption\" data-start=\"%.2f\" data-duration=\"%.2f\" data-track-index=\"1\">%s</div>\n",
							synced+1, ci+1, html.EscapeString(c.ID), ci+1, cStart, cDur, html.EscapeString(text),
						)
					}
				}
				cursor += dur
				synced++
			}
		}
	}

	// If a Kinocut .ass subtitle file exists (or we are displaying a draft), populate track 1 from it.
	if assLines := ParseASSDialogues(opts.AssPath); len(assLines) > 0 {
		captionTags.Reset()
		for i, ln := range assLines {
			cDur := ln.EndSec - ln.StartSec
			if cDur <= 0.1 {
				cDur = 1.5
			}
			if ln.EndSec > cursor {
				cursor = ln.EndSec
			}
			fmt.Fprintf(&captionTags,
				"      <div id=\"ass-%d\" data-sf-kind=\"caption\" data-sf-id=\"ass-%d\" class=\"clip sf-caption\" data-start=\"%.2f\" data-duration=\"%.2f\" data-track-index=\"1\">%s</div>\n",
				i+1, i+1, ln.StartSec, cDur, html.EscapeString(ln.Text),
			)
		}
	}

	// Track 2: only intentional visual overlay notes (skip AI status/debug log notes).
	noteCount := 0
	for i, n := range opts.Notes {
		text := strings.TrimSpace(n.Text)
		if text == "" {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(n.Kind)) {
		case "overlay", "hook", "meme":
		default:
			continue
		}
		start := n.TimestampS
		if start < 0 {
			start = 0
		}
		if start+2.5 > cursor {
			cursor = start + 2.5
		}
		fmt.Fprintf(&noteTags,
			"      <div id=\"note-%d\" data-sf-kind=\"note\" data-sf-id=\"%s\" class=\"clip sf-note\" data-start=\"%.2f\" data-duration=\"2.50\" data-track-index=\"2\">%s</div>\n",
			i+1, html.EscapeString(n.ID), start, html.EscapeString(text),
		)
		noteCount++
	}

	if cursor <= 0 {
		cursor = 10.0
	}
	fontSize := 54
	if cw > ch {
		fontSize = 44
	}

	var doc strings.Builder
	fmt.Fprintf(&doc, `<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=%d, height=%d" />
    <script src="https://cdn.jsdelivr.net/npm/gsap@3.15.0/dist/gsap.min.js"></script>
    <style>
      * { margin: 0; padding: 0; box-sizing: border-box; }
      html, body { width: %dpx; height: %dpx; overflow: hidden; background: #000; font-family: system-ui, -apple-system, sans-serif; }
      #root { position: relative; width: 100%%; height: 100%%; background: #000; }
      .sf-video { position: absolute; inset: 0; width: 100%%; height: 100%%; object-fit: cover; }
      .sf-caption {
        position: absolute;
        left: 7%%; right: 7%%; bottom: 24%%;
        text-align: center;
        color: #fff;
        font-size: %dpx;
        font-weight: 800;
        line-height: 1.15;
        text-shadow: 0 3px 14px rgba(0,0,0,0.9), 0 0 3px #000;
        pointer-events: auto;
      }
      .sf-note {
        position: absolute;
        left: 8%%; right: 8%%; top: 10%%;
        text-align: center;
        color: #fde68a;
        background: rgba(15,23,42,0.72);
        border: 2px solid rgba(251,191,36,0.55);
        border-radius: 12px;
        padding: 10px 18px;
        font-size: %dpx;
        font-weight: 700;
        pointer-events: auto;
      }
      .sf-empty {
        position: absolute; inset: 0; display: flex; align-items: center; justify-content: center;
        color: rgba(255,255,255,0.6); font-size: 42px; font-weight: 600;
      }
    </style>
  </head>
  <body>
    <div id="root" data-composition-id="main" data-start="0" data-duration="%.2f" data-width="%d" data-height="%d">
`, cw, ch, cw, ch, fontSize, fontSize-18, cursor, cw, ch)
	if synced == 0 && noteCount == 0 {
		doc.WriteString("      <div id=\"title\" class=\"clip sf-empty\" data-start=\"0\" data-duration=\"10\" data-track-index=\"0\">Add clips or render Draft v1, then Sync</div>\n")
	} else {
		doc.WriteString(videoTags.String())
		doc.WriteString(captionTags.String())
		doc.WriteString(noteTags.String())
	}
	doc.WriteString(`    </div>
    <script>
      window.__timelines = window.__timelines || {};
      const tl = gsap.timeline({ paused: true });
      window.__timelines["main"] = tl;
      tl.seek(0);
    </script>
  </body>
</html>
`)
	indexPath := filepath.Join(wsDir, "index.html")
	if err := os.WriteFile(indexPath, []byte(doc.String()), 0o644); err != nil {
		return synced + noteCount, err
	}
	return synced + noteCount, nil
}

// PullHyperFramesNotes reads edited data-sf-kind="note" layers from cache/hf/index.html
// and merges text/timing updates back into existingNotes (zero LLM tokens).
func PullHyperFramesNotes(projectDir string, existingNotes []Note) ([]Note, int, error) {
	indexPath := filepath.Join(HyperFramesDir(projectDir), "index.html")
	raw, err := os.ReadFile(indexPath)
	if err != nil {
		return existingNotes, 0, err
	}
	idxByID := make(map[string]int, len(existingNotes))
	out := make([]Note, len(existingNotes))
	copy(out, existingNotes)
	for i, n := range out {
		idxByID[n.ID] = i
	}
	updated := 0
	for _, match := range hfNoteDivRe.FindAllString(string(raw), -1) {
		idM := hfAttrIDRe.FindStringSubmatch(match)
		if len(idM) < 2 {
			continue
		}
		i, ok := idxByID[idM[1]]
		if !ok {
			continue
		}
		changed := false
		if txtM := hfInnerTextRe.FindStringSubmatch(match); len(txtM) >= 2 {
			nextText := strings.TrimSpace(html.UnescapeString(txtM[1]))
			if nextText != "" && nextText != out[i].Text {
				out[i].Text = nextText
				changed = true
			}
		}
		if stM := hfAttrStartRe.FindStringSubmatch(match); len(stM) >= 2 {
			if nextStart, pErr := strconv.ParseFloat(stM[1], 64); pErr == nil && nextStart >= 0 && nextStart != out[i].TimestampS {
				out[i].TimestampS = nextStart
				changed = true
			}
		}
		if changed {
			updated++
		}
	}
	return out, updated, nil
}

