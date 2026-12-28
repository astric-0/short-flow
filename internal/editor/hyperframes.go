package editor

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"math"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"short-flow/internal/clips"
	studioserver "short-flow/studio-server"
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
	baseDir      string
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

// SetBaseDir configures ShortFlow's local app-data directory so standalone builds extract studio-server automatically.
func (m *StudioManager) SetBaseDir(baseDir string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.baseDir = strings.TrimSpace(baseDir)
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
	if m.baseDir != "" {
		if dir, err := studioserver.EnsureExtracted(m.baseDir); err == nil {
			p := filepath.Join(dir, "server.mjs")
			if _, stErr := os.Stat(p); stErr == nil {
				return p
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
		return HyperFramesStatus{WorkspaceDir: wsDir, Detail: "Node.js not found on PATH. Install Node.js LTS from https://nodejs.org."}, err
	}
	script := m.findServerScript()
	if script == "" {
		return HyperFramesStatus{WorkspaceDir: wsDir, Detail: "studio-server/server.mjs not found"}, fmt.Errorf("studio-server/server.mjs not found")
	}
	scriptDir := filepath.Dir(script)
	if err := studioserver.EnsureInstalled(ctx, scriptDir, applyHideWindow); err != nil {
		return HyperFramesStatus{WorkspaceDir: wsDir, Command: nodeBin, Detail: err.Error()}, err
	}

	cmd := exec.Command(nodeBin, script)
	cmd.Dir = scriptDir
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
	stderrTail := studioserver.NewTailWriter(4096, os.Stderr)
	cmd.Stderr = stderrTail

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
			msg := "studio-server exited before reporting a port"
			if detail := stderrTail.String(); detail != "" {
				msg += ": " + detail
			}
			return HyperFramesStatus{WorkspaceDir: wsDir, Detail: msg}, fmt.Errorf("%s", msg)
		}
		port = p
	case <-waitDone:
		msg := "studio-server exited unexpectedly"
		if detail := stderrTail.String(); detail != "" {
			msg += ": " + detail
		}
		return HyperFramesStatus{WorkspaceDir: wsDir, Detail: msg}, fmt.Errorf("%s", msg)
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
	var localCandidates []string
	if cwd, err := os.Getwd(); err == nil {
		localCandidates = append(localCandidates,
			filepath.Join(cwd, "studio-server", "node_modules", ".bin", "hyperframes.cmd"),
			filepath.Join(cwd, "studio-server", "node_modules", ".bin", "hyperframes"),
			filepath.Join(cwd, "node_modules", ".bin", "hyperframes.cmd"),
			filepath.Join(cwd, "node_modules", ".bin", "hyperframes"),
		)
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		localCandidates = append(localCandidates,
			filepath.Join(exeDir, "studio-server", "node_modules", ".bin", "hyperframes.cmd"),
			filepath.Join(exeDir, "studio-server", "node_modules", ".bin", "hyperframes"),
		)
	}
	for _, cand := range localCandidates {
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand, nil, nil
		}
	}
	for _, bin := range []string{"hyperframes.cmd", "hyperframes"} {
		if p, err := exec.LookPath(bin); err == nil {
			return p, nil, nil
		}
	}
	for _, npxBin := range []string{"npx.cmd", "npx"} {
		if p, err := exec.LookPath(npxBin); err == nil {
			return p, []string{"--yes", "hyperframes"}, nil
		}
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
	args := append(append([]string{}, baseArgs...), "render", "--output", outputPath, "--gpu")
	return runHidden(ctx, wsDir, bin, args...)
}

// HFSyncCaption represents one optional caption overlay synced into HyperFrames index.html.
type HFSyncCaption struct {
	StartSec  float64            `json:"startSec"`
	EndSec    float64            `json:"endSec"`
	Text      string             `json:"text"`
	Words     []clips.WordTiming `json:"words,omitempty"`
	Effect    string             `json:"effect,omitempty"`
	Placement string             `json:"placement,omitempty"`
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
	DraftPath         string
	DraftVersion      int
	Track0DurationSec float64
	TimingOffsetMs    int
	WorkflowPath      string
	AssPath           string
	Scope             *EditScope
	Notes             []Note
	CaptionsByClip    map[string][]HFSyncCaption
	BGM               *BGMConfig
	ClipIntels        []*ClipIntel
	VaultAssets       []VaultAsset
	CacheDir          string
	FFmpegPath        string
	FFprobePath       string
}

// WorkflowHasBurnIn reports whether a Kinocut workflow JSON contains a burn_in step (legacy captions).
func WorkflowHasBurnIn(workflowPath string) bool {
	if strings.TrimSpace(workflowPath) == "" {
		return false
	}
	raw, err := os.ReadFile(workflowPath)
	if err != nil {
		return false
	}
	var spec struct {
		Steps []struct {
			Op string `json:"op"`
		} `json:"steps"`
	}
	if json.Unmarshal(raw, &spec) != nil {
		return false
	}
	for _, st := range spec.Steps {
		if strings.EqualFold(strings.TrimSpace(st.Op), "burn_in") {
			return true
		}
	}
	return false
}

// ExtractWorkflowAppliedCuts reads cut/remove_ranges steps from a Kinocut workflow JSON.
func ExtractWorkflowAppliedCuts(workflowPath string) []TimeRange {
	if strings.TrimSpace(workflowPath) == "" {
		return nil
	}
	raw, err := os.ReadFile(workflowPath)
	if err != nil {
		return nil
	}
	var spec struct {
		Steps []struct {
			Op     string         `json:"op"`
			Params map[string]any `json:"params"`
		} `json:"steps"`
	}
	if json.Unmarshal(raw, &spec) != nil {
		return nil
	}
	var cuts []TimeRange
	for _, st := range spec.Steps {
		op := strings.ToLower(strings.TrimSpace(st.Op))
		if op == "trim" {
			if s, ok := st.Params["start"].(float64); ok && s > 0 {
				cuts = append(cuts, TimeRange{StartSec: 0, EndSec: s, DurationSec: s})
			}
			continue
		}
		if op != "cut" && op != "remove_ranges" && op != "trim_cuts" {
			continue
		}
		if ranges, ok := st.Params["ranges"].([]any); ok {
			for _, r := range ranges {
				if rm, ok := r.(map[string]any); ok {
					s, _ := rm["start"].(float64)
					e, _ := rm["end"].(float64)
					if e > s {
						cuts = append(cuts, TimeRange{StartSec: s, EndSec: e, DurationSec: e - s})
					}
				}
			}
		}
	}
	return coalesceTimeRanges(cuts, 0.01)
}

// MapTimeRangeThroughCuts maps an arbitrary [startSec, endSec] range through applied cut ranges.
func MapTimeRangeThroughCuts(startSec, endSec float64, cuts []TimeRange) (float64, float64, bool) {
	if len(cuts) == 0 {
		return startSec, endSec, true
	}
	mergedCuts := coalesceTimeRanges(cuts, 0.01)
	shiftPoint := func(t float64) (float64, bool) {
		removed := 0.0
		for _, c := range mergedCuts {
			if t <= c.StartSec {
				break
			}
			if t >= c.EndSec {
				removed += c.EndSec - c.StartSec
			} else {
				return math.Max(0, c.StartSec-removed), true
			}
		}
		return math.Max(0, t-removed), false
	}
	s, sInCut := shiftPoint(startSec)
	e, eInCut := shiftPoint(endSec)
	if sInCut && eInCut && e <= s+0.05 {
		return 0, 0, false
	}
	if e <= s+0.08 {
		return 0, 0, false
	}
	return math.Round(s*100) / 100, math.Round(e*100) / 100, true
}

// MapCaptionsToAppliedCuts maps raw clip-timeline captions (and Words[]) through actual applied cut ranges.
func MapCaptionsToAppliedCuts(lines []HFSyncCaption, cuts []TimeRange) []HFSyncCaption {
	if len(lines) == 0 || len(cuts) == 0 {
		return lines
	}
	out := make([]HFSyncCaption, 0, len(lines))
	for _, ln := range lines {
		s, e, ok := MapTimeRangeThroughCuts(ln.StartSec, ln.EndSec, cuts)
		if !ok {
			continue
		}
		var mappedWords []clips.WordTiming
		for _, w := range ln.Words {
			ws, we, wok := MapTimeRangeThroughCuts(w.StartSec, w.EndSec, cuts)
			if !wok {
				continue
			}
			mappedWords = append(mappedWords, clips.WordTiming{
				Word:       w.Word,
				StartSec:   ws,
				EndSec:     we,
				Confidence: w.Confidence,
			})
		}
		out = append(out, HFSyncCaption{
			StartSec:  s,
			EndSec:    e,
			Text:      ln.Text,
			Words:     mappedWords,
			Effect:    ln.Effect,
			Placement: ln.Placement,
		})
	}
	return out
}

func nudgeCommentToSpeechGap(start, dur float64, denseSpeech []TimeRange) float64 {
	if len(denseSpeech) == 0 {
		return start
	}
	overlaps := func(candStart float64) bool {
		if candStart < 0 {
			return true
		}
		candEnd := candStart + math.Min(dur, 1.2)
		for _, sp := range denseSpeech {
			if sp.EndSec > candStart+0.05 && sp.StartSec < candEnd-0.05 {
				return true
			}
		}
		return false
	}
	if !overlaps(start) {
		return start
	}
	for _, off := range []float64{0.3, -0.3, 0.6, -0.6} {
		if cand := start + off; cand >= 0 && !overlaps(cand) {
			return math.Round(cand*100) / 100
		}
	}
	return start
}

var countdownSeqRe = regexp.MustCompile(`(?i)\b(?:3|three)\b[\s,.!]+\b(?:2|two)\b[\s,.!]+\b(?:1|one)\b`)

func hasRepeatedLetterRun(s string, minRun int) bool {
	var prev rune
	run := 0
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' {
			if r == prev {
				run++
				if run >= minRun {
					return true
				}
			} else {
				prev = r
				run = 1
			}
		} else {
			prev = 0
			run = 0
		}
	}
	return false
}

