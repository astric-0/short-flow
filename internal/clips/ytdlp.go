package clips

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// DownloadQuality presets supported by Clips Studio downloads.
const (
	QualityBest  = "best"
	Quality2160p = "2160"
	Quality1440p = "1440"
	Quality1080p = "1080"
	Quality720p  = "720"

	DefaultMaxParallel         = 1
	MaxParallelLimit           = 3
	DefaultConcurrentFragments = 2
	MaxConcurrentFragments     = 3
)

// ToolPaths reports which external media CLIs and JS runtimes are available on PATH.
type ToolPaths struct {
	YtDlp         string `json:"ytDlp"`
	FFmpeg        string `json:"ffmpeg"`
	FFprobe       string `json:"ffprobe"`
	JSRuntime     string `json:"jsRuntime"`     // "deno" | "node" | "bun" | ""
	JSRuntimePath string `json:"jsRuntimePath"` // resolved binary path on PATH
}

// DetectMediaTools resolves yt-dlp, ffmpeg, ffprobe, and a JS runtime (deno/node/bun) using lookPath.
func DetectMediaTools(lookPath func(string) (string, error)) ToolPaths {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	yt, _ := lookPath("yt-dlp")
	ff, _ := lookPath("ffmpeg")
	fp, _ := lookPath("ffprobe")
	jsName, jsPath := detectJSRuntime(lookPath)
	return ToolPaths{
		YtDlp:         yt,
		FFmpeg:        ff,
		FFprobe:       fp,
		JSRuntime:     jsName,
		JSRuntimePath: jsPath,
	}
}

func detectJSRuntime(lookPath func(string) (string, error)) (string, string) {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	for _, rt := range []string{"deno", "node", "bun"} {
		if p, err := lookPath(rt); err == nil && strings.TrimSpace(p) != "" {
			return rt, p
		}
	}
	return "", ""
}

// ValidateVideoDownloadTools fails fast with actionable install hints when yt-dlp,
// ffmpeg, or a JS runtime (deno/node/bun) is missing, preventing silent 360p fallbacks.
func ValidateVideoDownloadTools(tools ToolPaths) error {
	var missing []string
	if strings.TrimSpace(tools.YtDlp) == "" {
		missing = append(missing, "yt-dlp (install: winget install yt-dlp.yt-dlp)")
	}
	if strings.TrimSpace(tools.FFmpeg) == "" {
		missing = append(missing, "ffmpeg — required to merge HD/4K streams and cut clip ranges (install: winget install Gyan.FFmpeg)")
	}
	if strings.TrimSpace(tools.JSRuntime) == "" {
		missing = append(missing, "a JS runtime (deno, node, or bun) — required by yt-dlp for YouTube HD format extraction / EJS (install: winget install DenoLand.Deno or OpenJS.NodeJS.LTS)")
	}
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf("missing required download dependencies: %s. Restart ShortFlow after installing so PATH refreshes", strings.Join(missing, "; "))
}

// NormalizeDownloadQuality canonicalizes a quality preference to one of:
// "best" (default), "2160", "1440", "1080", or "720".
func NormalizeDownloadQuality(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "best", "max", "highest", "auto":
		return QualityBest
	case "2160", "2160p", "4k", "uhd":
		return Quality2160p
	case "1440", "1440p", "2k", "qhd":
		return Quality1440p
	case "1080", "1080p", "fhd":
		return Quality1080p
	case "720", "720p", "hd":
		return Quality720p
	default:
		return QualityBest
	}
}

// FormatSortAndSelector returns (-f, -S) for yt-dlp so highest resolution wins first
// (avoiding hard vcodec^=avc1 filters that cap YouTube at 1080p) while preferring H.264+AAC at equal height.
func FormatSortAndSelector(quality string) (formatExpr, sortExpr string) {
	q := NormalizeDownloadQuality(quality)
	if q == QualityBest {
		return "bv*+ba/b", "res,vcodec:h264,acodec:aac"
	}
	return fmt.Sprintf("bv*[height<=%s]+ba/b[height<=%s]/b", q, q),
		fmt.Sprintf("res:%s,vcodec:h264,acodec:aac", q)
}

// NormalizeConcurrentFragments clamps concurrent yt-dlp DASH/HLS fragments to 1..3 (default 2).
func NormalizeConcurrentFragments(n int) int {
	if n <= 0 {
		return DefaultConcurrentFragments
	}
	if n > MaxConcurrentFragments {
		return MaxConcurrentFragments
	}
	return n
}

