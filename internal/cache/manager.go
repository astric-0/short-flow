package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"short-flow/internal/store"
	"short-flow/internal/sync2way"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var unsafeSegment = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// ClearScope selects how aggressively Clear reclaims local cached media.
type ClearScope string

const (
	ClearUploadedAndPreviews ClearScope = "uploaded_and_previews"
	ClearAllMedia            ClearScope = "all"
)

// Spec identifies a remote Drive file (video or asset preview) to cache locally on demand.
type Spec struct {
	Stage        string `json:"stage"`
	ShortID      string `json:"shortId"`
	FileName     string `json:"fileName"`
	DriveFileID  string `json:"driveFileId"`
	ModifiedTime string `json:"modifiedTime"`
	SizeBytes    int64  `json:"sizeBytes"`
}

type cacheMeta struct {
	DriveFileID  string `json:"driveFileId"`
	ModifiedTime string `json:"modifiedTime"`
	SizeBytes    int64  `json:"sizeBytes"`
	CachedAt     string `json:"cachedAt"`
}

// Stats breaks down local cache storage by stage so Settings can display usage accurately.
type Stats struct {
	TotalBytes         int64 `json:"totalBytes"`
	FileCount          int   `json:"fileCount"`
	UploadedBytes      int64 `json:"uploadedBytes"`
	PreviewBytes       int64 `json:"previewBytes"`
	DraftsBytes        int64 `json:"draftsBytes"`
	ToBeUploadedBytes  int64 `json:"toBeUploadedBytes"`
	MaxBytes           int64 `json:"maxBytes"`
}

// ClearResult reports how many files and bytes were reclaimed cleanly.
type ClearResult struct {
	Scope        ClearScope `json:"scope"`
	RemovedCount int        `json:"removedCount"`
	FreedBytes   int64      `json:"freedBytes"`
	SkippedCount int        `json:"skippedCount"`
	Remaining    Stats      `json:"remaining"`
}

// DownloadFunc streams a Drive file by ID into w.
type DownloadFunc func(ctx context.Context, driveFileID string, w io.Writer) error

// ProgressFunc reports bytes written and expected total bytes.
type ProgressFunc func(downloaded, total int64)

// Manager handles on-demand local video/preview caching, size tracking, LRU enforcement, and safe clearing.
type Manager struct {
	mu          sync.Mutex
	baseDir     string
	maxBytes    atomic.Int64
	inFlight    map[string]*sync.Mutex
	protectedFn func() map[string]bool // active shortIDs or stage keys ("stage/shortID")
	isLockedFn  func(string) bool
	recycleFn   func(string) error
	onEvict     func(string)
	onChange    func(int64)
}

// NewManager creates a cache Manager rooted at baseDir.
func NewManager(baseDir string) *Manager {
	return &Manager{
		baseDir:    baseDir,
		inFlight:   make(map[string]*sync.Mutex),
		isLockedFn: sync2way.IsFileWriteLocked,
		recycleFn:  sync2way.MoveToRecycleBin,
	}
}

// SetBaseDir updates the cache root path safely and notifies listeners of updated size.
func (m *Manager) SetBaseDir(baseDir string) {
	m.mu.Lock()
	m.baseDir = baseDir
	m.mu.Unlock()
	m.notifyChange()
}

// BaseDir returns the current cache root path.
func (m *Manager) BaseDir() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.baseDir
}

// SetMaxBytes updates the automatic cache budget in bytes (<=0 disables auto-eviction).
func (m *Manager) SetMaxBytes(maxBytes int64) {
	m.maxBytes.Store(maxBytes)
}

// SetProtectedFunc injects a callback returning active shortIDs or "stage/shortID" keys that must not be evicted.
func (m *Manager) SetProtectedFunc(fn func() map[string]bool) {
	m.mu.Lock()
	m.protectedFn = fn
	m.mu.Unlock()
}

// SetOnEvict registers a callback invoked whenever a cached media path is removed or recycled.
func (m *Manager) SetOnEvict(fn func(path string)) {
	m.mu.Lock()
	m.onEvict = fn
	m.mu.Unlock()
}

