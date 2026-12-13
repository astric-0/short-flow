package obs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"short-flow/internal/drive"
	"short-flow/internal/logs"
	"short-flow/internal/store"
	"short-flow/internal/tasks"
	"sort"
	"strings"
	"sync"
	"time"
)

// ItemStatus describes whether a local OBS file needs uploading, updating, or is already synced.
type ItemStatus string

const (
	StatusPending ItemStatus = "pending"
	StatusUpdated ItemStatus = "updated"
	StatusSynced  ItemStatus = "synced"
	StatusLocked  ItemStatus = "locked"
)

const sessionRolloverHour = 4

var dateFolderRegex = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// ClipItem represents one video clip or session time-range text file discovered in the OBS drop folder.
type ClipItem struct {
	Key           string     `json:"key"`         // "<sessionDate>/<fileName>"
	SessionDate   string     `json:"sessionDate"` // "YYYY-MM-DD" using 4:00 AM rollover
	FileName      string     `json:"fileName"`
	Kind          string     `json:"kind"` // "video" | "notes"
	SourcePath    string     `json:"sourcePath"`
	OrganizedPath string     `json:"organizedPath"`
	AtRoot        bool       `json:"atRoot"`
	SizeBytes     int64      `json:"sizeBytes"`
	ModifiedAt    string     `json:"modifiedAt"`
	ModifiedUnix  int64      `json:"modifiedUnix"`
	Status        ItemStatus `json:"status"`
	DriveFolderID string     `json:"driveFolderId,omitempty"`
	DriveFileID   string     `json:"driveFileId,omitempty"`
	DriveURL      string     `json:"driveUrl,omitempty"`
	SyncedAt      string     `json:"syncedAt,omitempty"`
	NoteError     string     `json:"noteError,omitempty"`
}

// SessionGroup collects clips and time-range logs belonging to one stream day.
type SessionGroup struct {
	SessionDate   string     `json:"sessionDate"`
	DriveFolderID string     `json:"driveFolderId,omitempty"`
	DriveURL      string     `json:"driveUrl,omitempty"`
	PendingCount  int        `json:"pendingCount"`
	UpdatedCount  int        `json:"updatedCount"`
	SyncedCount   int        `json:"syncedCount"`
	LockedCount   int        `json:"lockedCount"`
	Items         []ClipItem `json:"items"`
}

// ScanState is the UI-ready view of the mapped OBS folder and its sync status.
type ScanState struct {
	LocalDir           string         `json:"localDir"`
	DriveFolderID      string         `json:"driveFolderId"`
	DriveFolderName    string         `json:"driveFolderName"`
	OrganizeLocal      bool           `json:"organizeLocal"`
	CurrentSessionDate string         `json:"currentSessionDate"`
	LastSyncedAt       string         `json:"lastSyncedAt,omitempty"`
	PendingCount       int            `json:"pendingCount"`
	UpdatedCount       int            `json:"updatedCount"`
	SyncedCount        int            `json:"syncedCount"`
	LockedCount        int            `json:"lockedCount"`
	ScanError          string         `json:"scanError,omitempty"`
	Sessions           []SessionGroup `json:"sessions"`
}

// Config pairs the local OBS drop folder with the chosen Google Drive destination.
type Config struct {
	LocalDir        string
	DriveFolderID   string
	DriveFolderName string
	OrganizeLocal   bool
}

// LedgerEntry persists one synced OBS file record to prevent duplicate re-uploads.
type LedgerEntry struct {
	Key           string `json:"key"`
	SessionDate   string `json:"sessionDate"`
	FileName      string `json:"fileName"`
	Kind          string `json:"kind"`
	SizeBytes     int64  `json:"sizeBytes"`
	ModifiedUnix  int64  `json:"modifiedUnix"`
	DriveRootID   string `json:"driveRootId"`
	DriveFolderID string `json:"driveFolderId"`
	DriveFileID   string `json:"driveFileId"`
	SyncedAt      string `json:"syncedAt"`
}

type ledgerDoc struct {
	LastSyncedAt string                 `json:"lastSyncedAt,omitempty"`
	Entries      map[string]LedgerEntry `json:"entries"`
}

