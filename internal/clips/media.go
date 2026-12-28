package clips

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"short-flow/internal/store"
	"strconv"
	"strings"
	"time"
)

type ytDLPMeta struct {
	ID             string       `json:"id"`
	Title          string       `json:"title"`
	Channel        string       `json:"channel"`
	Uploader       string       `json:"uploader"`
	Duration       float64      `json:"duration"`
	Thumbnail      string       `json:"thumbnail"`
	UploadDate     string       `json:"upload_date"`
	PlayableInEmb  *bool        `json:"playable_in_embed"`
	Comments       []ytComment  `json:"comments"`
}

type ytComment struct {
	ID        string `json:"id"`
	Author    string `json:"author"`
	Text      string `json:"text"`
	LikeCount int    `json:"like_count"`
	IsPinned  bool   `json:"is_pinned"`
	Timestamp int64  `json:"timestamp"`
}

var (
	ffmpegMeanVolRe = regexp.MustCompile(`silence_start:\s*([0-9.]+)`)
	ffmpegSilEndRe  = regexp.MustCompile(`silence_end:\s*([0-9.]+)`)
)

// ToolPaths reports which external media CLIs are available on PATH.
type ToolPaths struct {
	YtDlp   string `json:"ytDlp"`
	FFmpeg  string `json:"ffmpeg"`
	FFprobe string `json:"ffprobe"`
}

// DetectMediaTools resolves yt-dlp, ffmpeg, and ffprobe using exec.LookPath.
func DetectMediaTools(lookPath func(string) (string, error)) ToolPaths {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	yt, _ := lookPath("yt-dlp")
	ff, _ := lookPath("ffmpeg")
	fp, _ := lookPath("ffprobe")
	return ToolPaths{YtDlp: yt, FFmpeg: ff, FFprobe: fp}
}

// YtDlpAuthConfig configures optional documented yt-dlp authentication cookies (browser or cookies.txt).
type YtDlpAuthConfig struct {
	Browser    string `json:"browser"`    // "" | "firefox" | "chrome" | "edge" | "brave" | "opera"
	CookieFile string `json:"cookieFile"` // optional Netscape cookies.txt path
}

// YtDlpBaseArgs builds shared flags for yt-dlp: JS runtime detection (node/deno/bun),
// polite request pacing (--sleep-requests 1), and optional user-configured cookies.
func YtDlpBaseArgs(lookPath func(string) (string, error), auth YtDlpAuthConfig) []string {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	var args []string
	// yt-dlp 2026+ requires an explicit JS runtime flag when deno is absent.
	if _, err := lookPath("deno"); err == nil {
		args = append(args, "--js-runtimes", "deno")
	} else if _, err := lookPath("node"); err == nil {
		args = append(args, "--js-runtimes", "node")
	} else if _, err := lookPath("bun"); err == nil {
		args = append(args, "--js-runtimes", "bun")
	}
	args = append(args, "--sleep-requests", "1")
	if cf := strings.TrimSpace(auth.CookieFile); cf != "" {
		if st, err := os.Stat(cf); err == nil && !st.IsDir() {
			args = append(args, "--cookies", cf)
		}
	} else if br := strings.ToLower(strings.TrimSpace(auth.Browser)); br != "" {
		args = append(args, "--cookies-from-browser", br)
	}
	return args
}

// FormatYtDlpError converts noisy 429 / sign-in yt-dlp stderr into a clear actionable hint.
func FormatYtDlpError(raw string) string {
	low := strings.ToLower(raw)
	if strings.Contains(low, "http error 429") || strings.Contains(low, "too many requests") || strings.Contains(low, "sign in to confirm") {
		return "YouTube rate-limited anonymous requests (HTTP 429 / sign-in required). Select a signed-in browser (Firefox works best while Chrome/Edge is open) or a cookies.txt file in Downloads → YouTube Cookies, or pause parallel downloads and retry. Details: " + truncateErr(raw, 220)
	}
	if strings.Contains(low, "could not copy chrome cookie") || strings.Contains(low, "failed to decrypt") || strings.Contains(low, "database is locked") {
		return "Could not read cookies from that browser (Chromium locks its cookies database while open). Close the browser, switch to Firefox, or export a cookies.txt file. Details: " + truncateErr(raw, 200)
	}
	return raw
}

