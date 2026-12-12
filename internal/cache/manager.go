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
	"strings"
	"sync"
	"time"
)

var unsafeSegment = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// Spec identifies a remote Drive video file to cache locally on demand.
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

// DownloadFunc streams a Drive file by ID into w.
type DownloadFunc func(ctx context.Context, driveFileID string, w io.Writer) error

// ProgressFunc reports bytes written and expected total bytes.
type ProgressFunc func(downloaded, total int64)

// Manager handles on-demand local video caching and cache inspection.
type Manager struct {
	mu       sync.Mutex
	baseDir  string
	inFlight map[string]*sync.Mutex
}

// NewManager creates a cache Manager rooted at baseDir.
func NewManager(baseDir string) *Manager {
	return &Manager{
		baseDir:  baseDir,
		inFlight: make(map[string]*sync.Mutex),
	}
}

// SetBaseDir updates the cache root path safely.
func (m *Manager) SetBaseDir(baseDir string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.baseDir = baseDir
}

// BaseDir returns the current cache root path.
func (m *Manager) BaseDir() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.baseDir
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

// EnsureCached returns an existing cache hit or downloads the video via dl cleanly to a .part file first.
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
	defer lock.Unlock()

	if matchesCache(target, spec) {
		return target, true, nil
	}
	if dl == nil {
		return "", false, errors.New("download function unavailable")
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", false, fmt.Errorf("create cache dir: %w", err)
	}

	part := target + ".part"
	f, err := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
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
		return "", false, dlErr
	}
	if closeErr != nil {
		return "", false, closeErr
	}
	if ctx.Err() != nil {
		return "", false, ctx.Err()
	}

	if err := os.Rename(part, target); err != nil {
		return "", false, fmt.Errorf("commit cached file: %w", err)
	}
	info, err := os.Stat(target)
	if err != nil {
		return "", false, err
	}
	sizeBytes := spec.SizeBytes
	if sizeBytes <= 0 {
		sizeBytes = info.Size()
	}
	meta := cacheMeta{
		DriveFileID:  spec.DriveFileID,
		ModifiedTime: spec.ModifiedTime,
		SizeBytes:    sizeBytes,
		CachedAt:     time.Now().UTC().Format(time.RFC3339),
	}
	raw, _ := json.MarshalIndent(meta, "", "  ")
	if err := store.WriteAtomic(metaPath(target), append(raw, '\n')); err != nil {
		return "", false, err
	}
	return target, false, nil
}

// PromoteCopy mirrors an already-cached draft cut into ToBeUploaded cache so playback/AI need zero re-download.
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
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}
	srcFile, err := os.Open(srcPath)
	if err != nil {
		return "", err
	}
	defer srcFile.Close()

	part := target + ".part"
	dstFile, err := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(dstFile, srcFile); err != nil {
		_ = dstFile.Close()
		return "", err
	}
	if err := dstFile.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(part, target); err != nil {
		return "", err
	}
	sizeBytes := dst.SizeBytes
	if sizeBytes <= 0 {
		sizeBytes = srcInfo.Size()
	}
	meta := cacheMeta{
		DriveFileID:  dst.DriveFileID,
		ModifiedTime: dst.ModifiedTime,
		SizeBytes:    sizeBytes,
		CachedAt:     time.Now().UTC().Format(time.RFC3339),
	}
	raw, _ := json.MarshalIndent(meta, "", "  ")
	_ = store.WriteAtomic(metaPath(target), append(raw, '\n'))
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
	if _, err := os.Stat(metaPath(srcPath)); err == nil {
		_ = os.Rename(metaPath(srcPath), metaPath(dstPath))
	}
	meta := cacheMeta{
		DriveFileID:  driveFileID,
		ModifiedTime: modifiedTime,
		SizeBytes:    sizeBytes,
		CachedAt:     time.Now().UTC().Format(time.RFC3339),
	}
	raw, _ := json.MarshalIndent(meta, "", "  ")
	return store.WriteAtomic(metaPath(dstPath), append(raw, '\n'))
}

// TotalBytes computes total cached video bytes currently stored under baseDir.
func (m *Manager) TotalBytes() (int64, error) {
	base := m.BaseDir()
	if base == "" {
		return 0, nil
	}
	var total int64
	err := filepath.WalkDir(base, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if ext == ".mp4" || ext == ".mov" || ext == ".mkv" || ext == ".webm" || ext == ".part" {
			if info, err := d.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total, err
}

func (m *Manager) lockFor(key string) *sync.Mutex {
	m.mu.Lock()
	defer m.mu.Unlock()
	lk, ok := m.inFlight[key]
	if !ok {
		lk = &sync.Mutex{}
		m.inFlight[key] = lk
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
