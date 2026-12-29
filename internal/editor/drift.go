package editor

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	DriftRecommendedVersion = "0.9.4"
)

// DriftStatus describes local CutWire Drift availability and GPU H.264 encoder capabilities.
type DriftStatus struct {
	Installed      bool     `json:"installed"`
	BinaryPath     string   `json:"binaryPath,omitempty"`
	Source         string   `json:"source,omitempty"` // "settings" | "path" | "standard"
	Version        string   `json:"version,omitempty"`
	Codecs         []string `json:"codecs,omitempty"`
	PreferredCodec string   `json:"preferredCodec,omitempty"`
	Detail         string   `json:"detail,omitempty"`
}

// DriftOp represents a single tool operation inside Drift MCP apply().
type DriftOp struct {
	Tool string         `json:"tool"`
	Args map[string]any `json:"args"`
}

// DriftOpResult captures one item from apply().done.
type DriftOpResult struct {
	Tool   string          `json:"tool"`
	Result json.RawMessage `json:"result,omitempty"`
}

// DriftApplyResult mirrors the response envelope of Drift's apply tool.
type DriftApplyResult struct {
	OK           bool            `json:"ok"`
	Error        string          `json:"error,omitempty"`
	Detail       string          `json:"detail,omitempty"`
	Ignored      []string        `json:"ignored,omitempty"`
	Done         []DriftOpResult `json:"done,omitempty"`
	RolledBack   bool            `json:"rolled_back,omitempty"`
	RemovedClips []string        `json:"removed_clips,omitempty"`
}

var (
	driftProbeMu     sync.Mutex
	driftProbeCached DriftStatus
	driftProbeKey    string
	driftProbeAt     time.Time
)

// ResolveDriftBinary locates drift.exe from an optional settings override, PATH, or standard install locations.
func ResolveDriftBinary(overridePath string) (string, string) {
	if clean := strings.TrimSpace(overridePath); clean != "" {
		if st, err := os.Stat(clean); err == nil && !st.IsDir() {
			return filepath.Clean(clean), "settings"
		}
	}
	for _, cand := range []string{"drift.exe", "drift"} {
		if p, err := exec.LookPath(cand); err == nil && p != "" {
			return filepath.Clean(p), "path"
		}
	}
	var std []string
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		std = append(std, filepath.Join(pf, "Drift", "drift.exe"))
	} else {
		std = append(std, `C:\Program Files\Drift\drift.exe`)
	}
	if lad := os.Getenv("LOCALAPPDATA"); lad != "" {
		std = append(std, filepath.Join(lad, "Programs", "Drift", "drift.exe"))
	}
	if pf86 := os.Getenv("ProgramFiles(x86)"); pf86 != "" {
		std = append(std, filepath.Join(pf86, "Drift", "drift.exe"))
	}
	for _, p := range std {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return filepath.Clean(p), "standard"
		}
	}
	return "", ""
}

// DetectDrift probes Drift CLI/MCP availability and supported hardware codecs (cached per binary modtime).
func DetectDrift(ctx context.Context, overridePath string) DriftStatus {
	bin, src := ResolveDriftBinary(overridePath)
	if bin == "" {
		return DriftStatus{
			Installed: false,
			Detail:    "CutWire Drift not found. Install Drift (>= " + DriftRecommendedVersion + ") or set Drift Binary Path in Settings.",
		}
	}
	info, err := os.Stat(bin)
	if err != nil {
		return DriftStatus{
			Installed:  false,
			BinaryPath: bin,
			Source:     src,
			Detail:     fmt.Sprintf("Drift binary inaccessible: %v", err),
		}
	}
	cacheKey := fmt.Sprintf("%s|%d|%d", bin, info.Size(), info.ModTime().UnixNano())
	driftProbeMu.Lock()
	if driftProbeKey == cacheKey && time.Since(driftProbeAt) < 5*time.Minute && driftProbeCached.Installed {
		cached := driftProbeCached
		driftProbeMu.Unlock()
		return cached
	}
	driftProbeMu.Unlock()

	if ctx == nil {
		ctx = context.Background()
	}
	probeCtx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()

	client, err := StartDriftMCP(probeCtx, bin, "")
	if err != nil {
		return DriftStatus{
			Installed:  false,
			BinaryPath: bin,
			Source:     src,
			Detail:     fmt.Sprintf("Failed to launch headless Drift MCP: %v", err),
		}
	}
	defer client.Close()

	ver, err := client.Initialize(probeCtx)
	if err != nil {
		return DriftStatus{
			Installed:  false,
			BinaryPath: bin,
			Source:     src,
			Detail:     fmt.Sprintf("Drift MCP handshake failed: %v", err),
		}
	}

	codecs, pref := client.ListExportCodecs(probeCtx)
	st := DriftStatus{
		Installed:      true,
		BinaryPath:     bin,
		Source:         src,
		Version:        ver,
		Codecs:         codecs,
		PreferredCodec: pref,
		Detail:         fmt.Sprintf("Ready (%s · %s)", ver, pref),
	}

	driftProbeMu.Lock()
	driftProbeKey = cacheKey
	driftProbeAt = time.Now()
	driftProbeCached = st
	driftProbeMu.Unlock()
	return st
}