// YtDlpAuthConfig configures optional documented yt-dlp authentication cookies (browser or cookies.txt).
type YtDlpAuthConfig struct {
	Browser    string `json:"browser"`    // "" | "firefox" | "chrome" | "edge" | "brave" | "opera"
	CookieFile string `json:"cookieFile"` // optional Netscape cookies.txt path
}

// YtDlpBaseArgs builds shared yt-dlp flags using the default concurrent fragment limit (2).
func YtDlpBaseArgs(lookPath func(string) (string, error), auth YtDlpAuthConfig) []string {
	return YtDlpBaseArgsWithFragments(lookPath, auth, DefaultConcurrentFragments)
}

// YtDlpBaseArgsWithFragments builds shared yt-dlp flags: JS runtime + EJS remote components,
// HTTP 429 pacing/backoff retries, bounded fragment concurrency (1..3), and optional auth cookies.
func YtDlpBaseArgsWithFragments(lookPath func(string) (string, error), auth YtDlpAuthConfig, fragments int) []string {
	var args []string
	if jsName, _ := detectJSRuntime(lookPath); jsName != "" {
		args = append(args, "--js-runtimes", jsName)
	}
	fragStr := fmt.Sprintf("%d", NormalizeConcurrentFragments(fragments))
	args = append(args,
		"--remote-components", "ejs:github",
		"--sleep-requests", "1",
		"--retries", "5",
		"--fragment-retries", "5",
		"--retry-sleep", "http:exp=2:30",
		"--retry-sleep", "fragment:exp=2:30",
		"--concurrent-fragments", fragStr,
	)
	if cf := strings.TrimSpace(auth.CookieFile); cf != "" {
		if st, err := os.Stat(cf); err == nil && !st.IsDir() {
			args = append(args, "--cookies", cf)
		}
	} else if br := strings.ToLower(strings.TrimSpace(auth.Browser)); br != "" {
		args = append(args, "--cookies-from-browser", br)
	}
	return args
}

// VideoDownloadArgsOptions configures pure yt-dlp CLI argument generation for video/clip downloads.
type VideoDownloadArgsOptions struct {
	URL                 string
	OutPath             string
	Quality             string
	ConcurrentFragments int
	HasRange            bool
	StartSec            float64
	EndSec              float64
	Progress            bool
	Auth                YtDlpAuthConfig
	LookPath            func(string) (string, error)
}

// BuildVideoDownloadArgs validates tools (yt-dlp, ffmpeg, JS runtime) and constructs yt-dlp CLI args.
func BuildVideoDownloadArgs(opts VideoDownloadArgsOptions) (string, []string, error) {
	tools := DetectMediaTools(opts.LookPath)
	if err := ValidateVideoDownloadTools(tools); err != nil {
		return "", nil, err
	}
	if strings.TrimSpace(opts.URL) == "" {
		return "", nil, errors.New("video URL is required")
	}
	if strings.TrimSpace(opts.OutPath) == "" {
		return "", nil, errors.New("output path is required")
	}

	args := YtDlpBaseArgsWithFragments(opts.LookPath, opts.Auth, opts.ConcurrentFragments)
	if opts.Progress {
		args = append(args, "--newline", "--progress")
	}
	formatExpr, sortExpr := FormatSortAndSelector(opts.Quality)
	args = append(args,
		"--no-playlist",
		"--no-part",
		"--force-overwrites",
		"--sleep-interval", "1",
		"--max-sleep-interval", "3",
		"-f", formatExpr,
		"-S", sortExpr,
		"--merge-output-format", "mp4",
		"--ffmpeg-location", filepath.Dir(tools.FFmpeg),
		"-o", opts.OutPath,
	)
	if opts.HasRange {
		args = append(args,
			"--download-sections", fmt.Sprintf("*%s-%s", formatYtSectionTime(opts.StartSec), formatYtSectionTime(opts.EndSec)),
			"--force-keyframes-at-cuts",
		)
	}
	args = append(args, opts.URL)
	return tools.YtDlp, args, nil
}

// BuildAudioSliceArgs validates tools and constructs yt-dlp args for downloading a clip audio slice.
func BuildAudioSliceArgs(
	lookPath func(string) (string, error),
	auth YtDlpAuthConfig,
	startSec, endSec float64,
	outPath, url string,
) (ToolPaths, []string, error) {
	tools := DetectMediaTools(lookPath)
	if err := ValidateVideoDownloadTools(tools); err != nil {
		return ToolPaths{}, nil, err
	}
	args := append(YtDlpBaseArgs(lookPath, auth),
		"--no-playlist",
		"--force-overwrites",
		"--download-sections", fmt.Sprintf("*%s-%s", formatYtSectionTime(startSec), formatYtSectionTime(endSec)),
		"-f", "bestaudio[ext=m4a]/bestaudio/best",
		"--ffmpeg-location", filepath.Dir(tools.FFmpeg),
		"-o", outPath,
		url,
	)
	return tools, args, nil
}

