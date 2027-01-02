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
	StartSec            float64        `json:"startSec,omitempty"`
	EndSec              float64        `json:"endSec,omitempty"`
	PaddingSec          float64        `json:"paddingSec,omitempty"`
	Quality             string         `json:"quality,omitempty"`             // "best" | "2160" | "1440" | "1080" | "720"
	ConcurrentFragments int            `json:"concurrentFragments,omitempty"` // 1..3
	OutDir              string         `json:"outDir"`
	OutputFile   string         `json:"outputFile,omitempty"`
	OutputPath   string         `json:"outputPath,omitempty"`
	Status       DownloadStatus `json:"status"`
	Progress     int            `json:"progress"` // 0..100, or -1 indeterminate
	Speed        string         `json:"speed,omitempty"`
	ETA          string         `json:"eta,omitempty"`
	Detail       string         `json:"detail,omitempty"`
	Error        string         `json:"error,omitempty"`
	ForcedStart  bool           `json:"forcedStart,omitempty"`
	CreatedAt           string         `json:"createdAt"`
	StartedAt           string         `json:"startedAt,omitempty"`
	EndedAt             string         `json:"endedAt,omitempty"`
	runToken            uint64
}

const (
	downloadStoreVersion     = 2
	defaultInterJobCooldown  = 2 * time.Second
	defaultRateLimitCooldown = 20 * time.Second
)

// DownloadState is the persisted + live snapshot served to the Downloads tab.
type DownloadState struct {
	MaxParallel      int            `json:"maxParallel"`
	DefaultFragments int            `json:"defaultFragments"`
	DefaultOutDir    string         `json:"defaultOutDir"`
	DefaultQuality   string         `json:"defaultQuality"`
	RunningCount     int            `json:"runningCount"`
	QueuedCount      int            `json:"queuedCount"`
	CompletedCount   int            `json:"completedCount"`
	FailedCount      int            `json:"failedCount"`
	Items            []DownloadItem `json:"items"`
}

type downloadStoreDoc struct {
	StoreVersion     int            `json:"storeVersion,omitempty"`
	MaxParallel      int            `json:"maxParallel"`
	DefaultFragments int            `json:"defaultFragments,omitempty"`
	DefaultOutDir    string         `json:"defaultOutDir"`
	DefaultQuality   string         `json:"defaultQuality,omitempty"`
	Items            []DownloadItem `json:"items"`
}

type activeRun struct {
	token  uint64
	cancel context.CancelFunc
}

// DownloadManager manages queued yt-dlp downloads for both project clips and standalone URLs/ranges.
type DownloadManager struct {
	mu                  sync.Mutex
	storePath           string
	doc                 downloadStoreDoc
	cancels             map[string]activeRun
	itemTokens          map[string]uint64
	nextRunToken        uint64
	lookPath            func(string) (string, error)
	authFn              func() YtDlpAuthConfig
	onChange            func(DownloadState)
	onProjectClipDone   func(projectID, clipID, fileName string)
	runDownloadFn       func(ctx context.Context, item DownloadItem, onProgress func(pct int, speed, eta, detail string)) (string, string, error)
	now                 func() time.Time
	sleepFn             func(ctx context.Context, d time.Duration) error
	interJobCooldown    time.Duration
	rateLimitCooldown   time.Duration
	cooldownUntil       time.Time
	cooldownIsRateLimit bool
}

var (
	ytProgressPctRe   = regexp.MustCompile(`\[download\]\s+([0-9]+(?:\.[0-9]+)?)%`)
	ytProgressSpeedRe = regexp.MustCompile(`\bat\s+([0-9.]+\s*[KMGTP]?i?B/s)`)
	ytProgressETARe   = regexp.MustCompile(`\bETA\s+([0-9:]+)`)
	batchRangeRe      = regexp.MustCompile(`^((?:\d{1,2}:)?\d{1,2}:\d{2}|\d+(?:\.\d+)?)\s*[-–—]\s*((?:\d{1,2}:)?\d{1,2}:\d{2}|\d+(?:\.\d+)?)$`)
)