func truncateErr(s string, max int) string {
	clean := strings.Join(strings.Fields(s), " ")
	if len(clean) <= max {
		return clean
	}
	return clean[:max] + "..."
}

// IngestOptions controls how deeply yt-dlp fetches metadata, subtitles, and comments.
type IngestOptions struct {
	CommentMode string // "smart" (default, max 500 top+threads) | "all" | "none"
	MaxComments int
	Auth        YtDlpAuthConfig
	OnProgress  func(msg string)
}

// VideoCacheDir returns the strictly-local cache directory for one video inside a project.
func VideoCacheDir(proj Project, videoID string) string {
	return filepath.Join(proj.LocalDir, cacheDirName, videoID)
}

// IngestYouTubeVideo fetches metadata, auto-subs/manual VTT subtitles, and comments into cache/<videoID>/.
func (m *Manager) IngestYouTubeVideo(
	ctx context.Context,
	cfg Config,
	projectID, videoID string,
	opts IngestOptions,
	lookPath func(string) (string, error),
) (Project, VideoDigest, error) {
	tools := DetectMediaTools(lookPath)
	if tools.YtDlp == "" {
		return Project{}, VideoDigest{}, errors.New("yt-dlp not found on PATH — install via winget install yt-dlp.yt-dlp")
	}
	proj, err := m.findLocalProject(cfg.LocalDir, projectID)
	if err != nil {
		return Project{}, VideoDigest{}, err
	}
	vIdx := -1
	for i := range proj.Videos {
		if proj.Videos[i].ID == videoID {
			vIdx = i
			break
		}
	}
	if vIdx < 0 {
		return Project{}, VideoDigest{}, fmt.Errorf("video %q not found in project", videoID)
	}
	vid := &proj.Videos[vIdx]
	vid.IngestStatus = "ingesting"
	vid.IngestError = ""
	_, _ = m.SaveProject(proj)

	notify := func(s string) {
		if opts.OnProgress != nil {
			opts.OnProgress(s)
		}
	}

	vCache := VideoCacheDir(proj, videoID)
	if err := os.MkdirAll(vCache, 0o755); err != nil {
		return Project{}, VideoDigest{}, err
	}

	// Step 1: Fetch metadata + optional comments JSON via yt-dlp --write-info-json.
	commentMode := strings.ToLower(strings.TrimSpace(opts.CommentMode))
	if commentMode == "" {
		commentMode = "smart"
	}
	maxComments := opts.MaxComments
	if maxComments <= 0 {
		maxComments = 500
	}
	args := append(YtDlpBaseArgs(lookPath, opts.Auth),
		"--skip-download",
		"--no-playlist",
		"--write-info-json",
		"--write-subs",
		"--write-auto-subs",
		"--sub-langs", "en.*,en",
		"--sub-format", "vtt",
		"-o", filepath.Join(vCache, "source.%(ext)s"),
	)
	if commentMode != "none" {
		args = append(args, "--write-comments")
		if commentMode == "smart" {
			args = append(args, "--extractor-args", fmt.Sprintf("youtube:comment_sort=top;max_comments=%d,%d,all,100", maxComments, maxComments))
			notify(fmt.Sprintf("Fetching metadata, captions & top %d comments...", maxComments))
		} else {
			notify("Fetching metadata, captions & all comments (may take a while on large videos)...")
		}
	} else {
		notify("Fetching metadata & captions...")
	}
	args = append(args, vid.URL)

	cmd := exec.CommandContext(ctx, tools.YtDlp, args...)
	hideCommandWindow(cmd)
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		vid.IngestStatus = "error"
		vid.IngestError = err.Error()
		_, _ = m.SaveProject(proj)
		return Project{}, VideoDigest{}, err
	}
	if err := cmd.Start(); err != nil {
		vid.IngestStatus = "error"
		vid.IngestError = err.Error()
		_, _ = m.SaveProject(proj)
		return Project{}, VideoDigest{}, err
	}
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line != "" && (strings.Contains(line, "comment") || strings.Contains(line, "subtitle") || strings.Contains(line, "Downloading")) {
			notify(line)
		}
	}
	if waitErr := cmd.Wait(); waitErr != nil {
		// If info.json was written despite subtitle failure (e.g. 429 on secondary lang), continue safely.
		if _, stErr := os.Stat(filepath.Join(vCache, "source.info.json")); stErr != nil {
			msg := strings.TrimSpace(stderrBuf.String())
			if msg == "" {
				msg = waitErr.Error()
			}
			if ctx.Err() != nil {
				msg = "Canceled by user"
			} else {
				msg = FormatYtDlpError(msg)
			}
			vid.IngestStatus = "error"
			vid.IngestError = msg
			_, _ = m.SaveProject(proj)
			return Project{}, VideoDigest{}, errors.New(msg)
		}
	}

	// Step 2: Parse info.json + comments.
	digest := VideoDigest{VideoID: videoID}
	infoPath := filepath.Join(vCache, "source.info.json")
	if rawInfo, rErr := os.ReadFile(infoPath); rErr == nil {
		var meta ytDLPMeta
		if jErr := json.Unmarshal(rawInfo, &meta); jErr == nil {
			if strings.TrimSpace(meta.Title) != "" {
				vid.Title = strings.TrimSpace(meta.Title)
			}
			if meta.Channel != "" {
				vid.Channel = meta.Channel
			} else if meta.Uploader != "" {
				vid.Channel = meta.Uploader
			}
			vid.DurationSec = meta.Duration
			vid.ThumbnailURL = meta.Thumbnail
			if len(meta.UploadDate) == 8 {
				vid.PublishedAt = meta.UploadDate[:4] + "-" + meta.UploadDate[4:6] + "-" + meta.UploadDate[6:8]
			}
			if meta.PlayableInEmb != nil {
				vid.EmbedAllowed = *meta.PlayableInEmb
			} else {
				vid.EmbedAllowed = true
			}
			digest.Title = vid.Title
			digest.DurationSec = vid.DurationSec

			if len(meta.Comments) > 0 {
				rawComments := make([]RawComment, 0, len(meta.Comments))
				for _, c := range meta.Comments {
					rawComments = append(rawComments, RawComment{
						ID:        c.ID,
						Author:    c.Author,
						Text:      c.Text,
						LikeCount: c.LikeCount,
						IsPinned:  c.IsPinned,
						Timestamp: c.Timestamp,
					})
				}
				vid.HasComments = true
				vid.CommentsCount = len(rawComments)
				digest.CommentsTotal = len(rawComments)
				digest.Clusters = ClusterCommentsByTimestamp(rawComments, vid.DurationSec, 15, 18)
				digest.GeneralIdeas = ExtractGeneralIdeas(rawComments, 12)
				if cBytes, mErr := json.Marshal(rawComments); mErr == nil {
					_ = store.WriteAtomic(filepath.Join(vCache, "comments.json"), cBytes)
				}
				// Merge top general ideas into project contentIdeas without duplicating.
				existingIdea := map[string]bool{}
				for _, old := range proj.ContentIdeas {
					existingIdea[strings.ToLower(old)] = true
				}
				for _, idea := range digest.GeneralIdeas {
					if len(proj.ContentIdeas) >= 20 {
						break
					}
					if !existingIdea[strings.ToLower(idea)] {
						existingIdea[strings.ToLower(idea)] = true
						proj.ContentIdeas = append(proj.ContentIdeas, idea)
					}
				}
			}
		}
	}

	// Step 3: Parse first available English .vtt subtitle file cleanly.
	vttEntries, _ := filepath.Glob(filepath.Join(vCache, "source*.vtt"))
	if len(vttEntries) > 0 {
		if rawVTT, rErr := os.ReadFile(vttEntries[0]); rErr == nil {
			tLines := ParseVTTTranscript(string(rawVTT))
			if len(tLines) > 0 {
				vid.HasTranscript = true
				digest.TranscriptRows = len(tLines)
				if tBytes, mErr := json.Marshal(tLines); mErr == nil {
					_ = store.WriteAtomic(filepath.Join(vCache, "transcript.json"), tBytes)
				}
			}
		}
	}

	if dBytes, mErr := json.MarshalIndent(digest, "", "  "); mErr == nil {
		_ = store.WriteAtomic(filepath.Join(vCache, "digest.json"), append(dBytes, '\n'))
	}
	vid.IngestStatus = "ready"
	vid.AnalyzedAt = m.now().UTC().Format(time.RFC3339)

	saved, err := m.SaveProject(proj)
	return saved, digest, err
}