// SetOnChange registers a callback invoked with updated total cached bytes after mutations.
func (m *Manager) SetOnChange(fn func(totalBytes int64)) {
	m.mu.Lock()
	m.onChange = fn
	m.mu.Unlock()
}

// TargetPath resolves the deterministic local file path for spec.
func (m *Manager) TargetPath(spec Spec) (string, error) {
	base := m.BaseDir()
	if strings.TrimSpace(base) == "" {
		return "", errors.New("cache directory is not configured")
	}
	stage := sanitizeSegment(spec.Stage, "drafts")
	shortID := sanitizeSegment(spec.ShortID, "short")
	fileName := sanitizeSegment(filepath.Base(spec.FileName), "video.mp4")
	return filepath.Join(base, stage, shortID, fileName), nil
}

// Lookup returns the cached file path if it already matches spec's Drive ID, modTime, and size.
func (m *Manager) Lookup(spec Spec) (string, bool) {
	target, err := m.TargetPath(spec)
	if err != nil {
		return "", false
	}
	if !matchesCache(target, spec) {
		return "", false
	}
	return target, true
}

// EnsureCached returns an existing cache hit or downloads via dl to a .part file, verifying byte count and enforcing LRU budget.
func (m *Manager) EnsureCached(ctx context.Context, spec Spec, dl DownloadFunc, onProgress ProgressFunc) (string, bool, error) {
	if spec.DriveFileID == "" {
		return "", false, errors.New("driveFileId is required")
	}
	target, err := m.TargetPath(spec)
	if err != nil {
		return "", false, err
	}
	lock := m.lockFor(target)
	lock.Lock()

	if matchesCache(target, spec) {
		lock.Unlock()
		return target, true, nil
	}
	if dl == nil {
		lock.Unlock()
		return "", false, errors.New("download function unavailable")
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		lock.Unlock()
		return "", false, fmt.Errorf("create cache dir: %w", err)
	}

	part := target + ".part"
	f, err := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		lock.Unlock()
		return "", false, fmt.Errorf("open part file: %w", err)
	}

	pw := &progressWriter{
		dst:        f,
		total:      spec.SizeBytes,
		onProgress: onProgress,
	}
	dlErr := dl(ctx, spec.DriveFileID, pw)
	closeErr := f.Close()
	if dlErr != nil {
		_ = os.Remove(part)
		lock.Unlock()
		return "", false, dlErr
	}
	if closeErr != nil {
		_ = os.Remove(part)
		lock.Unlock()
		return "", false, closeErr
	}
	if ctx.Err() != nil {
		_ = os.Remove(part)
		lock.Unlock()
		return "", false, ctx.Err()
	}

	partInfo, err := os.Stat(part)
	if err != nil {
		_ = os.Remove(part)
		lock.Unlock()
		return "", false, err
	}
	if spec.SizeBytes > 0 && partInfo.Size() != spec.SizeBytes {
		_ = os.Remove(part)
		lock.Unlock()
		return "", false, fmt.Errorf("incomplete download for %s: got %d bytes, expected %d", spec.FileName, partInfo.Size(), spec.SizeBytes)
	}

	if err := os.Rename(part, target); err != nil {
		lock.Unlock()
		return "", false, fmt.Errorf("commit cached file: %w", err)
	}
	sizeBytes := partInfo.Size()
	if spec.SizeBytes > 0 {
		sizeBytes = spec.SizeBytes
	}
	if err := writeCacheMeta(target, spec, sizeBytes); err != nil {
		lock.Unlock()
		return "", false, err
	}
	lock.Unlock()

	_, _ = m.EnforceLimit(target)
	m.notifyChange()
	return target, false, nil
}

// PromoteCopy mirrors an already-cached or local file into cache so playback/AI need zero re-download.
func (m *Manager) PromoteCopy(srcPath string, dst Spec) (string, error) {
	if srcPath == "" {
		return "", nil
	}
	srcInfo, err := os.Stat(srcPath)
	if err != nil || srcInfo.IsDir() {
		return "", nil
	}
	target, err := m.TargetPath(dst)
	if err != nil {
		return "", err
	}
	if err := sync2way.CopyFileAtomic(srcPath, target); err != nil {
		return "", err
	}
	sizeBytes := dst.SizeBytes
	if sizeBytes <= 0 {
		sizeBytes = srcInfo.Size()
	}
	_ = writeCacheMeta(target, dst, sizeBytes)
	_, _ = m.EnforceLimit(target)
	m.notifyChange()
	return target, nil
}

