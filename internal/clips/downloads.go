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
	"sync"
	"time"
)

// DownloadStatus tracks lifecycle of one clip/video download queue item.
type DownloadStatus string

const (
	DLQueued      DownloadStatus = "queued"
	DLDownloading DownloadStatus = "downloading"
	DLCompleted   DownloadStatus = "completed"
	DLFailed      DownloadStatus = "failed"
	DLCanceled    DownloadStatus = "canceled"
)

// DownloadItem represents one project clip or standalone YouTube URL/range in the Download Manager.
type DownloadItem struct {
	ID           string         `json:"id"`
	SourceType   string         `json:"sourceType"` // "project_clip" | "standalone"
	ProjectID    string         `json:"projectId,omitempty"`
	ProjectTitle string         `json:"projectTitle,omitempty"`
	ClipID       string         `json:"clipId,omitempty"`
	VideoID      string         `json:"videoId"`
	URL          string         `json:"url"`
	Title        string         `json:"title"`
	StartSec     float64        `json:"startSec,omitempty"`
	EndSec       float64        `json:"endSec,omitempty"`
	PaddingSec   float64        `json:"paddingSec,omitempty"`
	OutDir       string         `json:"outDir"`
	OutputFile   string         `json:"outputFile,omitempty"`
	OutputPath   string         `json:"outputPath,omitempty"`
	Status       DownloadStatus `json:"status"`
	Progress     int            `json:"progress"` // 0..100, or -1 indeterminate
	Speed        string         `json:"speed,omitempty"`
	ETA          string         `json:"eta,omitempty"`
	Detail       string         `json:"detail,omitempty"`
	Error        string         `json:"error,omitempty"`
	ForcedStart  bool           `json:"forcedStart,omitempty"`
	CreatedAt    string         `json:"createdAt"`
	StartedAt    string         `json:"startedAt,omitempty"`
	EndedAt      string         `json:"endedAt,omitempty"`
}

// DownloadState is the persisted + live snapshot served to the Downloads tab.
type DownloadState struct {
	MaxParallel    int            `json:"maxParallel"`
	DefaultOutDir  string         `json:"defaultOutDir"`
	RunningCount   int            `json:"runningCount"`
	QueuedCount    int            `json:"queuedCount"`
	CompletedCount int            `json:"completedCount"`
	FailedCount    int            `json:"failedCount"`
	Items          []DownloadItem `json:"items"`
}

type downloadStoreDoc struct {
	MaxParallel   int            `json:"maxParallel"`
	DefaultOutDir string         `json:"defaultOutDir"`
	Items         []DownloadItem `json:"items"`
}

// DownloadManager manages parallel yt-dlp downloads for both project clips and standalone URLs/ranges.
type DownloadManager struct {
	mu                sync.Mutex
	storePath         string
	doc               downloadStoreDoc
	cancels           map[string]context.CancelFunc
	lookPath          func(string) (string, error)
	authFn            func() YtDlpAuthConfig
	onChange          func(DownloadState)
	onProjectClipDone func(projectID, clipID, fileName string)
	runDownloadFn     func(ctx context.Context, item DownloadItem, onProgress func(pct int, speed, eta, detail string)) (string, string, error)
	now               func() time.Time
}

var (
	ytProgressPctRe   = regexp.MustCompile(`\[download\]\s+([0-9]+(?:\.[0-9]+)?)%`)
	ytProgressSpeedRe = regexp.MustCompile(`\bat\s+([0-9.]+\s*[KMGTP]?i?B/s)`)
	ytProgressETARe   = regexp.MustCompile(`\bETA\s+([0-9:]+)`)
	batchRangeRe      = regexp.MustCompile(`^((?:\d{1,2}:)?\d{1,2}:\d{2}|\d+(?:\.\d+)?)\s*[-–—]\s*((?:\d{1,2}:)?\d{1,2}:\d{2}|\d+(?:\.\d+)?)$`)
)

