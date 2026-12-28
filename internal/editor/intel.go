package editor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"short-flow/internal/clips"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	MaxContactSheetsPerClip = 4
	DefaultSheetCols        = 4
	DefaultSheetRows        = 4
	InlineTranscriptLimit   = 2500
)

type IntelCacheKey struct {
	SourcePath  string `json:"sourcePath"`
	FileSize    int64  `json:"fileSize"`
	ModTimeUnix int64  `json:"modTimeUnix"`
}

type ClipMeta struct {
	DurationSec float64 `json:"durationSec"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	FPS         float64 `json:"fps"`
	HasAudio    bool    `json:"hasAudio"`
}

type TimeRange struct {
	StartSec    float64 `json:"startSec"`
	EndSec      float64 `json:"endSec"`
	DurationSec float64 `json:"durationSec"`
}

type AudioPeak struct {
	TimeSec float64 `json:"timeSec"`
	RMSdB   float64 `json:"rmsDb"`
	PeakdB  float64 `json:"peakDb"`
	Kind    string  `json:"kind"` // "rms_spike" | "loud_peak"
}

type IntelSegment struct {
	StartSec float64            `json:"startSec"`
	EndSec   float64            `json:"endSec"`
	Text     string             `json:"text"`
	Words    []clips.WordTiming `json:"words,omitempty"`
}

type SheetTile struct {
	Index   int     `json:"index"`
	TimeSec float64 `json:"timeSec"`
}

type ContactSheet struct {
	Kind     string      `json:"kind"` // "overview" | "window"
	Path     string      `json:"path"`
	StartSec float64     `json:"startSec"`
	EndSec   float64     `json:"endSec"`
	Cols     int         `json:"cols"`
	Rows     int         `json:"rows"`
	Tiles    []SheetTile `json:"tiles"`
}

type ClipIntel struct {
	ClipID        string         `json:"clipId"`
	CacheKey      IntelCacheKey  `json:"cacheKey"`
	DurationSec   float64        `json:"durationSec"`
	Width         int            `json:"width"`
	Height        int            `json:"height"`
	FPS           float64        `json:"fps"`
	HasAudio      bool           `json:"hasAudio"`
	Silences      []TimeRange    `json:"silences,omitempty"`
	AudioPeaks    []AudioPeak    `json:"audioPeaks,omitempty"`
	SceneCuts     []float64      `json:"sceneCuts,omitempty"`
	Segments      []IntelSegment `json:"segments,omitempty"`
	ContactSheets []ContactSheet `json:"contactSheets,omitempty"`
	UpdatedAt     time.Time      `json:"updatedAt"`
}

type AnalyzeOptions struct {
	Force         bool
	WhisperBinary string
	WhisperModel  string
	VADModelPath  string
	LookPath      func(string) (string, error)
	OnStage       func(stage string)
	LockWAV       func() func()
	LockCaptions  func() func()
}

func IntelDir(projectDir string) string {
	return filepath.Join(projectDir, "cache", "intel")
}

func IntelJSONPath(projectDir, clipID string) string {
	return filepath.Join(IntelDir(projectDir), clipID+".json")
}

func IntelSheetsDir(projectDir string) string {
	return filepath.Join(IntelDir(projectDir), "sheets")
}

// LoadClipIntel reads cached ClipIntel from <projectDir>/cache/intel/<clipId>.json.
func LoadClipIntel(projectDir, clipID string) (*ClipIntel, error) {
	var ci ClipIntel
	if err := readJSON(IntelJSONPath(projectDir, clipID), &ci); err != nil {
		return nil, err
	}
	return &ci, nil
}

// BuildCacheKey returns the file identity key for cache invalidation.
func BuildCacheKey(sourcePath string) (IntelCacheKey, error) {
	clean := filepath.Clean(strings.TrimSpace(sourcePath))
	info, err := os.Stat(clean)
	if err != nil {
		return IntelCacheKey{}, err
	}
	if info.IsDir() {
		return IntelCacheKey{}, fmt.Errorf("source path is a directory: %s", clean)
	}
	return IntelCacheKey{
		SourcePath:  clean,
		FileSize:    info.Size(),
		ModTimeUnix: info.ModTime().Unix(),
	}, nil
}

// IsIntelCacheValid returns true when cached ClipIntel matches the source file's key and all contact sheet files exist.
func IsIntelCacheValid(cached *ClipIntel, key IntelCacheKey) bool {
	if cached == nil {
		return false
	}
	if !strings.EqualFold(filepath.Clean(cached.CacheKey.SourcePath), filepath.Clean(key.SourcePath)) ||
		cached.CacheKey.FileSize != key.FileSize ||
		cached.CacheKey.ModTimeUnix != key.ModTimeUnix {
		return false
	}
	for _, sh := range cached.ContactSheets {
		if strings.TrimSpace(sh.Path) == "" {
			return false
		}
		if info, err := os.Stat(sh.Path); err != nil || info.IsDir() || info.Size() == 0 {
			return false
		}
	}
	return true
}

// ProbeClipMeta runs ffprobe to extract duration, resolution, FPS, and audio stream presence.
func ProbeClipMeta(ctx context.Context, tools clips.ToolPaths, sourcePath string) (ClipMeta, error) {
	if strings.TrimSpace(tools.FFprobe) == "" {
		return ClipMeta{}, fmt.Errorf("ffprobe not found on PATH")
	}
	cmd := exec.CommandContext(ctx, tools.FFprobe,
		"-v", "error",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		filepath.Clean(sourcePath),
	)
	applyHideWindow(cmd)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		return ClipMeta{}, fmt.Errorf("ffprobe failed: %s", msg)
	}
	var doc struct {
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
		Streams []struct {
			CodecType    string `json:"codec_type"`
			Width        int    `json:"width"`
			Height       int    `json:"height"`
			RFrameRate   string `json:"r_frame_rate"`
			AvgFrameRate string `json:"avg_frame_rate"`
			Duration     string `json:"duration"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(outBuf.Bytes(), &doc); err != nil {
		return ClipMeta{}, fmt.Errorf("parse ffprobe JSON: %w", err)
	}
	var meta ClipMeta
	if d, err := strconv.ParseFloat(strings.TrimSpace(doc.Format.Duration), 64); err == nil && d > 0 {
		meta.DurationSec = d
	}
	for _, st := range doc.Streams {
		switch st.CodecType {
		case "video":
			if meta.Width == 0 && st.Width > 0 {
				meta.Width = st.Width
				meta.Height = st.Height
			}
			if meta.FPS == 0 {
				if fps := parseFFprobeFPS(st.AvgFrameRate); fps > 0 {
					meta.FPS = fps
				} else if fps := parseFFprobeFPS(st.RFrameRate); fps > 0 {
					meta.FPS = fps
				}
			}
			if meta.DurationSec == 0 {
				if d, err := strconv.ParseFloat(strings.TrimSpace(st.Duration), 64); err == nil && d > 0 {
					meta.DurationSec = d
				}
			}
		case "audio":
			meta.HasAudio = true
		}
	}
	return meta, nil
}