// RenameShortDir moves a Short's local cache directory when its slug changes (zero re-download).
func (m *Manager) RenameShortDir(stage, oldShortID, newShortID string) error {
	base := m.BaseDir()
	if strings.TrimSpace(base) == "" || oldShortID == "" || newShortID == "" || oldShortID == newShortID {
		return nil
	}
	stageSeg := sanitizeSegment(stage, "drafts")
	oldDir := filepath.Join(base, stageSeg, sanitizeSegment(oldShortID, "short"))
	newDir := filepath.Join(base, stageSeg, sanitizeSegment(newShortID, "short"))
	if _, err := os.Stat(oldDir); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if _, err := os.Stat(newDir); err == nil {
		return fmt.Errorf("local cache directory %s already exists", newDir)
	}
	return os.Rename(oldDir, newDir)
}

// MoveCachedFile relocates a cached video and its .cachemeta.json to another stage/short/filename via os.Rename.
func (m *Manager) MoveCachedFile(
	srcStage, srcShortID, srcFileName string,
	dstStage, dstShortID, dstFileName string,
	driveFileID, modifiedTime string, sizeBytes int64,
) error {
	srcPath, err := m.TargetPath(Spec{Stage: srcStage, ShortID: srcShortID, FileName: srcFileName})
	if err != nil {
		return err
	}
	if _, err := os.Stat(srcPath); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	dstPath, err := m.TargetPath(Spec{Stage: dstStage, ShortID: dstShortID, FileName: dstFileName})
	if err != nil {
		return err
	}
	if srcPath == dstPath {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}
	if err := os.Rename(srcPath, dstPath); err != nil {
		return err
	}
	m.fireEvict(srcPath)
	if _, err := os.Stat(metaPath(srcPath)); err == nil {
		_ = os.Rename(metaPath(srcPath), metaPath(dstPath))
	}
	err = writeCacheMeta(dstPath, Spec{
		DriveFileID:  driveFileID,
		ModifiedTime: modifiedTime,
		SizeBytes:    sizeBytes,
	}, sizeBytes)
	m.notifyChange()
	return err
}

// Stats returns per-stage cached payload usage inside baseDir (including videos & assets_preview files).
func (m *Manager) Stats() (Stats, error) {
	items, total, err := m.scanPayloadFiles()
	st := Stats{
		TotalBytes: total,
		FileCount:  len(items),
		MaxBytes:   m.maxBytes.Load(),
	}
	for _, it := range items {
		switch it.stage {
		case "uploaded":
			st.UploadedBytes += it.sizeBytes
		case "assets_preview":
			st.PreviewBytes += it.sizeBytes
		case "drafts":
			st.DraftsBytes += it.sizeBytes
		case "to_be_uploaded":
			st.ToBeUploadedBytes += it.sizeBytes
		}
	}
	return st, err
}

// TotalBytes computes total cached payload bytes across videos and previews stored under baseDir.
func (m *Manager) TotalBytes() (int64, error) {
	_, total, err := m.scanPayloadFiles()
	return total, err
}

// Clear safely moves cached media payloads matching scope to Windows Recycle Bin, skipping active downloads,
// locked files, and active AI tasks, and preserving AI metadata (context.json, meta.json, audit-context.json).
func (m *Manager) Clear(scope ClearScope) (ClearResult, error) {
	if scope == "" {
		scope = ClearUploadedAndPreviews
	}
	if scope != ClearUploadedAndPreviews && scope != ClearAllMedia {
		return ClearResult{}, fmt.Errorf("invalid cache clear scope %q", scope)
	}
	items, _, err := m.scanPayloadFiles()
	if err != nil {
		return ClearResult{}, err
	}
	res := ClearResult{Scope: scope}
	for _, it := range items {
		if scope == ClearUploadedAndPreviews && it.stage != "uploaded" && it.stage != "assets_preview" {
			continue
		}
		if m.tryRecyclePayload(it) {
			res.RemovedCount++
			res.FreedBytes += it.sizeBytes
		} else {
			res.SkippedCount++
		}
	}
	m.pruneEmptySubdirs()
	res.Remaining, _ = m.Stats()
	m.notifyChange()
	return res, nil
}