// BuildIngestMetadataArgs constructs fast metadata + VTT subtitle args (without heavy comment scraping).
func BuildIngestMetadataArgs(
	lookPath func(string) (string, error),
	auth YtDlpAuthConfig,
	outTemplate, url string,
) ([]string, error) {
	tools := DetectMediaTools(lookPath)
	if strings.TrimSpace(tools.YtDlp) == "" {
		return nil, errors.New("yt-dlp not found on PATH — install via winget install yt-dlp.yt-dlp")
	}
	args := append(YtDlpBaseArgs(lookPath, auth),
		"--skip-download",
		"--no-playlist",
		"--write-info-json",
		"--write-subs",
		"--write-auto-subs",
		"--sub-langs", "en.*,en",
		"--sub-format", "vtt",
		"--sleep-subtitles", "3",
		"-o", outTemplate,
		url,
	)
	return args, nil
}

// BuildIngestCommentsArgs constructs Phase 2 comment-only yt-dlp args so comment rate-limits
// never discard metadata or VTT subtitles fetched in Phase 1.
func BuildIngestCommentsArgs(
	lookPath func(string) (string, error),
	auth YtDlpAuthConfig,
	commentMode string,
	maxComments int,
	outTemplate, url string,
) []string {
	if maxComments <= 0 {
		maxComments = 500
	}
	args := append(YtDlpBaseArgs(lookPath, auth),
		"--skip-download",
		"--no-playlist",
		"--write-info-json",
		"--write-comments",
		"-o", outTemplate,
	)
	if strings.ToLower(strings.TrimSpace(commentMode)) != "all" {
		args = append(args, "--extractor-args", fmt.Sprintf("youtube:comment_sort=top;max_comments=%d,%d,all,100", maxComments, maxComments))
	}
	return append(args, url)
}

// FormatYtDlpError converts noisy 429 / sign-in / EJS / ffmpeg yt-dlp stderr into clear actionable hints.
func FormatYtDlpError(raw string) string {
	low := strings.ToLower(raw)
	if strings.Contains(low, "http error 429") || strings.Contains(low, "too many requests") || strings.Contains(low, "sign in to confirm") {
		return "YouTube rate-limited requests (HTTP 429 / sign-in required). Select a signed-in browser (Firefox works best while Chrome/Edge is open) or a cookies.txt file in Downloads → YouTube Cookies, lower Parallel slots, and retry. Details: " + truncateErr(raw, 220)
	}
	if strings.Contains(low, "could not copy chrome cookie") || strings.Contains(low, "failed to decrypt") || strings.Contains(low, "database is locked") {
		return "Could not read cookies from that browser (Chromium locks its cookies database while open). Close the browser, switch to Firefox, or export a cookies.txt file. Details: " + truncateErr(raw, 200)
	}
	if strings.Contains(low, "signature solving failed") || strings.Contains(low, "n challenge") || strings.Contains(low, "only images are available") || strings.Contains(low, "ejs") || strings.Contains(low, "js runtime") {
		return "yt-dlp could not solve YouTube's JS/EJS challenge for HD formats. Ensure Deno or Node.js is installed (winget install DenoLand.Deno) and yt-dlp is up to date (winget upgrade yt-dlp.yt-dlp). Details: " + truncateErr(raw, 220)
	}
	if strings.Contains(low, "ffmpeg is not installed") || (strings.Contains(low, "ffmpeg") && strings.Contains(low, "merging")) {
		return "ffmpeg is required to merge HD video+audio streams or cut clip ranges. Install via: winget install Gyan.FFmpeg and restart ShortFlow. Details: " + truncateErr(raw, 200)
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

// splitLinesOrCR splits scanner tokens on \n, \r\n, or bare \r so live yt-dlp/ffmpeg progress updates never stall.
func splitLinesOrCR(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		if data[i] == '\r' && i+1 < len(data) && data[i+1] == '\n' {
			return i + 2, data[:i], nil
		}
		if data[i] == '\r' && i+1 == len(data) && !atEOF {
			return 0, nil, nil
		}
		return i + 1, data[:i], nil
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}
