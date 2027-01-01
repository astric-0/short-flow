package editor

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// ExtractMomentClip writes a lightweight low-res MP4 (480px wide, 8fps, 64kbps audio)
// covering [startSec..endSec] so AI agents can inspect a specific video moment without reading the whole file.
func ExtractMomentClip(ctx context.Context, ffmpegPath, srcVideoPath string, startSec, endSec float64, outPath string) error {
	if strings.TrimSpace(ffmpegPath) == "" || strings.TrimSpace(srcVideoPath) == "" {
		return fmt.Errorf("ffmpeg and source video path required")
	}
	s := math.Max(0, startSec)
	e := math.Max(s+0.5, endSec)
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	part := outPath + ".part.mp4"
	_ = os.Remove(part)

	args := []string{
		"-y", "-hide_banner", "-loglevel", "error",
		"-ss", fmt.Sprintf("%.3f", s),
		"-t", fmt.Sprintf("%.3f", e-s),
		"-i", srcVideoPath,
		"-vf", "scale=480:-2:flags=fast_bilinear,fps=8",
		"-c:v", "libx264", "-preset", "ultrafast", "-crf", "30", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "64k", "-ac", "1",
		"-movflags", "+faststart",
		part,
	}
	cmd := exec.CommandContext(ctx, ffmpegPath, args...)
	applyHideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		_ = os.Remove(part)
		return fmt.Errorf("extract moment clip: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return os.Rename(part, outPath)
}

// ExtractMomentStrip renders a compact 3x2 low-res JPEG contact strip over [startSec..endSec].
func ExtractMomentStrip(ctx context.Context, ffmpegPath, srcVideoPath string, startSec, endSec float64, outJPG string) error {
	if strings.TrimSpace(ffmpegPath) == "" || strings.TrimSpace(srcVideoPath) == "" {
		return fmt.Errorf("ffmpeg and source video path required")
	}
	s := math.Max(0, startSec)
	e := math.Max(s+0.6, endSec)
	if err := os.MkdirAll(filepath.Dir(outJPG), 0o755); err != nil {
		return err
	}
	dur := e - s
	fpsExpr := fmt.Sprintf("%.4f", 6.0/dur)
	vf := fmt.Sprintf("fps=%s,scale=320:-1,tile=3x2", fpsExpr)

	args := []string{
		"-y", "-hide_banner", "-loglevel", "error",
		"-ss", fmt.Sprintf("%.3f", s),
		"-t", fmt.Sprintf("%.3f", dur),
		"-i", srcVideoPath,
		"-vf", vf,
		"-frames:v", "1", "-q:v", "5",
		outJPG,
	}
	cmd := exec.CommandContext(ctx, ffmpegPath, args...)
	applyHideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("extract moment strip: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// ExtractAudioSliceWAV extracts a short 16kHz mono WAV slice [startSec..endSec] for single-line re-expression.
func ExtractAudioSliceWAV(ctx context.Context, ffmpegPath, srcPath string, startSec, endSec float64, outWAV string) error {
	if strings.TrimSpace(ffmpegPath) == "" || strings.TrimSpace(srcPath) == "" {
		return fmt.Errorf("ffmpeg and source path required")
	}
	s := math.Max(0, startSec)
	e := math.Max(s+0.5, endSec)
	if err := os.MkdirAll(filepath.Dir(outWAV), 0o755); err != nil {
		return err
	}
	args := []string{
		"-y", "-hide_banner", "-loglevel", "error",
		"-ss", fmt.Sprintf("%.3f", s),
		"-t", fmt.Sprintf("%.3f", e-s),
		"-i", srcPath,
		"-vn", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le",
		outWAV,
	}
	cmd := exec.CommandContext(ctx, ffmpegPath, args...)
	applyHideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("extract audio slice: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// PreparePeakMoments extracts up to maxMoments low-res moment clips + 3x2 strips around top AudioPeaks.
type MomentArtifact struct {
	StartSec  float64 `json:"startSec"`
	EndSec    float64 `json:"endSec"`
	ClipMP4   string  `json:"clipMp4,omitempty"`
	StripJPG  string  `json:"stripJpg,omitempty"`
	PeakLabel string  `json:"peakLabel,omitempty"`
}

func PreparePeakMoments(ctx context.Context, ffmpegPath, srcVideoPath, momentsDir string, intel *ClipIntel, maxMoments int) []MomentArtifact {
	if ffmpegPath == "" || srcVideoPath == "" || intel == nil || len(intel.AudioPeaks) == 0 {
		return nil
	}
	if maxMoments <= 0 {
		maxMoments = 4
	}
	peaks := make([]AudioPeak, len(intel.AudioPeaks))
	copy(peaks, intel.AudioPeaks)
	sort.Slice(peaks, func(i, j int) bool { return peaks[i].RMSdB > peaks[j].RMSdB })

	var chosen []AudioPeak
	for _, pk := range peaks {
		tooClose := false
		for _, c := range chosen {
			if math.Abs(pk.TimeSec-c.TimeSec) < 4.5 {
				tooClose = true
				break
			}
		}
		if !tooClose {
			chosen = append(chosen, pk)
			if len(chosen) >= maxMoments {
				break
			}
		}
	}

	out := make([]MomentArtifact, 0, len(chosen))
	for i, pk := range chosen {
		s := math.Max(0, pk.TimeSec-2.5)
		e := pk.TimeSec + 3.0
		if intel.DurationSec > 0 && e > intel.DurationSec {
			e = intel.DurationSec
		}
		mp4Path := filepath.Join(momentsDir, fmt.Sprintf("peak_%d_%.0f.mp4", i+1, pk.TimeSec))
		jpgPath := filepath.Join(momentsDir, fmt.Sprintf("peak_%d_%.0f.jpg", i+1, pk.TimeSec))
		var art MomentArtifact
		art.StartSec = round3(s)
		art.EndSec = round3(e)
		art.PeakLabel = fmt.Sprintf("%s (%.1f dB @ %.1fs)", pk.Kind, pk.RMSdB, pk.TimeSec)
		if ExtractMomentClip(ctx, ffmpegPath, srcVideoPath, s, e, mp4Path) == nil {
			art.ClipMP4 = mp4Path
		}
		if ExtractMomentStrip(ctx, ffmpegPath, srcVideoPath, s, e, jpgPath) == nil {
			art.StripJPG = jpgPath
		}
		if art.ClipMP4 != "" || art.StripJPG != "" {
			out = append(out, art)
		}
	}
	return out
}