// EnforceLimit evicts oldest cached payloads in priority order (assets_preview -> uploaded -> drafts -> to_be_uploaded)
// until TotalBytes <= maxBytes, skipping protectedPaths, active tasks, in-flight downloads, and locked files.
func (m *Manager) EnforceLimit(keepPaths ...string) (ClearResult, error) {
	limit := m.maxBytes.Load()
	if limit <= 0 {
		st, err := m.Stats()
		return ClearResult{Remaining: st}, err
	}
	items, total, err := m.scanPayloadFiles()
	if err != nil || total <= limit {
		st, _ := m.Stats()
		return ClearResult{Remaining: st}, err
	}

	keepSet := make(map[string]bool, len(keepPaths))
	for _, p := range keepPaths {
		if p != "" {
			keepSet[strings.ToLower(filepath.Clean(p))] = true
		}
	}

	sort.Slice(items, func(i, j int) bool {
		pi, pj := stageEvictPriority(items[i].stage), stageEvictPriority(items[j].stage)
		if pi != pj {
			return pi < pj
		}
		if !items[i].modTime.Equal(items[j].modTime) {
			return items[i].modTime.Before(items[j].modTime)
		}
		return items[i].path < items[j].path
	})

	res := ClearResult{Scope: "lru_limit"}
	remaining := total
	for _, it := range items {
		if remaining <= limit {
			break
		}
		if keepSet[strings.ToLower(filepath.Clean(it.path))] {
			res.SkippedCount++
			continue
		}
		if m.tryRecyclePayload(it) {
			remaining -= it.sizeBytes
			res.RemovedCount++
			res.FreedBytes += it.sizeBytes
		} else {
			res.SkippedCount++
		}
	}
	m.pruneEmptySubdirs()
	res.Remaining, _ = m.Stats()
	if res.RemovedCount > 0 {
		m.notifyChange()
	}
	return res, nil
}

type cachedPayloadItem struct {
	path      string
	stage     string
	shortID   string
	sizeBytes int64
	modTime   time.Time
}

func (m *Manager) scanPayloadFiles() ([]cachedPayloadItem, int64, error) {
	base := m.BaseDir()
	if strings.TrimSpace(base) == "" {
		return nil, 0, nil
	}
	cleanBase := filepath.Clean(base)
	var items []cachedPayloadItem
	var total int64

	err := filepath.WalkDir(cleanBase, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		lower := strings.ToLower(name)
		// Preserve cache manifests and AI packaging bundles; ignore active .part buffers in totals/eviction.
		if isReservedCacheArtifact(lower) {
			return nil
		}
		info, iErr := d.Info()
		if iErr != nil {
			return nil
		}
		rel, rErr := filepath.Rel(cleanBase, path)
		if rErr != nil {
			return nil
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		stage, shortID := "", ""
		if len(parts) >= 1 {
			stage = strings.ToLower(parts[0])
		}
		if len(parts) >= 2 {
			shortID = parts[1]
		}
		sz := info.Size()
		total += sz
		items = append(items, cachedPayloadItem{
			path:      path,
			stage:     stage,
			shortID:   shortID,
			sizeBytes: sz,
			modTime:   info.ModTime(),
		})
		return nil
	})
	return items, total, err
}

func (m *Manager) tryRecyclePayload(it cachedPayloadItem) bool {
	if m.isProtected(it.stage, it.shortID) {
		return false
	}
	lock := m.lockFor(it.path)
	if !lock.TryLock() {
		return false
	}
	defer lock.Unlock()

	if m.isLockedFn != nil && m.isLockedFn(it.path) {
		return false
	}
	m.fireEvict(it.path)

	recycle := m.recycleFn
	if recycle == nil {
		recycle = sync2way.MoveToRecycleBin
	}
	if err := recycle(it.path); err != nil {
		return false
	}
	_ = os.Remove(metaPath(it.path))
	return true
}