// Manager handles scanning, 4:00 AM session date organization, and manual 1-way Drive sync of OBS buffers.
type Manager struct {
	mu         sync.Mutex
	ledgerPath string
	ledger     ledgerDoc
	tracker    *tasks.Tracker
	logger     *logs.Logger
	now        func() time.Time
	loc        *time.Location
}

// NewManager loads or initializes baseDir/obs_sync_ledger.json.
func NewManager(baseDir string, tracker *tasks.Tracker, logger *logs.Logger) (*Manager, error) {
	m := &Manager{
		ledgerPath: filepath.Join(baseDir, "obs_sync_ledger.json"),
		ledger: ledgerDoc{
			Entries: map[string]LedgerEntry{},
		},
		tracker: tracker,
		logger:  logger,
		now:     time.Now,
		loc:     time.Local,
	}
	raw, err := os.ReadFile(m.ledgerPath)
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read obs ledger: %w", err)
	}
	var doc ledgerDoc
	if len(strings.TrimSpace(string(raw))) > 0 {
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, fmt.Errorf("parse obs ledger %s: %w", m.ledgerPath, err)
		}
		if doc.Entries == nil {
			doc.Entries = map[string]LedgerEntry{}
		}
		m.ledger = doc
	}
	return m, nil
}

// SessionDateForTime buckets timestamps into "YYYY-MM-DD" using a 4:00 AM rollover so late-night streams stay unified.
func SessionDateForTime(t time.Time, loc *time.Location) string {
	if loc == nil {
		loc = time.Local
	}
	local := t.In(loc)
	if local.Hour() < sessionRolloverHour {
		local = local.AddDate(0, 0, -1)
	}
	return local.Format("2006-01-02")
}

// Scan inspects cfg.LocalDir (non-destructively) and computes synced vs pending vs updated statuses.
func (m *Manager) Scan(cfg Config) ScanState {
	m.mu.Lock()
	ledger := cloneLedger(m.ledger)
	now := m.now()
	loc := m.loc
	m.mu.Unlock()

	return m.scanWithLedger(cfg, ledger, now, loc, nil)
}