// ReadVideoDigest loads cache/<videoID>/digest.json if present.
func ReadVideoDigest(proj Project, videoID string) (VideoDigest, error) {
	raw, err := os.ReadFile(filepath.Join(VideoCacheDir(proj, videoID), "digest.json"))
	if err != nil {
		return VideoDigest{}, err
	}
	var d VideoDigest
	if err := json.Unmarshal(raw, &d); err != nil {
		return VideoDigest{}, err
	}
	return d, nil
}

// ReadVideoTranscript loads parsed VTT transcript lines from cache/<videoID>/transcript.json.
func ReadVideoTranscript(proj Project, videoID string) ([]CaptionLine, error) {
	raw, err := os.ReadFile(filepath.Join(VideoCacheDir(proj, videoID), "transcript.json"))
	if err != nil {
		return nil, err
	}
	var lines []CaptionLine
	if err := json.Unmarshal(raw, &lines); err != nil {
		return nil, err
	}
	return lines, nil
}

// DownloadClip cuts and saves [startSec - paddingSec, endSec + paddingSec] into project videos/*.mp4.
func (m *Manager) DownloadClip(
	ctx context.Context,
	cfg Config,
	projectID, clipID string,
	paddingSec float64,
	lookPath func(string) (string, error),
	onProgress func(msg string),
) (Project, ClipItem, error) {
	tools := DetectMediaTools(lookPath)
	if tools.YtDlp == "" {
		return Project{}, ClipItem{}, errors.New("yt-dlp not found on PATH")
	}
	proj, err := m.findLocalProject(cfg.LocalDir, projectID)
	if err != nil {
		return Project{}, ClipItem{}, err
	}
	cIdx := -1
	for i := range proj.Clips {
		if proj.Clips[i].ID == clipID {
			cIdx = i
			break
		}
	}
	if cIdx < 0 {
		return Project{}, ClipItem{}, fmt.Errorf("clip %q not found", clipID)
	}
	clip := &proj.Clips[cIdx]
	var vidURL string
	for _, v := range proj.Videos {
		if v.ID == clip.VideoID {
			vidURL = v.URL
			break
		}
	}
	if vidURL == "" && ytIDPattern.MatchString(strings.TrimSpace(clip.VideoID)) {
		vidURL = "https://www.youtube.com/watch?v=" + strings.TrimSpace(clip.VideoID)
	}
	if vidURL == "" {
		return Project{}, ClipItem{}, fmt.Errorf("source video %q not found in project", clip.VideoID)
	}
	if paddingSec < 0 {
		paddingSec = 0
	}
	start := math.Max(0, clip.StartSec-paddingSec)
	end := clip.EndSec + paddingSec
	vidDir := filepath.Join(proj.LocalDir, videosDirName)
	if err := os.MkdirAll(vidDir, 0o755); err != nil {
		return Project{}, ClipItem{}, err
	}
	fileName := fmt.Sprintf("%02d_%s-%s_%s.mp4",
		max(clip.Order, 1),
		strings.ReplaceAll(FormatTimestamp(start), ":", "m")+"s",
		strings.ReplaceAll(FormatTimestamp(end), ":", "m")+"s",
		slugify(clip.Title, 36),
	)
	outPath := filepath.Join(vidDir, fileName)
	section := fmt.Sprintf("*%s-%s", formatYtSectionTime(start), formatYtSectionTime(end))
	args := append(YtDlpBaseArgs(lookPath, YtDlpAuthConfig{}),
		"--no-playlist",
		"--no-part",
		"--force-overwrites",
		"--download-sections", section,
		"--force-keyframes-at-cuts",
		"-f", "bv*[height<=1080]+ba/b[height<=1080]/b",
		"--merge-output-format", "mp4",
		"-o", outPath,
	)
	if tools.FFmpeg != "" {
		args = append(args, "--ffmpeg-location", filepath.Dir(tools.FFmpeg))
	}
	args = append(args, vidURL)
	if onProgress != nil {
		onProgress(fmt.Sprintf("Downloading clip %q (%s - %s)...", clip.Title, FormatTimestamp(start), FormatTimestamp(end)))
	}
	cmd := exec.CommandContext(ctx, tools.YtDlp, args...)
	hideCommandWindow(cmd)
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderrBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		if ctx.Err() != nil {
			msg = "Canceled by user"
		} else {
			msg = FormatYtDlpError(msg)
		}
		return Project{}, ClipItem{}, errors.New(msg)
	}
	clip.VideoFileName = fileName
	clip.Status = ClipDownloaded
	clip.UpdatedAt = m.now().UTC().Format(time.RFC3339)

	saved, err := m.SaveProject(proj)
	var updated ClipItem
	for _, c := range saved.Clips {
		if c.ID == clipID {
			updated = c
			break
		}
	}
	return saved, updated, err
}

