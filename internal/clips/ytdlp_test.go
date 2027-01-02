package clips

import (
	"bufio"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func fakeLookPath(present map[string]string) func(string) (string, error) {
	return func(name string) (string, error) {
		if p, ok := present[name]; ok {
			return p, nil
		}
		return "", errors.New("not found: " + name)
	}
}

func hasFlagPair(args []string, flag, val string) bool {
	for i := 0; i < len(args)-1; i++ {
		if args[i] == flag && args[i+1] == val {
			return true
		}
	}
	return false
}

func TestDetectMediaToolsAndJSRuntimePriority(t *testing.T) {
	lp := fakeLookPath(map[string]string{
		"yt-dlp": `C:\tools\yt-dlp.exe`,
		"ffmpeg": `C:\tools\ffmpeg.exe`,
		"node":   `C:\Program Files\nodejs\node.exe`,
		"bun":    `C:\tools\bun.exe`,
	})
	tools := DetectMediaTools(lp)
	if tools.JSRuntime != "node" || tools.JSRuntimePath != `C:\Program Files\nodejs\node.exe` {
		t.Fatalf("expected node fallback when deno absent, got %+v", tools)
	}

	lpDeno := fakeLookPath(map[string]string{
		"yt-dlp": `C:\tools\yt-dlp.exe`,
		"ffmpeg": `C:\tools\ffmpeg.exe`,
		"deno":   `C:\tools\deno.exe`,
		"node":   `C:\Program Files\nodejs\node.exe`,
	})
	toolsDeno := DetectMediaTools(lpDeno)
	if toolsDeno.JSRuntime != "deno" {
		t.Fatalf("expected deno priority over node, got %+v", toolsDeno)
	}
}

func TestValidateVideoDownloadToolsFailsFastOnMissingDeps(t *testing.T) {
	if err := ValidateVideoDownloadTools(ToolPaths{
		YtDlp:     "yt-dlp.exe",
		FFmpeg:    "ffmpeg.exe",
		JSRuntime: "node",
	}); err != nil {
		t.Fatalf("expected valid tools to pass, got %v", err)
	}

	errNoFF := ValidateVideoDownloadTools(ToolPaths{
		YtDlp:     "yt-dlp.exe",
		JSRuntime: "node",
	})
	if errNoFF == nil || !strings.Contains(errNoFF.Error(), "ffmpeg") {
		t.Fatalf("expected actionable ffmpeg error, got %v", errNoFF)
	}

	errNoJS := ValidateVideoDownloadTools(ToolPaths{
		YtDlp:  "yt-dlp.exe",
		FFmpeg: "ffmpeg.exe",
	})
	if errNoJS == nil || !strings.Contains(errNoJS.Error(), "JS runtime") {
		t.Fatalf("expected actionable JS runtime error, got %v", errNoJS)
	}
}

func TestFormatSortAndSelector(t *testing.T) {
	fBest, sBest := FormatSortAndSelector("")
	if fBest != "bv*+ba/b" || sBest != "res,vcodec:h264,acodec:aac" {
		t.Fatalf("unexpected best selector: f=%q S=%q", fBest, sBest)
	}
	if strings.Contains(fBest, "vcodec^=avc1") || strings.Contains(fBest, "1080") {
		t.Fatalf("best selector must not hard-filter avc1 or cap at 1080p: %q", fBest)
	}

	f1440, s1440 := FormatSortAndSelector("2K")
	if f1440 != "bv*[height<=1440]+ba/b[height<=1440]/b" || s1440 != "res:1440,vcodec:h264,acodec:aac" {
		t.Fatalf("unexpected 1440p selector: f=%q S=%q", f1440, s1440)
	}

	f4k, s4k := FormatSortAndSelector("4k")
	if f4k != "bv*[height<=2160]+ba/b[height<=2160]/b" || s4k != "res:2160,vcodec:h264,acodec:aac" {
		t.Fatalf("unexpected 4K selector: f=%q S=%q", f4k, s4k)
	}
}

func TestBuildVideoDownloadArgsIncludesEJSBackoffAuthAndQuality(t *testing.T) {
	cookieFile := filepath.Join(t.TempDir(), "cookies.txt")
	if err := os.WriteFile(cookieFile, []byte("# Netscape HTTP Cookie File\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	lp := fakeLookPath(map[string]string{
		"yt-dlp": `C:\tools\yt-dlp.exe`,
		"ffmpeg": `C:\tools\ffmpeg\bin\ffmpeg.exe`,
		"node":   `C:\tools\node.exe`,
	})

	bin, args, err := BuildVideoDownloadArgs(VideoDownloadArgsOptions{
		URL:                 "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
		OutPath:             `C:\out\clip.mp4`,
		Quality:             "best",
		ConcurrentFragments: 3,
		HasRange:            true,
		StartSec:            65,
		EndSec:              95,
		Progress:            true,
		Auth:                YtDlpAuthConfig{CookieFile: cookieFile},
		LookPath:            lp,
	})
	if err != nil {
		t.Fatalf("BuildVideoDownloadArgs error: %v", err)
	}
	if bin != `C:\tools\yt-dlp.exe` {
		t.Fatalf("unexpected binary: %q", bin)
	}
	requiredPairs := [][2]string{
		{"--js-runtimes", "node"},
		{"--remote-components", "ejs:github"},
		{"--sleep-requests", "1"},
		{"--retries", "5"},
		{"--fragment-retries", "5"},
		{"--retry-sleep", "http:exp=2:30"},
		{"--retry-sleep", "fragment:exp=2:30"},
		{"--concurrent-fragments", "3"},
		{"--sleep-interval", "1"},
		{"--max-sleep-interval", "3"},
		{"--cookies", cookieFile},
		{"-f", "bv*+ba/b"},
		{"-S", "res,vcodec:h264,acodec:aac"},
		{"--merge-output-format", "mp4"},
		{"--ffmpeg-location", filepath.Dir(`C:\tools\ffmpeg\bin\ffmpeg.exe`)},
		{"--download-sections", "*01:05.00-01:35.00"},
	}
	for _, pair := range requiredPairs {
		if !hasFlagPair(args, pair[0], pair[1]) {
			t.Fatalf("missing flag pair %q %q in args: %v", pair[0], pair[1], args)
		}
	}
	if !slices.Contains(args, "--force-keyframes-at-cuts") || !slices.Contains(args, "--newline") {
		t.Fatalf("missing range/progress flags in args: %v", args)
	}
}

func TestBuildAudioSliceAndIngestArgs(t *testing.T) {
	lp := fakeLookPath(map[string]string{
		"yt-dlp": `C:\tools\yt-dlp.exe`,
		"ffmpeg": `C:\tools\ffmpeg.exe`,
		"deno":   `C:\tools\deno.exe`,
	})
	_, audioArgs, err := BuildAudioSliceArgs(lp, YtDlpAuthConfig{Browser: "firefox"}, 10, 25, "out.m4a", "https://youtu.be/aaaaaaaaaaa")
	if err != nil {
		t.Fatalf("BuildAudioSliceArgs error: %v", err)
	}
	if !hasFlagPair(audioArgs, "--cookies-from-browser", "firefox") || !hasFlagPair(audioArgs, "--js-runtimes", "deno") {
		t.Fatalf("audio slice args missing auth/js-runtime: %v", audioArgs)
	}

	metaArgs, err := BuildIngestMetadataArgs(lp, YtDlpAuthConfig{Browser: "firefox"}, "source.%(ext)s", "https://youtu.be/aaaaaaaaaaa")
	if err != nil {
		t.Fatalf("BuildIngestMetadataArgs error: %v", err)
	}
	if !hasFlagPair(metaArgs, "--sleep-subtitles", "3") || slices.Contains(metaArgs, "--write-comments") {
		t.Fatalf("Phase 1 ingest args should pace subtitles and omit --write-comments: %v", metaArgs)
	}

	cmtArgs := BuildIngestCommentsArgs(lp, YtDlpAuthConfig{Browser: "firefox"}, "smart", 250, "comments.%(ext)s", "https://youtu.be/aaaaaaaaaaa")
	if !slices.Contains(cmtArgs, "--write-comments") || !hasFlagPair(cmtArgs, "--extractor-args", "youtube:comment_sort=top;max_comments=250,250,all,100") {
		t.Fatalf("Phase 2 comment args mismatch: %v", cmtArgs)
	}
}

func TestFormatYtDlpErrorAndCRSplitter(t *testing.T) {
	if got := FormatYtDlpError("ERROR: [youtube] Signature solving failed: n challenge"); !strings.Contains(got, "EJS") {
		t.Fatalf("expected EJS hint, got %q", got)
	}
	if got := FormatYtDlpError("ERROR: ffmpeg is not installed"); !strings.Contains(got, "Gyan.FFmpeg") {
		t.Fatalf("expected ffmpeg hint, got %q", got)
	}

	sc := bufio.NewScanner(strings.NewReader("[download] 10%\r[download] 55%\r\n[download] 100%\n"))
	sc.Split(splitLinesOrCR)
	var lines []string
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if len(lines) != 3 || lines[1] != "[download] 55%" {
		t.Fatalf("unexpected CR split lines: %v", lines)
	}
}

func TestDownloadManagerQualityPersistenceAndMissingToolFailure(t *testing.T) {
	base := t.TempDir()
	noFFmpegLP := fakeLookPath(map[string]string{
		"yt-dlp": `C:\tools\yt-dlp.exe`,
		"node":   `C:\tools\node.exe`,
	})
	dm, err := NewDownloadManager(base, filepath.Join(base, "dl"), noFFmpegLP, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if dm.State().DefaultQuality != QualityBest {
		t.Fatalf("expected defaultQuality=best, got %q", dm.State().DefaultQuality)
	}

	st := dm.SetDefaultQuality("1440")
	if st.DefaultQuality != Quality1440p {
		t.Fatalf("expected 1440, got %q", st.DefaultQuality)
	}

	// Reload from disk to confirm persistence.
	dm2, err := NewDownloadManager(base, filepath.Join(base, "dl"), noFFmpegLP, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if dm2.State().DefaultQuality != Quality1440p {
		t.Fatalf("expected persisted defaultQuality=1440, got %q", dm2.State().DefaultQuality)
	}

	// Override runDownloadFn while testing enqueue snapshot so no background worker races TempDir cleanup.
	dm2.runDownloadFn = func(ctx context.Context, item DownloadItem, onProgress func(int, string, string, string)) (string, string, error) {
		return dm2.defaultRunDownload(ctx, item, onProgress)
	}
	st, errs := dm2.EnqueueStandaloneWithQuality("https://youtu.be/aaaaaaaaaaa", "", 0, "")
	if len(errs) != 0 || len(st.Items) != 1 || st.Items[0].Quality != Quality1440p {
		t.Fatalf("expected item with snapshotted quality 1440, got %+v errs=%v", st, errs)
	}
	// Wait briefly for the background enqueue worker to finish its fast pre-flight failure before TempDir cleanup.
	for i := 0; i < 40; i++ {
		if cur := dm2.State(); cur.RunningCount == 0 && cur.FailedCount == 1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if cur := dm2.State(); cur.FailedCount != 1 || !strings.Contains(cur.Items[0].Error, "ffmpeg") {
		t.Fatalf("expected background worker to fail fast with ffmpeg error, got %+v", cur)
	}
	_, _, runErr := dm2.defaultRunDownload(context.Background(), st.Items[0], func(int, string, string, string) {})
	if runErr == nil || !strings.Contains(runErr.Error(), "ffmpeg") {
		t.Fatalf("expected defaultRunDownload to fail fast when ffmpeg missing, got %v", runErr)
	}
}