func (m *Manager) scanWithLedger(
	cfg Config,
	ledger ledgerDoc,
	now time.Time,
	loc *time.Location,
	lockedErrors map[string]string,
) ScanState {
	cleanLocal := strings.TrimSpace(cfg.LocalDir)
	if cleanLocal != "" {
		cleanLocal = filepath.Clean(cleanLocal)
	}
	state := ScanState{
		LocalDir:           cleanLocal,
		DriveFolderID:      strings.TrimSpace(cfg.DriveFolderID),
		DriveFolderName:    strings.TrimSpace(cfg.DriveFolderName),
		OrganizeLocal:      cfg.OrganizeLocal,
		CurrentSessionDate: SessionDateForTime(now, loc),
		LastSyncedAt:       ledger.LastSyncedAt,
		Sessions:           []SessionGroup{},
	}
	if cleanLocal == "" {
		return state
	}
	info, err := os.Stat(cleanLocal)
	if err != nil {
		state.ScanError = fmt.Sprintf("Cannot open %s: %v", cleanLocal, err)
		return state
	}
	if !info.IsDir() {
		state.ScanError = fmt.Sprintf("%s is not a folder", cleanLocal)
		return state
	}

	discovered := make(map[string]ClipItem)

	addDiscovered := func(sessionDate, fileName, kind, path string, st os.FileInfo, atRoot bool) {
		key := sessionDate + "/" + fileName
		modUnix := st.ModTime().Unix()
		item := ClipItem{
			Key:           key,
			SessionDate:   sessionDate,
			FileName:      fileName,
			Kind:          kind,
			SourcePath:    path,
			OrganizedPath: filepath.Join(cleanLocal, sessionDate, fileName),
			AtRoot:        atRoot,
			SizeBytes:     st.Size(),
			ModifiedAt:    st.ModTime().In(loc).Format(time.RFC3339),
			ModifiedUnix:  modUnix,
		}
		if prev, exists := discovered[key]; exists {
			// When both root active session notes and copied subfolder notes exist, keep the fresher copy.
			if prev.AtRoot && !atRoot && (prev.ModifiedUnix > modUnix || (prev.ModifiedUnix == modUnix && prev.SizeBytes >= st.Size())) {
				return
			}
			if !prev.AtRoot && atRoot && (modUnix < prev.ModifiedUnix || (modUnix == prev.ModifiedUnix && st.Size() < prev.SizeBytes)) {
				return
			}
		}
		if lockErr, hasErr := lockedErrors[key]; hasErr {
			item.Status = StatusLocked
			item.NoteError = lockErr
			discovered[key] = item
			return
		}
		if entry, ok := ledger.Entries[key]; ok && entry.DriveRootID == state.DriveFolderID && state.DriveFolderID != "" {
			item.DriveFolderID = entry.DriveFolderID
			item.DriveFileID = entry.DriveFileID
			item.DriveURL = drive.FolderURL(entry.DriveFolderID)
			item.SyncedAt = entry.SyncedAt
			if entry.SizeBytes == st.Size() && absInt64(entry.ModifiedUnix-modUnix) <= 2 {
				item.Status = StatusSynced
			} else if kind == "notes" {
				item.Status = StatusUpdated
			} else {
				item.Status = StatusUpdated
			}
		} else {
			item.Status = StatusPending
		}
		discovered[key] = item
	}

	entries, err := os.ReadDir(cleanLocal)
	if err != nil {
		state.ScanError = fmt.Sprintf("Failed to list %s: %v", cleanLocal, err)
		return state
	}

	for _, ent := range entries {
		name := ent.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		fullPath := filepath.Join(cleanLocal, name)
		if ent.IsDir() {
			if !dateFolderRegex.MatchString(name) {
				continue
			}
			subEntries, sErr := os.ReadDir(fullPath)
			if sErr != nil {
				continue
			}
			for _, sub := range subEntries {
				if sub.IsDir() || strings.HasPrefix(sub.Name(), ".") {
					continue
				}
				kind, ok := classifyOBSFile(sub.Name())
				if !ok {
					continue
				}
				subPath := filepath.Join(fullPath, sub.Name())
				st, stErr := os.Stat(subPath)
				if stErr != nil || st.Size() == 0 {
					continue
				}
				addDiscovered(name, sub.Name(), kind, subPath, st, false)
			}
			continue
		}

		kind, ok := classifyOBSFile(name)
		if !ok {
			continue
		}
		st, stErr := os.Stat(fullPath)
		if stErr != nil || st.Size() == 0 {
			continue
		}
		sessDate := SessionDateForTime(st.ModTime(), loc)
		addDiscovered(sessDate, name, kind, fullPath, st, true)
	}

	byDate := make(map[string]*SessionGroup)
	for _, it := range discovered {
		grp, ok := byDate[it.SessionDate]
		if !ok {
			grp = &SessionGroup{
				SessionDate: it.SessionDate,
				Items:       []ClipItem{},
			}
			byDate[it.SessionDate] = grp
		}
		if it.DriveFolderID != "" && grp.DriveFolderID == "" {
			grp.DriveFolderID = it.DriveFolderID
			grp.DriveURL = drive.FolderURL(it.DriveFolderID)
		}
		switch it.Status {
		case StatusPending:
			grp.PendingCount++
			state.PendingCount++
		case StatusUpdated:
			grp.UpdatedCount++
			state.UpdatedCount++
		case StatusSynced:
			grp.SyncedCount++
			state.SyncedCount++
		case StatusLocked:
			grp.LockedCount++
			state.LockedCount++
		}
		grp.Items = append(grp.Items, it)
	}

	groups := make([]SessionGroup, 0, len(byDate))
	for _, g := range byDate {
		sort.Slice(g.Items, func(i, j int) bool {
			if g.Items[i].Kind != g.Items[j].Kind {
				return g.Items[i].Kind == "notes" // Time-range .txt logs first, then video clips
			}
			if g.Items[i].ModifiedUnix != g.Items[j].ModifiedUnix {
				return g.Items[i].ModifiedUnix > g.Items[j].ModifiedUnix
			}
			return g.Items[i].FileName < g.Items[j].FileName
		})
		groups = append(groups, *g)
	}
	sort.Slice(groups, func(i, j int) bool {
		return groups[i].SessionDate > groups[j].SessionDate
	})
	state.Sessions = groups
	return state
}