func parseFFprobeFPS(raw string) float64 {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "0/0" {
		return 0
	}
	if strings.Contains(raw, "/") {
		parts := strings.SplitN(raw, "/", 2)
		num, err1 := strconv.ParseFloat(parts[0], 64)
		den, err2 := strconv.ParseFloat(parts[1], 64)
		if err1 == nil && err2 == nil && den > 0 && num > 0 {
			return math.Round((num/den)*100) / 100
		}
		return 0
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || v <= 0 {
		return 0
	}
	return math.Round(v*100) / 100
}

// AnalyzeClipIntel runs cached video intel extraction (ffprobe, silences, audio peaks, scene cuts,
// Whisper segments/words, and FFmpeg contact sheets) and persists cache/intel/<clipId>.json.
func AnalyzeClipIntel(ctx context.Context, projectDir string, clip ClipItem, opts AnalyzeOptions) (*ClipIntel, error) {
	if strings.TrimSpace(clip.SourcePath) == "" {
		return nil, fmt.Errorf("clip %s has no sourcePath", clip.ID)
	}
	key, err := BuildCacheKey(clip.SourcePath)
	if err != nil {
		return nil, err
	}
	if !opts.Force {
		if cached, cErr := LoadClipIntel(projectDir, clip.ID); cErr == nil && IsIntelCacheValid(cached, key) {
			return cached, nil
		}
	}

	report := func(stage string) {
		if opts.OnStage != nil {
			opts.OnStage(stage)
		}
	}

	tools := clips.DetectMediaTools(opts.LookPath)
	intel := &ClipIntel{
		ClipID:      clip.ID,
		CacheKey:    key,
		DurationSec: clip.DurationSec,
		Width:       clip.Width,
		Height:      clip.Height,
		FPS:         clip.FPS,
		HasAudio:    clip.HasAudio,
		UpdatedAt:   time.Now().UTC(),
	}

	report("probing")
	if tools.FFprobe != "" {
		if meta, pErr := ProbeClipMeta(ctx, tools, key.SourcePath); pErr == nil {
			if meta.DurationSec > 0 {
				intel.DurationSec = meta.DurationSec
			}
			if meta.Width > 0 {
				intel.Width = meta.Width
				intel.Height = meta.Height
			}
			if meta.FPS > 0 {
				intel.FPS = meta.FPS
			}
			intel.HasAudio = meta.HasAudio
		}
	}

	if tools.FFmpeg != "" && intel.HasAudio {
		report("audio_analysis")
		if silences, sErr := clips.DetectSilenceWindows(ctx, key.SourcePath, "-35dB", 0.35, opts.LookPath); sErr == nil {
			for _, s := range silences {
				dur := s.EndSec - s.StartSec
				if dur > 0 {
					intel.Silences = append(intel.Silences, TimeRange{
						StartSec:    math.Round(s.StartSec*100) / 100,
						EndSec:      math.Round(s.EndSec*100) / 100,
						DurationSec: math.Round(dur*100) / 100,
					})
				}
			}
		}
		if peaks, aErr := detectAudioPeaksFFmpeg(ctx, tools.FFmpeg, key.SourcePath); aErr == nil {
			intel.AudioPeaks = peaks
		}
	}

	if tools.FFmpeg != "" && intel.DurationSec > 0 {
		report("scene_cuts")
		if cuts, scErr := detectSceneCutsFFmpeg(ctx, tools.FFmpeg, key.SourcePath, intel.DurationSec); scErr == nil {
			intel.SceneCuts = cuts
		}
	}

	// Whisper / Captions: reuse existing captions/<clipId>.json unless Force=true or missing.
	// Skip auto-Whisper on long clips (> 180s) so + Local Intel finishes in < 1m and explicit
	// Generate Captions owns chunked Hinglish transcription without CPU starvation.
	report("transcript")
	capPath := filepath.Join(projectDir, "captions", clip.ID+".json")
	var capLines []clips.CaptionLine
	readExistingCaptions := func() []clips.CaptionLine {
		var lines []clips.CaptionLine
		if raw, rErr := os.ReadFile(capPath); rErr == nil {
			_ = json.Unmarshal(raw, &lines)
		}
		return lines
	}
	if !opts.Force {
		capLines = readExistingCaptions()
	}
	if (len(capLines) == 0 || opts.Force) && ShouldAutoRunIntelWhisper(intel.DurationSec) && tools.FFmpeg != "" && intel.HasAudio &&
		strings.TrimSpace(opts.WhisperBinary) != "" && strings.TrimSpace(opts.WhisperModel) != "" {
		wavPath := filepath.Join(IntelDir(projectDir), clip.ID+"_16k.wav")
		checkWAV := func() bool {
			if wInfo, wErr := os.Stat(wavPath); wErr == nil && !wInfo.IsDir() && wInfo.Size() >= 1024 {
				if srcInfo, sErr := os.Stat(key.SourcePath); sErr != nil || !wInfo.ModTime().Before(srcInfo.ModTime()) {
					return true
				}
			}
			return false
		}
		wavOK := checkWAV()
		if !wavOK {
			var unlockWAV func()
			if opts.LockWAV != nil {
				unlockWAV = opts.LockWAV()
			}
			if !checkWAV() {
				wavOK = clips.ExtractAudioFile16kMonoWAV(ctx, tools.FFmpeg, key.SourcePath, wavPath) == nil
			} else {
				wavOK = true
			}
			if unlockWAV != nil {
				unlockWAV()
			}
		}
		if wavOK {
			if segs, wErr := clips.RunWhisperWithOptions(ctx, opts.WhisperBinary, opts.WhisperModel, wavPath, clips.WhisperRunOptions{
				Language:     "hinglish",
				FastMode:     true,
				DisableDTW:   true,
				VADModelPath: opts.VADModelPath,
			}); wErr == nil && len(segs) > 0 {
				var unlockCaps func()
				if opts.LockCaptions != nil {
					unlockCaps = opts.LockCaptions()
				}
				if cLines, segList := ApplyIntelWhisperDraft(capPath, opts.Force, segs, intel.Silences, intel.DurationSec); len(cLines) > 0 {
					capLines = cLines
					intel.Segments = segList
				} else if !opts.Force {
					capLines = readExistingCaptions()
				}
				if unlockCaps != nil {
					unlockCaps()
				}
			}
		}
	}
	if len(intel.Segments) == 0 && len(capLines) > 0 {
		intel.Segments = make([]IntelSegment, len(capLines))
		for i, ln := range capLines {
			words := ln.Words
			if len(words) == 0 {
				words = clips.InterpolateWordTimings(ln.Text, ln.StartSec, ln.EndSec, ln.Confidence)
			}
			intel.Segments[i] = IntelSegment{
				StartSec: ln.StartSec,
				EndSec:   ln.EndSec,
				Text:     ln.Text,
				Words:    words,
			}
		}
	}

	if tools.FFmpeg != "" && intel.DurationSec > 0 {
		report("contact_sheets")
		windows := PlanClipContactSheetWindows(intel.DurationSec, intel.AudioPeaks)
		for _, w := range windows {
			sh, shErr := ExtractWindowContactSheet(ctx, projectDir, clip, w.StartSec, w.EndSec, w.Suffix, tools)
			if shErr == nil && sh != nil {
				sh.Kind = w.Kind
				intel.ContactSheets = append(intel.ContactSheets, *sh)
			}
		}
	}

	intel.UpdatedAt = time.Now().UTC()
	if err := writeJSONAtomic(IntelJSONPath(projectDir, clip.ID), intel); err != nil {
		return nil, err
	}
	return intel, nil
}

type sheetWindowPlan struct {
	Kind     string
	Suffix   string
	StartSec float64
	EndSec   float64
}

// PlanClipContactSheetWindows plans 1 overview sheet plus up to 3 peak-window sheets for clips > 120s.
func PlanClipContactSheetWindows(durationSec float64, peaks []AudioPeak) []sheetWindowPlan {
	if durationSec <= 0 {
		return nil
	}
	plans := []sheetWindowPlan{{
		Kind:     "overview",
		Suffix:   "overview",
		StartSec: 0,
		EndSec:   durationSec,
	}}
	if durationSec <= 120 || len(peaks) == 0 {
		return plans
	}
	sorted := append([]AudioPeak(nil), peaks...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].RMSdB > sorted[j].RMSdB })
	const halfWin = 16.0
	for _, pk := range sorted {
		if len(plans) >= MaxContactSheetsPerClip {
			break
		}
		ws := math.Max(0, pk.TimeSec-halfWin)
		we := math.Min(durationSec, pk.TimeSec+halfWin)
		if we-ws < 4 {
			continue
		}
		overlaps := false
		for _, existing := range plans[1:] {
			if math.Abs(ws-existing.StartSec) < 20 {
				overlaps = true
				break
			}
		}
		if overlaps {
			continue
		}
		plans = append(plans, sheetWindowPlan{
			Kind:     "window",
			Suffix:   fmt.Sprintf("peak_%d", len(plans)),
			StartSec: math.Round(ws*100) / 100,
			EndSec:   math.Round(we*100) / 100,
		})
	}
	return plans
}