func (m *Manager) isProtected(stage, shortID string) bool {
	m.mu.Lock()
	fn := m.protectedFn
	m.mu.Unlock()
	if fn == nil {
		return false
	}
	prot := fn()
	if len(prot) == 0 {
		return false
	}
	if prot[stage] || prot[shortID] || prot[stage+"/"+shortID] {
		return true
	}
	return false
}

func (m *Manager) fireEvict(path string) {
	m.mu.Lock()
	fn := m.onEvict
	m.mu.Unlock()
	if fn != nil {
		fn(path)
	}
}

func (m *Manager) notifyChange() {
	m.mu.Lock()
	fn := m.onChange
	m.mu.Unlock()
	if fn != nil {
		total, _ := m.TotalBytes()
		fn(total)
	}
}

func (m *Manager) pruneEmptySubdirs() {
	base := m.BaseDir()
	if strings.TrimSpace(base) == "" {
		return
	}
	cleanBase := filepath.Clean(base)
	var dirs []string
	_ = filepath.WalkDir(cleanBase, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() && path != cleanBase {
			dirs = append(dirs, path)
		}
		return nil
	})
	for i := len(dirs) - 1; i >= 0; i-- {
		entries, err := os.ReadDir(dirs[i])
		if err == nil && len(entries) == 0 {
			_ = os.Remove(dirs[i])
		}
	}
}

func stageEvictPriority(stage string) int {
	switch stage {
	case "assets_preview":
		return 0
	case "uploaded":
		return 1
	case "drafts":
		return 2
	case "to_be_uploaded":
		return 3
	default:
		return 4
	}
}

func isReservedCacheArtifact(lowerName string) bool {
	if strings.HasSuffix(lowerName, ".cachemeta.json") || strings.HasSuffix(lowerName, ".part") {
		return true
	}
	switch lowerName {
	case "context.json", "meta.json", "audit-context.json", "state.json":
		return true
	default:
		return false
	}
}

func writeCacheMeta(target string, spec Spec, sizeBytes int64) error {
	meta := cacheMeta{
		DriveFileID:  spec.DriveFileID,
		ModifiedTime: spec.ModifiedTime,
		SizeBytes:    sizeBytes,
		CachedAt:     time.Now().UTC().Format(time.RFC3339),
	}
	raw, _ := json.MarshalIndent(meta, "", "  ")
	return store.WriteAtomic(metaPath(target), append(raw, '\n'))
}

func (m *Manager) lockFor(key string) *sync.Mutex {
	clean := filepath.Clean(key)
	m.mu.Lock()
	defer m.mu.Unlock()
	lk, ok := m.inFlight[clean]
	if !ok {
		lk = &sync.Mutex{}
		m.inFlight[clean] = lk
	}
	return lk
}

func matchesCache(target string, spec Spec) bool {
	info, err := os.Stat(target)
	if err != nil || info.IsDir() || info.Size() == 0 {
		return false
	}
	raw, err := os.ReadFile(metaPath(target))
	if err != nil {
		return false
	}
	var meta cacheMeta
	if json.Unmarshal(raw, &meta) != nil {
		return false
	}
	if meta.DriveFileID != spec.DriveFileID {
		return false
	}
	if spec.ModifiedTime != "" && meta.ModifiedTime != spec.ModifiedTime {
		return false
	}
	if spec.SizeBytes > 0 && info.Size() != spec.SizeBytes {
		return false
	}
	return true
}

func metaPath(target string) string {
	return target + ".cachemeta.json"
}

func sanitizeSegment(in, fallback string) string {
	cleaned := unsafeSegment.ReplaceAllString(strings.TrimSpace(in), "_")
	cleaned = strings.Trim(cleaned, "._-")
	if cleaned == "" {
		return fallback
	}
	return cleaned
}

type progressWriter struct {
	dst        io.Writer
	total      int64
	written    int64
	lastEmit   time.Time
	onProgress ProgressFunc
}

func (p *progressWriter) Write(b []byte) (int, error) {
	n, err := p.dst.Write(b)
	p.written += int64(n)
	if p.onProgress != nil && (time.Since(p.lastEmit) >= 80*time.Millisecond || (p.total > 0 && p.written >= p.total)) {
		p.lastEmit = time.Now()
		p.onProgress(p.written, p.total)
	}
	return n, err
}