// Sync organizes loose OBS files (if OrganizeLocal is true) and performs manual 1-way upload/upsert to Drive.
func (m *Manager) Sync(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	onState func(ScanState),
) (ScanState, error) {
	if cli == nil {
		return ScanState{}, errors.New("Google Drive client is not connected")
	}
	if strings.TrimSpace(cfg.LocalDir) == "" {
		return ScanState{}, errors.New("choose a local OBS clips folder first")
	}
	if strings.TrimSpace(cfg.DriveFolderID) == "" {
		return ScanState{}, errors.New("choose a destination Google Drive folder first")
	}

	scan := m.Scan(cfg)
	if scan.ScanError != "" {
		return scan, errors.New(scan.ScanError)
	}

	var queue []ClipItem
	for _, grp := range scan.Sessions {
		for _, it := range grp.Items {
			needsUpload := it.Status == StatusPending || it.Status == StatusUpdated || it.Status == StatusLocked
			needsLocalMove := cfg.OrganizeLocal && it.AtRoot && (it.Kind == "video" || it.SessionDate < scan.CurrentSessionDate)
			if needsUpload || needsLocalMove {
				queue = append(queue, it)
			}
		}
	}
	if len(queue) == 0 {
		return scan, nil
	}

	var totalBytes int64
	for _, it := range queue {
		if it.Status != StatusSynced {
			totalBytes += it.SizeBytes
		}
	}

	taskID := ""
	taskCtx := ctx
	if m.tracker != nil {
		taskID, taskCtx = m.tracker.Start(
			ctx,
			tasks.KindUpload,
			fmt.Sprintf("Syncing OBS clips (%d items)", len(queue)),
			"Preparing folders...",
			"",
			"obs",
			0,
			true,
		)
	}

	dateFolders := make(map[string]drive.Item)
	remoteChildren := make(map[string][]drive.Item)
	lockedErrors := make(map[string]string)
	var doneBytes int64

	ensureDateFolder := func(sessionDate string) (drive.Item, error) {
		if f, ok := dateFolders[sessionDate]; ok {
			return f, nil
		}
		f, err := cli.EnsureFolder(taskCtx, cfg.DriveFolderID, sessionDate)
		if err != nil {
			return drive.Item{}, err
		}
		dateFolders[sessionDate] = f
		if children, lErr := cli.ListChildren(taskCtx, f.ID); lErr == nil {
			remoteChildren[sessionDate] = children
		}
		return f, nil
	}

	for idx, it := range queue {
		if taskCtx.Err() != nil {
			if m.tracker != nil && taskID != "" {
				m.tracker.Fail(taskID, taskCtx.Err())
			}
			return m.Scan(cfg), taskCtx.Err()
		}

		activePath := it.SourcePath
		activeName := it.FileName
		needsUpload := it.Status != StatusSynced

		// 1. Safe local arrangement into <YYYY-MM-DD>/ folder when enabled.
		if cfg.OrganizeLocal && it.AtRoot {
			targetDir := filepath.Join(filepath.Clean(cfg.LocalDir), it.SessionDate)
			if err := os.MkdirAll(targetDir, 0o755); err != nil {
				lockedErrors[it.Key] = fmt.Sprintf("mkdir failed: %v", err)
				continue
			}

			if it.Kind == "video" {
				destPath, renamed := nextAvailablePath(targetDir, activeName)
				if err := os.Rename(activePath, destPath); err != nil {
					lockedErrors[it.Key] = fmt.Sprintf("File busy or locked by OBS: %v", err)
					if m.logger != nil {
						m.logger.Warn("OBS sync skipped locked clip %s: %v", activePath, err)
					}
					continue
				}
				activePath = destPath
				activeName = filepath.Base(destPath)
				if renamed {
					it.Key = it.SessionDate + "/" + activeName
					it.FileName = activeName
					needsUpload = true
				}
			} else {
				// Text/time-range logs: move only if from a prior ended session day; copy today's live log to avoid breaking OBS writes.
				destPath := filepath.Join(targetDir, activeName)
				if it.SessionDate < scan.CurrentSessionDate {
					destPath, renamed := nextAvailablePath(targetDir, activeName)
					if err := os.Rename(activePath, destPath); err != nil {
						lockedErrors[it.Key] = fmt.Sprintf("Notes file locked: %v", err)
						continue
					}
					activePath = destPath
					activeName = filepath.Base(destPath)
					if renamed {
						it.Key = it.SessionDate + "/" + activeName
						it.FileName = activeName
						needsUpload = true
					}
				} else {
					if err := copyFileAtomic(activePath, destPath); err != nil {
						lockedErrors[it.Key] = fmt.Sprintf("Copy notes failed: %v", err)
						continue
					}
				}
			}
		}

		if !needsUpload {
			continue
		}

		stNow, sErr := os.Stat(activePath)
		if sErr != nil {
			lockedErrors[it.Key] = sErr.Error()
			continue
		}

		dateFolder, err := ensureDateFolder(it.SessionDate)
		if err != nil {
			if m.tracker != nil && taskID != "" {
				m.tracker.Fail(taskID, err)
			}
			return m.Scan(cfg), err
		}

		var uploadedItem drive.Item
		if it.Kind == "notes" {
			data, rErr := os.ReadFile(activePath)
			if rErr != nil {
				lockedErrors[it.Key] = fmt.Sprintf("Read notes failed: %v", rErr)
				continue
			}
			if m.tracker != nil && taskID != "" {
				m.tracker.UpdateProgress(taskID, calcPct(doneBytes, totalBytes), fmt.Sprintf("[%d/%d] Updating %s", idx+1, len(queue), activeName))
			}
			uploadedItem, err = cli.UpsertTextFile(taskCtx, dateFolder.ID, activeName, detectMimeType(activeName), data)
			if err != nil {
				if m.tracker != nil && taskID != "" {
					m.tracker.Fail(taskID, err)
				}
				return m.Scan(cfg), err
			}
			doneBytes += stNow.Size()
		} else {
			// Check remote folder first so clearing local ledger never re-uploads identical videos.
			var existingRemote *drive.Item
			for i := range remoteChildren[it.SessionDate] {
				c := remoteChildren[it.SessionDate][i]
				if c.MimeType != drive.FolderMimeType && c.Name == activeName && c.SizeBytes == stNow.Size() {
					existingRemote = &c
					break
				}
			}
			if existingRemote != nil {
				uploadedItem = *existingRemote
				doneBytes += stNow.Size()
			} else {
				f, oErr := os.Open(activePath)
				if oErr != nil {
					lockedErrors[it.Key] = fmt.Sprintf("File busy: %v", oErr)
					continue
				}
				fileTotal := stNow.Size()
				uploadedItem, err = cli.UploadFile(taskCtx, dateFolder.ID, activeName, detectMimeType(activeName), f, fileTotal, func(cur, tot int64) {
					if m.tracker != nil && taskID != "" {
						pct := calcPct(doneBytes+cur, totalBytes)
						detail := fmt.Sprintf("[%d/%d] %s (%.1f/%.1f MB)", idx+1, len(queue), activeName, toMB(cur), toMB(fileTotal))
						m.tracker.UpdateProgress(taskID, pct, detail)
					}
				})
				_ = f.Close()
				if err != nil {
					if m.tracker != nil && taskID != "" {
						m.tracker.Fail(taskID, err)
					}
					return m.Scan(cfg), err
				}
				doneBytes += fileTotal
				remoteChildren[it.SessionDate] = append(remoteChildren[it.SessionDate], uploadedItem)
			}
		}

		syncedNow := m.now().UTC().Format(time.RFC3339)
		m.mu.Lock()
		if m.ledger.Entries == nil {
			m.ledger.Entries = map[string]LedgerEntry{}
		}
		m.ledger.LastSyncedAt = syncedNow
		m.ledger.Entries[it.Key] = LedgerEntry{
			Key:           it.Key,
			SessionDate:   it.SessionDate,
			FileName:      activeName,
			Kind:          it.Kind,
			SizeBytes:     stNow.Size(),
			ModifiedUnix:  stNow.ModTime().Unix(),
			DriveRootID:   cfg.DriveFolderID,
			DriveFolderID: dateFolder.ID,
			DriveFileID:   uploadedItem.ID,
			SyncedAt:      syncedNow,
		}
		_ = m.saveLedgerLocked()
		ledgerSnap := cloneLedger(m.ledger)
		nowSnap := m.now()
		locSnap := m.loc
		m.mu.Unlock()

		if onState != nil {
			onState(m.scanWithLedger(cfg, ledgerSnap, nowSnap, locSnap, lockedErrors))
		}
	}

	m.mu.Lock()
	ledgerSnap := cloneLedger(m.ledger)
	nowSnap := m.now()
	locSnap := m.loc
	m.mu.Unlock()

	finalState := m.scanWithLedger(cfg, ledgerSnap, nowSnap, locSnap, lockedErrors)
	if m.tracker != nil && taskID != "" {
		msg := fmt.Sprintf("Synced %d item(s)", finalState.SyncedCount)
		if finalState.LockedCount > 0 {
			msg += fmt.Sprintf(" (%d busy/skipped)", finalState.LockedCount)
		}
		m.tracker.Complete(taskID, msg)
	}
	if onState != nil {
		onState(finalState)
	}
	return finalState, nil
}