// NewDownloadManager loads persisted download state from baseDir/clips_downloads.json (default maxParallel=2).
func NewDownloadManager(
	baseDir string,
	defaultOutDir string,
	lookPath func(string) (string, error),
	onChange func(DownloadState),
	onProjectClipDone func(projectID, clipID, fileName string),
) (*DownloadManager, error) {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	dm := &DownloadManager{
		storePath: filepath.Join(baseDir, "clips_downloads.json"),
		doc: downloadStoreDoc{
			MaxParallel:   2,
			DefaultOutDir: defaultOutDir,
			Items:         []DownloadItem{},
		},
		cancels:           map[string]context.CancelFunc{},
		lookPath:          lookPath,
		onChange:          onChange,
		onProjectClipDone: onProjectClipDone,
		now:               time.Now,
	}
	dm.runDownloadFn = dm.defaultRunDownload

	raw, err := os.ReadFile(dm.storePath)
	if errors.Is(err, os.ErrNotExist) {
		return dm, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read clips downloads: %w", err)
	}
	if len(strings.TrimSpace(string(raw))) > 0 {
		var loaded downloadStoreDoc
		if err := json.Unmarshal(raw, &loaded); err != nil {
			return nil, fmt.Errorf("parse clips downloads: %w", err)
		}
		if loaded.MaxParallel < 1 {
			loaded.MaxParallel = 2
		}
		if loaded.MaxParallel > 8 {
			loaded.MaxParallel = 8
		}
		if strings.TrimSpace(loaded.DefaultOutDir) == "" {
			loaded.DefaultOutDir = defaultOutDir
		}
		// Any job stuck in "downloading" from a previous app close transitions back to queued cleanly.
		for i := range loaded.Items {
			if loaded.Items[i].Status == DLDownloading {
				loaded.Items[i].Status = DLQueued
				loaded.Items[i].Detail = "Re-queued after restart"
				loaded.Items[i].Progress = 0
			}
		}
		dm.doc = loaded
	}
	return dm, nil
}

// SetAuthProvider registers a callback supplying current yt-dlp cookie settings (browser or cookies.txt).
func (dm *DownloadManager) SetAuthProvider(fn func() YtDlpAuthConfig) {
	dm.mu.Lock()
	dm.authFn = fn
	dm.mu.Unlock()
}

// State returns an immutable snapshot of the Download Manager queue and counters.
func (dm *DownloadManager) State() DownloadState {
	dm.mu.Lock()
	defer dm.mu.Unlock()
	return dm.snapshotLocked()
}

func (dm *DownloadManager) snapshotLocked() DownloadState {
	itemsCopy := make([]DownloadItem, len(dm.doc.Items))
	copy(itemsCopy, dm.doc.Items)
	st := DownloadState{
		MaxParallel:   dm.doc.MaxParallel,
		DefaultOutDir: dm.doc.DefaultOutDir,
		Items:         itemsCopy,
	}
	for _, it := range itemsCopy {
		switch it.Status {
		case DLDownloading:
			st.RunningCount++
		case DLQueued:
			st.QueuedCount++
		case DLCompleted:
			st.CompletedCount++
		case DLFailed:
			st.FailedCount++
		}
	}
	return st
}

// SetMaxParallel changes the concurrency limit (1..8) and immediately dispatches waiting items if increased.
func (dm *DownloadManager) SetMaxParallel(n int) DownloadState {
	if n < 1 {
		n = 1
	}
	if n > 8 {
		n = 8
	}
	dm.mu.Lock()
	dm.doc.MaxParallel = n
	_ = dm.saveLocked()
	toStart := dm.claimNextLocked()
	snap := dm.snapshotLocked()
	dm.mu.Unlock()
	dm.emit(snap)
	dm.launch(toStart)
	return snap
}