// ComputeSheetTileTimes returns uniform sample timestamps inside [startSec, endSec].
func ComputeSheetTileTimes(startSec, endSec float64, cols, rows int) []SheetTile {
	total := cols * rows
	if total <= 0 || endSec <= startSec {
		return nil
	}
	dur := endSec - startSec
	tiles := make([]SheetTile, 0, total)
	for i := 0; i < total; i++ {
		t := startSec + (float64(i)+0.5)*dur/float64(total)
		if t >= endSec {
			t = math.Max(startSec, endSec-0.05)
		}
		tiles = append(tiles, SheetTile{
			Index:   i,
			TimeSec: math.Round(t*100) / 100,
		})
	}
	return tiles
}

// ExtractWindowContactSheet renders a 4x4 JPEG contact sheet (~1280px wide, 320px per tile)
// for [startSec, endSec], applying Windows-safe drawtext timestamps with clean fallback.
func ExtractWindowContactSheet(
	ctx context.Context,
	projectDir string,
	clip ClipItem,
	startSec, endSec float64,
	suffix string,
	tools clips.ToolPaths,
) (*ContactSheet, error) {
	if tools.FFmpeg == "" {
		tools = clips.DetectMediaTools(nil)
	}
	if tools.FFmpeg == "" {
		return nil, fmt.Errorf("ffmpeg not found on PATH")
	}
	if endSec <= startSec {
		return nil, fmt.Errorf("invalid contact sheet window [%.2f, %.2f]", startSec, endSec)
	}
	sheetsDir := IntelSheetsDir(projectDir)
	if err := os.MkdirAll(sheetsDir, 0o755); err != nil {
		return nil, err
	}
	if strings.TrimSpace(suffix) == "" {
		suffix = fmt.Sprintf("w_%d_%d", int(startSec), int(endSec))
	}
	outPath := filepath.Join(sheetsDir, fmt.Sprintf("%s_%s.jpg", clip.ID, suffix))
	tiles := ComputeSheetTileTimes(startSec, endSec, DefaultSheetCols, DefaultSheetRows)
	dur := endSec - startSec
	fpsVal := float64(len(tiles)) / dur
	if fpsVal <= 0 {
		fpsVal = 1
	}

	baseFilter := fmt.Sprintf("fps=%.6f,scale=320:-1", fpsVal)
	tileSuffix := fmt.Sprintf("tile=%dx%d", DefaultSheetCols, DefaultSheetRows)

	// Best-effort drawtext timestamp overlay using Windows-safe font path, falling back cleanly if drawtext fails.
	if fontArg := windowsDrawtextFont(); fontArg != "" {
		vfWithText := fmt.Sprintf("%s,drawtext=%s:text='%%{pts\\:hms}':x=6:y=6:fontsize=16:fontcolor=white:box=1:boxcolor=black@0.65,%s",
			baseFilter, fontArg, tileSuffix)
		if err := runSheetFFmpeg(ctx, tools.FFmpeg, clip.SourcePath, startSec, dur, vfWithText, outPath); err == nil {
			return &ContactSheet{
				Kind:     "window",
				Path:     outPath,
				StartSec: startSec,
				EndSec:   endSec,
				Cols:     DefaultSheetCols,
				Rows:     DefaultSheetRows,
				Tiles:    tiles,
			}, nil
		}
	}

	vfPlain := fmt.Sprintf("%s,%s", baseFilter, tileSuffix)
	if err := runSheetFFmpeg(ctx, tools.FFmpeg, clip.SourcePath, startSec, dur, vfPlain, outPath); err != nil {
		return nil, err
	}
	return &ContactSheet{
		Kind:     "window",
		Path:     outPath,
		StartSec: startSec,
		EndSec:   endSec,
		Cols:     DefaultSheetCols,
		Rows:     DefaultSheetRows,
		Tiles:    tiles,
	}, nil
}