// NewDownloadManager loads persisted download state from baseDir/clips_downloads.json (default maxParallel=1, fragments=2).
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
			StoreVersion:     downloadStoreVersion,
			MaxParallel:      DefaultMaxParallel,
			DefaultFragments: DefaultConcurrentFragments,
			DefaultOutDir:    defaultOutDir,
			DefaultQuality:   QualityBest,
			Items:            []DownloadItem{},
		},
		cancels:           map[string]activeRun{},
		itemTokens:        map[string]uint64{},
		lookPath:          lookPath,
		onChange:          onChange,
		onProjectClipDone: onProjectClipDone,
		now:               time.Now,
		sleepFn:           sleepWithContext,
		interJobCooldown:  defaultInterJobCooldown,
		rateLimitCooldown: defaultRateLimitCooldown,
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
		if loaded.StoreVersion < downloadStoreVersion {
			if loaded.MaxParallel == 2 {
				loaded.MaxParallel = DefaultMaxParallel
			}
			loaded.StoreVersion = downloadStoreVersion
		}
		if loaded.MaxParallel < 1 {
			loaded.MaxParallel = DefaultMaxParallel
		}
		if loaded.MaxParallel > MaxParallelLimit {
			loaded.MaxParallel = MaxParallelLimit
		}
		loaded.DefaultFragments = NormalizeConcurrentFragments(loaded.DefaultFragments)
		if strings.TrimSpace(loaded.DefaultOutDir) == "" {
			loaded.DefaultOutDir = defaultOutDir
		}
		loaded.DefaultQuality = NormalizeDownloadQuality(loaded.DefaultQuality)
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
		MaxParallel:      dm.doc.MaxParallel,
		DefaultFragments: NormalizeConcurrentFragments(dm.doc.DefaultFragments),
		DefaultOutDir:    dm.doc.DefaultOutDir,
		DefaultQuality:   NormalizeDownloadQuality(dm.doc.DefaultQuality),
		Items:            itemsCopy,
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

