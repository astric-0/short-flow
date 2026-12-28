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
	"regexp"
	"runtime"
	"short-flow/internal/clips"
	"strconv"
	"strings"
	"time"
)

type ExportPreset string

const (
	Preset1080p30 ExportPreset = "1080p30"
	Preset1080p60 ExportPreset = "1080p60"
	Preset1440p60 ExportPreset = "1440p60"
	PresetSource  ExportPreset = "source"
)

type ExportQuality string

const (
	QualityFast     ExportQuality = "fast"
	QualityBalanced ExportQuality = "balanced"
	QualityHigh     ExportQuality = "high"
)

type ExportEngine string

const (
	EngineHyperFrames ExportEngine = "hyperframes"
	EngineDraftCopy   ExportEngine = "draft_copy"
)

type ExportOptions struct {
	Engine     ExportEngine  `json:"engine"`
	Version    int           `json:"version"`
	OutputPath string        `json:"outputPath"`
	Preset     ExportPreset  `json:"preset"`
	Quality    ExportQuality `json:"quality"`
	ExportSRT  bool          `json:"exportSrt"`
}

type ExportDefaults struct {
	DefaultOutputPath string `json:"defaultOutputPath"`
	HasDraft          bool   `json:"hasDraft"`
	DraftPath         string `json:"draftPath,omitempty"`
	DraftSizeBytes    int64  `json:"draftSizeBytes,omitempty"`
	HasWorkflowSpec   bool   `json:"hasWorkflowSpec"`
	HasHFWorkspace    bool   `json:"hasHfWorkspace"`
	HasCaptions       bool   `json:"hasCaptions"`
	CanExport         bool   `json:"canExport"`
	DisabledReason    string `json:"disabledReason,omitempty"`
	Aspect            string `json:"aspect"`
	ClipCount         int    `json:"clipCount"`
}

type ExportResult struct {
	OutputPath    string        `json:"outputPath"`
	FileSizeBytes int64         `json:"fileSizeBytes"`
	Width         int           `json:"width"`
	Height        int           `json:"height"`
	FPS           int           `json:"fps"`
	Preset        ExportPreset  `json:"preset"`
	Quality       ExportQuality `json:"quality"`
	SRTPath       string        `json:"srtPath,omitempty"`
	SRTLineCount  int           `json:"srtLineCount,omitempty"`
	Engine        ExportEngine  `json:"engine"`
}

// DefaultExportPath returns <projectDir>/exports/<sanitized-slug>_v<N>.mp4.
func DefaultExportPath(projectDir string, proj *Project, version int) string {
	if version <= 0 {
		version = 1
	}
	slug := "video"
	if proj != nil {
		if s := slugify(proj.Slug); s != "" && s != "untitled" {
			slug = s
		} else if s := slugify(proj.Title); s != "" {
			slug = s
		}
	}
	return filepath.Join(projectDir, "exports", fmt.Sprintf("%s_v%d.mp4", slug, version))
}

// ResolveExportDims returns pixel (width, height, fps) for an aspect ratio and preset.
func ResolveExportDims(aspect string, preset ExportPreset) (int, int, int) {
	fps := 30
	targetShort := 1080
	switch preset {
	case Preset1080p60:
		fps = 60
	case Preset1440p60:
		fps = 60
		targetShort = 1440
	}

	norm := NormalizeAspectRatio(aspect)
	parts := strings.Split(norm, ":")
	if len(parts) == 2 {
		w, errW := strconv.ParseFloat(parts[0], 64)
		h, errH := strconv.ParseFloat(parts[1], 64)
		if errW == nil && errH == nil && w > 0 && h > 0 {
			if w == h {
				return targetShort, targetShort, fps
			}
			if h > w {
				ch := int(float64(targetShort)*h/w + 0.5)
				if ch%2 != 0 {
					ch++
				}
				return targetShort, ch, fps
			}
			cw := int(float64(targetShort)*w/h + 0.5)
			if cw%2 != 0 {
				cw++
			}
			return cw, targetShort, fps
		}
	}
	if targetShort == 1440 {
		return 1440, 2560, fps
	}
	return 1080, 1920, fps
}