// OpenDriftProject opens a .drift project file in the interactive Drift desktop window.
func OpenDriftProject(binPath, driftFile string) error {
	if strings.TrimSpace(binPath) == "" {
		return errors.New("drift binary path is empty")
	}
	cleanFile := filepath.Clean(driftFile)
	if _, err := os.Stat(cleanFile); err != nil {
		return fmt.Errorf("drift project file missing: %w", err)
	}
	cmd := exec.Command(binPath, cleanFile)
	cmd.Dir = filepath.Dir(cleanFile)
	return cmd.Start()
}

// DriftVersionFile returns the canonical path versions/v<N>.drift for a ShortFlow project version.
func DriftVersionFile(projectDir string, version int) string {
	if version <= 0 {
		version = 1
	}
	return filepath.Join(projectDir, "versions", fmt.Sprintf("v%d.drift", version))
}

// DriftDraftOutPath returns the path for a rendered version draft MP4 under cache/.
func DriftDraftOutPath(projectDir string, version int, tsMilli int64) string {
	if version <= 0 {
		version = 1
	}
	return filepath.Join(projectDir, "cache", fmt.Sprintf("v%d_drift_draft_%d.mp4", version, tsMilli))
}

// PruneOldDriftDrafts removes stale v<N>_drift_draft_*.mp4 files while keeping keepPath.
func PruneOldDriftDrafts(projectDir string, version int, keepPath string) {
	if version <= 0 {
		version = 1
	}
	cacheDir := filepath.Join(projectDir, "cache")
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return
	}
	prefix := fmt.Sprintf("v%d_drift_draft_", version)
	cleanKeep := filepath.Clean(keepPath)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(strings.ToLower(name), ".mp4") {
			continue
		}
		full := filepath.Clean(filepath.Join(cacheDir, name))
		if keepPath != "" && strings.EqualFold(full, cleanKeep) {
			continue
		}
		_ = os.Remove(full)
	}
}

// ResolveDriftDraftPath returns the newest cache/v<N>_drift_draft_*.mp4 if present.
func ResolveDriftDraftPath(projectDir string, version int) string {
	if version <= 0 {
		version = 1
	}
	cacheDir := filepath.Join(projectDir, "cache")
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return ""
	}
	prefix := fmt.Sprintf("v%d_drift_draft_", version)
	type cand struct {
		path string
		mod  int64
	}
	var cands []cand
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, prefix) && strings.HasSuffix(strings.ToLower(name), ".mp4") {
			full := filepath.Join(cacheDir, name)
			if st, sErr := os.Stat(full); sErr == nil && !st.IsDir() && st.Size() > 0 {
				cands = append(cands, cand{path: full, mod: st.ModTime().UnixNano()})
			}
		}
	}
	if len(cands) == 0 {
		return ""
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].mod > cands[j].mod })
	return cands[0].path
}

// MCPClient communicates with `drift --headless --mcp-stdio --isolated-session` over JSON-RPC stdio.
type MCPClient struct {
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	writeMu   sync.Mutex
	pendMu    sync.Mutex
	pending   map[int64]chan rpcResponse
	nextID    atomic.Int64
	stderrBuf *tailBuf
	doneCh    chan struct{}
	closeOnce sync.Once
}

type rpcResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// StartDriftMCP spawns a headless isolated Drift MCP subprocess.
func StartDriftMCP(ctx context.Context, binPath, workDir string) (*MCPClient, error) {
	if strings.TrimSpace(binPath) == "" {
		return nil, errors.New("drift binary path required")
	}
	args := []string{"--headless", "--mcp-stdio", "--isolated-session"}
	cmd := exec.Command(binPath, args...)
	if strings.TrimSpace(workDir) != "" {
		cmd.Dir = workDir
	}
	applyHideWindow(cmd)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("drift stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("drift stdout pipe: %w", err)
	}
	stderrTail := &tailBuf{maxBytes: 4096}
	cmd.Stderr = stderrTail

	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("start drift headless: %w", err)
	}

	c := &MCPClient{
		cmd:       cmd,
		stdin:     stdin,
		pending:   make(map[int64]chan rpcResponse),
		stderrBuf: stderrTail,
		doneCh:    make(chan struct{}),
	}

	go c.readLoop(stdout)
	go func() {
		_ = cmd.Wait()
		close(c.doneCh)
		c.failAllPending("drift process exited")
	}()

	if ctx != nil {
		go func() {
			select {
			case <-ctx.Done():
				c.Close()
			case <-c.doneCh:
			}
		}()
	}

	return c, nil
}

type tailBuf struct {
	mu       sync.Mutex
	buf      []byte
	maxBytes int
}

func (w *tailBuf) Write(p []byte) (int, error) {
	w.mu.Lock()
	w.buf = append(w.buf, p...)
	if len(w.buf) > w.maxBytes {
		w.buf = append([]byte(nil), w.buf[len(w.buf)-w.maxBytes:]...)
	}
	w.mu.Unlock()
	return len(p), nil
}

func (w *tailBuf) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return strings.TrimSpace(string(w.buf))
}

func (c *MCPClient) readLoop(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 8*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || !strings.HasPrefix(line, "{") {
			continue
		}
		var env struct {
			ID     *int64          `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal([]byte(line), &env) != nil || env.ID == nil {
			continue
		}
		c.pendMu.Lock()
		ch, ok := c.pending[*env.ID]
		if ok {
			delete(c.pending, *env.ID)
		}
		c.pendMu.Unlock()
		if ok {
			ch <- rpcResponse{Result: env.Result, Error: env.Error}
			close(ch)
		}
	}
}

func (c *MCPClient) failAllPending(reason string) {
	c.pendMu.Lock()
	for id, ch := range c.pending {
		delete(c.pending, id)
		ch <- rpcResponse{Error: &struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}{Code: -1, Message: reason}}
		close(ch)
	}
	c.pendMu.Unlock()
}

// Close gracefully closes stdin and ensures the Drift process tree exits.
func (c *MCPClient) Close() {
	c.closeOnce.Do(func() {
		c.writeMu.Lock()
		if c.stdin != nil {
			_ = c.stdin.Close()
		}
		c.writeMu.Unlock()

		select {
		case <-c.doneCh:
			return
		case <-time.After(1500 * time.Millisecond):
		}

		if c.cmd != nil && c.cmd.Process != nil {
			if runtime.GOOS == "windows" {
				kill := exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(c.cmd.Process.Pid))
				applyHideWindow(kill)
				_ = kill.Run()
			}
			_ = c.cmd.Process.Kill()
		}
		select {
		case <-c.doneCh:
		case <-time.After(time.Second):
		}
	})
}

func (c *MCPClient) callRPC(ctx context.Context, method string, params any) (json.RawMessage, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	id := c.nextID.Add(1)
	ch := make(chan rpcResponse, 1)

	c.pendMu.Lock()
	select {
	case <-c.doneCh:
		c.pendMu.Unlock()
		return nil, fmt.Errorf("drift process closed (%s)", c.stderrBuf.String())
	default:
	}
	c.pending[id] = ch
	c.pendMu.Unlock()

	payload := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		c.pendMu.Lock()
		delete(c.pending, id)
		c.pendMu.Unlock()
		return nil, err
	}

	c.writeMu.Lock()
	_, wErr := c.stdin.Write(append(raw, '\n'))
	c.writeMu.Unlock()
	if wErr != nil {
		c.pendMu.Lock()
		delete(c.pending, id)
		c.pendMu.Unlock()
		return nil, fmt.Errorf("write rpc: %w", wErr)
	}

	select {
	case resp := <-ch:
		if resp.Error != nil {
			return nil, fmt.Errorf("rpc %s (%d): %s", method, resp.Error.Code, resp.Error.Message)
		}
		return resp.Result, nil
	case <-ctx.Done():
		c.pendMu.Lock()
		delete(c.pending, id)
		c.pendMu.Unlock()
		return nil, ctx.Err()
	}
}

func (c *MCPClient) notify(method string, params any) error {
	payload := map[string]any{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err = c.stdin.Write(append(raw, '\n'))
	return err
}

// Initialize performs MCP handshake and returns Drift server version string.
func (c *MCPClient) Initialize(ctx context.Context) (string, error) {
	raw, err := c.callRPC(ctx, "initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo": map[string]any{
			"name":    "short-flow",
			"version": "1.0",
		},
	})
	if err != nil {
		return "", err
	}
	_ = c.notify("notifications/initialized", map[string]any{})
	var info struct {
		ServerInfo struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	_ = json.Unmarshal(raw, &info)
	if info.ServerInfo.Version != "" {
		return info.ServerInfo.Version, nil
	}
	return DriftRecommendedVersion, nil
}

// CallTool invokes a Drift MCP tool by name and decodes the text payload as JSON.
func (c *MCPClient) CallTool(ctx context.Context, name string, args map[string]any) (json.RawMessage, error) {
	if args == nil {
		args = map[string]any{}
	}
	raw, err := c.callRPC(ctx, "tools/call", map[string]any{
		"name":      name,
		"arguments": args,
	})
	if err != nil {
		return nil, err
	}
	var res struct {
		IsError bool `json:"isError"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, fmt.Errorf("decode %s result: %w", name, err)
	}
	text := ""
	for _, part := range res.Content {
		if part.Type == "text" && strings.TrimSpace(part.Text) != "" {
			text = part.Text
			break
		}
	}
	if res.IsError {
		return nil, fmt.Errorf("%s failed: %s", name, text)
	}
	if strings.TrimSpace(text) == "" {
		return json.RawMessage(`{}`), nil
	}
	return json.RawMessage(text), nil
}