// WhisperVocalFilter isolates speech frequencies and levels quiet/screamed vocal dynamics for Whisper+Silero VAD.
const WhisperVocalFilter = "highpass=f=120,lowpass=f=7500,dynaudnorm=f=150:g=15:p=0.9"

func extractMono16kWAV(ctx context.Context, ffmpegBin, srcMediaPath, afFilter string, hasSlice bool, startSec, durSec float64, outWAVPath string) error {
	if strings.TrimSpace(ffmpegBin) == "" {
		return errors.New("ffmpeg not found on PATH")
	}
	if hasSlice && durSec <= 0 {
		return fmt.Errorf("invalid chunk duration %.2fs", durSec)
	}
	if err := os.MkdirAll(filepath.Dir(outWAVPath), 0o755); err != nil {
		return err
	}
	tmpPath := outWAVPath + ".part.wav"
	args := []string{"-y"}
	if hasSlice {
		if startSec < 0 {
			startSec = 0
		}
		args = append(args, "-ss", fmt.Sprintf("%.3f", startSec))
	}
	args = append(args, "-i", filepath.Clean(srcMediaPath))
	if hasSlice {
		args = append(args, "-t", fmt.Sprintf("%.3f", durSec))
	}
	args = append(args, "-vn")
	if strings.TrimSpace(afFilter) != "" {
		args = append(args, "-af", afFilter)
	}
	args = append(args, "-ar", "16000", "-ac", "1", "-c:a", "pcm_s16le", tmpPath)
	cmd := exec.CommandContext(ctx, ffmpegBin, args...)
	configureCancelTreeKill(cmd)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		_ = os.Remove(tmpPath)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("ffmpeg audio extract: %s", strings.TrimSpace(errBuf.String()))
	}
	if err := os.Rename(tmpPath, outWAVPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// ExtractAudioFile16kMonoWAV atomically extracts a 16 kHz mono PCM WAV file directly from a local media file.
func ExtractAudioFile16kMonoWAV(ctx context.Context, ffmpegBin, srcMediaPath, outWAVPath string) error {
	return extractMono16kWAV(ctx, ffmpegBin, srcMediaPath, "", false, 0, 0, outWAVPath)
}

// ExtractAudioChunk16kMonoWAV atomically extracts a [startSec, startSec+durSec] slice as a 16 kHz mono PCM WAV.
func ExtractAudioChunk16kMonoWAV(ctx context.Context, ffmpegBin, srcMediaPath string, startSec, durSec float64, outWAVPath string) error {
	return extractMono16kWAV(ctx, ffmpegBin, srcMediaPath, "", true, startSec, durSec, outWAVPath)
}

// ExtractVocalFile16kMonoWAV extracts a bandpass-filtered, dynamically leveled 16 kHz mono WAV strictly for Whisper+VAD input.
func ExtractVocalFile16kMonoWAV(ctx context.Context, ffmpegBin, srcMediaPath, outWAVPath string) error {
	return extractMono16kWAV(ctx, ffmpegBin, srcMediaPath, WhisperVocalFilter, false, 0, 0, outWAVPath)
}

// ExtractVocalChunk16kMonoWAV extracts a vocal-isolated [startSec, startSec+durSec] WAV slice strictly for Whisper+VAD input.
func ExtractVocalChunk16kMonoWAV(ctx context.Context, ffmpegBin, srcMediaPath string, startSec, durSec float64, outWAVPath string) error {
	return extractMono16kWAV(ctx, ffmpegBin, srcMediaPath, WhisperVocalFilter, true, startSec, durSec, outWAVPath)
}

// ExtractClipAudioWAV extracts a 16 kHz mono WAV slice for Whisper/audio checks (from local MP4 if available, else yt-dlp).
func ExtractClipAudioWAV(
	ctx context.Context,
	proj Project,
	clip ClipItem,
	outWAVPath string,
	lookPath func(string) (string, error),
) error {
	tools := DetectMediaTools(lookPath)
	if tools.FFmpeg == "" {
		return errors.New("ffmpeg not found on PATH")
	}
	if err := os.MkdirAll(filepath.Dir(outWAVPath), 0o755); err != nil {
		return err
	}
	// Fast path: extract directly from downloaded local clip MP4 when present.
	if clip.VideoFileName != "" {
		localMP4 := filepath.Join(proj.LocalDir, videosDirName, clip.VideoFileName)
		if st, err := os.Stat(localMP4); err == nil && !st.IsDir() {
			return ExtractAudioFile16kMonoWAV(ctx, tools.FFmpeg, localMP4, outWAVPath)
		}
	}
	if tools.YtDlp == "" {
		return errors.New("yt-dlp not found on PATH and clip video is not downloaded yet")
	}
	vidURL := ""
	for _, v := range proj.Videos {
		if v.ID == clip.VideoID {
			vidURL = v.URL
			break
		}
	}
	if vidURL == "" {
		return fmt.Errorf("video %q not found in project", clip.VideoID)
	}
	tmpRaw := strings.TrimSuffix(outWAVPath, filepath.Ext(outWAVPath)) + ".src.m4a"
	section := fmt.Sprintf("*%s-%s", formatYtSectionTime(clip.StartSec), formatYtSectionTime(clip.EndSec))
	cmd := exec.CommandContext(ctx, tools.YtDlp,
		"--no-playlist", "--force-overwrites",
		"--download-sections", section,
		"-f", "bestaudio[ext=m4a]/bestaudio/best",
		"-o", tmpRaw,
		vidURL,
	)
	hideCommandWindow(cmd)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("yt-dlp audio slice: %s", strings.TrimSpace(errBuf.String()))
	}
	ffCmd := exec.CommandContext(ctx, tools.FFmpeg,
		"-y", "-i", tmpRaw,
		"-vn", "-ar", "16000", "-ac", "1", "-c:a", "pcm_s16le",
		outWAVPath,
	)
	hideCommandWindow(ffCmd)
	errBuf.Reset()
	ffCmd.Stderr = &errBuf
	if err := ffCmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg wav convert: %s", strings.TrimSpace(errBuf.String()))
	}
	return nil
}