func runSheetFFmpeg(ctx context.Context, ffmpegBin, srcPath string, startSec, dur float64, vf, outPath string) error {
	args := []string{"-y"}
	if startSec > 0 {
		args = append(args, "-ss", fmt.Sprintf("%.2f", startSec))
	}
	args = append(args,
		"-t", fmt.Sprintf("%.2f", dur),
		"-i", filepath.Clean(srcPath),
		"-frames:v", "1",
		"-vf", vf,
		"-q:v", "4",
		outPath,
	)
	cmd := exec.CommandContext(ctx, ffmpegBin, args...)
	applyHideWindow(cmd)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg contact sheet: %s", strings.TrimSpace(errBuf.String()))
	}
	return nil
}

func windowsDrawtextFont() string {
	candidates := []string{
		`C:\Windows\Fonts\consola.ttf`,
		`C:\Windows\Fonts\arial.ttf`,
		`C:\Windows\Fonts\segoeui.ttf`,
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			escaped := strings.ReplaceAll(filepath.ToSlash(p), ":", `\:`)
			return "fontfile='" + escaped + "'"
		}
	}
	return ""
}

// ApplyIntelWhisperDraft rejects hallucinated Whisper output, snaps silence-drifted lines,
// sanitizes captions, and writes capPath atomically only when force==true or no non-empty
// caption file already exists.
func ApplyIntelWhisperDraft(capPath string, force bool, rawSegs []clips.WhisperSegment, silences []TimeRange, durSec float64) ([]clips.CaptionLine, []IntelSegment) {
	if len(rawSegs) == 0 {
		return nil, nil
	}
	capLines := make([]clips.CaptionLine, len(rawSegs))
	for i, seg := range rawSegs {
		capLines[i] = seg.CaptionLine
	}
	if clips.IsHallucinatedWhisperOutput(capLines) {
		return nil, nil
	}
	if len(silences) > 0 {
		silPeaks := make([]clips.AudioPeak, 0, len(silences))
		for _, sil := range silences {
			silPeaks = append(silPeaks, clips.AudioPeak{StartSec: sil.StartSec, EndSec: sil.EndSec})
		}
		if sws := clips.ComputeSpeechWindows(silPeaks, durSec); len(sws) > 0 {
			if snapped, ok := clips.DetectAndSnapCaptionSilenceDrift(capLines, sws); ok {
				capLines = snapped
			}
		}
	}
	cleaned := clips.SanitizeCaptionLines(capLines)
	if len(cleaned) == 0 {
		return nil, nil
	}
	segs := make([]IntelSegment, len(cleaned))
	for i, ln := range cleaned {
		words := ln.Words
		if len(words) == 0 {
			words = clips.InterpolateWordTimings(ln.Text, ln.StartSec, ln.EndSec, ln.Confidence)
		}
		segs[i] = IntelSegment{
			StartSec: ln.StartSec,
			EndSec:   ln.EndSec,
			Text:     ln.Text,
			Words:    words,
		}
	}
	shouldWrite := force
	if !shouldWrite {
		var existing []clips.CaptionLine
		if raw, rErr := os.ReadFile(capPath); rErr != nil || json.Unmarshal(raw, &existing) != nil || len(existing) == 0 {
			shouldWrite = true
		}
	}
	if shouldWrite {
		_ = writeJSONAtomic(capPath, cleaned)
	}
	return cleaned, segs
}