// Apply sends a batch of operations to Drift apply() and checks ok=true.
func (c *MCPClient) Apply(ctx context.Context, ops []DriftOp, atomic, history bool) (DriftApplyResult, error) {
	if len(ops) == 0 {
		return DriftApplyResult{OK: true}, nil
	}
	raw, err := c.CallTool(ctx, "apply", map[string]any{
		"ops":     ops,
		"atomic":  atomic,
		"history": history,
	})
	if err != nil {
		return DriftApplyResult{}, err
	}
	var parsed DriftApplyResult
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return DriftApplyResult{}, fmt.Errorf("parse apply reply: %w (%s)", err, string(raw))
	}
	if !parsed.OK {
		return parsed, fmt.Errorf("drift apply error %s: %s", parsed.Error, parsed.Detail)
	}
	return parsed, nil
}

// Inspect invokes inspect with optional clips/detail flags.
func (c *MCPClient) Inspect(ctx context.Context, clipsFlag, detailFlag bool) (json.RawMessage, error) {
	args := map[string]any{}
	if clipsFlag {
		args["clips"] = true
	}
	if detailFlag {
		args["detail"] = true
	}
	return c.CallTool(ctx, "inspect", args)
}

// ListExportCodecs calls list_export_options and returns H.264 codec options + recommended fastest codec.
func (c *MCPClient) ListExportCodecs(ctx context.Context) ([]string, string) {
	raw, err := c.CallTool(ctx, "list_export_options", nil)
	if err != nil {
		return []string{"h264"}, "h264"
	}
	var parsed struct {
		Video []struct {
			ID    string `json:"id"`
			Label string `json:"label"`
		} `json:"video"`
	}
	_ = json.Unmarshal(raw, &parsed)
	var list []string
	seen := map[string]bool{}
	for _, co := range parsed.Video {
		id := strings.TrimSpace(co.ID)
		if id != "" && !seen[id] {
			seen[id] = true
			list = append(list, id)
		}
	}
	// Fallback text scan if schema wraps codecs under nested objects
	rawLower := strings.ToLower(string(raw))
	for _, cand := range []string{"h264_nvenc", "h264_amf", "h264_qsv", "h264", "hevc_nvenc", "hevc_amf"} {
		if strings.Contains(rawLower, `"`+cand+`"`) && !seen[cand] {
			seen[cand] = true
			list = append(list, cand)
		}
	}
	if len(list) == 0 {
		list = []string{"h264"}
	}
	pref := "h264"
	for _, cand := range []string{"h264_nvenc", "h264_amf", "h264_qsv", "h264"} {
		if seen[cand] {
			pref = cand
			break
		}
	}
	return list, pref
}