// HyperFramesResolutionFlag maps standard orientations to verified `hyperframes render --resolution` presets.
// Returns "" for custom aspect ratios so HyperFrames uses the composition's authored dimensions.
func HyperFramesResolutionFlag(aspect string, preset ExportPreset) string {
	norm := NormalizeAspectRatio(aspect)
	is1440 := preset == Preset1440p60
	switch norm {
	case "16:9":
		if is1440 {
			return "landscape-1440p"
		}
		return "landscape"
	case "9:16":
		if is1440 {
			return "portrait-1440p"
		}
		return "portrait"
	case "1:1":
		if is1440 {
			return "square-1440p"
		}
		return "square"
	default:
		return ""
	}
}

// HyperFramesQualityFlag maps ExportQuality to verified `hyperframes render --quality` values.
func HyperFramesQualityFlag(q ExportQuality) string {
	switch q {
	case QualityFast:
		return "draft"
	case QualityHigh:
		return "delivery"
	default:
		return "looks"
	}
}

// BuildProjectSRT builds a SubRip (.srt) string from .ass dialogues (preferred) or
// sequentially offset per-clip captions/<clipId>.json files.
func BuildProjectSRT(projectDir string, proj *Project, version int) (string, int, error) {
	if assPath := FindWorkflowASSPath(projectDir, version); assPath != "" {
		if assLines := ParseASSDialogues(assPath); len(assLines) > 0 {
			lines := make([]clips.CaptionLine, len(assLines))
			for i, a := range assLines {
				lines[i] = clips.CaptionLine{
					ID:       fmt.Sprintf("ass-%d", i+1),
					StartSec: a.StartSec,
					EndSec:   a.EndSec,
					Text:     a.Text,
				}
			}
			srt := clips.FormatSRT(lines, false)
			return srt, len(lines), nil
		}
	}

	if proj == nil {
		return "", 0, nil
	}
	var allLines []clips.CaptionLine
	cursor := 0.0
	for _, sc := range proj.Scenes {
		for _, c := range sc.Clips {
			dur := c.DurationSec
			if c.TrimEndSec > c.TrimStartSec && c.TrimEndSec > 0 {
				dur = c.TrimEndSec - c.TrimStartSec
			}
			capPath := filepath.Join(projectDir, "captions", c.ID+".json")
			if raw, err := os.ReadFile(capPath); err == nil {
				var clipLines []clips.CaptionLine
				if json.Unmarshal(raw, &clipLines) == nil {
					for _, ln := range clipLines {
						if strings.TrimSpace(ln.Text) == "" {
							continue
						}
						start := cursor + ln.StartSec
						end := cursor + ln.EndSec
						if end <= start {
							end = start + 1.5
						}
						ln.StartSec = start
						ln.EndSec = end
						allLines = append(allLines, ln)
					}
				}
			}
			if dur > 0 {
				cursor += dur
			}
		}
	}
	if len(allLines) == 0 {
		return "", 0, nil
	}
	return clips.FormatSRT(allLines, false), len(allLines), nil
}

// CopyFileAtomic copies src to dst via a temporary .part.mp4 file, rejecting identical src/dst.
func CopyFileAtomic(src, dst string) error {
	cleanSrc := filepath.Clean(strings.TrimSpace(src))
	cleanDst := filepath.Clean(strings.TrimSpace(dst))
	if cleanSrc == "" || cleanDst == "" {
		return errors.New("source and destination paths are required")
	}
	srcInfo, err := os.Stat(cleanSrc)
	if err != nil {
		return err
	}
	if dstInfo, err := os.Stat(cleanDst); err == nil && os.SameFile(srcInfo, dstInfo) {
		return errors.New("destination path must differ from source file")
	}
	if err := os.MkdirAll(filepath.Dir(cleanDst), 0o755); err != nil {
		return err
	}
	partPath := cleanDst + ".part.mp4"
	in, err := os.Open(cleanSrc)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(partPath)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(partPath)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(partPath)
		return closeErr
	}
	if err := os.Rename(partPath, cleanDst); err != nil {
		_ = os.Remove(partPath)
		return err
	}
	return nil
}

var (
	reHFWidth  = regexp.MustCompile(`data-width="(\d+)"`)
	reHFHeight = regexp.MustCompile(`data-height="(\d+)"`)
)