// DetectAutoCaptionEffect deterministically detects dramatic kinetic effects when Effect is empty.
// An explicit Effect (including "standard") bypasses auto-detection.
func DetectAutoCaptionEffect(text string) string {
	clean := strings.TrimSpace(text)
	if clean == "" {
		return ""
	}
	if countdownSeqRe.MatchString(clean) {
		return "countdown"
	}
	// Count repeated normalized words (>= 3 letters)
	counts := map[string]int{}
	for _, raw := range strings.Fields(strings.ToLower(clean)) {
		tok := strings.Trim(raw, ".,!?;:\"'()-")
		if len(tok) >= 3 {
			counts[tok]++
			if counts[tok] >= 3 {
				return "repeat_scatter"
			}
		}
	}
	if len([]rune(clean)) <= 22 && (hasRepeatedLetterRun(clean, 3) || strings.Contains(clean, "?!") || (clean == strings.ToUpper(clean) && strings.Contains(clean, "!"))) {
		return "scream_escalate"
	}
	return ""
}

func isCountdownToken(word string) bool {
	tok := strings.Trim(strings.ToLower(strings.TrimSpace(word)), ".,!?;:\"'()-")
	switch tok {
	case "3", "2", "1", "three", "two", "one", "go":
		return true
	}
	return false
}

func captionWordsNeedSync(text string, words []clips.WordTiming) bool {
	fields := strings.Fields(strings.TrimSpace(text))
	if len(fields) == 0 || len(words) == 0 {
		return false
	}
	if len(words) != len(fields) {
		return true
	}
	for i, f := range fields {
		if strings.TrimSpace(words[i].Word) != f {
			return true
		}
	}
	return false
}