// UpdateIntelSegments updates cached cache/intel/<clipId>.json Segments (when cached intel exists)
// so Turn-1 FormatIntelDigest immediately reflects newly generated/edited captions.
func UpdateIntelSegments(projectDir, clipID string, lines []clips.CaptionLine) error {
	intel, err := LoadClipIntel(projectDir, clipID)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	segs := make([]IntelSegment, 0, len(lines))
	for _, ln := range lines {
		txt := strings.TrimSpace(ln.Text)
		if txt == "" {
			continue
		}
		words := ln.Words
		if len(words) == 0 {
			words = clips.InterpolateWordTimings(txt, ln.StartSec, ln.EndSec, ln.Confidence)
		}
		segs = append(segs, IntelSegment{
			StartSec: ln.StartSec,
			EndSec:   ln.EndSec,
			Text:     txt,
			Words:    words,
		})
	}
	intel.Segments = segs
	intel.UpdatedAt = time.Now().UTC()
	return writeJSONAtomic(IntelJSONPath(projectDir, clipID), intel)
}

var (
	astatsPtsTimeRe = regexp.MustCompile(`pts_time:([0-9.]+)`)
	astatsRMSRe     = regexp.MustCompile(`lavfi\.astats\.Overall\.RMS_level=(-?[0-9.]+)`)
	astatsPeakRe    = regexp.MustCompile(`lavfi\.astats\.Overall\.Peak_level=(-?[0-9.]+)`)
	showinfoPtsRe   = regexp.MustCompile(`pts_time:([0-9.]+)`)
)