func readHyperFramesCanvasDims(wsDir string) (int, int) {
	if strings.TrimSpace(wsDir) == "" {
		return 0, 0
	}
	raw, err := os.ReadFile(filepath.Join(wsDir, "index.html"))
	if err != nil {
		return 0, 0
	}
	head := string(raw)
	if len(head) > 4096 {
		head = head[:4096]
	}
	wm := reHFWidth.FindStringSubmatch(head)
	hm := reHFHeight.FindStringSubmatch(head)
	if len(wm) != 2 || len(hm) != 2 {
		return 0, 0
	}
	w, _ := strconv.Atoi(wm[1])
	h, _ := strconv.Atoi(hm[1])
	return w, h
}

// BuildHyperFramesRenderArgs builds the `hyperframes render` CLI arguments with hardware GPU
// encoding enabled (--gpu, which automatically falls back to libx264 when unsupported) and
// omits redundant --resolution flags when index.html already matches the target dimensions.
func BuildHyperFramesRenderArgs(baseArgs []string, wsDir, outPath, aspect string, opts ExportOptions) []string {
	targetW, targetH, fps := ResolveExportDims(aspect, opts.Preset)
	args := append([]string{}, baseArgs...)
	args = append(args, "render", "--output", outPath, "--gpu", "--quality", HyperFramesQualityFlag(opts.Quality))
	if fps > 0 {
		args = append(args, "--fps", strconv.Itoa(fps))
	}
	if opts.Preset != PresetSource {
		compW, compH := readHyperFramesCanvasDims(wsDir)
		if !(compW > 0 && compH > 0 && compW == targetW && compH == targetH) {
			if resFlag := HyperFramesResolutionFlag(aspect, opts.Preset); resFlag != "" {
				args = append(args, "--resolution", resFlag)
			}
		}
	}
	return args
}

// RenderHyperFramesStreaming runs `hyperframes render` with verified CLI flags, streams output lines,
// writes atomically via <outPath>.part.mp4, and kills the full process tree on cancellation.
func RenderHyperFramesStreaming(
	ctx context.Context,
	projectDir, outPath, aspect string,
	opts ExportOptions,
	onLine func(string),
) error {
	wsDir := HyperFramesDir(projectDir)
	if _, err := os.Stat(filepath.Join(wsDir, "index.html")); err != nil {
		return fmt.Errorf("HyperFrames workspace not initialized at %s", wsDir)
	}
	bin, baseArgs, err := resolveHyperFramesBinary()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	partPath := outPath + ".part.mp4"
	_ = os.Remove(partPath)

	args := BuildHyperFramesRenderArgs(baseArgs, wsDir, partPath, aspect, opts)

	if err := runStreamingWithTreeKill(ctx, wsDir, bin, args, onLine); err != nil {
		_ = os.Remove(partPath)
		return err
	}
	if info, err := os.Stat(partPath); err != nil || info.Size() == 0 {
		_ = os.Remove(partPath)
		return errors.New("HyperFrames render produced an empty output file")
	}
	if err := os.Rename(partPath, outPath); err != nil {
		_ = os.Remove(partPath)
		return err
	}
	return nil
}

func detectFFmpegGPUVideoCodec(ctx context.Context, ffmpegBin string) string {
	probeCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(probeCtx, ffmpegBin, "-hide_banner", "-encoders")
	applyHideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	text := string(out)
	for _, codec := range []string{"h264_nvenc", "h264_amf", "h264_qsv"} {
		if strings.Contains(text, codec) {
			return codec
		}
	}
	return ""
}