func emitKineticCaptionHTML(
	id string,
	ln HFSyncCaption,
	captionTags, gsapTweens *strings.Builder,
) {
	dur := ln.EndSec - ln.StartSec
	if dur <= 0.1 {
		dur = 1.5
	}
	if len(ln.Words) > 0 && captionWordsNeedSync(ln.Text, ln.Words) {
		ln.Words = clips.RemapWordTimingsToText(ln.Text, ln.StartSec, ln.StartSec+dur, 1.0, ln.Words)
	}
	placeCls := "sf-cap-lower-center"
	switch strings.ToLower(strings.TrimSpace(ln.Placement)) {
	case "lower-left":
		placeCls = "sf-cap-lower-left"
	case "lower-right":
		placeCls = "sf-cap-lower-right"
	}
	eff := strings.ToLower(strings.TrimSpace(ln.Effect))
	if eff == "" {
		eff = DetectAutoCaptionEffect(ln.Text)
	}
	switch eff {
	case "countdown":
		words := ln.Words
		if len(words) == 0 {
			words = clips.InterpolateWordTimings(ln.Text, ln.StartSec, ln.StartSec+dur, 1.0)
		}
		var inner strings.Builder
		for wi, w := range words {
			wid := fmt.Sprintf("%s-w-%d", id, wi)
			popScale := 1.08
			if isCountdownToken(w.Word) {
				popScale = 1.24
			}
			fmt.Fprintf(&inner, `<span id="%s" class="sf-word">%s</span> `, wid, html.EscapeString(w.Word))
			outAt := w.EndSec
			if outAt <= w.StartSec {
				outAt = w.StartSec + 0.25
			}
			if wi+1 < len(words) && words[wi+1].StartSec > w.StartSec+0.02 {
				outAt = words[wi+1].StartSec
			}
			fmt.Fprintf(gsapTweens,
				"      gsap.set(\"#%s\", { opacity: 0, scale: 0.65, color: \"#ffffff\" });\n"+
					"      tl.fromTo(\"#%s\", { opacity: 0, scale: 0.65, color: \"#ffffff\" }, { opacity: 1, scale: %.2f, color: \"#ffe14d\", duration: 0.14, ease: \"back.out(2)\", immediateRender: false }, %.2f);\n"+
					"      tl.to(\"#%s\", { scale: 1.00, color: \"#ffffff\", duration: 0.10, immediateRender: false }, %.2f);\n",
				wid, wid, popScale, w.StartSec, wid, outAt,
			)
		}
		fmt.Fprintf(captionTags,
			"      <div id=\"%s\" data-sf-kind=\"caption\" data-sf-id=\"%s\" class=\"clip sf-caption %s\" data-start=\"%.2f\" data-duration=\"%.2f\" data-track-index=\"1\">%s</div>\n",
			id, id, placeCls, ln.StartSec, dur, strings.TrimSpace(inner.String()),
		)
	case "repeat_scatter":
		words := ln.Words
		if len(words) == 0 {
			words = clips.InterpolateWordTimings(ln.Text, ln.StartSec, ln.StartSec+dur, 1.0)
		}
		leftStops := []int{8, 18, 28, 36, 14, 30}
		bottomStops := []int{20, 28, 23, 30, 19, 26}
		tilts := []int{-5, 4, -3, 5, -4, 3}
		var inner strings.Builder
		for wi, w := range words {
			wid := fmt.Sprintf("%s-r-%d", id, wi)
			lPct := leftStops[wi%len(leftStops)]
			bPct := bottomStops[wi%len(bottomStops)]
			rot := tilts[wi%len(tilts)]
			fmt.Fprintf(&inner, `<span id="%s" class="sf-scatter-word" style="left: %d%%; bottom: %d%%;">%s</span>`,
				wid, lPct, bPct, html.EscapeString(w.Word))
			outAt := w.EndSec + 0.08
			if wi+1 < len(words) && words[wi+1].StartSec > w.StartSec+0.06 {
				outAt = words[wi+1].StartSec
			}
			fmt.Fprintf(gsapTweens,
				"      gsap.set(\"#%s\", { opacity: 0, scale: 0.7, rotation: %d, color: \"#ffffff\" });\n"+
					"      tl.fromTo(\"#%s\", { opacity: 0, scale: 0.7, rotation: %d, color: \"#ffffff\" }, { opacity: 1, scale: 1.12, rotation: %d, color: \"#ffe14d\", duration: 0.12, ease: \"back.out(2)\", immediateRender: false }, %.2f);\n"+
					"      tl.to(\"#%s\", { opacity: 0, scale: 0.88, rotation: %d, color: \"#ffffff\", duration: 0.09, immediateRender: false }, %.2f);\n",
				wid, rot, wid, rot, rot, w.StartSec, wid, rot, outAt,
			)
		}
		fmt.Fprintf(captionTags,
			"      <div id=\"%s\" data-sf-kind=\"caption\" data-sf-id=\"%s\" class=\"clip sf-caption sf-scatter-wrap\" data-start=\"%.2f\" data-duration=\"%.2f\" data-track-index=\"1\">%s</div>\n",
			id, id, ln.StartSec, dur, inner.String(),
		)
	case "scream_escalate":
		runes := []rune(ln.Text)
		if len(runes) == 0 {
			return
		}
		var inner strings.Builder
		step := dur / float64(len(runes))
		if step > 0.09 {
			step = 0.09
		}
		for ci, r := range runes {
			if r == ' ' {
				inner.WriteString(" ")
				continue
			}
			cid := fmt.Sprintf("%s-c-%d", id, ci)
			frac := float64(ci) / float64(maxInt(1, len(runes)-1))
			targetScale := 0.85 + frac*0.53
			jitterY := -4.0
			if ci%2 == 1 {
				jitterY = 4.0
			}
			tAt := ln.StartSec + float64(ci)*step
			outAt := math.Min(ln.StartSec+dur, tAt+0.18)
			fmt.Fprintf(&inner, `<span id="%s" class="sf-char">%s</span>`, cid, html.EscapeString(string(r)))
			fmt.Fprintf(gsapTweens,
				"      gsap.set(\"#%s\", { opacity: 0, scale: 0.6, color: \"#ffffff\" });\n"+
					"      tl.fromTo(\"#%s\", { opacity: 0, scale: 0.6, y: %.1f, color: \"#ffffff\" }, { opacity: 1, scale: %.2f, y: 0, color: \"#ffe14d\", duration: 0.12, ease: \"back.out(1.8)\", immediateRender: false }, %.2f);\n"+
					"      tl.to(\"#%s\", { color: \"#ffffff\", duration: 0.08, immediateRender: false }, %.2f);\n",
				cid, cid, jitterY, targetScale, tAt, cid, outAt,
			)
		}
		fmt.Fprintf(captionTags,
			"      <div id=\"%s\" data-sf-kind=\"caption\" data-sf-id=\"%s\" class=\"clip sf-caption %s\" data-start=\"%.2f\" data-duration=\"%.2f\" data-track-index=\"1\">%s</div>\n",
			id, id, placeCls, ln.StartSec, dur, inner.String(),
		)
	case "slam":
		words := ln.Words
		if len(words) == 0 {
			words = clips.InterpolateWordTimings(ln.Text, ln.StartSec, ln.StartSec+dur, 1.0)
		}
		sid := id + "-s"
		var inner strings.Builder
		for wi, w := range words {
			wid := fmt.Sprintf("%s-w-%d", id, wi)
			fmt.Fprintf(&inner, `<span id="%s" class="sf-word">%s</span> `, wid, html.EscapeString(w.Word))
			outAt := w.EndSec
			if outAt <= w.StartSec {
				outAt = w.StartSec + 0.25
			}
			fmt.Fprintf(gsapTweens,
				"      tl.to(\"#%s\", { color: \"#ffe14d\", scale: 1.08, duration: 0.08, immediateRender: false }, %.2f);\n"+
					"      tl.to(\"#%s\", { color: \"#ffffff\", scale: 1.00, duration: 0.08, immediateRender: false }, %.2f);\n",
				wid, w.StartSec, wid, outAt,
			)
		}
		fmt.Fprintf(captionTags,
			"      <div id=\"%s\" data-sf-kind=\"caption\" data-sf-id=\"%s\" class=\"clip sf-caption %s\" data-start=\"%.2f\" data-duration=\"%.2f\" data-track-index=\"1\"><span id=\"%s\" class=\"sf-word sf-slam-pill\">%s</span></div>\n",
			id, id, placeCls, ln.StartSec, dur, sid, strings.TrimSpace(inner.String()),
		)
		fmt.Fprintf(gsapTweens,
			"      tl.fromTo(\"#%s\", { scale: 1.38, opacity: 0 }, { scale: 1, opacity: 1, duration: 0.16, ease: \"back.out(2.2)\", immediateRender: false }, %.2f);\n",
			sid, ln.StartSec,
		)
	case "whisper":
		sid := id + "-s"
		fmt.Fprintf(captionTags,
			"      <div id=\"%s\" data-sf-kind=\"caption\" data-sf-id=\"%s\" class=\"clip sf-caption %s\" data-start=\"%.2f\" data-duration=\"%.2f\" data-track-index=\"1\"><span id=\"%s\" class=\"sf-word sf-whisper\">%s</span></div>\n",
			id, id, placeCls, ln.StartSec, dur, sid, html.EscapeString(ln.Text),
		)
		fmt.Fprintf(gsapTweens,
			"      tl.fromTo(\"#%s\", { opacity: 0, scale: 0.94 }, { opacity: 0.78, scale: 0.94, duration: 0.20, immediateRender: false }, %.2f);\n",
			sid, ln.StartSec,
		)
	default:
		words := ln.Words
		if len(words) == 0 {
			words = clips.InterpolateWordTimings(ln.Text, ln.StartSec, ln.StartSec+dur, 1.0)
		}
		if len(words) > 0 {
			var inner strings.Builder
			for wi, w := range words {
				wid := fmt.Sprintf("%s-w-%d", id, wi)
				fmt.Fprintf(&inner, `<span id="%s" class="sf-word">%s</span> `, wid, html.EscapeString(w.Word))
				outAt := w.EndSec
				if outAt <= w.StartSec {
					outAt = w.StartSec + 0.25
				}
				fmt.Fprintf(gsapTweens,
					"      tl.to(\"#%s\", { color: \"#ffe14d\", duration: 0.06, immediateRender: false }, %.2f);\n"+
						"      tl.to(\"#%s\", { color: \"#ffffff\", duration: 0.08, immediateRender: false }, %.2f);\n",
					wid, w.StartSec, wid, outAt,
				)
			}
			fmt.Fprintf(captionTags,
				"      <div id=\"%s\" data-sf-kind=\"caption\" data-sf-id=\"%s\" class=\"clip sf-caption %s\" data-start=\"%.2f\" data-duration=\"%.2f\" data-track-index=\"1\">%s</div>\n",
				id, id, placeCls, ln.StartSec, dur, strings.TrimSpace(inner.String()),
			)
		} else {
			fmt.Fprintf(captionTags,
				"      <div id=\"%s\" data-sf-kind=\"caption\" data-sf-id=\"%s\" class=\"clip sf-caption %s\" data-start=\"%.2f\" data-duration=\"%.2f\" data-track-index=\"1\">%s</div>\n",
				id, id, placeCls, ln.StartSec, dur, html.EscapeString(ln.Text),
			)
		}
	}
}