// SetMaxParallel changes the concurrency limit (1..3) and immediately dispatches waiting items if increased.
func (dm *DownloadManager) SetMaxParallel(n int) DownloadState {
	if n < 1 {
		n = 1
	}
	if n > MaxParallelLimit {
		n = MaxParallelLimit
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

// SetDefaultFragments updates the concurrent DASH/HLS fragment count (1..3, default 2).
func (dm *DownloadManager) SetDefaultFragments(n int) DownloadState {
	norm := NormalizeConcurrentFragments(n)
	dm.mu.Lock()
	dm.doc.DefaultFragments = norm
	_ = dm.saveLocked()
	snap := dm.snapshotLocked()
	dm.mu.Unlock()
	dm.emit(snap)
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

// SetDefaultQuality updates the preferred download resolution ("best" | "2160" | "1440" | "1080" | "720").
func (dm *DownloadManager) SetDefaultQuality(quality string) DownloadState {
	norm := NormalizeDownloadQuality(quality)
	dm.mu.Lock()
	dm.doc.DefaultQuality = norm
	_ = dm.saveLocked()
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

// EnqueueStandalone adds one or more standalone YouTube videos/clip ranges to the queue using the saved default quality.
func (dm *DownloadManager) EnqueueStandalone(rawLines, outDir string, paddingSec float64) (DownloadState, []string) {
	return dm.EnqueueStandaloneWithQuality(rawLines, outDir, paddingSec, "")
}

// EnqueueStandaloneWithQuality adds standalone YouTube videos/clip ranges with an explicit quality override (or default if empty).
func (dm *DownloadManager) EnqueueStandaloneWithQuality(rawLines, outDir string, paddingSec float64, quality string) (DownloadState, []string) {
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
	q := NormalizeDownloadQuality(quality)
	if strings.TrimSpace(quality) == "" {
		q = NormalizeDownloadQuality(dm.doc.DefaultQuality)
	}
	frags := NormalizeConcurrentFragments(dm.doc.DefaultFragments)
	for _, it := range parsed {
		it.ID = newShortID("dl")
		it.OutDir = targetDir
		it.PaddingSec = paddingSec
		it.Quality = q
		it.ConcurrentFragments = frags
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

// EnqueueProjectClips adds one or more project clips into the shared Download Manager queue using the saved default quality.
func (dm *DownloadManager) EnqueueProjectClips(proj Project, clipIDs []string, paddingSec float64) DownloadState {
	return dm.EnqueueProjectClipsWithQuality(proj, clipIDs, paddingSec, "")
}

// EnqueueProjectClipsWithQuality adds project clips with an explicit quality override (or default if empty).
func (dm *DownloadManager) EnqueueProjectClipsWithQuality(proj Project, clipIDs []string, paddingSec float64, quality string) DownloadState {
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
	q := NormalizeDownloadQuality(quality)
	if strings.TrimSpace(quality) == "" {
		q = NormalizeDownloadQuality(dm.doc.DefaultQuality)
	}
	frags := NormalizeConcurrentFragments(dm.doc.DefaultFragments)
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
			ID:                  newShortID("dl"),
			SourceType:          "project_clip",
			ProjectID:           proj.ID,
			ProjectTitle:        proj.Title,
			ClipID:              c.ID,
			VideoID:             c.VideoID,
			URL:                 vidURL,
			Title:               c.Title,
			StartSec:            c.StartSec,
			EndSec:              c.EndSec,
			PaddingSec:          paddingSec,
			Quality:             q,
			ConcurrentFragments: frags,
			OutDir:              videosDir,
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
		if dm.doc.Items[i].Status == DLFailed || dm.doc.Items[i].Status == DLCanceled {
			dm.doc.Items[i].Quality = NormalizeDownloadQuality(dm.doc.DefaultQuality)
			dm.doc.Items[i].ConcurrentFragments = NormalizeConcurrentFragments(dm.doc.DefaultFragments)
		}
		dm.nextRunToken++
		tok := dm.nextRunToken
		dm.itemTokens[id] = tok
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
		cp.runToken = tok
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
	delete(dm.itemTokens, id)
	ar, hasCancel := dm.cancels[id]
	if hasCancel {
		delete(dm.cancels, id)
	}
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
	if hasCancel && ar.cancel != nil {
		ar.cancel()
	}
	dm.emit(snap)
	dm.launch(toStart)
	return snap
}

// Retry re-queues a failed or canceled item (refreshing quality/fragments defaults) and starts workers if a slot is available.
func (dm *DownloadManager) Retry(id string) DownloadState {
	dm.mu.Lock()
	defQuality := NormalizeDownloadQuality(dm.doc.DefaultQuality)
	defFrags := NormalizeConcurrentFragments(dm.doc.DefaultFragments)
	for i := range dm.doc.Items {
		if dm.doc.Items[i].ID == id && (dm.doc.Items[i].Status == DLFailed || dm.doc.Items[i].Status == DLCanceled) {
			dm.doc.Items[i].Status = DLQueued
			dm.doc.Items[i].Quality = defQuality
			dm.doc.Items[i].ConcurrentFragments = defFrags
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

// RetryFailed re-queues all failed items at once (refreshing quality/fragments defaults).
func (dm *DownloadManager) RetryFailed() DownloadState {
	dm.mu.Lock()
	defQuality := NormalizeDownloadQuality(dm.doc.DefaultQuality)
	defFrags := NormalizeConcurrentFragments(dm.doc.DefaultFragments)
	for i := range dm.doc.Items {
		if dm.doc.Items[i].Status == DLFailed {
			dm.doc.Items[i].Status = DLQueued
			dm.doc.Items[i].Quality = defQuality
			dm.doc.Items[i].ConcurrentFragments = defFrags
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
		dm.nextRunToken++
		tok := dm.nextRunToken
		dm.itemTokens[dm.doc.Items[i].ID] = tok
		dm.doc.Items[i].Status = DLDownloading
		dm.doc.Items[i].ForcedStart = false
		dm.doc.Items[i].Progress = -1
		dm.doc.Items[i].Error = ""
		dm.doc.Items[i].Detail = "Starting download..."
		dm.doc.Items[i].StartedAt = dm.now().UTC().Format(time.RFC3339)
		dm.doc.Items[i].EndedAt = ""
		cp := dm.doc.Items[i]
		cp.runToken = tok
		out = append(out, cp)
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

func sleepWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func isYtDlpRateLimitError(msg string) bool {
	low := strings.ToLower(msg)
	return strings.Contains(low, "429") ||
		strings.Contains(low, "too many requests") ||
		strings.Contains(low, "rate-limited") ||
		strings.Contains(low, "sign-in required") ||
		strings.Contains(low, "sign in to confirm")
}

func (dm *DownloadManager) isCurrentRunLocked(itemID string, runToken uint64) bool {
	if runToken == 0 || dm.itemTokens[itemID] != runToken {
		return false
	}
	for _, it := range dm.doc.Items {
		if it.ID == itemID {
			return it.Status == DLDownloading
		}
	}
	return false
}

func (dm *DownloadManager) execute(item DownloadItem) {
	ctx, cancel := context.WithCancel(context.Background())
	dm.mu.Lock()
	if !dm.isCurrentRunLocked(item.ID, item.runToken) {
		dm.mu.Unlock()
		cancel()
		return
	}
	dm.cancels[item.ID] = activeRun{token: item.runToken, cancel: cancel}

	var waitDur time.Duration
	var waitDetail string
	var waitSnap *DownloadState
	if !item.ForcedStart {
		now := dm.now()
		if dm.cooldownUntil.After(now) {
			waitDur = dm.cooldownUntil.Sub(now)
			secs := int(math.Ceil(waitDur.Seconds()))
			if dm.cooldownIsRateLimit {
				waitDetail = fmt.Sprintf("Rate-limit cooldown (%ds)...", secs)
			} else {
				waitDetail = fmt.Sprintf("Cooling down (%ds) before next download...", secs)
			}
		}
		if dm.interJobCooldown > 0 {
			nextFloor := now.Add(waitDur).Add(dm.interJobCooldown)
			if nextFloor.After(dm.cooldownUntil) {
				dm.cooldownUntil = nextFloor
				if waitDur == 0 {
					dm.cooldownIsRateLimit = false
				}
			}
		}
		if waitDur > 0 {
			for i := range dm.doc.Items {
				if dm.doc.Items[i].ID == item.ID && dm.doc.Items[i].Status == DLDownloading {
					dm.doc.Items[i].Detail = waitDetail
					break
				}
			}
			snap := dm.snapshotLocked()
			waitSnap = &snap
		}
	}
	sleepFn := dm.sleepFn
	if sleepFn == nil {
		sleepFn = sleepWithContext
	}
	dm.mu.Unlock()

	if waitSnap != nil {
		dm.emit(*waitSnap)
	}
	var outFile, outPath string
	var err error
	if waitDur > 0 {
		err = sleepFn(ctx, waitDur)
		if err == nil {
			dm.mu.Lock()
			if !dm.isCurrentRunLocked(item.ID, item.runToken) {
				if ar, ok := dm.cancels[item.ID]; ok && ar.token == item.runToken {
					delete(dm.cancels, item.ID)
				}
				dm.mu.Unlock()
				cancel()
				return
			}
			for i := range dm.doc.Items {
				if dm.doc.Items[i].ID == item.ID && dm.doc.Items[i].Status == DLDownloading {
					dm.doc.Items[i].Detail = "Starting download..."
					break
				}
			}
			snap := dm.snapshotLocked()
			dm.mu.Unlock()
			dm.emit(snap)
		}
	}

	if err == nil {
		lastEmit := time.Now()
		outFile, outPath, err = dm.runDownloadFn(ctx, item, func(pct int, speed, eta, detail string) {
			dm.mu.Lock()
			if !dm.isCurrentRunLocked(item.ID, item.runToken) {
				dm.mu.Unlock()
				return
			}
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
	}

	dm.mu.Lock()
	if ar, ok := dm.cancels[item.ID]; ok && ar.token == item.runToken {
		delete(dm.cancels, item.ID)
	}
	if !dm.isCurrentRunLocked(item.ID, item.runToken) {
		dm.mu.Unlock()
		cancel()
		return
	}
	delete(dm.itemTokens, item.ID)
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
	finishNow := dm.now()
	if err != nil && !wasCanceled && isYtDlpRateLimitError(err.Error()) {
		if dm.rateLimitCooldown > 0 {
			until := finishNow.Add(dm.rateLimitCooldown)
			if until.After(dm.cooldownUntil) || !dm.cooldownIsRateLimit {
				dm.cooldownUntil = until
				dm.cooldownIsRateLimit = true
			}
		}
	} else if !wasCanceled && dm.interJobCooldown > 0 {
		until := finishNow.Add(dm.interJobCooldown)
		if until.After(dm.cooldownUntil) {
			dm.cooldownUntil = until
			dm.cooldownIsRateLimit = false
		}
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
	dm.mu.Lock()
	authFn := dm.authFn
	defQuality := dm.doc.DefaultQuality
	defFrags := dm.doc.DefaultFragments
	defOutDir := dm.doc.DefaultOutDir
	dm.mu.Unlock()
	var auth YtDlpAuthConfig
	if authFn != nil {
		auth = authFn()
	}

	quality := item.Quality
	if strings.TrimSpace(quality) == "" {
		quality = defQuality
	}
	frags := item.ConcurrentFragments
	if frags <= 0 {
		frags = defFrags
	}
	frags = NormalizeConcurrentFragments(frags)

	outDir := strings.TrimSpace(item.OutDir)
	if outDir == "" {
		outDir = defOutDir
	}
	hasRange := item.EndSec > item.StartSec
	var start, end float64
	var fileName string
	if hasRange {
		start = math.Max(0, item.StartSec-item.PaddingSec)
		end = item.EndSec + item.PaddingSec
		fileName = fmt.Sprintf("%s-%s_%s.mp4",
			strings.ReplaceAll(FormatTimestamp(start), ":", "m")+"s",
			strings.ReplaceAll(FormatTimestamp(end), ":", "m")+"s",
			slugify(item.Title, 38),
		)
	} else {
		fileName = fmt.Sprintf("%s_%s.mp4", slugify(item.Title, 42), item.VideoID)
	}
	outPath := filepath.Join(outDir, fileName)

	ytdlpBin, args, err := BuildVideoDownloadArgs(VideoDownloadArgsOptions{
		URL:                 item.URL,
		OutPath:             outPath,
		Quality:             quality,
		ConcurrentFragments: frags,
		HasRange:            hasRange,
		StartSec:            start,
		EndSec:              end,
		Progress:            true,
		Auth:                auth,
		LookPath:            dm.lookPath,
	})
	if err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", "", err
	}

	cmd := exec.CommandContext(ctx, ytdlpBin, args...)
	configureCancelTreeKill(cmd)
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
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	sc.Split(splitLinesOrCR)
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