// SetDefaultOutDir updates the default output folder for standalone (non-project) downloads.
func (dm *DownloadManager) SetDefaultOutDir(dir string) DownloadState {
	clean := filepath.Clean(strings.TrimSpace(dir))
	dm.mu.Lock()
	if clean != "" && clean != "." {
		dm.doc.DefaultOutDir = clean
		_ = dm.saveLocked()
	}
	snap := dm.snapshotLocked()
	dm.mu.Unlock()
	dm.emit(snap)
	return snap
}

// ParseBatchURLInput parses newline-separated standalone entries such as:
//   https://youtu.be/dQw4w9WgXcQ
//   https://youtu.be/dQw4w9WgXcQ 14:22-14:58
//   https://youtu.be/dQw4w9WgXcQ 1:05:10-1:06:00 | Clutch Moment
func ParseBatchURLInput(raw string) ([]DownloadItem, []string) {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var items []DownloadItem
	var errs []string
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		customTitle := ""
		left := trim
		if idx := strings.Index(trim, "|"); idx >= 0 {
			left = strings.TrimSpace(trim[:idx])
			customTitle = strings.TrimSpace(trim[idx+1:])
		}
		fields := strings.Fields(left)
		if len(fields) == 0 {
			continue
		}
		vID, canonURL, err := ExtractYouTubeVideoID(fields[0])
		if err != nil {
			errs = append(errs, fmt.Sprintf("%q: %s", trim, err.Error()))
			continue
		}
		var startSec, endSec float64
		if len(fields) >= 2 {
			rangeToken := strings.Join(fields[1:], "")
			if m := batchRangeRe.FindStringSubmatch(rangeToken); len(m) == 3 {
				s, ok1 := parseFlexibleSec(m[1])
				e, ok2 := parseFlexibleSec(m[2])
				if ok1 && ok2 && e > s {
					startSec = s
					endSec = e
				} else {
					errs = append(errs, fmt.Sprintf("%q: invalid time range %q", trim, rangeToken))
					continue
				}
			} else {
				errs = append(errs, fmt.Sprintf("%q: unrecognized range %q (use MM:SS-MM:SS or H:MM:SS-H:MM:SS)", trim, rangeToken))
				continue
			}
		}
		if customTitle == "" {
			if endSec > startSec {
				customTitle = fmt.Sprintf("Clip %s-%s (%s)", FormatTimestamp(startSec), FormatTimestamp(endSec), vID)
			} else {
				customTitle = "YouTube Video (" + vID + ")"
			}
		}
		items = append(items, DownloadItem{
			SourceType: "standalone",
			VideoID:    vID,
			URL:        canonURL,
			Title:      customTitle,
			StartSec:   startSec,
			EndSec:     endSec,
		})
	}
	return items, errs
}