// DetectSilenceWindows runs ffmpeg silencedetect on audioPath to flag dead air segments cheaply (zero tokens).
func DetectSilenceWindows(ctx context.Context, audioPath string, noiseDB string, minDurSec float64, lookPath func(string) (string, error)) ([]AudioPeak, error) {
	tools := DetectMediaTools(lookPath)
	if tools.FFmpeg == "" {
		return nil, errors.New("ffmpeg not found on PATH")
	}
	if strings.TrimSpace(noiseDB) == "" {
		noiseDB = "-32dB"
	}
	if minDurSec <= 0 {
		minDurSec = 1.5
	}
	filter := fmt.Sprintf("silencedetect=noise=%s:d=%.2f", noiseDB, minDurSec)
	cmd := exec.CommandContext(ctx, tools.FFmpeg, "-i", audioPath, "-af", filter, "-f", "null", "-")
	configureCancelTreeKill(cmd)
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf
	_ = cmd.Run() // ffmpeg exits 0 on valid input; parse stderr below.
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	var peaks []AudioPeak
	var curStart float64
	hasStart := false
	for _, line := range strings.Split(stderrBuf.String(), "\n") {
		if m := ffmpegMeanVolRe.FindStringSubmatch(line); len(m) == 2 {
			if v, err := strconv.ParseFloat(m[1], 64); err == nil {
				curStart = v
				hasStart = true
			}
		} else if m := ffmpegSilEndRe.FindStringSubmatch(line); len(m) == 2 && hasStart {
			if v, err := strconv.ParseFloat(m[1], 64); err == nil {
				peaks = append(peaks, AudioPeak{StartSec: curStart, EndSec: v, Label: "silence"})
			}
			hasStart = false
		}
	}
	return peaks, nil
}

func formatYtSectionTime(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	h := int(sec) / 3600
	m := (int(sec) % 3600) / 60
	s := sec - float64(h*3600+m*60)
	if h > 0 {
		return fmt.Sprintf("%02d:%02d:%05.2f", h, m, s)
	}
	return fmt.Sprintf("%02d:%05.2f", m, s)
}