func buildFFmpegTranscodeArgs(src, partPath string, width, height, fps int, quality ExportQuality, gpuCodec string) []string {
	crf := "20"
	preset := "medium"
	nvPreset := "p4"
	amfQuality := "balanced"
	switch quality {
	case QualityFast:
		crf = "24"
		preset = "veryfast"
		nvPreset = "p2"
		amfQuality = "speed"
	case QualityHigh:
		crf = "16"
		preset = "slow"
		nvPreset = "p6"
		amfQuality = "quality"
	}

	vf := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2", width, height, width, height)
	args := []string{
		"-y", "-i", filepath.Clean(src),
		"-vf", vf,
		"-r", strconv.Itoa(fps),
	}
	switch gpuCodec {
	case "h264_nvenc":
		args = append(args, "-c:v", "h264_nvenc", "-preset", nvPreset, "-cq", crf, "-pix_fmt", "yuv420p")
	case "h264_amf":
		args = append(args, "-c:v", "h264_amf", "-quality", amfQuality, "-pix_fmt", "yuv420p")
	case "h264_qsv":
		args = append(args, "-c:v", "h264_qsv", "-preset", preset, "-global_quality", crf, "-pix_fmt", "yuv420p")
	default:
		args = append(args, "-c:v", "libx264", "-crf", crf, "-preset", preset, "-pix_fmt", "yuv420p")
	}
	return append(args, "-c:a", "aac", "-b:a", "192k", "-movflags", "+faststart", partPath)
}

// TranscodeDraftFFmpeg transcodes src to outPath at target (width, height, fps, quality) atomically,
// preferring available hardware H.264 encoders (NVENC/AMF/QSV) with automatic libx264 fallback.
func TranscodeDraftFFmpeg(
	ctx context.Context,
	ffmpegBin, src, outPath string,
	width, height, fps int,
	quality ExportQuality,
	onLine func(string),
) error {
	if strings.TrimSpace(ffmpegBin) == "" {
		return errors.New("ffmpeg not found on PATH")
	}
	srcInfo, err := os.Stat(src)
	if err != nil {
		return err
	}
	if dstInfo, err := os.Stat(outPath); err == nil && os.SameFile(srcInfo, dstInfo) {
		return errors.New("destination path must differ from source draft file")
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	partPath := outPath + ".part.mp4"
	_ = os.Remove(partPath)

	gpuCodec := detectFFmpegGPUVideoCodec(ctx, ffmpegBin)
	if gpuCodec != "" {
		gpuArgs := buildFFmpegTranscodeArgs(src, partPath, width, height, fps, quality, gpuCodec)
		if err := runStreamingWithTreeKill(ctx, filepath.Dir(outPath), ffmpegBin, gpuArgs, onLine); err == nil {
			if err := os.Rename(partPath, outPath); err != nil {
				_ = os.Remove(partPath)
				return err
			}
			return nil
		} else if ctx.Err() != nil {
			_ = os.Remove(partPath)
			return err
		}
		_ = os.Remove(partPath)
	}

	args := buildFFmpegTranscodeArgs(src, partPath, width, height, fps, quality, "")
	if err := runStreamingWithTreeKill(ctx, filepath.Dir(outPath), ffmpegBin, args, onLine); err != nil {
		_ = os.Remove(partPath)
		return err
	}
	if err := os.Rename(partPath, outPath); err != nil {
		_ = os.Remove(partPath)
		return err
	}
	return nil
}

func runStreamingWithTreeKill(ctx context.Context, dir, bin string, args []string, onLine func(string)) error {
	cmd := exec.Command(bin, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	applyHideWindow(cmd)

	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	if err := cmd.Start(); err != nil {
		_ = pw.Close()
		_ = pr.Close()
		return err
	}

	doneCh := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		_ = pw.Close()
		doneCh <- err
	}()

	var tail []string
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		sc := bufio.NewScanner(pr)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			tail = append(tail, line)
			if len(tail) > 12 {
				tail = tail[len(tail)-12:]
			}
			if onLine != nil {
				onLine(line)
			}
		}
	}()

	var runErr error
	select {
	case runErr = <-doneCh:
	case <-ctx.Done():
		killProcessTree(cmd)
		<-doneCh
		runErr = ctx.Err()
	}
	<-readDone
	_ = pr.Close()

	if runErr != nil {
		if len(tail) > 0 {
			return fmt.Errorf("%w: %s", runErr, strings.Join(tail[maxInt(0, len(tail)-4):], " | "))
		}
		return runErr
	}
	return nil
}

func killProcessTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	if runtime.GOOS == "windows" {
		killCmd := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		applyHideWindow(killCmd)
		_ = killCmd.Run()
		return
	}
	_ = cmd.Process.Kill()
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