func parseFlexibleSec(raw string) (float64, bool) {
	if s, ok := ParseTimestamp(raw); ok {
		return s, true
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// EnqueueStandalone adds one or more standalone YouTube videos/clip ranges to the queue and starts eligible workers.
func (dm *DownloadManager) EnqueueStandalone(rawLines, outDir string, paddingSec float64) (DownloadState, []string) {
	parsed, errs := ParseBatchURLInput(rawLines)
	if len(parsed) == 0 {
		return dm.State(), errs
	}
	nowISO := dm.now().UTC().Format(time.RFC3339)
	dm.mu.Lock()
	targetDir := strings.TrimSpace(outDir)
	if targetDir == "" {
		targetDir = dm.doc.DefaultOutDir
	}
	if paddingSec < 0 {
		paddingSec = 0
	}
	for _, it := range parsed {
		it.ID = newShortID("dl")
		it.OutDir = targetDir
		it.PaddingSec = paddingSec
		it.Status = DLQueued
		it.Progress = 0
		it.Detail = "Waiting in queue"
		it.CreatedAt = nowISO
		dm.doc.Items = append([]DownloadItem{it}, dm.doc.Items...)
	}
	_ = dm.saveLocked()
	toStart := dm.claimNextLocked()
	snap := dm.snapshotLocked()
	dm.mu.Unlock()
	dm.emit(snap)
	dm.launch(toStart)
	return snap, errs
}

// EnqueueProjectClips adds one or more project clips into the shared Download Manager queue.
func (dm *DownloadManager) EnqueueProjectClips(proj Project, clipIDs []string, paddingSec float64) DownloadState {
	if len(clipIDs) == 0 || strings.TrimSpace(proj.LocalDir) == "" {
		return dm.State()
	}
	nowISO := dm.now().UTC().Format(time.RFC3339)
	wanted := map[string]bool{}
	for _, id := range clipIDs {
		wanted[id] = true
	}
	videosDir := filepath.Join(proj.LocalDir, videosDirName)
	if paddingSec < 0 {
		paddingSec = 0
	}

	dm.mu.Lock()
	for _, c := range proj.Clips {
		if !wanted[c.ID] {
			continue
		}
		// Skip duplicate if the exact same project clip is already queued or actively downloading.
		dup := false
		for _, ex := range dm.doc.Items {
			if ex.ProjectID == proj.ID && ex.ClipID == c.ID && (ex.Status == DLQueued || ex.Status == DLDownloading) {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		vidURL := ""
		for _, v := range proj.Videos {
			if v.ID == c.VideoID {
				vidURL = v.URL
				break
			}
		}
		if vidURL == "" && ytIDPattern.MatchString(strings.TrimSpace(c.VideoID)) {
			vidURL = "https://www.youtube.com/watch?v=" + strings.TrimSpace(c.VideoID)
		}
		if vidURL == "" {
			continue
		}
		dm.doc.Items = append([]DownloadItem{{
			ID:           newShortID("dl"),
			SourceType:   "project_clip",
			ProjectID:    proj.ID,
			ProjectTitle: proj.Title,
			ClipID:       c.ID,
			VideoID:      c.VideoID,
			URL:          vidURL,
			Title:        c.Title,
			StartSec:     c.StartSec,
			EndSec:       c.EndSec,
			PaddingSec:   paddingSec,
			OutDir:       videosDir,
			Status:       DLQueued,
			Progress:     0,
			Detail:       "Waiting in queue",
			CreatedAt:    nowISO,
		}}, dm.doc.Items...)
	}
	_ = dm.saveLocked()
	toStart := dm.claimNextLocked()
	snap := dm.snapshotLocked()
	dm.mu.Unlock()
	dm.emit(snap)
	dm.launch(toStart)
	return snap
}

// StartNow immediately starts a queued, failed, or canceled item even if maxParallel slots are already occupied.
func (dm *DownloadManager) StartNow(id string) DownloadState {
	dm.mu.Lock()
	var launchItem *DownloadItem
	for i := range dm.doc.Items {
		if dm.doc.Items[i].ID != id {
			continue
		}
		if dm.doc.Items[i].Status == DLDownloading {
			break
		}
		dm.doc.Items[i].Status = DLDownloading
		dm.doc.Items[i].ForcedStart = true
		dm.doc.Items[i].Progress = -1
		dm.doc.Items[i].Error = ""
		dm.doc.Items[i].Speed = ""
		dm.doc.Items[i].ETA = ""
		dm.doc.Items[i].Detail = "Starting now..."
		dm.doc.Items[i].StartedAt = dm.now().UTC().Format(time.RFC3339)
		dm.doc.Items[i].EndedAt = ""
		cp := dm.doc.Items[i]
		launchItem = &cp
		break
	}
	_ = dm.saveLocked()
	snap := dm.snapshotLocked()
	dm.mu.Unlock()
	dm.emit(snap)
	if launchItem != nil {
		dm.launch([]DownloadItem{*launchItem})
	}
	return snap
}

// Cancel stops a running download or marks a queued item as canceled.
func (dm *DownloadManager) Cancel(id string) DownloadState {
	dm.mu.Lock()
	cancelFn := dm.cancels[id]
	for i := range dm.doc.Items {
		if dm.doc.Items[i].ID == id && (dm.doc.Items[i].Status == DLQueued || dm.doc.Items[i].Status == DLDownloading) {
			dm.doc.Items[i].Status = DLCanceled
			dm.doc.Items[i].Detail = "Canceled"
			dm.doc.Items[i].EndedAt = dm.now().UTC().Format(time.RFC3339)
			break
		}
	}
	_ = dm.saveLocked()
	toStart := dm.claimNextLocked()
	snap := dm.snapshotLocked()
	dm.mu.Unlock()
	if cancelFn != nil {
		cancelFn()
	}
	dm.emit(snap)
	dm.launch(toStart)
	return snap
}

// Retry re-queues a failed or canceled item and starts workers if a slot is available.
func (dm *DownloadManager) Retry(id string) DownloadState {
	dm.mu.Lock()
	for i := range dm.doc.Items {
		if dm.doc.Items[i].ID == id && (dm.doc.Items[i].Status == DLFailed || dm.doc.Items[i].Status == DLCanceled) {
			dm.doc.Items[i].Status = DLQueued
			dm.doc.Items[i].Progress = 0
			dm.doc.Items[i].Error = ""
			dm.doc.Items[i].Speed = ""
			dm.doc.Items[i].ETA = ""
			dm.doc.Items[i].Detail = "Waiting in queue"
			dm.doc.Items[i].EndedAt = ""
			break
		}
	}
	_ = dm.saveLocked()
	toStart := dm.claimNextLocked()
	snap := dm.snapshotLocked()
	dm.mu.Unlock()
	dm.emit(snap)
	dm.launch(toStart)
	return snap
}

// RetryFailed re-queues all failed items at once.
func (dm *DownloadManager) RetryFailed() DownloadState {
	dm.mu.Lock()
	for i := range dm.doc.Items {
		if dm.doc.Items[i].Status == DLFailed {
			dm.doc.Items[i].Status = DLQueued
			dm.doc.Items[i].Progress = 0
			dm.doc.Items[i].Error = ""
			dm.doc.Items[i].Detail = "Waiting in queue"
			dm.doc.Items[i].EndedAt = ""
		}
	}
	_ = dm.saveLocked()
	toStart := dm.claimNextLocked()
	snap := dm.snapshotLocked()
	dm.mu.Unlock()
	dm.emit(snap)
	dm.launch(toStart)
	return snap
}

// ClearFinished removes completed/canceled list entries only (never deletes downloaded MP4 files!).
func (dm *DownloadManager) ClearFinished() DownloadState {
	dm.mu.Lock()
	kept := make([]DownloadItem, 0, len(dm.doc.Items))
	for _, it := range dm.doc.Items {
		if it.Status == DLCompleted || it.Status == DLCanceled {
			continue
		}
		kept = append(kept, it)
	}
	dm.doc.Items = kept
	_ = dm.saveLocked()
	snap := dm.snapshotLocked()
	dm.mu.Unlock()
	dm.emit(snap)
	return snap
}

// RemoveItem removes one non-running entry from the download list (never deletes files on disk).
func (dm *DownloadManager) RemoveItem(id string) DownloadState {
	dm.mu.Lock()
	kept := make([]DownloadItem, 0, len(dm.doc.Items))
	for _, it := range dm.doc.Items {
		if it.ID == id && it.Status != DLDownloading {
			continue
		}
		kept = append(kept, it)
	}
	dm.doc.Items = kept
	_ = dm.saveLocked()
	snap := dm.snapshotLocked()
	dm.mu.Unlock()
	dm.emit(snap)
	return snap
}

func (dm *DownloadManager) claimNextLocked() []DownloadItem {
	running := 0
	for _, it := range dm.doc.Items {
		if it.Status == DLDownloading {
			running++
		}
	}
	var out []DownloadItem
	// FIFO order from oldest queued (end of slice since new items prepend).
	for i := len(dm.doc.Items) - 1; i >= 0 && running < dm.doc.MaxParallel; i-- {
		if dm.doc.Items[i].Status != DLQueued {
			continue
		}
		dm.doc.Items[i].Status = DLDownloading
		dm.doc.Items[i].ForcedStart = false
		dm.doc.Items[i].Progress = -1
		dm.doc.Items[i].Error = ""
		dm.doc.Items[i].Detail = "Starting download..."
		dm.doc.Items[i].StartedAt = dm.now().UTC().Format(time.RFC3339)
		dm.doc.Items[i].EndedAt = ""
		out = append(out, dm.doc.Items[i])
		running++
	}
	if len(out) > 0 {
		_ = dm.saveLocked()
	}
	return out
}

func (dm *DownloadManager) launch(items []DownloadItem) {
	for _, it := range items {
		go dm.execute(it)
	}
}

func (dm *DownloadManager) execute(item DownloadItem) {
	ctx, cancel := context.WithCancel(context.Background())
	dm.mu.Lock()
	dm.cancels[item.ID] = cancel
	dm.mu.Unlock()

	lastEmit := time.Now()
	outFile, outPath, err := dm.runDownloadFn(ctx, item, func(pct int, speed, eta, detail string) {
		dm.mu.Lock()
		for i := range dm.doc.Items {
			if dm.doc.Items[i].ID == item.ID && dm.doc.Items[i].Status == DLDownloading {
				if pct >= 0 {
					dm.doc.Items[i].Progress = pct
				}
				if speed != "" {
					dm.doc.Items[i].Speed = speed
				}
				if eta != "" {
					dm.doc.Items[i].ETA = eta
				}
				if detail != "" {
					dm.doc.Items[i].Detail = detail
				}
				break
			}
		}
		shouldEmit := time.Since(lastEmit) >= 200*time.Millisecond
		var snap DownloadState
		if shouldEmit {
			lastEmit = time.Now()
			snap = dm.snapshotLocked()
		}
		dm.mu.Unlock()
		if shouldEmit {
			dm.emit(snap)
		}
	})

	dm.mu.Lock()
	delete(dm.cancels, item.ID)
	wasCanceled := false
	for i := range dm.doc.Items {
		if dm.doc.Items[i].ID != item.ID {
			continue
		}
		if dm.doc.Items[i].Status == DLCanceled || ctx.Err() != nil {
			wasCanceled = true
			dm.doc.Items[i].Status = DLCanceled
			dm.doc.Items[i].Detail = "Canceled"
			dm.doc.Items[i].EndedAt = dm.now().UTC().Format(time.RFC3339)
		} else if err != nil {
			dm.doc.Items[i].Status = DLFailed
			dm.doc.Items[i].Error = err.Error()
			dm.doc.Items[i].Detail = "Download failed"
			dm.doc.Items[i].Speed = ""
			dm.doc.Items[i].ETA = ""
			dm.doc.Items[i].EndedAt = dm.now().UTC().Format(time.RFC3339)
		} else {
			dm.doc.Items[i].Status = DLCompleted
			dm.doc.Items[i].Progress = 100
			dm.doc.Items[i].OutputFile = outFile
			dm.doc.Items[i].OutputPath = outPath
			dm.doc.Items[i].Speed = ""
			dm.doc.Items[i].ETA = ""
			dm.doc.Items[i].Detail = "Saved locally"
			dm.doc.Items[i].EndedAt = dm.now().UTC().Format(time.RFC3339)
		}
		break
	}
	_ = dm.saveLocked()
	next := dm.claimNextLocked()
	snap := dm.snapshotLocked()
	dm.mu.Unlock()

	cancel()
	if !wasCanceled && err == nil && item.SourceType == "project_clip" && item.ProjectID != "" && item.ClipID != "" && dm.onProjectClipDone != nil {
		dm.onProjectClipDone(item.ProjectID, item.ClipID, outFile)
	}
	dm.emit(snap)
	dm.launch(next)
}

func (dm *DownloadManager) defaultRunDownload(
	ctx context.Context,
	item DownloadItem,
	onProgress func(pct int, speed, eta, detail string),
) (string, string, error) {
	tools := DetectMediaTools(dm.lookPath)
	if tools.YtDlp == "" {
		return "", "", errors.New("yt-dlp not found on PATH — install via winget install yt-dlp.yt-dlp")
	}
	outDir := strings.TrimSpace(item.OutDir)
	if outDir == "" {
		outDir = dm.doc.DefaultOutDir
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", "", err
	}

	hasRange := item.EndSec > item.StartSec
	var fileName string
	if hasRange {
		start := math.Max(0, item.StartSec-item.PaddingSec)
		end := item.EndSec + item.PaddingSec
		fileName = fmt.Sprintf("%s-%s_%s.mp4",
			strings.ReplaceAll(FormatTimestamp(start), ":", "m")+"s",
			strings.ReplaceAll(FormatTimestamp(end), ":", "m")+"s",
			slugify(item.Title, 38),
		)
	} else {
		fileName = fmt.Sprintf("%s_%s.mp4", slugify(item.Title, 42), item.VideoID)
	}
	outPath := filepath.Join(outDir, fileName)

	dm.mu.Lock()
	authFn := dm.authFn
	dm.mu.Unlock()
	var auth YtDlpAuthConfig
	if authFn != nil {
		auth = authFn()
	}
	args := append(YtDlpBaseArgs(dm.lookPath, auth),
		"--newline",
		"--progress",
		"--no-playlist",
		"--no-part",
		"--force-overwrites",
		"-f", "bv*[height<=1080]+ba/b[height<=1080]/b",
		"--merge-output-format", "mp4",
		"-o", outPath,
	)
	if hasRange {
		start := math.Max(0, item.StartSec-item.PaddingSec)
		end := item.EndSec + item.PaddingSec
		args = append(args,
			"--download-sections", fmt.Sprintf("*%s-%s", formatYtSectionTime(start), formatYtSectionTime(end)),
			"--force-keyframes-at-cuts",
		)
	}
	if tools.FFmpeg != "" {
		args = append(args, "--ffmpeg-location", filepath.Dir(tools.FFmpeg))
	}
	args = append(args, item.URL)

	cmd := exec.CommandContext(ctx, tools.YtDlp, args...)
	hideCommandWindow(cmd)
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", "", err
	}
	if err := cmd.Start(); err != nil {
		return "", "", err
	}
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		pct := -1
		speed := ""
		eta := ""
		if m := ytProgressPctRe.FindStringSubmatch(line); len(m) == 2 {
			if f, pErr := strconv.ParseFloat(m[1], 64); pErr == nil {
				pct = int(math.Round(f))
			}
		}
		if m := ytProgressSpeedRe.FindStringSubmatch(line); len(m) == 2 {
			speed = m[1]
		}
		if m := ytProgressETARe.FindStringSubmatch(line); len(m) == 2 {
			eta = m[1]
		}
		if pct >= 0 || strings.Contains(line, "Merging") || strings.Contains(line, "Downloading") {
			onProgress(pct, speed, eta, line)
		}
	}
	if err := cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return "", "", ctx.Err()
		}
		msg := strings.TrimSpace(stderrBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", "", errors.New(FormatYtDlpError(msg))
	}
	return fileName, outPath, nil
}

func (dm *DownloadManager) emit(snap DownloadState) {
	if dm.onChange != nil {
		dm.onChange(snap)
	}
}

func (dm *DownloadManager) saveLocked() error {
	raw, err := json.MarshalIndent(dm.doc, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteAtomic(dm.storePath, append(raw, '\n'))
}
