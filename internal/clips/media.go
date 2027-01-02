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

	// Step 1: Fetch metadata + English VTT subtitles first (kept separate from heavy comment scraping
	// so YouTube 429s during comment pagination never discard metadata or transcripts).
	commentMode := strings.ToLower(strings.TrimSpace(opts.CommentMode))
	if commentMode == "" {
		commentMode = "smart"
	}
	maxComments := opts.MaxComments
	if maxComments <= 0 {
		maxComments = 500
	}
	metaArgs, err := BuildIngestMetadataArgs(lookPath, opts.Auth, filepath.Join(vCache, "source.%(ext)s"), vid.URL)
	if err != nil {
		vid.IngestStatus = "error"
		vid.IngestError = err.Error()
		_, _ = m.SaveProject(proj)
		return Project{}, VideoDigest{}, err
	}
	notify("Fetching metadata & captions...")

	cmd := exec.CommandContext(ctx, tools.YtDlp, metaArgs...)
	configureCancelTreeKill(cmd)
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
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	sc.Split(splitLinesOrCR)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line != "" && (strings.Contains(line, "subtitle") || strings.Contains(line, "Downloading") || strings.Contains(line, "Sleeping")) {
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

	// Step 1b: Optional comment scraping (isolated into comments.info.json; non-fatal if rate-limited).
	var commentMeta ytDLPMeta
	if commentMode != "none" {
		if commentMode == "smart" {
			notify(fmt.Sprintf("Fetching top %d comments...", maxComments))
		} else {
			notify("Fetching all comments (may take a while on large videos)...")
		}
		cArgs := BuildIngestCommentsArgs(lookPath, opts.Auth, commentMode, maxComments, filepath.Join(vCache, "comments.%(ext)s"), vid.URL)
		cCmd := exec.CommandContext(ctx, tools.YtDlp, cArgs...)
		configureCancelTreeKill(cCmd)
		var cErrBuf bytes.Buffer
		cCmd.Stderr = &cErrBuf
		if cErr := cCmd.Run(); cErr != nil {
			if ctx.Err() != nil {
				vid.IngestStatus = "error"
				vid.IngestError = "Canceled by user"
				_, _ = m.SaveProject(proj)
				return Project{}, VideoDigest{}, errors.New("Canceled by user")
			}
			cMsg := strings.TrimSpace(cErrBuf.String())
			if cMsg == "" {
				cMsg = cErr.Error()
			}
			vid.IngestError = "Comments skipped (metadata & captions saved): " + truncateErr(FormatYtDlpError(cMsg), 180)
			notify(vid.IngestError)
		} else if rawC, rErr := os.ReadFile(filepath.Join(vCache, "comments.info.json")); rErr == nil {
			_ = json.Unmarshal(rawC, &commentMeta)
		}
	}

	// Step 2: Parse info.json + comments.
	digest := VideoDigest{VideoID: videoID}
	infoPath := filepath.Join(vCache, "source.info.json")
	if rawInfo, rErr := os.ReadFile(infoPath); rErr == nil {
		var meta ytDLPMeta
		if jErr := json.Unmarshal(rawInfo, &meta); jErr == nil {
			if len(commentMeta.Comments) > 0 {
				meta.Comments = commentMeta.Comments
			}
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
	quality string,
	auth YtDlpAuthConfig,
	lookPath func(string) (string, error),
	onProgress func(msg string),
) (Project, ClipItem, error) {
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
	ytdlpBin, args, err := BuildVideoDownloadArgs(VideoDownloadArgsOptions{
		URL:      vidURL,
		OutPath:  outPath,
		Quality:  quality,
		HasRange: true,
		StartSec: start,
		EndSec:   end,
		Auth:     auth,
		LookPath: lookPath,
	})
	if err != nil {
		return Project{}, ClipItem{}, err
	}
	if onProgress != nil {
		onProgress(fmt.Sprintf("Downloading clip %q (%s - %s)...", clip.Title, FormatTimestamp(start), FormatTimestamp(end)))
	}
	cmd := exec.CommandContext(ctx, ytdlpBin, args...)
	configureCancelTreeKill(cmd)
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
	auth YtDlpAuthConfig,
	lookPath func(string) (string, error),
) error {
	tools := DetectMediaTools(lookPath)
	if tools.FFmpeg == "" {
		return errors.New("ffmpeg not found on PATH — install via: winget install Gyan.FFmpeg")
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
	vidURL := ""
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
		return fmt.Errorf("video %q not found in project", clip.VideoID)
	}
	tmpRaw := strings.TrimSuffix(outWAVPath, filepath.Ext(outWAVPath)) + ".src.m4a"
	checkedTools, args, err := BuildAudioSliceArgs(lookPath, auth, clip.StartSec, clip.EndSec, tmpRaw, vidURL)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, checkedTools.YtDlp, args...)
	configureCancelTreeKill(cmd)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("yt-dlp audio slice: %s", FormatYtDlpError(msg))
	}
	ffCmd := exec.CommandContext(ctx, checkedTools.FFmpeg,
		"-y", "-i", tmpRaw,
		"-vn", "-ar", "16000", "-ac", "1", "-c:a", "pcm_s16le",
		outWAVPath,
	)
	configureCancelTreeKill(ffCmd)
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
