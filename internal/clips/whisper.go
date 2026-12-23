package clips

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"short-flow/internal/store"
	"strings"
	"time"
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
			Name:        "tiny.en",
			Label:       "Tiny (English)",
			SizeLabel:   "~75 MB",
			FileName:    "ggml-tiny.en.bin",
			DownloadURL: base + "ggml-tiny.en.bin",
			Notes:       "Fastest on CPU, lower accuracy on fast gaming callouts.",
		},
		{
			Name:        "base.en",
			Label:       "Base (English · Recommended)",
			SizeLabel:   "~142 MB",
			FileName:    "ggml-base.en.bin",
			DownloadURL: base + "ggml-base.en.bin",
			Notes:       "Best speed/accuracy balance for clip transcripts before AI cleanup.",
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
			st.Installed = true
			st.BinaryPath = cfg
			st.Source = "custom"
		}
	}
	if !st.Installed {
		managedDir := ManagedWhisperDir(baseDir)
		for _, candidate := range []string{"whisper-cli.exe", "main.exe", "whisper-cli"} {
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

type whisperJSONDoc struct {
	Transcription []struct {
		Offsets struct {
			From int64 `json:"from"`
			To   int64 `json:"to"`
		} `json:"offsets"`
		Text   string `json:"text"`
		Tokens []struct {
			Text string  `json:"text"`
			P    float64 `json:"p"`
		} `json:"tokens"`
	} `json:"transcription"`
}

// RunWhisperOnWAV runs whisper-cli.exe on a 16 kHz mono WAV file and parses timestamped CaptionLines.
func RunWhisperOnWAV(ctx context.Context, binaryPath, modelPath, wavPath string) ([]CaptionLine, error) {
	if _, err := os.Stat(binaryPath); err != nil {
		return nil, fmt.Errorf("whisper binary unavailable: %w", err)
	}
	if _, err := os.Stat(modelPath); err != nil {
		return nil, fmt.Errorf("whisper model unavailable: %w", err)
	}
	outPrefix := strings.TrimSuffix(wavPath, filepath.Ext(wavPath)) + "_whisper"
	cmd := exec.CommandContext(ctx, binaryPath,
		"-m", modelPath,
		"-f", wavPath,
		"-l", "en",
		"-ojf",
		"-np",
		"-of", outPrefix,
	)
	hideCommandWindow(cmd)
	var errBuf strings.Builder
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("whisper-cli failed: %s", msg)
	}
	raw, err := os.ReadFile(outPrefix + ".json")
	if err != nil {
		return nil, fmt.Errorf("read whisper JSON output: %w", err)
	}
	return ParseWhisperJSON(raw)
}

// ParseWhisperJSON converts whisper.cpp -ojf JSON output into sanitized CaptionLine entries,
// flagging low-confidence segments as unclear for AI audio double-check.
func ParseWhisperJSON(raw []byte) ([]CaptionLine, error) {
	var doc whisperJSONDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse whisper JSON: %w", err)
	}
	out := make([]CaptionLine, 0, len(doc.Transcription))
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
		unclear := strings.Contains(low, "[blank_audio]") ||
			strings.Contains(low, "[inaudible]") ||
			strings.Contains(low, "(inaudible)") ||
			(probCnt > 0 && avgConf < 0.45)
		if low == "[blank_audio]" || low == "[silence]" {
			continue
		}
		out = append(out, CaptionLine{
			ID:         fmt.Sprintf("line-%03d", len(out)+1),
			StartSec:   float64(seg.Offsets.From) / 1000.0,
			EndSec:     float64(seg.Offsets.To) / 1000.0,
			Speaker:    "Speaker",
			Text:       StripEmojisFromDialogue(txt),
			Unclear:    unclear,
			Confidence: avgConf,
		})
	}
	return out, nil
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