func detectAudioPeaksFFmpeg(ctx context.Context, ffmpegBin, srcPath string) ([]AudioPeak, error) {
	cmd := exec.CommandContext(ctx, ffmpegBin,
		"-i", filepath.Clean(srcPath),
		"-vn",
		"-af", "asetnsamples=n=48000:p=0,astats=metadata=1:reset=1,ametadata=print:key=lavfi.astats.Overall.RMS_level:file=-",
		"-f", "null", "-",
	)
	configureCancelTreeKill(cmd)
	var outBuf bytes.Buffer
	cmd.Stdout = &outBuf
	_ = cmd.Run()

	type sample struct {
		t   float64
		rms float64
	}
	var samples []sample
	curT := -1.0
	for _, line := range strings.Split(outBuf.String(), "\n") {
		if m := astatsPtsTimeRe.FindStringSubmatch(line); len(m) == 2 {
			if v, err := strconv.ParseFloat(m[1], 64); err == nil {
				curT = v
			}
		} else if m := astatsRMSRe.FindStringSubmatch(line); len(m) == 2 && curT >= 0 {
			if rms, err := strconv.ParseFloat(m[1], 64); err == nil && !math.IsInf(rms, 0) && !math.IsNaN(rms) {
				samples = append(samples, sample{t: curT, rms: rms})
			}
			curT = -1.0
		}
	}
	if len(samples) == 0 {
		return nil, nil
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i].rms > samples[j].rms })
	var peaks []AudioPeak
	for _, s := range samples {
		if len(peaks) >= 12 {
			break
		}
		if s.rms < -30 {
			break
		}
		tooClose := false
		for _, p := range peaks {
			if math.Abs(p.TimeSec-s.t) < 3.0 {
				tooClose = true
				break
			}
		}
		if tooClose {
			continue
		}
		peaks = append(peaks, AudioPeak{
			TimeSec: math.Round(s.t*100) / 100,
			RMSdB:   math.Round(s.rms*10) / 10,
			Kind:    "rms_spike",
		})
	}
	sort.Slice(peaks, func(i, j int) bool { return peaks[i].TimeSec < peaks[j].TimeSec })
	return peaks, nil
}

