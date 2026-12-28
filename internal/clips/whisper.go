package clips

import (
	"archive/zip"
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"short-flow/internal/store"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// WhisperModelSpec describes one supported whisper.cpp GGML model downloadable from Settings.
type WhisperModelSpec struct {
	Name        string `json:"name"`
	Label       string `json:"label"`
	SizeLabel   string `json:"sizeLabel"`
	DownloadURL string `json:"downloadUrl"`
	FileName    string `json:"fileName"`
	Notes       string `json:"notes"`
}

// WhisperStatus reports current local whisper.cpp binary and model availability.
type WhisperStatus struct {
	Installed       bool               `json:"installed"`
	BinaryPath      string             `json:"binaryPath,omitempty"`
	Source          string             `json:"source,omitempty"` // "custom" | "managed" | "path"
	ModelsDir       string             `json:"modelsDir"`
	InstalledModels []string           `json:"installedModels"`
	ActiveModel     string             `json:"activeModel"`
	CaptionMode     string             `json:"captionMode"` // "whisper_ai" | "whisper_only" | "ai_only"
	Catalog         []WhisperModelSpec `json:"catalog"`
}

// WhisperModelCatalog lists supported English/multilingual GGML models for whisper.cpp.
func WhisperModelCatalog() []WhisperModelSpec {
	const base = "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/"
	return []WhisperModelSpec{
		{
			Name:        "small",
			Label:       "Small (Multilingual · Recommended for Hinglish)",
			SizeLabel:   "~466 MB",
			FileName:    "ggml-small.bin",
			DownloadURL: base + "ggml-small.bin",
			Notes:       "Multilingual model for accurate Hinglish + gaming callouts.",
		},
		{
			Name:        "medium",
			Label:       "Medium (Multilingual)",
			SizeLabel:   "~1.5 GB",
			FileName:    "ggml-medium.bin",
			DownloadURL: base + "ggml-medium.bin",
			Notes:       "Highest multilingual accuracy; slower on CPU-only machines.",
		},
		{
			Name:        "tiny.en",
			Label:       "Tiny (English)",
			SizeLabel:   "~75 MB",
			FileName:    "ggml-tiny.en.bin",
			DownloadURL: base + "ggml-tiny.en.bin",
			Notes:       "Fastest on CPU, lower accuracy on fast gaming callouts.",
		},
		{
			Name:        "base.en",
			Label:       "Base (English)",
			SizeLabel:   "~142 MB",
			FileName:    "ggml-base.en.bin",
			DownloadURL: base + "ggml-base.en.bin",
			Notes:       "Fast English-only speed/accuracy balance.",
		},
		{
			Name:        "small.en",
			Label:       "Small (English)",
			SizeLabel:   "~466 MB",
			FileName:    "ggml-small.en.bin",
			DownloadURL: base + "ggml-small.en.bin",
			Notes:       "Sharper accuracy on accented/overlapping teammate comms.",
		},
		{
			Name:        "medium.en",
			Label:       "Medium (English)",
			SizeLabel:   "~1.5 GB",
			FileName:    "ggml-medium.en.bin",
			DownloadURL: base + "ggml-medium.en.bin",
			Notes:       "Highest English accuracy; slower on CPU-only machines.",
		},
	}
}

const (
	SileroVADFileName = "ggml-silero-v5.1.2.bin"
	SileroVADURL      = "https://huggingface.co/ggml-org/whisper-vad/resolve/main/ggml-silero-v5.1.2.bin"
)

// SileroVADPathIfInstalled returns the cached Silero VAD GGML path if already present (> 100 KB).
func SileroVADPathIfInstalled(baseDir string) string {
	if strings.TrimSpace(baseDir) == "" {
		return ""
	}
	p := filepath.Join(ManagedWhisperModelsDir(baseDir), SileroVADFileName)
	if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Size() > 100*1024 {
		return p
	}
	return ""
}

// EnsureSileroVADModel ensures ggml-silero-v5.1.2.bin (~885 KB) is present in ManagedWhisperModelsDir(baseDir),
// downloading it atomically if missing (reusing existing file if > 100 KB).
func EnsureSileroVADModel(ctx context.Context, baseDir string, onProgress func(msg string)) (string, error) {
	if existing := SileroVADPathIfInstalled(baseDir); existing != "" {
		return existing, nil
	}
	if strings.TrimSpace(baseDir) == "" {
		return "", errors.New("baseDir is required for Silero VAD download")
	}
	modelsDir := ManagedWhisperModelsDir(baseDir)
	if err := os.MkdirAll(modelsDir, 0o755); err != nil {
		return "", err
	}
	finalPath := filepath.Join(modelsDir, SileroVADFileName)
	partPath := finalPath + ".part"
	if onProgress != nil {
		onProgress("Downloading Silero VAD (~885 KB) for fast noise filtering...")
	}
	if err := downloadWithProgress(ctx, SileroVADURL, partPath, onProgress); err != nil {
		_ = os.Remove(partPath)
		return "", err
	}
	info, err := os.Stat(partPath)
	if err != nil || info.Size() <= 100*1024 {
		_ = os.Remove(partPath)
		return "", errors.New("downloaded Silero VAD file is invalid/too small")
	}
	if err := os.Rename(partPath, finalPath); err != nil {
		_ = os.Remove(partPath)
		return "", err
	}
	return finalPath, nil
}

// ManagedWhisperDir returns ShortFlow's self-contained whisper.cpp tool folder.
func ManagedWhisperDir(baseDir string) string {
	return filepath.Join(baseDir, "tools", "whisper")
}

// ManagedWhisperModelsDir returns ShortFlow's GGML model directory.
func ManagedWhisperModelsDir(baseDir string) string {
	return filepath.Join(ManagedWhisperDir(baseDir), "models")
}

// DetectWhisper inspects custom path, managed install dir, and PATH for whisper.cpp + installed GGML models.
func DetectWhisper(baseDir, configuredBinary, activeModel, captionMode string, lookPath func(string) (string, error)) WhisperStatus {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	modelsDir := ManagedWhisperModelsDir(baseDir)
	st := WhisperStatus{
		ModelsDir:       modelsDir,
		InstalledModels: []string{},
		ActiveModel:     activeModel,
		CaptionMode:     captionMode,
		Catalog:         WhisperModelCatalog(),
	}
	if st.ActiveModel == "" {
		st.ActiveModel = "base.en"
	}
	if st.CaptionMode == "" {
		st.CaptionMode = "whisper_ai"
	}

	if cfg := strings.TrimSpace(configuredBinary); cfg != "" {
		if info, err := os.Stat(cfg); err == nil && !info.IsDir() {
			chosen := cfg
			baseLow := strings.ToLower(filepath.Base(cfg))
			if baseLow == "main.exe" || baseLow == "main" {
				for _, alt := range []string{"whisper-cli.exe", "whisper-cli"} {
					cand := filepath.Join(filepath.Dir(cfg), alt)
					if aInfo, aErr := os.Stat(cand); aErr == nil && !aInfo.IsDir() {
						chosen = cand
						break
					}
				}
			}
			st.Installed = true
			st.BinaryPath = chosen
			st.Source = "custom"
		}
	}
	if !st.Installed {
		managedDir := ManagedWhisperDir(baseDir)
		for _, candidate := range []string{"whisper-cli.exe", "whisper-cli", "main.exe", "main"} {
			p := filepath.Join(managedDir, candidate)
			if info, err := os.Stat(p); err == nil && !info.IsDir() {
				st.Installed = true
				st.BinaryPath = p
				st.Source = "managed"
				break
			}
		}
	}
	if !st.Installed {
		for _, candidate := range []string{"whisper-cli", "whisper-cpp"} {
			if p, err := lookPath(candidate); err == nil && p != "" {
				st.Installed = true
				st.BinaryPath = p
				st.Source = "path"
				break
			}
		}
	}

	for _, spec := range st.Catalog {
		if info, err := os.Stat(filepath.Join(modelsDir, spec.FileName)); err == nil && !info.IsDir() && info.Size() > 1024*1024 {
			st.InstalledModels = append(st.InstalledModels, spec.Name)
		}
	}
	return st
}

type ghRelease struct {
	TagName string `json:"tag_name"`
	Draft   bool   `json:"draft"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func pickWhisperReleaseAsset(releases []ghRelease) (tag, assetName, dlURL string) {
	for _, rel := range releases {
		if rel.Draft {
			continue
		}
		for _, a := range rel.Assets {
			low := strings.ToLower(a.Name)
			if low == "whisper-bin-x64.zip" || (strings.Contains(low, "whisper-bin-x64") && strings.HasSuffix(low, ".zip")) {
				return rel.TagName, a.Name, a.BrowserDownloadURL
			}
		}
	}
	return "", "", ""
}

// InstallWhisperBinary downloads the latest official Windows x64 whisper.cpp release archive into baseDir/tools/whisper/.
// ggml-org/whisper.cpp publishes prebuilt Windows binaries on rolling bXXXX prereleases while vX.Y.Z tags may have 0 assets,
// so we scan recent releases and pick the newest one that actually ships whisper-bin-x64.zip.
func InstallWhisperBinary(ctx context.Context, baseDir string, onProgress func(msg string)) (string, error) {
	if onProgress != nil {
		onProgress("Checking latest whisper.cpp Windows release...")
	}
	reqCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, "https://api.github.com/repos/ggml-org/whisper.cpp/releases?per_page=15", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "ShortFlow-Desktop")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch whisper.cpp release metadata: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub release check returned HTTP %d", resp.StatusCode)
	}
	var releases []ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return "", fmt.Errorf("parse whisper.cpp release JSON: %w", err)
	}
	tagName, assetName, dlURL := pickWhisperReleaseAsset(releases)
	if dlURL == "" {
		return "", fmt.Errorf("no whisper-bin-x64.zip asset found in the last %d whisper.cpp releases", len(releases))
	}

	destDir := ManagedWhisperDir(baseDir)
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}
	zipPath := filepath.Join(destDir, assetName+".part")
	if onProgress != nil {
		onProgress(fmt.Sprintf("Downloading %s (%s)...", assetName, tagName))
	}
	if err := downloadWithProgress(ctx, dlURL, zipPath, onProgress); err != nil {
		return "", err
	}
	if onProgress != nil {
		onProgress("Extracting whisper-cli.exe and runtime libraries...")
	}
	exePath, err := extractWhisperZip(zipPath, destDir)
	if err != nil {
		return "", err
	}
	// Best-effort auto-download of Silero VAD (~885 KB) so Hinglish gaming clips stay loop-free.
	if _, vadErr := EnsureSileroVADModel(ctx, baseDir, onProgress); vadErr != nil {
		log.Printf("whisper Silero VAD optional fetch skipped (%v)", vadErr)
	}
	return exePath, nil
}

// DownloadWhisperModel streams a GGML .bin model from HuggingFace atomically into baseDir/tools/whisper/models/.
func DownloadWhisperModel(ctx context.Context, baseDir, modelName string, onProgress func(msg string)) (string, error) {
	var spec *WhisperModelSpec
	for _, s := range WhisperModelCatalog() {
		if strings.EqualFold(s.Name, strings.TrimSpace(modelName)) {
			cc := s
			spec = &cc
			break
		}
	}
	if spec == nil {
		return "", fmt.Errorf("unknown Whisper model %q", modelName)
	}
	modelsDir := ManagedWhisperModelsDir(baseDir)
	if err := os.MkdirAll(modelsDir, 0o755); err != nil {
		return "", err
	}
	finalPath := filepath.Join(modelsDir, spec.FileName)
	partPath := finalPath + ".part"
	if onProgress != nil {
		onProgress(fmt.Sprintf("Downloading %s (%s)...", spec.Label, spec.SizeLabel))
	}
	if err := downloadWithProgress(ctx, spec.DownloadURL, partPath, onProgress); err != nil {
		return "", err
	}
	if err := os.Rename(partPath, finalPath); err != nil {
		return "", err
	}
	return finalPath, nil
}

type WordTiming struct {
	Word       string  `json:"word"`
	StartSec   float64 `json:"startSec"`
	EndSec     float64 `json:"endSec"`
	Confidence float64 `json:"confidence,omitempty"`
}

type WhisperSegment struct {
	CaptionLine
}

type whisperJSONToken struct {
	Text    string  `json:"text"`
	P       float64 `json:"p"`
	TDTW    int64   `json:"t_dtw"`
	Offsets struct {
		From int64 `json:"from"`
		To   int64 `json:"to"`
	} `json:"offsets"`
}

type whisperJSONDoc struct {
	Transcription []struct {
		Offsets struct {
			From int64 `json:"from"`
			To   int64 `json:"to"`
		} `json:"offsets"`
		Text   string             `json:"text"`
		Tokens []whisperJSONToken `json:"tokens"`
	} `json:"transcription"`
}

// RunWhisperOnWAV runs whisper-cli.exe on a 16 kHz mono WAV file and parses timestamped CaptionLines.
func RunWhisperOnWAV(ctx context.Context, binaryPath, modelPath, wavPath string) ([]CaptionLine, error) {
	segs, err := RunWhisperDetailedOnWAV(ctx, binaryPath, modelPath, wavPath)
	if err != nil {
		return nil, err
	}
	out := make([]CaptionLine, len(segs))
	for i, s := range segs {
		out[i] = s.CaptionLine
	}
	return out, nil
}

const hinglishGamingPrompt = "Hinglish gaming commentary: bhai, headshot, spectre, clutch, arrey, dekha, kaise, chalo theek hai, bro, nice, reload, knife"

// IsMultilingualWhisperModel reports whether modelPath/modelName is multilingual (not *.en.bin).
func IsMultilingualWhisperModel(modelPathOrName string) bool {
	low := strings.ToLower(strings.TrimSpace(filepath.Base(modelPathOrName)))
	if low == "" {
		return false
	}
	if strings.HasSuffix(low, ".en.bin") || strings.HasSuffix(low, ".en") || strings.Contains(low, ".en.") {
		return false
	}
	return true
}

// WhisperDTWPreset maps a GGML model filename to a valid whisper.cpp -dtw preset.
// Returns "" for unknown custom models so -dtw is omitted safely.
func WhisperDTWPreset(modelPathOrName string) string {
	low := strings.ToLower(strings.TrimSpace(filepath.Base(modelPathOrName)))
	if low == "" {
		return ""
	}
	presets := []string{
		"large-v3", "large-v2", "large-v1",
		"medium.en", "medium",
		"small.en", "small",
		"base.en", "base",
		"tiny.en", "tiny",
	}
	for _, p := range presets {
		if low == p || strings.Contains(low, "ggml-"+p) || strings.HasPrefix(low, p+".") || strings.HasPrefix(low, p+"-") {
			return p
		}
	}
	return ""
}

// WhisperRunOptions controls threading, beam search, DTW timing, VAD filtering, and live -pp streaming.
type WhisperRunOptions struct {
	Language        string
	FastMode        bool          // true => -bo 1 -bs 1 -mc 64 (keeps Hinglish Latin prompt context)
	DisableDTW      bool          // true => omit -dtw to save significant CPU time
	Threads         int           // <= 0 defaults to min(runtime.NumCPU(), 4)
	VADModelPath    string        // optional Silero VAD model path
	VADThreshold    float64       // defaults to 0.30 when <= 0
	VADSpeechPadMs  int           // defaults to 300 when <= 0
	VADMinSpeechMs  int           // defaults to 150 when <= 0
	VADMinSilenceMs int           // defaults to 200 when <= 0
	VADMaxSpeechSec float64       // defaults to 5.5 when <= 0
	OnPercent       func(pct int) // optional 0..100 progress callback via -pp
}

func resolveWhisperThreads(requested int) int {
	if requested > 0 {
		return requested
	}
	n := runtime.NumCPU()
	if n > 4 {
		n = 4
	}
	if n < 1 {
		n = 1
	}
	return n
}

func buildWhisperArgsInternal(modelPath, wavPath, outPrefix, langMode string, withDTWAndSOW bool) []string {
	return buildWhisperArgsWithOpts(modelPath, wavPath, outPrefix, WhisperRunOptions{
		Language:   langMode,
		DisableDTW: !withDTWAndSOW,
	}, withDTWAndSOW, true, true)
}

func buildWhisperArgsWithOpts(modelPath, wavPath, outPrefix string, opts WhisperRunOptions, includeDTWAndSOW, includeFastFlags, includeVAD bool) []string {
	args := []string{
		"-m", modelPath,
		"-f", wavPath,
		"-t", strconv.Itoa(resolveWhisperThreads(opts.Threads)),
	}
	if !IsMultilingualWhisperModel(modelPath) {
		args = append(args, "-l", "en")
	} else {
		mode := strings.ToLower(strings.TrimSpace(opts.Language))
		switch mode {
		case "en":
			args = append(args, "-l", "en")
		case "hi", "hinglish":
			args = append(args, "-l", "hi", "--prompt", hinglishGamingPrompt)
		default: // "auto" or ""
			args = append(args, "-l", "auto", "--prompt", hinglishGamingPrompt)
		}
	}
	if opts.FastMode && includeFastFlags {
		args = append(args, "-bo", "1", "-bs", "1", "-mc", "64")
	}
	if includeVAD && strings.TrimSpace(opts.VADModelPath) != "" {
		vt := opts.VADThreshold
		if vt <= 0 {
			vt = 0.30
		}
		vp := opts.VADSpeechPadMs
		if vp <= 0 {
			vp = 300
		}
		vspd := opts.VADMinSpeechMs
		if vspd <= 0 {
			vspd = 150
		}
		vsd := opts.VADMinSilenceMs
		if vsd <= 0 {
			vsd = 200
		}
		vmsd := opts.VADMaxSpeechSec
		if vmsd <= 0 {
			vmsd = 5.5
		}
		args = append(args,
			"--vad",
			"-vm", opts.VADModelPath,
			"-vt", fmt.Sprintf("%.2f", vt),
			"-vp", strconv.Itoa(vp),
			"-vspd", strconv.Itoa(vspd),
			"-vsd", strconv.Itoa(vsd),
			"-vmsd", fmt.Sprintf("%.1f", vmsd),
		)
	}
	if includeDTWAndSOW {
		args = append(args, "-sow")
		if !opts.DisableDTW {
			if preset := WhisperDTWPreset(modelPath); preset != "" {
				args = append(args, "-dtw", preset)
			}
		}
	}
	if opts.OnPercent != nil && (includeDTWAndSOW || includeFastFlags || includeVAD) {
		args = append(args, "-ojf", "-pp", "-of", outPrefix)
	} else {
		args = append(args, "-ojf", "-np", "-of", outPrefix)
	}
	return args
}

// BuildWhisperArgs builds safe whisper-cli flags for English-only or multilingual Hinglish models.
func BuildWhisperArgs(modelPath, wavPath, outPrefix, langMode string) []string {
	return buildWhisperArgsInternal(modelPath, wavPath, outPrefix, langMode, true)
}

// RunWhisperDetailedOnWAV runs whisper-cli.exe on a 16 kHz mono WAV file and returns segments with validated word timings.
func RunWhisperDetailedOnWAV(ctx context.Context, binaryPath, modelPath, wavPath string) ([]WhisperSegment, error) {
	return RunWhisperDetailedWithLanguage(ctx, binaryPath, modelPath, wavPath, "hinglish")
}

// RunWhisperDetailedWithLanguage runs whisper-cli.exe with explicit language mode ("hinglish" | "en" | "auto" | "hi").
func RunWhisperDetailedWithLanguage(ctx context.Context, binaryPath, modelPath, wavPath, langMode string) ([]WhisperSegment, error) {
	return RunWhisperWithOptions(ctx, binaryPath, modelPath, wavPath, WhisperRunOptions{Language: langMode})
}

var whisperProgressRe = regexp.MustCompile(`(?i)progress\s*=\s*(\d{1,3})\s*%`)

func parseWhisperProgressChunk(chunk string) (int, bool) {
	m := whisperProgressRe.FindStringSubmatch(chunk)
	if len(m) != 2 {
		return 0, false
	}
	v, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, false
	}
	if v < 0 {
		v = 0
	}
	if v > 100 {
		v = 100
	}
	return v, true
}

func scanCRLF(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	for i, b := range data {
		if b == '\n' || b == '\r' {
			return i + 1, data[:i], nil
		}
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}

// RunWhisperWithOptions runs whisper-cli.exe with configurable speed/threading/DTW/VAD options,
// optional live -pp stderr progress streaming, and immediate process-tree termination on ctx cancel.
func RunWhisperWithOptions(ctx context.Context, binaryPath, modelPath, wavPath string, opts WhisperRunOptions) ([]WhisperSegment, error) {
	if _, err := os.Stat(binaryPath); err != nil {
		return nil, fmt.Errorf("whisper binary unavailable: %w", err)
	}
	if _, err := os.Stat(modelPath); err != nil {
		return nil, fmt.Errorf("whisper model unavailable: %w", err)
	}
	cleanOpts := opts
	if vp := strings.TrimSpace(cleanOpts.VADModelPath); vp != "" {
		if info, sErr := os.Stat(vp); sErr != nil || info.IsDir() || info.Size() <= 100*1024 {
			cleanOpts.VADModelPath = ""
		}
	}
	outPrefix := strings.TrimSuffix(wavPath, filepath.Ext(wavPath)) + "_whisper"
	runOnce := func(args []string, usePP bool) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		cmd := exec.CommandContext(ctx, binaryPath, args...)
		configureCancelTreeKill(cmd)
		if !usePP || cleanOpts.OnPercent == nil {
			var errBuf strings.Builder
			cmd.Stderr = &errBuf
			if err := cmd.Run(); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				msg := strings.TrimSpace(errBuf.String())
				if msg == "" {
					msg = err.Error()
				}
				return fmt.Errorf("whisper-cli failed: %s", msg)
			}
			return nil
		}

		cmd.Stdout = io.Discard
		stderrPipe, pErr := cmd.StderrPipe()
		if pErr != nil {
			return pErr
		}
		if sErr := cmd.Start(); sErr != nil {
			return sErr
		}
		var tail []string
		lastPct := -1
		lastEmit := time.Time{}
		scanner := bufio.NewScanner(stderrPipe)
		scanner.Buffer(make([]byte, 0, 8192), 64*1024)
		scanner.Split(scanCRLF)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			if pct, ok := parseWhisperProgressChunk(line); ok {
				now := time.Now()
				if lastPct < 0 || pct == 100 || pct-lastPct >= 2 || now.Sub(lastEmit) >= 250*time.Millisecond {
					if pct >= lastPct {
						lastPct = pct
						lastEmit = now
						cleanOpts.OnPercent(pct)
					}
				}
				continue
			}
			tail = append(tail, line)
			if len(tail) > 18 {
				tail = tail[len(tail)-18:]
			}
		}
		if wErr := cmd.Wait(); wErr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			msg := strings.TrimSpace(strings.Join(tail, " | "))
			if msg == "" {
				msg = wErr.Error()
			}
			return fmt.Errorf("whisper-cli failed: %s", msg)
		}
		if lastPct < 100 {
			cleanOpts.OnPercent(100)
		}
		return nil
	}
	args := buildWhisperArgsWithOpts(modelPath, wavPath, outPrefix, cleanOpts, true, true, true)
	if err := runOnce(args, cleanOpts.OnPercent != nil); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		log.Printf("whisper-cli warning (%v); retrying without optional -dtw/-sow/-mc/--vad/-pp flags", err)
		fallbackOpts := cleanOpts
		fallbackOpts.OnPercent = nil
		fallbackArgs := buildWhisperArgsWithOpts(modelPath, wavPath, outPrefix, fallbackOpts, false, false, false)
		if fbErr := runOnce(fallbackArgs, false); fbErr != nil {
			return nil, fbErr
		}
	}
	raw, err := os.ReadFile(outPrefix + ".json")
	if err != nil {
		return nil, fmt.Errorf("read whisper JSON output: %w", err)
	}
	return ParseWhisperDetailedJSON(raw)
}

// IsHallucinatedWhisperOutput reports whether Whisper output shows repetitive looping hallucination
// (for example, English-only models looping one phrase across non-English / Hinglish audio).
func IsHallucinatedWhisperOutput(lines []CaptionLine) bool {
	if len(lines) < 3 {
		return false
	}
	counts := map[string]int{}
	nonEmpty := 0
	maxCnt := 0
	for _, ln := range lines {
		norm := strings.ToLower(strings.TrimSpace(StripCaptionMetaTags(ln.Text)))
		if norm == "" {
			continue
		}
		nonEmpty++
		counts[norm]++
		if counts[norm] > maxCnt {
			maxCnt = counts[norm]
		}
	}
	if nonEmpty < 3 {
		return false
	}
	return maxCnt >= 3 && maxCnt*10 >= nonEmpty*6
}

// ParseWhisperJSON converts whisper.cpp -ojf JSON output into sanitized CaptionLine entries,
// flagging low-confidence segments as unclear for AI audio double-check.
func ParseWhisperJSON(raw []byte) ([]CaptionLine, error) {
	segs, err := ParseWhisperDetailedJSON(raw)
	if err != nil {
		return nil, err
	}
	out := make([]CaptionLine, len(segs))
	for i, s := range segs {
		out[i] = s.CaptionLine
	}
	return out, nil
}

func hasRepeatedPhraseInSegment(txt string) bool {
	fields := strings.Fields(strings.ToLower(StripCaptionMetaTags(txt)))
	clean := make([]string, 0, len(fields))
	for _, f := range fields {
		tok := strings.Trim(f, ".,!?;:\"'()-…")
		if tok != "" {
			clean = append(clean, tok)
		}
	}
	if len(clean) < 6 {
		return false
	}
	for gramLen := 1; gramLen <= 3; gramLen++ {
		if len(clean) < gramLen*3 {
			continue
		}
		counts := map[string]int{}
		for i := 0; i <= len(clean)-gramLen; i += gramLen {
			g := strings.Join(clean[i:i+gramLen], " ")
			counts[g]++
			if counts[g] >= 3 {
				return true
			}
		}
	}
	return false
}

// ParseWhisperDetailedJSON converts whisper.cpp -ojf JSON output into segments with word timings
// strictly clamped/validated against each parent segment's [StartSec, EndSec], rebasing VAD-compressed
// token offsets (#4046/#3754) and splitting overlong segments across >=0.35s internal token pauses.
func ParseWhisperDetailedJSON(raw []byte) ([]WhisperSegment, error) {
	var doc whisperJSONDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse whisper JSON: %w", err)
	}
	out := make([]WhisperSegment, 0, len(doc.Transcription))
	for _, seg := range doc.Transcription {
		txt := strings.TrimSpace(seg.Text)
		if txt == "" {
			continue
		}
		low := strings.ToLower(txt)
		var probSum float64
		var probCnt int
		for _, tk := range seg.Tokens {
			if strings.HasPrefix(tk.Text, "[_") {
				continue
			}
			probSum += tk.P
			probCnt++
		}
		avgConf := 0.0
		if probCnt > 0 {
			avgConf = probSum / float64(probCnt)
		}
		startSec := float64(seg.Offsets.From) / 1000.0
		endSec := float64(seg.Offsets.To) / 1000.0
		durSec := endSec - startSec
		sparseStretch := durSec >= 3.0 && float64(probCnt)/durSec < 1.2
		cleanText := StripEmojisFromDialogue(txt)
		unclear := strings.Contains(low, "[blank_audio]") ||
			strings.Contains(low, "[inaudible]") ||
			strings.Contains(low, "(inaudible)") ||
			(probCnt > 0 && avgConf < 0.48) ||
			sparseStretch ||
			hasRepeatedPhraseInSegment(cleanText)
		if low == "[blank_audio]" || low == "[silence]" {
			continue
		}

		// Upstream whisper.cpp #4046/#3754 VAD token-timeline guard:
		// When --vad skips earlier audio, token Offsets may live on compressed VAD timeline (starting near 0)
		// outside the parent segment's [startSec, endSec]. Rebase relative deltas cleanly onto [startSec, endSec].
		var tokDeltaShift float64
		outsideCnt, checkedCnt := 0, 0
		firstTokFrom := -1.0
		for _, tk := range seg.Tokens {
			if strings.HasPrefix(tk.Text, "[_") || tk.TDTW > 0 || tk.Offsets.To <= tk.Offsets.From {
				continue
			}
			ts := float64(tk.Offsets.From) / 1000.0
			te := float64(tk.Offsets.To) / 1000.0
			if firstTokFrom < 0 {
				firstTokFrom = ts
			}
			checkedCnt++
			if te < startSec-0.5 || ts > endSec+0.5 {
				outsideCnt++
			}
		}
		if startSec > 1.0 && checkedCnt > 0 && outsideCnt*2 > checkedCnt && firstTokFrom >= 0 {
			tokDeltaShift = startSec - firstTokFrom
		}

		type rawWord struct {
			word   string
			start  float64
			end    float64
			pSum   float64
			pCnt   int
			hasOff bool
		}
		var grouped []rawWord
		for ti, tk := range seg.Tokens {
			if strings.HasPrefix(tk.Text, "[_") {
				continue
			}
			var tStart, tEnd float64
			var hasOff bool
			if tk.TDTW > 0 {
				tStart = float64(tk.TDTW) / 100.0
				// Find end of DTW token using the next token's DTW timestamp, falling back to offset.to or parent endSec.
				tEnd = 0
				for nj := ti + 1; nj < len(seg.Tokens); nj++ {
					if strings.HasPrefix(seg.Tokens[nj].Text, "[_") {
						continue
					}
					if seg.Tokens[nj].TDTW > tk.TDTW {
						tEnd = float64(seg.Tokens[nj].TDTW) / 100.0
					}
					break
				}
				if tEnd <= tStart {
					offTo := float64(tk.Offsets.To)/1000.0 + tokDeltaShift
					if offTo > tStart {
						tEnd = offTo
					} else if endSec > tStart {
						tEnd = endSec
					} else {
						tEnd = tStart + 0.08
					}
				}
				if tStart < startSec && tStart >= startSec-0.25 {
					tStart = startSec
				}
				if tEnd > endSec && tEnd <= endSec+0.25 {
					tEnd = endSec
				}
				hasOff = tEnd > tStart
			} else {
				tStart = float64(tk.Offsets.From)/1000.0 + tokDeltaShift
				tEnd = float64(tk.Offsets.To)/1000.0 + tokDeltaShift
				if tStart < startSec {
					tStart = startSec
				}
				if tEnd > endSec && endSec > startSec {
					tEnd = endSec
				}
				hasOff = tEnd > tStart
			}
			startsNew := len(grouped) == 0 || strings.HasPrefix(tk.Text, " ")
			piece := strings.TrimSpace(StripEmojisFromDialogue(tk.Text))
			if piece == "" {
				continue
			}
			isPunctOnly := strings.Trim(piece, ".,!?;:\"'()-…") == ""
			if isPunctOnly && len(grouped) > 0 {
				cur := &grouped[len(grouped)-1]
				cur.word += piece
				if hasOff && tEnd > cur.end {
					cur.end = tEnd
				}
				continue
			}
			if startsNew {
				grouped = append(grouped, rawWord{
					word:   piece,
					start:  tStart,
					end:    tEnd,
					pSum:   tk.P,
					pCnt:   1,
					hasOff: hasOff,
				})
			} else {
				cur := &grouped[len(grouped)-1]
				cur.word += piece
				if hasOff {
					if !cur.hasOff || tStart < cur.start {
						cur.start = tStart
					}
					if !cur.hasOff || tEnd > cur.end {
						cur.end = tEnd
					}
					cur.hasOff = true
				}
				cur.pSum += tk.P
				cur.pCnt++
			}
		}

		// Keep real audio timings when at least half the words have valid offsets inside [startSec-0.25, endSec+0.25];
		// fill missing gaps rather than nuking the entire segment's DTW alignment.
		validAnchors := make([]WordTiming, 0, len(grouped))
		validCount := 0
		if len(grouped) > 0 && endSec > startSec {
			prevEnd := startSec
			for _, gw := range grouped {
				if !gw.hasOff || gw.end <= gw.start || gw.start < startSec-0.25 || gw.end > endSec+0.25 {
					continue
				}
				ws := gw.start
				we := gw.end
				if ws < startSec {
					ws = startSec
				}
				if we > endSec {
					we = endSec
				}
				if ws < prevEnd-0.05 {
					continue
				}
				if ws < prevEnd {
					ws = prevEnd
				}
				if we <= ws {
					continue
				}
				conf := avgConf
				if gw.pCnt > 0 {
					conf = gw.pSum / float64(gw.pCnt)
				}
				validAnchors = append(validAnchors, WordTiming{
					Word:       gw.word,
					StartSec:   ws,
					EndSec:     we,
					Confidence: conf,
				})
				validCount++
				prevEnd = we
			}
		}

		hasRealAnchors := len(grouped) > 0 && validCount*2 >= len(grouped) && len(validAnchors) > 0
		var words []WordTiming
		if hasRealAnchors {
			if validCount == len(grouped) {
				words = validAnchors
			} else {
				words = RemapWordTimingsToText(cleanText, startSec, endSec, avgConf, validAnchors)
			}
			// Tighten trailing VAD pad overshoot when last real token ended well before parent seg.Offsets.To.
			lastTokEnd := words[len(words)-1].EndSec
			if endSec-lastTokEnd > 0.6 && lastTokEnd > startSec+0.15 {
				endSec = math.Min(endSec, lastTokEnd+0.12)
			}
		} else {
			words = InterpolateWordTimings(cleanText, startSec, endSec, avgConf)
		}

		// Split overlong segments (>3.5s or >=9 words) on internal token pauses >= 0.35s
		// so snappy gamer speech doesn't stay glued into 6-10s multi-beat lines.
		var splitSlices [][]WordTiming
		if hasRealAnchors && len(words) >= 2 && (endSec-startSec > 3.5 || len(words) >= 9) {
			curStart := 0
			for wi := 0; wi < len(words)-1; wi++ {
				if words[wi+1].StartSec-words[wi].EndSec >= 0.35 {
					splitSlices = append(splitSlices, words[curStart:wi+1])
					curStart = wi + 1
				}
			}
			if curStart < len(words) {
				splitSlices = append(splitSlices, words[curStart:])
			}
		}
		if len(splitSlices) > 1 {
			for si, sl := range splitSlices {
				if len(sl) == 0 {
					continue
				}
				var sb strings.Builder
				var sConfSum float64
				for k, w := range sl {
					if k > 0 {
						sb.WriteByte(' ')
					}
					sb.WriteString(w.Word)
					sConfSum += w.Confidence
				}
				subText := strings.TrimSpace(sb.String())
				if subText == "" {
					continue
				}
				subStart := sl[0].StartSec
				if si == 0 && startSec < subStart && subStart-startSec <= 0.35 {
					subStart = startSec
				}
				subEnd := sl[len(sl)-1].EndSec
				if subEnd <= subStart {
					subEnd = subStart + 0.2
				}
				subConf := avgConf
				if len(sl) > 0 && sConfSum > 0 {
					subConf = sConfSum / float64(len(sl))
				}
				out = append(out, WhisperSegment{
					CaptionLine: CaptionLine{
						ID:         fmt.Sprintf("line-%03d", len(out)+1),
						StartSec:   math.Round(subStart*1000) / 1000,
						EndSec:     math.Round(subEnd*1000) / 1000,
						Speaker:    "Speaker",
						Text:       subText,
						Unclear:    unclear || hasRepeatedPhraseInSegment(subText),
						Confidence: subConf,
						Words:      sl,
					},
				})
			}
			continue
		}

		out = append(out, WhisperSegment{
			CaptionLine: CaptionLine{
				ID:         fmt.Sprintf("line-%03d", len(out)+1),
				StartSec:   startSec,
				EndSec:     endSec,
				Speaker:    "Speaker",
				Text:       cleanText,
				Unclear:    unclear,
				Confidence: avgConf,
				Words:      words,
			},
		})
	}
	// Signal 3: Detect isolated Devanagari script flips inside a predominantly Latin pass.
	totalLatin, totalDev := 0, 0
	type scriptCounts struct{ lat, dev int }
	segScripts := make([]scriptCounts, len(out))
	for i, seg := range out {
		var lc, dc int
		for _, r := range seg.Text {
			if unicode.In(r, unicode.Devanagari) {
				dc++
			} else if unicode.IsLetter(r) && r <= unicode.MaxASCII {
				lc++
			}
		}
		segScripts[i] = scriptCounts{lat: lc, dev: dc}
		totalLatin += lc
		totalDev += dc
	}
	if totalLatin >= totalDev*2 {
		for i := range out {
			if segScripts[i].dev > segScripts[i].lat {
				out[i].Unclear = true
			}
		}
	}
	return out, nil
}

// InterpolateWordTimings distributes words proportionally by character length inside [startSec, endSec].
func InterpolateWordTimings(text string, startSec, endSec, conf float64) []WordTiming {
	fields := strings.Fields(strings.TrimSpace(text))
	if len(fields) == 0 || endSec <= startSec {
		return nil
	}
	totalChars := 0
	for _, f := range fields {
		totalChars += len([]rune(f))
	}
	if totalChars <= 0 {
		totalChars = len(fields)
	}
	dur := endSec - startSec
	cursor := startSec
	out := make([]WordTiming, 0, len(fields))
	for i, f := range fields {
		frac := float64(len([]rune(f))) / float64(totalChars)
		wEnd := cursor + dur*frac
		if i == len(fields)-1 || wEnd > endSec {
			wEnd = endSec
		}
		out = append(out, WordTiming{
			Word:       f,
			StartSec:   cursor,
			EndSec:     wEnd,
			Confidence: conf,
		})
		cursor = wEnd
	}
	return out
}

func downloadWithProgress(ctx context.Context, rawURL, destPath string, onProgress func(msg string)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "ShortFlow-Desktop")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download returned HTTP %d", resp.StatusCode)
	}
	f, err := os.Create(destPath)
	if err != nil {
		return err
	}
	buf := make([]byte, 64*1024)
	var done int64
	total := resp.ContentLength
	lastEmit := time.Now()
	for {
		n, rErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := f.Write(buf[:n]); wErr != nil {
				_ = f.Close()
				return wErr
			}
			done += int64(n)
			if onProgress != nil && time.Since(lastEmit) >= 250*time.Millisecond {
				lastEmit = time.Now()
				if total > 0 {
					onProgress(fmt.Sprintf("Downloading: %.1f / %.1f MB (%d%%)",
						float64(done)/(1024*1024), float64(total)/(1024*1024), done*100/total))
				} else {
					onProgress(fmt.Sprintf("Downloading: %.1f MB", float64(done)/(1024*1024)))
				}
			}
		}
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			_ = f.Close()
			return rErr
		}
	}
	return f.Close()
}

func extractWhisperZip(zipPath, destDir string) (string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", err
	}
	defer zr.Close()
	foundExe := ""
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		base := filepath.Base(f.Name)
		low := strings.ToLower(base)
		if !strings.HasSuffix(low, ".exe") && !strings.HasSuffix(low, ".dll") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			return "", err
		}
		outPath := filepath.Join(destDir, base)
		if err := store.WriteAtomic(outPath, data); err != nil {
			return "", err
		}
		if low == "whisper-cli.exe" || (low == "main.exe" && foundExe == "") {
			foundExe = outPath
		}
	}
	if foundExe == "" {
		return "", errors.New("whisper-cli.exe not found inside downloaded archive")
	}
	return foundExe, nil
}