// ReadNotePreview reads up to 64 KB of a local time-range .txt file for inline preview in the UI.
func ReadNotePreview(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("path is empty")
	}
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	defer f.Close()
	buf, err := io.ReadAll(io.LimitReader(f, 64*1024))
	if err != nil {
		return "", err
	}
	return string(buf), nil
}

func (m *Manager) saveLedgerLocked() error {
	raw, err := json.MarshalIndent(m.ledger, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteAtomic(m.ledgerPath, append(raw, '\n'))
}

func cloneLedger(in ledgerDoc) ledgerDoc {
	out := ledgerDoc{
		LastSyncedAt: in.LastSyncedAt,
		Entries:      make(map[string]LedgerEntry, len(in.Entries)),
	}
	for k, v := range in.Entries {
		out.Entries[k] = v
	}
	return out
}

func classifyOBSFile(name string) (string, bool) {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".mkv", ".mp4", ".mov", ".webm", ".m4v":
		return "video", true
	case ".txt", ".md", ".srt", ".csv":
		return "notes", true
	default:
		return "", false
	}
}

func detectMimeType(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mkv":
		return "video/x-matroska"
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".mov":
		return "video/quicktime"
	case ".webm":
		return "video/webm"
	case ".txt", ".srt":
		return "text/plain"
	case ".md":
		return "text/markdown"
	case ".csv":
		return "text/csv"
	default:
		if mt := mime.TypeByExtension(filepath.Ext(name)); mt != "" {
			return mt
		}
		return "application/octet-stream"
	}
}

func nextAvailablePath(dir, name string) (string, bool) {
	candidate := filepath.Join(dir, name)
	if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
		return candidate, false
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 2; ; i++ {
		alt := filepath.Join(dir, fmt.Sprintf("%s_%d%s", stem, i, ext))
		if _, err := os.Stat(alt); errors.Is(err, os.ErrNotExist) {
			return alt, true
		}
	}
}

func copyFileAtomic(src, dst string) error {
	st, err := os.Stat(src)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := store.WriteAtomic(dst, data); err != nil {
		return err
	}
	_ = os.Chtimes(dst, st.ModTime(), st.ModTime())
	return nil
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func calcPct(done, total int64) int {
	if total <= 0 {
		return -1
	}
	pct := int((done * 100) / total)
	if pct > 100 {
		return 100
	}
	return pct
}

func toMB(b int64) float64 {
	return float64(b) / (1024.0 * 1024.0)
}