// ShouldAutoRunIntelWhisper skips slow CPU auto-Whisper on >180s clips during background + Local Intel.
func ShouldAutoRunIntelWhisper(durSec float64) bool {
	return durSec > 0 && durSec <= 180.0
}

func buildSceneCutsFilter(durSec float64) string {
	fps := 2
	if durSec > 120.0 {
		fps = 1
	}
	return fmt.Sprintf("fps=%d,scale=320:-1,select='gt(scene,0.35)',showinfo", fps)
}

func detectSceneCutsFFmpeg(ctx context.Context, ffmpegBin, srcPath string, durSec float64) ([]float64, error) {
	// Downscale to 320px wide before scene diff (and sample 1 fps on >120s videos) so 1080p60 stays fast.
	vf := buildSceneCutsFilter(durSec)
	cmd := exec.CommandContext(ctx, ffmpegBin,
		"-i", filepath.Clean(srcPath),
		"-an",
		"-vf", vf,
		"-f", "null", "-",
	)
	configureCancelTreeKill(cmd)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	_ = cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	var cuts []float64
	for _, line := range strings.Split(errBuf.String(), "\n") {
		if !strings.Contains(line, "Parsed_showinfo") {
			continue
		}
		if m := showinfoPtsRe.FindStringSubmatch(line); len(m) == 2 {
			if t, err := strconv.ParseFloat(m[1], 64); err == nil {
				t = math.Round(t*100) / 100
				if len(cuts) == 0 || t-cuts[len(cuts)-1] >= 0.5 {
					cuts = append(cuts, t)
					if len(cuts) >= 200 {
						break
					}
				}
			}
		}
	}
	return cuts, nil
}