var (
	assTagRe        = regexp.MustCompile(`\{[^}]*\}`)
	hfNoteDivRe     = regexp.MustCompile(`(?s)<div[^>]*data-sf-kind="(note|comment)"[^>]*>.*?</div>`)
	hfAttrKindRe    = regexp.MustCompile(`data-sf-kind="([^"]+)"`)
	hfAttrIDRe      = regexp.MustCompile(`data-sf-id="([^"]+)"`)
	hfAttrStartRe   = regexp.MustCompile(`data-start="([^"]+)"`)
	hfInnerHTMLRe   = regexp.MustCompile(`(?s)^<div[^>]*>(.*)</div>$`)
	hfCommentSpanRe = regexp.MustCompile(`(?is)<span[^>]*class="[^"]*sf-comment-hl[^"]*"[^>]*>(.*?)</span>`)
	hfHTMLTagRe     = regexp.MustCompile(`<[^>]+>`)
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
// latest Kinocut draft (or raw clips), .ass/JSON captions, visual/SFX cues, and GSAP zooms—using zero LLM tokens.
func SyncHyperFramesHybrid(projectDir string, p Project, opts HFSyncOptions) (int, error) {
	wsDir := HyperFramesDir(projectDir)
	mediaDir := filepath.Join(wsDir, "media")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		return 0, err
	}

	cw, ch := resolveCanvasDims(p.Format)
	isPortrait := ch > cw
	fontSize := 54
	if !isPortrait {
		fontSize = 44
	}
	var videoTags strings.Builder
	var captionTags strings.Builder
	var overlayTags strings.Builder
	var sfxTags strings.Builder
	var bgmTags strings.Builder
	var noteTags strings.Builder
	var gsapZooms strings.Builder
	cursor := 0.0
	synced := 0

	cutoutCacheDir := strings.TrimSpace(opts.CacheDir)
	if cutoutCacheDir == "" {
		cutoutCacheDir = filepath.Join(projectDir, "cache")
	}
	var denseSpeech []TimeRange
	for _, lines := range opts.CaptionsByClip {
		for _, ln := range lines {
			if len(strings.Fields(ln.Text)) >= 4 && ln.EndSec > ln.StartSec {
				denseSpeech = append(denseSpeech, TimeRange{StartSec: ln.StartSec, EndSec: ln.EndSec, DurationSec: ln.EndSec - ln.StartSec})
			}
		}
	}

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

	// Pre-scan active cues so we know audible full-screen cutaway windows (for Track 0 ducking),
	// applied Kinocut cuts, contact-sheet overview for comment clutter avoidance, and pop animations.
	scope := p.EffectiveScope()
	if opts.Scope != nil {
		scope = *opts.Scope
	}
	ver := opts.DraftVersion
	if ver <= 0 {
		ver = p.ActiveVersion
	}
	if ver <= 0 {
		ver = 1
	}
	specPath := strings.TrimSpace(opts.WorkflowPath)
	if specPath == "" {
		specPath = filepath.Join(projectDir, "versions", fmt.Sprintf("v%d.workflow.json", ver))
	}
	if !scope.Cuts {
		opts.DraftPath = ""
		specPath = ""
	}
	hasRawDraftFile := false
	if strings.TrimSpace(opts.DraftPath) != "" {
		if info, sErr := os.Stat(opts.DraftPath); sErr == nil && !info.IsDir() {
			hasRawDraftFile = true
		}
	}
	// Determine true Track 0 duration (prefer real ffprobe duration / Track0DurationSec over stale project.json DurationSec)
	realDur := opts.Track0DurationSec
	if hasRawDraftFile && realDur <= 0 && strings.TrimSpace(opts.FFprobePath) != "" {
		if meta, mErr := ProbeClipMeta(context.Background(), clips.ToolPaths{FFprobe: opts.FFprobePath}, opts.DraftPath); mErr == nil && meta.DurationSec > 0.1 {
			realDur = meta.DurationSec
		}
	}
	var appliedCuts []TimeRange
	if hasRawDraftFile {
		appliedCuts = ExtractWorkflowAppliedCuts(specPath)
		if len(appliedCuts) > 0 && len(denseSpeech) > 0 {
			mappedDense := make([]TimeRange, 0, len(denseSpeech))
			for _, ds := range denseSpeech {
				if ms, me, kept := MapTimeRangeThroughCuts(ds.StartSec, ds.EndSec, appliedCuts); kept && me > ms {
					mappedDense = append(mappedDense, TimeRange{StartSec: ms, EndSec: me, DurationSec: me - ms})
				}
			}
			denseSpeech = mappedDense
		}
	}

	var overviewSheet *ContactSheet
	for _, ci := range opts.ClipIntels {
		if ci != nil && len(ci.ContactSheets) > 0 {
			overviewSheet = &ci.ContactSheets[0]
			break
		}
	}
	if overviewSheet == nil {
		for _, sc := range p.Scenes {
			for _, c := range sc.Clips {
				if ci, lErr := LoadClipIntel(projectDir, c.ID); lErr == nil && len(ci.ContactSheets) > 0 {
					overviewSheet = &ci.ContactSheets[0]
					break
				}
			}
			if overviewSheet != nil {
				break
			}
		}
	}

	type duckWindow struct {
		start float64
		end   float64
	}
	type popTarget struct {
		selector  string
		start     float64
		dur       float64
		rotation  float64
		scaleFrom float64
	}
	type visualBox struct {
		start float64
		end   float64
		rect  SlotRect
	}
	var duckWindows []duckWindow
	var zoomCues []Note
	var popTargets []popTarget
	var visualBoxes []visualBox
	var prevCommentSlot TopCommentSlot
	prevCommentEnd := -1.0
	prevCommentNormText := ""
	commentIdx := 0
	activeCueFiles := make(map[string]bool)
	cueCount := 0

	for i, n := range opts.Notes {
		if !scope.AllowsNote(n) {
			continue
		}
		kind := strings.ToLower(strings.TrimSpace(n.Kind))
		start := n.TimestampS
		if start < 0 {
			start = 0
		}
		dur := n.DurationSec
		if dur <= 0 {
			dur = DefaultCueDuration(kind)
		}
		if hasRawDraftFile && len(appliedCuts) > 0 {
			ms, me, kept := MapTimeRangeThroughCuts(start, start+dur, appliedCuts)
			if !kept {
				continue
			}
			start = ms
			dur = math.Max(0.2, me-ms)
		}
		if realDur > 0 {
			if start >= realDur-0.05 {
				continue
			}
			if start+dur > realDur {
				dur = math.Max(0.1, realDur-start)
			}
		}

		if kind == "zoom" {
			nCopy := n
			nCopy.TimestampS = start
			nCopy.DurationSec = dur
			if nCopy.ZoomScale < 1.05 {
				nCopy.ZoomScale = 1.18
			}
			if nCopy.ZoomScale > 1.45 {
				nCopy.ZoomScale = 1.45
			}
			zoomCues = append(zoomCues, nCopy)
			cueCount++
			continue
		}

		assetPath := strings.TrimSpace(n.AssetPath)
		if assetPath != "" {
			info, stErr := os.Stat(assetPath)
			if stErr != nil || info.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(assetPath))
			safeCueName := fmt.Sprintf("cue_%s_%s%s", slugify(n.ID), slugify(strings.TrimSuffix(filepath.Base(assetPath), ext)), ext)
			dst := filepath.Join(mediaDir, safeCueName)
			if lErr := linkOrCopyFile(assetPath, dst); lErr != nil {
				continue
			}
			activeCueFiles[safeCueName] = true
			if start+dur > cursor {
				cursor = start + dur
			}

			if kind == "sfx" || ext == ".mp3" || ext == ".wav" || ext == ".ogg" || ext == ".m4a" {
				vol := n.Volume
				if vol <= 0 || vol > 1 {
					vol = 0.85
				}
				fmt.Fprintf(&sfxTags,
					"      <audio id=\"sfx-%d\" data-sf-kind=\"sfx\" data-cue-id=\"%s\" class=\"clip\" src=\"media/%s\" data-start=\"%.2f\" data-duration=\"%.2f\" data-track-index=\"3\" data-volume=\"%.2f\" data-fade-in=\"0.03\" data-fade-out=\"0.08\"></audio>\n",
					i+1, html.EscapeString(n.ID), html.EscapeString(safeCueName), start, dur, vol,
				)
				cueCount++
				continue
			}

			placement := NormalizePlacement(n.Placement, kind)
			posClass := "sf-pos-" + placement
			scalePct := n.ScalePct
			if scalePct <= 0 {
				scalePct = 100
			} else if scalePct < 40 {
				scalePct = 40
			} else if scalePct > 160 {
				scalePct = 160
			}
			overlayStyle := ""
			if placement != "full" && scalePct != 100 {
				r := OverlaySlotRect(placement, scalePct)
				wPct := (r.X1 - r.X0) * 100.0
				hPct := (r.Y1 - r.Y0) * 100.0
				overlayStyle = fmt.Sprintf(` style="max-width: %.1f%%; max-height: %.1f%%;"`, wPct, hPct)
			}
			vbRect := OverlaySlotRect(placement, scalePct)
			if ext == ".gif" {
				if n.RemoveBG {
					if cutPath, isNative, cErr := EnsureGIFCutout(context.Background(), opts.FFmpegPath, assetPath, cutoutCacheDir); cErr == nil && cutPath != "" {
						cutExt := strings.ToLower(filepath.Ext(cutPath))
						if cutExt == ".webm" {
							webmName := fmt.Sprintf("cue_%s_%s_cut.webm", slugify(n.ID), slugify(strings.TrimSuffix(filepath.Base(assetPath), ext)))
							if lErr := linkOrCopyFile(cutPath, filepath.Join(mediaDir, webmName)); lErr == nil {
								activeCueFiles[webmName] = true
								fmt.Fprintf(&overlayTags,
									"      <video id=\"cue-%d\" data-sf-kind=\"gif\" data-cue-id=\"%s\" class=\"clip sf-overlay sf-cutout %s\"%s src=\"media/%s\" data-start=\"%.2f\" data-duration=\"%.2f\" data-track-index=\"2\" loop muted playsinline></video>\n",
									i+1, html.EscapeString(n.ID), posClass, overlayStyle, html.EscapeString(webmName), start, dur,
								)
								visualBoxes = append(visualBoxes, visualBox{start: start, end: start + dur, rect: vbRect})
								popTargets = append(popTargets, popTarget{selector: fmt.Sprintf("#cue-%d", i+1), start: start, dur: dur})
								cueCount++
								continue
							}
						} else if isNative {
							posClass += " sf-cutout"
						}
					}
				}
				fmt.Fprintf(&overlayTags,
					"      <img id=\"cue-%d\" data-sf-kind=\"gif\" data-cue-id=\"%s\" class=\"clip sf-overlay %s\"%s src=\"media/%s\" data-start=\"%.2f\" data-duration=\"%.2f\" data-track-index=\"2\" />\n",
					i+1, html.EscapeString(n.ID), posClass, overlayStyle, html.EscapeString(safeCueName), start, dur,
				)
				visualBoxes = append(visualBoxes, visualBox{start: start, end: start + dur, rect: vbRect})
				popTargets = append(popTargets, popTarget{selector: fmt.Sprintf("#cue-%d", i+1), start: start, dur: dur})
				cueCount++
				continue
			}
			if ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".webp" {
				fmt.Fprintf(&overlayTags,
					"      <img id=\"cue-%d\" data-sf-kind=\"overlay\" data-cue-id=\"%s\" class=\"clip sf-overlay %s\"%s src=\"media/%s\" data-start=\"%.2f\" data-duration=\"%.2f\" data-track-index=\"2\" />\n",
					i+1, html.EscapeString(n.ID), posClass, overlayStyle, html.EscapeString(safeCueName), start, dur,
				)
				visualBoxes = append(visualBoxes, visualBox{start: start, end: start + dur, rect: vbRect})
				popTargets = append(popTargets, popTarget{selector: fmt.Sprintf("#cue-%d", i+1), start: start, dur: dur})
				cueCount++
				continue
			}
			if ext == ".mp4" || ext == ".webm" || ext == ".mov" {
				isMuted := placement != "full"
				if n.Muted != nil {
					isMuted = *n.Muted
				}
				audioAttrs := `muted data-has-audio="false"`
				if !isMuted {
					vol := n.Volume
					if vol <= 0 || vol > 1 {
						vol = 0.9
					}
					audioAttrs = fmt.Sprintf(`data-has-audio="true" data-volume="%.2f"`, vol)
					if placement == "full" {
						duckWindows = append(duckWindows, duckWindow{start: start, end: start + dur})
					}
				}
				fmt.Fprintf(&overlayTags,
					"      <video id=\"cue-%d\" data-sf-kind=\"cutaway\" data-cue-id=\"%s\" class=\"clip sf-overlay %s\"%s src=\"media/%s\" data-start=\"%.2f\" data-duration=\"%.2f\" data-track-index=\"2\" %s playsinline></video>\n",
					i+1, html.EscapeString(n.ID), posClass, overlayStyle, html.EscapeString(safeCueName), start, dur, audioAttrs,
				)
				if placement != "full" {
					visualBoxes = append(visualBoxes, visualBox{start: start, end: start + dur, rect: vbRect})
				}
				popTargets = append(popTargets, popTarget{selector: fmt.Sprintf("#cue-%d", i+1), start: start, dur: dur})
				cueCount++
				continue
			}
		}

		// Text-only note fallback (exclude internal editing instructions like "hook", "cut", "feedback").
		text := strings.TrimSpace(n.Text)
		if text == "" {
			continue
		}
		switch kind {
		case "comment":
			if n.DurationSec <= 0 {
				wc := len(strings.Fields(text))
				dur = math.Max(2.6, math.Min(4.4, 1.4+0.34*float64(wc)))
			}
			start = nudgeCommentToSpeechGap(start, dur, denseSpeech)
			normComment := strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(text, "*", "")), " "))
			isUserComment := strings.EqualFold(strings.TrimSpace(n.Author), "user") || strings.EqualFold(strings.TrimSpace(n.Origin), "user")
			if start < prevCommentEnd {
				if !isUserComment && normComment != "" && normComment == prevCommentNormText && start+dur <= prevCommentEnd+0.2 {
					continue // drop only near-identical overlapping AI duplicate comment
				}
				start = math.Round((prevCommentEnd+0.08)*100) / 100
				if realDur > 0 && start >= realDur-0.1 {
					continue
				}
				if realDur > 0 && start+dur > realDur {
					dur = math.Max(0.2, realDur-start)
				}
			}
			prevCommentEnd = start + dur
			prevCommentNormText = normComment
			if start+dur > cursor {
				cursor = start + dur
			}
			var activeRects []SlotRect
			for _, vb := range visualBoxes {
				if vb.end > start && vb.start < start+dur {
					activeRects = append(activeRects, vb.rect)
				}
			}
			slot := PickCommentSlotRect(n.Placement, overviewSheet, start, activeRects, prevCommentSlot, commentIdx)
			rot := CommentRotationDeg(slot, commentIdx)
			prevCommentSlot = slot
			commentIdx++
			visualBoxes = append(visualBoxes, visualBox{start: start, end: start + dur, rect: TopSlotRect(slot)})
			formattedHTML := FormatEditorCommentHTML(text)
			commentEff := strings.ToLower(strings.TrimSpace(n.Effect))
			effCls := ""
			if commentEff == "whisper" {
				effCls = " sf-whisper"
			}
			commentScale := n.ScalePct
			if commentScale <= 0 {
				commentScale = 100
			} else if commentScale < 40 {
				commentScale = 40
			} else if commentScale > 160 {
				commentScale = 160
			}
			commentStyle := ""
			if commentScale != 100 {
				baseFS := float64(fontSize - 14)
				baseMaxW := 44.0
				if slot == SlotCenterTop {
					baseMaxW = 68.0
				}
				commentStyle = fmt.Sprintf(` style="font-size: %.1fpx; max-width: %.1f%%;"`, baseFS*float64(commentScale)/100.0, math.Min(86.0, baseMaxW*float64(commentScale)/100.0))
			}
			fmt.Fprintf(&noteTags,
				"      <div id=\"comment-%d\" data-sf-kind=\"comment\" data-sf-id=\"%s\" class=\"clip sf-comment sf-comment-%s%s\"%s data-start=\"%.2f\" data-duration=\"%.2f\" data-track-index=\"2\">%s</div>\n",
				i+1, html.EscapeString(n.ID), slot, effCls, commentStyle, start, dur, formattedHTML,
			)
			commentScaleFrom := 0.72
			if commentEff == "slam" {
				commentScaleFrom = 1.38
			}
			popTargets = append(popTargets, popTarget{selector: fmt.Sprintf("#comment-%d", i+1), start: start, dur: dur, rotation: rot, scaleFrom: commentScaleFrom})
			cueCount++
			continue
		case "overlay", "meme":
		default:
			continue
		}
		if start+dur > cursor {
			cursor = start + dur
		}
		noteScale := n.ScalePct
		if noteScale <= 0 {
			noteScale = 100
		} else if noteScale < 40 {
			noteScale = 40
		} else if noteScale > 160 {
			noteScale = 160
		}
		noteStyle := ""
		if noteScale != 100 {
			noteStyle = fmt.Sprintf(` style="font-size: %.1fpx;"`, float64(fontSize-18)*float64(noteScale)/100.0)
		}
		fmt.Fprintf(&noteTags,
			"      <div id=\"note-%d\" data-sf-kind=\"note\" data-sf-id=\"%s\" class=\"clip sf-note\"%s data-start=\"%.2f\" data-duration=\"%.2f\" data-track-index=\"2\">%s</div>\n",
			i+1, html.EscapeString(n.ID), noteStyle, start, dur, html.EscapeString(text),
		)
		cueCount++
	}

	// Prune stale cue_* files in cache/hf/media/ no longer referenced by active cues.
	if entries, rErr := os.ReadDir(mediaDir); rErr == nil {
		for _, ent := range entries {
			if !ent.IsDir() && strings.HasPrefix(ent.Name(), "cue_") && !activeCueFiles[ent.Name()] {
				_ = os.Remove(filepath.Join(mediaDir, ent.Name()))
			}
		}
	}

	buildAutomationAttr := func(clipStart, clipDur float64) string {
		var pts []map[string]any
		clipEnd := clipStart + clipDur
		for _, dw := range duckWindows {
			if dw.end <= clipStart || dw.start >= clipEnd {
				continue
			}
			relS := dw.start - clipStart
			relE := dw.end - clipStart
			if relS < 0 {
				relS = 0
			}
			if relE > clipDur {
				relE = clipDur
			}
			if relE <= relS {
				continue
			}
			if len(pts) == 0 {
				pts = append(pts, map[string]any{"t": 0.0, "v": 1.0})
			}
			if relS > 0.05 {
				pts = append(pts, map[string]any{"t": relS - 0.05, "v": 1.0})
			}
			pts = append(pts, map[string]any{"t": relS, "v": 0.08})
			pts = append(pts, map[string]any{"t": relE, "v": 0.08})
			if relE+0.05 <= clipDur {
				pts = append(pts, map[string]any{"t": relE + 0.05, "v": 1.0})
			}
		}
		if len(pts) == 0 {
			return ""
		}
		raw, err := json.Marshal(map[string]any{
			"version": 1,
			"lanes": []map[string]any{{
				"target": "volume",
				"points": pts,
			}},
		})
		if err != nil {
			return ""
		}
		return fmt.Sprintf(` data-automation='%s'`, html.EscapeString(string(raw)))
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
			// Refresh copy so updated re-renders always show the latest video bytes.
			if _, stErr := os.Stat(dst); stErr == nil {
				_ = os.Truncate(dst, 0)
			}
			in, oErr := os.Open(opts.DraftPath)
			if oErr == nil {
				out, cErr := os.Create(dst)
				if cErr == nil {
					_, _ = io.Copy(out, in)
					_ = out.Close()
					dur := realDur
					if dur <= 0 {
						dur = clipDurSum
					}
					if dur <= 0 {
						dur = 30.0
					}
					realDur = dur
					cursor = dur
					autoAttr := buildAutomationAttr(0, dur)
					fmt.Fprintf(&videoTags,
						"        <video id=\"draft-v%d\" data-sf-kind=\"draft\" data-sf-id=\"v%d\" class=\"clip sf-video\" src=\"media/%s\" data-start=\"0.00\" data-duration=\"%.2f\" data-track-index=\"0\" data-has-audio=\"true\"%s playsinline></video>\n",
						ver, ver, html.EscapeString(safeName), dur, autoAttr,
					)
					synced = 1
					hasDraft = true
				}
				_ = in.Close()
			}
		}
	}

	if !hasDraft {
		clipCursor := 0.0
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
				mediaStartAttr := ""
				if c.TrimStartSec > 0 {
					mediaStartAttr = fmt.Sprintf(` data-media-start="%.2f"`, c.TrimStartSec)
				}
				autoAttr := buildAutomationAttr(clipCursor, dur)
				fmt.Fprintf(&videoTags,
					"        <video id=\"clip-%d\" data-sf-kind=\"clip\" data-sf-id=\"%s\" class=\"clip sf-video\" src=\"media/%s\" data-start=\"%.2f\" data-duration=\"%.2f\"%s data-track-index=\"0\" data-has-audio=\"true\"%s playsinline></video>\n",
					synced+1, html.EscapeString(c.ID), html.EscapeString(safeName), clipCursor, dur, mediaStartAttr, autoAttr,
				)
				if scope.Captions {
					for ci, ln := range opts.CaptionsByClip[c.ID] {
						text := clips.StripCaptionMetaTags(ln.Text)
						if text == "" {
							continue
						}
						relS := ln.StartSec - c.TrimStartSec
						relE := ln.EndSec - c.TrimStartSec
						if relE <= 0 || relS >= dur {
							continue
						}
						if relS < 0 {
							relS = 0
						}
						if relE > dur {
							relE = dur
						}
						cStart := clipCursor + relS
						cDur := relE - relS
						if cDur <= 0.1 {
							cDur = 0.1
						}
						var shiftedWords []clips.WordTiming
						for _, w := range ln.Words {
							ws := w.StartSec - c.TrimStartSec
							we := w.EndSec - c.TrimStartSec
							if we <= 0 || ws >= dur {
								continue
							}
							if ws < 0 {
								ws = 0
							}
							if we > dur {
								we = dur
							}
							shiftedWords = append(shiftedWords, clips.WordTiming{
								Word:       w.Word,
								StartSec:   clipCursor + ws,
								EndSec:     clipCursor + we,
								Confidence: w.Confidence,
							})
						}
						emitKineticCaptionHTML(
							fmt.Sprintf("cap-%d-%d", synced+1, ci+1),
							HFSyncCaption{
								StartSec:  cStart,
								EndSec:    cStart + cDur,
								Text:      text,
								Words:     shiftedWords,
								Effect:    ln.Effect,
								Placement: ln.Placement,
							},
							&captionTags, &gsapZooms,
						)
					}
				}
				clipCursor += dur
				if clipCursor > cursor {
					cursor = clipCursor
				}
				synced++
			}
		}
	}

	// Track 1 captions when using Kinocut draft:
	// - If legacy workflow has op="burn_in", skip Track 1 to prevent double captions.
	// - Otherwise prefer .ass if present, else map captions/<clipId>.json through applied workflow cuts.
	if scope.Captions && hasDraft {
		ver := opts.DraftVersion
		if ver <= 0 {
			ver = p.ActiveVersion
		}
		if ver <= 0 {
			ver = 1
		}
		specPath := strings.TrimSpace(opts.WorkflowPath)
		if specPath == "" {
			specPath = filepath.Join(projectDir, "versions", fmt.Sprintf("v%d.workflow.json", ver))
		}
		if WorkflowHasBurnIn(specPath) {
			captionTags.Reset()
		} else if assLines := ParseASSDialogues(opts.AssPath); len(assLines) > 0 {
			captionTags.Reset()
			for i, ln := range assLines {
				cleanTxt := clips.StripCaptionMetaTags(ln.Text)
				if cleanTxt == "" {
					continue
				}
				cDur := ln.EndSec - ln.StartSec
				if cDur <= 0.1 {
					cDur = 1.5
				}
				if ln.EndSec > cursor {
					cursor = ln.EndSec
				}
				fmt.Fprintf(&captionTags,
					"      <div id=\"ass-%d\" data-sf-kind=\"caption\" data-sf-id=\"ass-%d\" class=\"clip sf-caption\" data-start=\"%.2f\" data-duration=\"%.2f\" data-track-index=\"1\">%s</div>\n",
					i+1, i+1, ln.StartSec, cDur, html.EscapeString(cleanTxt),
				)
			}
		} else {
			var rawLines []HFSyncCaption
			cOff := 0.0
			for _, sc := range p.Scenes {
				for _, c := range sc.Clips {
					d := c.DurationSec
					if c.TrimEndSec > c.TrimStartSec && c.TrimEndSec > 0 {
						d = c.TrimEndSec - c.TrimStartSec
					}
					if d <= 0 {
						continue
					}
					for _, ln := range opts.CaptionsByClip[c.ID] {
						cleanTxt := clips.StripCaptionMetaTags(ln.Text)
						if cleanTxt == "" {
							continue
						}
						s := ln.StartSec - c.TrimStartSec
						e := ln.EndSec - c.TrimStartSec
						if e > 0 && s < d {
							var shiftedWords []clips.WordTiming
							for _, w := range ln.Words {
								ws := w.StartSec - c.TrimStartSec
								we := w.EndSec - c.TrimStartSec
								if we > 0 && ws < d {
									shiftedWords = append(shiftedWords, clips.WordTiming{
										Word:       w.Word,
										StartSec:   cOff + math.Max(0, ws),
										EndSec:     cOff + math.Min(d, we),
										Confidence: w.Confidence,
									})
								}
							}
							rawLines = append(rawLines, HFSyncCaption{
								StartSec:  cOff + math.Max(0, s),
								EndSec:    cOff + math.Min(d, e),
								Text:      cleanTxt,
								Words:     shiftedWords,
								Effect:    ln.Effect,
								Placement: ln.Placement,
							})
						}
					}
					cOff += d
				}
			}
			mapped := MapCaptionsToAppliedCuts(rawLines, ExtractWorkflowAppliedCuts(specPath))
			if len(mapped) > 0 {
				captionTags.Reset()
				for i, ln := range mapped {
					if realDur > 0 {
						if ln.StartSec >= realDur-0.05 {
							continue
						}
						if ln.EndSec > realDur {
							ln.EndSec = realDur
						}
						var clampedWords []clips.WordTiming
						for _, w := range ln.Words {
							if w.StartSec >= realDur-0.05 {
								continue
							}
							if w.EndSec > realDur {
								w.EndSec = realDur
							}
							clampedWords = append(clampedWords, w)
						}
						ln.Words = clampedWords
					}
					if opts.TimingOffsetMs != 0 {
						offSec := float64(opts.TimingOffsetMs) / 1000.0
						ln.StartSec = math.Max(0, ln.StartSec+offSec)
						ln.EndSec = math.Max(ln.StartSec+0.1, ln.EndSec+offSec)
						for wi := range ln.Words {
							ln.Words[wi].StartSec = math.Max(0, ln.Words[wi].StartSec+offSec)
							ln.Words[wi].EndSec = math.Max(ln.Words[wi].StartSec+0.02, ln.Words[wi].EndSec+offSec)
						}
					}
					emitKineticCaptionHTML(fmt.Sprintf("cap-d-%d", i+1), ln, &captionTags, &gsapZooms)
				}
			}
		}
	}

	if realDur > 0 {
		cursor = realDur
	}
	if cursor <= 0 {
		cursor = 10.0
	}

	// Track 4: Dynamic BGM (<audio data-sf-kind="bgm" data-track-index="4">) with speech ducking,
	// cutaway/punchline cutouts, quiet-intro offset, and crossfaded tiling.
	activeBGMFiles := map[string]bool{}
	var bgmCfg BGMConfig
	if opts.BGM != nil {
		bgmCfg = *opts.BGM
	} else if rawBGM, rErr := os.ReadFile(filepath.Join(projectDir, "bgm.json")); rErr == nil {
		_ = json.Unmarshal(rawBGM, &bgmCfg)
	}
	if scope.BGM && bgmCfg.Enabled {
		// Build merged timeline-space ClipIntel from opts.ClipIntels or cached intel/<clipId>.json.
		intelMap := map[string]*ClipIntel{}
		for _, ci := range opts.ClipIntels {
			if ci != nil && ci.ClipID != "" {
				intelMap[ci.ClipID] = ci
			}
		}
		mergedIntel := &ClipIntel{}
		tOff := 0.0
		for _, sc := range p.Scenes {
			for _, c := range sc.Clips {
				dur := c.DurationSec
				if c.TrimEndSec > c.TrimStartSec && c.TrimEndSec > 0 {
					dur = c.TrimEndSec - c.TrimStartSec
				}
				if dur <= 0 {
					continue
				}
				ci := intelMap[c.ID]
				if ci == nil {
					if loaded, lErr := LoadClipIntel(projectDir, c.ID); lErr == nil {
						ci = loaded
					}
				}
				if ci != nil {
					trimS := c.TrimStartSec
					for _, seg := range ci.Segments {
						s := seg.StartSec - trimS
						e := seg.EndSec - trimS
						if e > 0 && s < dur {
							mergedIntel.Segments = append(mergedIntel.Segments, IntelSegment{
								StartSec: tOff + math.Max(0, s),
								EndSec:   tOff + math.Min(dur, e),
								Text:     seg.Text,
							})
						}
					}
					for _, sil := range ci.Silences {
						s := sil.StartSec - trimS
						e := sil.EndSec - trimS
						if e > 0 && s < dur {
							mergedIntel.Silences = append(mergedIntel.Silences, TimeRange{
								StartSec: tOff + math.Max(0, s),
								EndSec:   tOff + math.Min(dur, e),
							})
						}
					}
				}
				tOff += dur
			}
		}
		if hasRawDraftFile && len(appliedCuts) > 0 {
			mappedSegs := make([]IntelSegment, 0, len(mergedIntel.Segments))
			for _, seg := range mergedIntel.Segments {
				if ms, me, kept := MapTimeRangeThroughCuts(seg.StartSec, seg.EndSec, appliedCuts); kept && me > ms {
					seg.StartSec = ms
					seg.EndSec = me
					mappedSegs = append(mappedSegs, seg)
				}
			}
			mergedIntel.Segments = mappedSegs
			mappedSils := make([]TimeRange, 0, len(mergedIntel.Silences))
			for _, sil := range mergedIntel.Silences {
				if ms, me, kept := MapTimeRangeThroughCuts(sil.StartSec, sil.EndSec, appliedCuts); kept && me > ms {
					mappedSils = append(mappedSils, TimeRange{StartSec: ms, EndSec: me, DurationSec: me - ms})
				}
			}
			mergedIntel.Silences = mappedSils
		}

		acts := bgmCfg.Segments
		if len(acts) == 0 && strings.TrimSpace(bgmCfg.Path) != "" {
			acts = []BGMSegment{{
				StartSec:       0,
				EndSec:         cursor,
				Path:           bgmCfg.Path,
				Name:           bgmCfg.Name,
				VolumeDB:       bgmCfg.VolumeDB,
				StartOffsetSec: bgmCfg.StartOffsetSec,
			}}
		}
		for actIdx, act := range acts {
			actPath := strings.TrimSpace(act.Path)
			if actPath == "" {
				continue
			}
			info, stErr := os.Stat(actPath)
			if stErr != nil || info.IsDir() {
				continue
			}
			actStart := math.Max(0, act.StartSec)
			actEnd := act.EndSec
			if actEnd <= actStart {
				actEnd = cursor
			}
			if realDur > 0 && actEnd > realDur {
				actEnd = realDur
			}
			if actEnd <= actStart {
				continue
			}
			ext := strings.ToLower(filepath.Ext(actPath))
			if ext == "" {
				ext = ".mp3"
			}
			safeBGMName := fmt.Sprintf("bgm_%d_%s%s", actIdx+1, slugify(strings.TrimSuffix(filepath.Base(actPath), ext)), ext)
			dst := filepath.Join(mediaDir, safeBGMName)
			if lErr := linkOrCopyFile(actPath, dst); lErr != nil {
				continue
			}
			activeBGMFiles[safeBGMName] = true

			volDB := act.VolumeDB
			if volDB == 0 {
				volDB = bgmCfg.VolumeDB
			}
			if volDB == 0 {
				volDB = -18
			}
			volGain := math.Pow(10, volDB/20.0)
			if volGain < 0.001 {
				volGain = 0.001
			} else if volGain > 2.0 {
				volGain = 2.0
			}

			_, trackDur := DetectBGMIntroOffset(context.Background(), "", opts.FFprobePath, actPath)
			env := BuildBGMEnvelope(actStart, actEnd, mergedIntel, opts.Notes, bgmCfg.DuckDepthDB, bgmCfg.AutoDuckEnabled(), bgmCfg.CutOnPunchlineEnabled())
			tiles := PlanBGMTiles(actStart, actEnd, trackDur, act.StartOffsetSec)
			for tileIdx, tile := range tiles {
				tileEnv := SliceAutomationEnvelope(env, tile.StartSec-actStart, tile.DurationSec)
				autoAttr := ""
				if enc := EncodeHFAutomationJSON(tileEnv); enc != "" {
					autoAttr = fmt.Sprintf(` data-automation="%s"`, html.EscapeString(enc))
				}
				fmt.Fprintf(&bgmTags,
					"      <audio id=\"bgm-%d-%d\" data-sf-kind=\"bgm\" data-track-index=\"4\" class=\"clip\" src=\"media/%s\" data-start=\"%.2f\" data-duration=\"%.2f\" data-media-start=\"%.2f\" data-volume=\"%.6f\" data-fade-in=\"%.2f\" data-fade-out=\"%.2f\"%s></audio>\n",
					actIdx+1, tileIdx+1, html.EscapeString(safeBGMName), tile.StartSec, tile.DurationSec, tile.MediaStartSec, volGain, tile.FadeInSec, tile.FadeOutSec, autoAttr,
				)
			}
		}
	}
	// Prune stale bgm_* files in cache/hf/media/ no longer referenced by active BGM.
	if entries, rErr := os.ReadDir(mediaDir); rErr == nil {
		for _, ent := range entries {
			if !ent.IsDir() && strings.HasPrefix(ent.Name(), "bgm_") && !activeBGMFiles[ent.Name()] {
				_ = os.Remove(filepath.Join(mediaDir, ent.Name()))
			}
		}
	}

	topClear := "6%"
	rightClear := "5%"
	leftClear := "5%"
	captionBottom := "10%"
	if isPortrait {
		topClear = "12%"
		rightClear = "16%"
		leftClear = "6%"
		captionBottom = "24%"
	}

	// Build paused GSAP punch-in zoom tweens + pop-in/out tweens for GIFs/overlays/comments.
	lastZoomEnd := -1.0
	for _, z := range zoomCues {
		if z.TimestampS < lastZoomEnd {
			continue
		}
		zEnd := z.TimestampS + z.DurationSec
		fmt.Fprintf(&gsapZooms,
			"      tl.fromTo(\"#sf-camera\", { scale: 1 }, { scale: %.2f, duration: 0.22, ease: \"power2.out\" }, %.2f);\n"+
				"      tl.fromTo(\"#sf-camera\", { scale: %.2f }, { scale: 1, duration: 0.22, ease: \"power2.inOut\" }, %.2f);\n",
			z.ZoomScale, z.TimestampS, z.ZoomScale, zEnd,
		)
		lastZoomEnd = zEnd + 0.25
	}
	for _, pt := range popTargets {
		popOut := math.Max(pt.start+0.18, pt.start+pt.dur-0.15)
		scaleFrom := pt.scaleFrom
		if scaleFrom <= 0 {
			scaleFrom = 0.72
		}
		if pt.start > 0 {
			fmt.Fprintf(&gsapZooms, "      gsap.set(%q, { opacity: 0 });\n", pt.selector)
		}
		fmt.Fprintf(&gsapZooms,
			"      tl.fromTo(%q, { scale: %.2f, opacity: 0, rotation: %.2f }, { scale: 1, opacity: 1, rotation: %.2f, duration: 0.18, ease: \"back.out(1.7)\", immediateRender: false }, %.2f);\n"+
				"      tl.to(%q, { scale: 0.85, opacity: 0, rotation: %.2f, duration: 0.15, ease: \"power2.in\", immediateRender: false }, %.2f);\n",
			pt.selector, scaleFrom, pt.rotation, pt.rotation, pt.start, pt.selector, pt.rotation, popOut,
		)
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
      .sf-camera { position: absolute; inset: 0; width: 100%%; height: 100%%; overflow: hidden; transform-origin: center center; }
      .sf-video { position: absolute; inset: 0; width: 100%%; height: 100%%; object-fit: cover; }
      .sf-overlay { position: absolute; object-fit: contain; pointer-events: auto; z-index: 20; border-radius: 16px; border: 2px solid rgba(255,255,255,0.22); box-shadow: 0 12px 32px rgba(0,0,0,0.55); }
      .sf-cutout { border: none !important; border-radius: 0 !important; box-shadow: none !important; filter: drop-shadow(0 3px 8px rgba(0,0,0,0.35)); }
      .sf-pos-top-left { top: %s; left: %s; max-width: 34%%; max-height: 28%%; }
      .sf-pos-top-right { top: %s; right: %s; max-width: 34%%; max-height: 28%%; }
      .sf-pos-center-top { top: %s; left: 50%%; transform: translateX(-50%%); max-width: 56%%; max-height: 30%%; }
      .sf-pos-full { inset: 0; width: 100%%; height: 100%%; object-fit: cover; border-radius: 0; border: none; box-shadow: none; z-index: 25; }
      .sf-caption {
        position: absolute;
        left: 7%%; right: 7%%; bottom: %s;
        text-align: center;
        color: #ffffff;
        font-size: %dpx;
        font-weight: 900;
        line-height: 1.15;
        -webkit-text-stroke: 3px #000000;
        paint-order: stroke fill;
        text-shadow: -2px -2px 0 #000, 2px -2px 0 #000, -2px 2px 0 #000, 2px 2px 0 #000, 0 4px 10px rgba(0,0,0,0.85);
        pointer-events: auto;
        z-index: 30;
      }
      .sf-cap-lower-center { left: 7%%; right: 7%%; text-align: center; }
      .sf-cap-lower-left { left: 6%%; right: 30%%; text-align: left; transform: rotate(-2.5deg); }
      .sf-cap-lower-right { left: 30%%; right: 6%%; text-align: right; transform: rotate(2.5deg); }
      .sf-word, .sf-char { display: inline-block; }
      .sf-kw-yellow { color: #ffe14d; }
      .sf-slam-pill { display: inline-block; color: #ffffff; background: transparent; border: none; }
      .sf-scatter-wrap { inset: 0; left: 0; right: 0; bottom: 0; pointer-events: none; }
      .sf-scatter-word { position: absolute; display: inline-block; font-weight: 900; max-width: 56%%; }
      .sf-whisper { font-style: italic; font-weight: 600; opacity: 0.78; }
      .sf-comment {
        position: absolute;
        text-align: center;
        color: #ffffff;
        background: transparent;
        border: none;
        box-shadow: none;
        font-size: %dpx;
        font-weight: 900;
        font-style: italic;
        line-height: 1.12;
        letter-spacing: 0.01em;
        -webkit-text-stroke: 3px #000000;
        paint-order: stroke fill;
        text-shadow: -2px -2px 0 #000, 2px -2px 0 #000, -2px 2px 0 #000, 2px 2px 0 #000, 0 4px 10px rgba(0,0,0,0.85);
        pointer-events: auto;
        z-index: 36;
        max-width: 44%%;
      }
      .sf-comment-hl { color: #ffe14d; }
      .sf-comment-top-left { top: 10%%; left: 6%%; text-align: left; }
      .sf-comment-center-top { top: 10%%; left: 50%%; transform: translateX(-50%%); max-width: 68%%; }
      .sf-comment-top-right { top: 10%%; right: 14%%; text-align: right; }
      .sf-comment-upper-mid-left { top: 41%%; left: 6%%; text-align: left; }
      .sf-comment-upper-mid-right { top: 41%%; right: 14%%; text-align: right; }
      .sf-note {
        position: absolute;
        left: 8%%; right: 8%%; top: %s;
        text-align: center;
        color: #fde68a;
        background: rgba(15,23,42,0.72);
        border: 2px solid rgba(251,191,36,0.55);
        border-radius: 12px;
        padding: 10px 18px;
        font-size: %dpx;
        font-weight: 700;
        pointer-events: auto;
        z-index: 35;
      }
      .sf-empty {
        position: absolute; inset: 0; display: flex; align-items: center; justify-content: center;
        color: rgba(255,255,255,0.6); font-size: 42px; font-weight: 600;
      }
    </style>
  </head>
  <body>
    <div id="root" data-composition-id="main" data-start="0" data-duration="%.2f" data-width="%d" data-height="%d">
`, cw, ch, cw, ch, topClear, leftClear, topClear, rightClear, topClear, captionBottom, fontSize, fontSize-14, topClear, fontSize-18, cursor, cw, ch)
	if synced == 0 && cueCount == 0 {
		doc.WriteString("      <div id=\"title\" class=\"clip sf-empty\" data-start=\"0\" data-duration=\"10\" data-track-index=\"0\">Add clips or render Draft v1, then Sync</div>\n")
	} else {
		doc.WriteString("      <div id=\"sf-camera\" class=\"sf-camera\">\n")
		doc.WriteString(videoTags.String())
		doc.WriteString("      </div>\n")
		doc.WriteString(captionTags.String())
		doc.WriteString(overlayTags.String())
		doc.WriteString(sfxTags.String())
		doc.WriteString(bgmTags.String())
		doc.WriteString(noteTags.String())
	}
	fmt.Fprintf(&doc, `    </div>
    <script>
      const tl = gsap.timeline({ paused: true });
%s      window.__timelines = window.__timelines || {};
      window.__timelines["main"] = tl;
      tl.seek(0);
    </script>
  </body>
</html>
`, gsapZooms.String())
	indexPath := filepath.Join(wsDir, "index.html")
	if err := os.WriteFile(indexPath, []byte(doc.String()), 0o644); err != nil {
		return synced + cueCount, err
	}
	return synced + cueCount, nil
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
		kind := "note"
		if km := hfAttrKindRe.FindStringSubmatch(match); len(km) >= 2 {
			kind = strings.ToLower(strings.TrimSpace(km[1]))
		}
		changed := false
		if txtM := hfInnerHTMLRe.FindStringSubmatch(match); len(txtM) >= 2 {
			inner := txtM[1]
			if kind == "comment" {
				inner = hfCommentSpanRe.ReplaceAllString(inner, "*$1*")
			}
			inner = hfHTMLTagRe.ReplaceAllString(inner, "")
			nextText := strings.TrimSpace(html.UnescapeString(inner))
			if kind == "comment" {
				// Unwrap outer parentheses added by FormatEditorCommentHTML when source didn't have them.
				trimmedOrig := strings.TrimSpace(out[i].Text)
				if !(strings.HasPrefix(trimmedOrig, "(") && strings.HasSuffix(trimmedOrig, ")")) &&
					strings.HasPrefix(nextText, "(") && strings.HasSuffix(nextText, ")") && len(nextText) >= 2 {
					nextText = strings.TrimSpace(nextText[1 : len(nextText)-1])
				}
			}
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