// OpenProject opens an existing .drift file inside headless Drift.
func (c *MCPClient) OpenProject(ctx context.Context, driftPath string) error {
	_, err := c.Apply(ctx, []DriftOp{{
		Tool: "load_project",
		Args: map[string]any{"path": filepath.Clean(driftPath)},
	}}, false, false)
	return err
}

// SaveProject persists the active Drift timeline to disk at driftPath.
func (c *MCPClient) SaveProject(ctx context.Context, driftPath string) error {
	clean := filepath.Clean(driftPath)
	if err := os.MkdirAll(filepath.Dir(clean), 0o755); err != nil {
		return err
	}
	_, err := c.Apply(ctx, []DriftOp{{
		Tool: "save_project",
		Args: map[string]any{"path": clean},
	}}, false, false)
	return err
}

// ExportMP4 starts export_video on the current Drift project and polls progress until completion or cancellation.
func (c *MCPClient) ExportMP4(
	ctx context.Context,
	outMP4 string,
	codec string,
	preset string,
	crf int,
	fps int,
	height int,
	onProgress func(pct int, detail string),
) error {
	cleanOut := filepath.Clean(outMP4)
	if !strings.EqualFold(filepath.Ext(cleanOut), ".mp4") {
		cleanOut += ".mp4"
	}
	if err := os.MkdirAll(filepath.Dir(cleanOut), 0o755); err != nil {
		return err
	}
	partPath := strings.TrimSuffix(cleanOut, filepath.Ext(cleanOut)) + ".part.mp4"
	_ = os.Remove(partPath)

	args := map[string]any{
		"path":  partPath,
		"audio": "aac",
		"rate":  "crf",
	}
	if strings.TrimSpace(codec) != "" {
		args["video"] = strings.TrimSpace(codec)
	}
	if strings.TrimSpace(preset) != "" {
		args["preset"] = strings.TrimSpace(preset)
	}
	if crf > 0 {
		args["crf"] = crf
	}
	if fps > 0 {
		args["fps"] = fps
	}
	if height > 0 {
		args["height"] = height
	}

	if _, err := c.Apply(ctx, []DriftOp{{Tool: "export_video", Args: args}}, false, false); err != nil {
		_ = os.Remove(partPath)
		return err
	}

	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			_, _ = c.CallTool(context.Background(), "cancel_export", nil)
			_ = os.Remove(partPath)
			return ctx.Err()
		case <-c.doneCh:
			_ = os.Remove(partPath)
			return errors.New("drift terminated unexpectedly during export")
		case <-ticker.C:
			raw, err := c.CallTool(ctx, "export_status", nil)
			if err != nil {
				raw, err = c.Inspect(ctx, false, false)
				if err != nil {
					continue
				}
			}
			var st struct {
				Busy     bool    `json:"busy"`
				Active   bool    `json:"active"`
				Progress float64 `json:"progress"`
				Message  string  `json:"message"`
				Error    string  `json:"error"`
				Export   *struct {
					Active   bool    `json:"active"`
					Progress float64 `json:"progress"`
					Error    string  `json:"error"`
				} `json:"export"`
			}
			if json.Unmarshal(raw, &st) != nil {
				continue
			}
			active := st.Busy || st.Active
			prog := st.Progress
			errStr := st.Error
			if st.Export != nil {
				active = st.Export.Active
				prog = st.Export.Progress
				if st.Export.Error != "" {
					errStr = st.Export.Error
				}
			}
			if errStr != "" {
				_ = os.Remove(partPath)
				return fmt.Errorf("drift export error: %s", errStr)
			}
			if prog <= 1.0 && prog > 0 {
				prog *= 100
			}
			if onProgress != nil {
				pct := int(prog)
				if pct < 0 {
					pct = 0
				}
				if pct > 99 && active {
					pct = 99
				}
				detail := strings.TrimSpace(st.Message)
				if detail == "" {
					detail = fmt.Sprintf("GPU Encoding (%s)...", codec)
				}
				onProgress(pct, detail)
			}
			if !active {
				if info, sErr := os.Stat(partPath); sErr == nil && info.Size() > 0 {
					if rErr := os.Rename(partPath, cleanOut); rErr != nil {
						if cErr := CopyFileAtomic(partPath, cleanOut); cErr != nil {
							_ = os.Remove(partPath)
							return cErr
						}
						_ = os.Remove(partPath)
					}
					return nil
				}
				return errors.New("drift export finished without creating output MP4")
			}
		}
	}
}