// FormatInlineTranscript builds a compact timestamped transcript string if total length <= maxChars.
func FormatInlineTranscript(segs []IntelSegment, maxChars int) (string, bool) {
	if len(segs) == 0 {
		return "", false
	}
	var b strings.Builder
	for _, s := range segs {
		txt := strings.TrimSpace(s.Text)
		if txt == "" {
			continue
		}
		fmt.Fprintf(&b, "[%.1f-%.1f] %s\n", s.StartSec, s.EndSec, txt)
		if maxChars > 0 && b.Len() > maxChars {
			return "", false
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return "", false
	}
	return out, true
}

// FormatIntelDigest formats a compact, scalable Video Intel summary for buildEditorDirectorPrompt.
func FormatIntelDigest(clip ClipItem, intel *ClipIntel, projectDir string) string {
	if intel == nil {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "  video_intel: %dx%d @ %.2ffps | audio=%v | silences=%d | peaks=%d | scene_cuts=%d\n",
		intel.Width, intel.Height, intel.FPS, intel.HasAudio,
		len(intel.Silences), len(intel.AudioPeaks), len(intel.SceneCuts))
	if dur := intel.DurationSec; dur > 0 || clip.DurationSec > 0 {
		if dur <= 0 {
			dur = clip.DurationSec
		}
		speechDur := 0.0
		if len(intel.Segments) > 0 {
			for _, seg := range intel.Segments {
				if seg.EndSec > seg.StartSec {
					speechDur += seg.EndSec - seg.StartSec
				}
			}
		} else {
			silDur := 0.0
			for _, sil := range intel.Silences {
				silDur += sil.DurationSec
			}
			speechDur = dur - silDur
			if speechDur < 0 {
				speechDur = 0
			}
		}
		speechDensityPct := (speechDur / dur) * 100.0
		if speechDensityPct > 100 {
			speechDensityPct = 100
		} else if speechDensityPct < 0 {
			speechDensityPct = 0
		}
		sceneCutsPerMin := float64(len(intel.SceneCuts)) / (dur / 60.0)
		peakCount := len(intel.AudioPeaks)
		bpmRange := "75-105 BPM"
		if sceneCutsPerMin >= 15 || peakCount >= 8 {
			bpmRange = "120-145 BPM"
		} else if sceneCutsPerMin >= 6 || peakCount >= 3 {
			bpmRange = "100-125 BPM"
		}
		duckHint := "rhythmic/melodic bed works well"
		if speechDensityPct > 65 {
			duckHint = "sparse/ambient instrumentation recommended (high speech density)"
		}
		fmt.Fprintf(&b, "  musical_pacing_profile: speechDensityPct=%.0f%% | sceneCutsPerMin=%.1f | peakCount=%d | suggestedBPMRange=%s | duckingHint=%s\n",
			speechDensityPct, sceneCutsPerMin, peakCount, bpmRange, duckHint)
	}
	if len(intel.Silences) > 0 {
		limit := len(intel.Silences)
		if limit > 6 {
			limit = 6
		}
		var parts []string
		for _, s := range intel.Silences[:limit] {
			parts = append(parts, fmt.Sprintf("%.1f-%.1fs(%.1fs)", s.StartSec, s.EndSec, s.DurationSec))
		}
		fmt.Fprintf(&b, "  top_silences: %s\n", strings.Join(parts, ", "))

		totalD := intel.DurationSec
		if totalD <= 0 {
			totalD = clip.DurationSec
		}
		silPeaks := make([]clips.AudioPeak, 0, len(intel.Silences))
		for _, s := range intel.Silences {
			silPeaks = append(silPeaks, clips.AudioPeak{StartSec: s.StartSec, EndSec: s.EndSec})
		}
		if sws := clips.ComputeSpeechWindows(silPeaks, totalD); len(sws) > 0 {
			lim := len(sws)
			if lim > 14 {
				lim = 14
			}
			var swParts []string
			for _, w := range sws[:lim] {
				swParts = append(swParts, fmt.Sprintf("%.2f-%.2f", w.StartSec, w.EndSec))
			}
			fmt.Fprintf(&b, "  speech_windows (silencedetect): %s\n", strings.Join(swParts, ", "))
		}
	}
	if len(intel.AudioPeaks) > 0 {
		limit := len(intel.AudioPeaks)
		if limit > 6 {
			limit = 6
		}
		var parts []string
		for _, pk := range intel.AudioPeaks[:limit] {
			parts = append(parts, fmt.Sprintf("%.1fs(%.1fdB)", pk.TimeSec, pk.RMSdB))
		}
		fmt.Fprintf(&b, "  top_audio_peaks: %s\n", strings.Join(parts, ", "))
	}
	if len(intel.SceneCuts) > 0 {
		limit := len(intel.SceneCuts)
		if limit > 12 {
			limit = 12
		}
		var parts []string
		for _, c := range intel.SceneCuts[:limit] {
			parts = append(parts, fmt.Sprintf("%.1fs", c))
		}
		fmt.Fprintf(&b, "  scene_cuts_sample: %s\n", strings.Join(parts, ", "))
	}
	for _, sh := range intel.ContactSheets {
		fmt.Fprintf(&b, "  contact_sheet (%s, %.1f-%.1fs, %dx%d): `%s`\n",
			sh.Kind, sh.StartSec, sh.EndSec, sh.Cols, sh.Rows, sh.Path)
	}
	fmt.Fprintf(&b, "  intel_json: `%s`\n", IntelJSONPath(projectDir, clip.ID))

	if inline, ok := FormatInlineTranscript(intel.Segments, InlineTranscriptLimit); ok {
		fmt.Fprintf(&b, "  transcript_segments:\n%s\n", indentLines(inline, "    "))
	} else if len(intel.Segments) > 0 {
		fmt.Fprintf(&b, "  transcript_segments: (%d segments, >%d chars — read `%s` or `captions/%s.json` around candidate timestamps)\n",
			len(intel.Segments), InlineTranscriptLimit, IntelJSONPath(projectDir, clip.ID), clip.ID)
	}
	return b.String()
}

func indentLines(s, prefix string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = prefix + l
	}
	return strings.Join(lines, "\n")
}
