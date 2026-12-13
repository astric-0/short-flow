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

const (
	sessionRolloverHour = 4
	activeModWindow     = 5 * time.Second
)

var dateFolderRegex = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

type ledgerDoc struct {
	LastSyncedAt string                 `json:"lastSyncedAt,omitempty"`
	Entries      map[string]LedgerEntry `json:"entries"`
	FolderPins   map[string]FolderPin   `json:"folderPins,omitempty"`
}

// Manager handles live Local + Drive OBS reconciliation, active-writer guards,
// validated manual transfers, 2-way renames, recoverable trashing, and folder pins.
type Manager struct {
	mu         sync.Mutex
	ledgerPath string
	ledger     ledgerDoc
	tracker    *tasks.Tracker
	logger     *logs.Logger
	now        func() time.Time
	loc        *time.Location
	checkBusy  func(path string, st os.FileInfo, now time.Time) bool
	trashLocal func(path string) error
}

// NewManager loads or initializes baseDir/obs_sync_ledger.json.
func NewManager(baseDir string, tracker *tasks.Tracker, logger *logs.Logger) (*Manager, error) {
	m := &Manager{
		ledgerPath: filepath.Join(baseDir, "obs_sync_ledger.json"),
		ledger: ledgerDoc{
			Entries:    map[string]LedgerEntry{},
			FolderPins: map[string]FolderPin{},
		},
		tracker:    tracker,
		logger:     logger,
		now:        time.Now,
		loc:        time.Local,
		checkBusy:  defaultIsActivelyWritten,
		trashLocal: moveToRecycleBin,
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
		if doc.FolderPins == nil {
			doc.FolderPins = map[string]FolderPin{}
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

// Scan inspects cfg.LocalDir locally using the cached ledger when Drive is offline.
func (m *Manager) Scan(cfg Config) ScanState {
	return m.scanInternal(context.Background(), nil, cfg, false, nil)
}

// ScanWithDrive queries live Google Drive date folders and merges them with local OBS clips and notes.
func (m *Manager) ScanWithDrive(ctx context.Context, cli drive.Client, cfg Config) ScanState {
	if cli == nil || strings.TrimSpace(cfg.DriveFolderID) == "" {
		return m.scanInternal(ctx, nil, cfg, false, nil)
	}
	return m.scanInternal(ctx, cli, cfg, true, nil)
}

func defaultIsActivelyWritten(path string, st os.FileInfo, now time.Time) bool {
	if isFileWriteLocked(path) {
		return true
	}
	if st != nil {
		age := now.Sub(st.ModTime())
		if age >= 0 && age < activeModWindow {
			return true
		}
	}
	return false
}

func (m *Manager) isPathBusy(path string, st os.FileInfo, now time.Time) bool {
	if m.checkBusy != nil {
		return m.checkBusy(path, st, now)
	}
	return defaultIsActivelyWritten(path, st, now)
}

type localRecord struct {
	key            string
	sessionDate    string
	fileName       string
	kind           string
	sourcePath     string
	rootPath       string
	organizedPath  string
	atRoot         bool
	isActiveWriter bool
	sizeBytes      int64
	modTime        time.Time
	modUnix        int64
	alreadySyncedL bool // true when today's root .txt matches its daily local copy
}

func (m *Manager) scanInternal(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	useDrive bool,
	extraWarnings map[string]string,
) ScanState {
	m.mu.Lock()
	ledger := cloneLedger(m.ledger)
	now := m.now()
	loc := m.loc
	m.mu.Unlock()

	cleanLocal := strings.TrimSpace(cfg.LocalDir)
	if cleanLocal != "" {
		cleanLocal = filepath.Clean(cleanLocal)
	}
	driveRootID := strings.TrimSpace(cfg.DriveFolderID)
	currentSession := SessionDateForTime(now, loc)

	state := ScanState{
		LocalDir:           cleanLocal,
		DriveFolderID:      driveRootID,
		DriveFolderName:    strings.TrimSpace(cfg.DriveFolderName),
		OrganizeLocal:      cfg.OrganizeLocal,
		CurrentSessionDate: currentSession,
		LastSyncedAt:       ledger.LastSyncedAt,
		Sessions:           []SessionGroup{},
	}

	localRecords := make(map[string]*localRecord)
	if cleanLocal != "" {
		if lErr := m.scanLocalFolder(cleanLocal, currentSession, now, loc, localRecords); lErr != nil {
			state.ScanError = lErr.Error()
		}
	}

	remoteFolders := make(map[string]drive.Item)
	remoteByDate := make(map[string]map[string][]drive.Item)
	driveScanned := false

	if useDrive && cli != nil && driveRootID != "" {
		subfolders, err := cli.ListSubfolders(ctx, driveRootID)
		if err != nil {
			errMsg := fmt.Sprintf("Drive scan failed: %v", err)
			if state.ScanError != "" {
				state.ScanError += "; " + errMsg
			} else {
				state.ScanError = errMsg
			}
		} else {
			dateFolders := make([]drive.Item, 0, len(subfolders))
			for _, f := range subfolders {
				if dateFolderRegex.MatchString(f.Name) {
					remoteFolders[f.Name] = f
					dateFolders = append(dateFolders, f)
				}
			}
			childrenByDate, childErr := fetchDateFolderChildren(ctx, cli, dateFolders)
			if childErr != nil {
				errMsg := fmt.Sprintf("Drive folder listing failed: %v", childErr)
				if state.ScanError != "" {
					state.ScanError += "; " + errMsg
				} else {
					state.ScanError = errMsg
				}
			} else {
				driveScanned = true
				for _, f := range dateFolders {
					byName := make(map[string][]drive.Item)
					for _, child := range childrenByDate[f.Name] {
						if child.MimeType == drive.FolderMimeType {
							continue
						}
						if _, ok := classifyOBSFile(child.Name); !ok {
							continue
						}
						byName[child.Name] = append(byName[child.Name], child)
					}
					remoteByDate[f.Name] = byName
				}
			}
		}
	}
	state.DriveScanned = driveScanned

	byDate := make(map[string]*SessionGroup)
	ensureGroup := func(sessDate string) *SessionGroup {
		if g, ok := byDate[sessDate]; ok {
			return g
		}
		g := &SessionGroup{
			SessionDate: sessDate,
			Pin:         ledger.FolderPins[pinKey(driveRootID, sessDate)],
			Items:       []ClipItem{},
		}
		if rf, ok := remoteFolders[sessDate]; ok {
			g.DriveFolderID = rf.ID
			g.DriveURL = drive.FolderURL(rf.ID)
		}
		byDate[sessDate] = g
		return g
	}

	matchedRemote := make(map[string]bool)

	for _, rec := range localRecords {
		baseKey := rec.sessionDate + "/" + rec.fileName
		isRootCollision := strings.HasSuffix(rec.key, "@root")

		entry, hasLedger := ledger.Entries[rec.key]
		if !hasLedger && isRootCollision {
			entry, hasLedger = ledger.Entries[baseKey]
		}
		if hasLedger && (driveRootID == "" || entry.DriveRootID != driveRootID) {
			hasLedger = false
		}

		var remoteMatch *drive.Item
		if driveScanned {
			candidates := remoteByDate[rec.sessionDate][rec.fileName]
			if len(candidates) > 0 {
				chosen := pickDriveCandidate(candidates, entry, hasLedger, rec.sizeBytes)
				remoteMatch = &chosen
				if !isRootCollision {
					matchedRemote[baseKey] = true
				}
			}
		}

		item := ClipItem{
			Key:            rec.key,
			SessionDate:    rec.sessionDate,
			FileName:       rec.fileName,
			Kind:           rec.kind,
			SourcePath:     rec.sourcePath,
			RootPath:       rec.rootPath,
			OrganizedPath:  rec.organizedPath,
			AtRoot:         rec.atRoot,
			LocalExists:    true,
			IsActiveWriter: rec.isActiveWriter,
			LocalSizeBytes: rec.sizeBytes,
			SizeBytes:      rec.sizeBytes,
			ModifiedAt:     rec.modTime.In(loc).Format(time.RFC3339),
			ModifiedUnix:   rec.modUnix,
		}

		if remoteMatch != nil {
			item.DriveExists = !isRootCollision
			item.DriveSizeBytes = remoteMatch.SizeBytes
			item.DriveFolderID = remoteFolders[rec.sessionDate].ID
			item.DriveFileID = remoteMatch.ID
			item.DriveURL = drive.FolderURL(item.DriveFolderID)
		} else if !driveScanned && hasLedger && !isRootCollision {
			item.DriveFolderID = entry.DriveFolderID
			item.DriveFileID = entry.DriveFileID
			item.DriveURL = drive.FolderURL(entry.DriveFolderID)
			item.SyncedAt = entry.SyncedAt
		}
		if hasLedger && item.SyncedAt == "" {
			item.SyncedAt = entry.SyncedAt
		}

		switch {
		case rec.isActiveWriter:
			item.Status = StatusActive
			item.NoteError = "Being written by OBS — skipped until writing finishes"
		case isRootCollision:
			item.Status = StatusConflict
			if remoteMatch != nil && remoteMatch.SizeBytes != rec.sizeBytes {
				item.NoteError = fmt.Sprintf("Filename exists in %s/ and Drive (%s vs local %s)", rec.sessionDate, formatBytesShort(remoteMatch.SizeBytes), formatBytesShort(rec.sizeBytes))
			} else {
				item.NoteError = fmt.Sprintf("Same filename already exists in %s/", rec.sessionDate)
			}
		case driveScanned && remoteMatch != nil:
			if rec.sizeBytes == remoteMatch.SizeBytes {
				item.Status = StatusSynced
			} else if hasLedger && entry.DriveFileID == remoteMatch.ID && entry.SizeBytes == remoteMatch.SizeBytes {
				item.Status = StatusModified
			} else {
				item.Status = StatusConflict
				item.NoteError = fmt.Sprintf("Size mismatch: Local %s vs Drive %s", formatBytesShort(rec.sizeBytes), formatBytesShort(remoteMatch.SizeBytes))
			}
		case driveScanned && remoteMatch == nil:
			item.Status = StatusLocalOnly
		case !driveScanned && hasLedger:
			if entry.SizeBytes == rec.sizeBytes && absInt64(entry.ModifiedUnix-rec.modUnix) <= 2 {
				item.Status = StatusSynced
			} else {
				item.Status = StatusModified
			}
		default:
			item.Status = StatusLocalOnly
		}

		if warn, ok := extraWarnings[rec.key]; ok && warn != "" {
			item.NoteError = warn
		}

		grp := ensureGroup(rec.sessionDate)
		applyItemCapabilities(&item, grp.Pin, driveScanned)
		grp.Items = append(grp.Items, item)
	}

	// Add Drive-only files missing locally.
	if driveScanned {
		for sessDate, byName := range remoteByDate {
			folder := remoteFolders[sessDate]
			for name, candidates := range byName {
				baseKey := sessDate + "/" + name
				if matchedRemote[baseKey] {
					continue
				}
				entry, hasLedger := ledger.Entries[baseKey]
				if hasLedger && entry.DriveRootID != driveRootID {
					hasLedger = false
				}
				chosen := pickDriveCandidate(candidates, entry, hasLedger, -1)
				kind, _ := classifyOBSFile(name)
				modUnix := parseDriveTimeUnix(chosen.ModifiedTime)
				modAt := chosen.ModifiedTime
				if modAt == "" {
					modAt = chosen.CreatedTime
				}
				item := ClipItem{
					Key:            baseKey,
					SessionDate:    sessDate,
					FileName:       name,
					Kind:           kind,
					OrganizedPath:  filepath.Join(cleanLocal, sessDate, name),
					LocalExists:    false,
					DriveExists:    true,
					DriveSizeBytes: chosen.SizeBytes,
					SizeBytes:      chosen.SizeBytes,
					ModifiedAt:     modAt,
					ModifiedUnix:   modUnix,
					Status:         StatusDriveOnly,
					DriveFolderID:  folder.ID,
					DriveFileID:    chosen.ID,
					DriveURL:       drive.FolderURL(folder.ID),
				}
				if warn, ok := extraWarnings[baseKey]; ok && warn != "" {
					item.NoteError = warn
				}
				grp := ensureGroup(sessDate)
				applyItemCapabilities(&item, grp.Pin, driveScanned)
				grp.Items = append(grp.Items, item)
			}
		}
	}

	groups := make([]SessionGroup, 0, len(byDate))
	for _, g := range byDate {
		// Hide empty 0-file date folders.
		if len(g.Items) == 0 {
			continue
		}
		for i := range g.Items {
			it := &g.Items[i]
			if g.DriveFolderID == "" && it.DriveFolderID != "" {
				g.DriveFolderID = it.DriveFolderID
				g.DriveURL = drive.FolderURL(it.DriveFolderID)
			}
			switch it.Status {
			case StatusLocalOnly:
				g.LocalOnlyCount++
				g.OutOfSyncCount++
				state.LocalOnlyCount++
				state.OutOfSyncCount++
			case StatusDriveOnly:
				g.DriveOnlyCount++
				g.OutOfSyncCount++
				state.DriveOnlyCount++
				state.OutOfSyncCount++
			case StatusModified:
				g.ModifiedCount++
				g.OutOfSyncCount++
				state.ModifiedCount++
				state.OutOfSyncCount++
			case StatusConflict:
				g.ConflictCount++
				g.OutOfSyncCount++
				state.ConflictCount++
				state.OutOfSyncCount++
			case StatusActive:
				g.ActiveCount++
				g.OutOfSyncCount++
				state.ActiveCount++
				state.OutOfSyncCount++
			case StatusSynced:
				g.SyncedCount++
				state.SyncedCount++
				if driveScanned && it.LocalExists && it.DriveExists && it.LocalSizeBytes == it.DriveSizeBytes {
					if !(it.Kind == "notes" && it.SessionDate >= currentSession) {
						g.FreeableLocalCount++
						g.FreeableLocalBytes += it.LocalSizeBytes
						if g.Pin != PinLocalOnly {
							state.FreeableLocalCount++
							state.FreeableLocalBytes += it.LocalSizeBytes
						}
					}
					g.FreeableDriveCount++
					g.FreeableDriveBytes += it.DriveSizeBytes
				}
			}

			rec := localRecords[it.Key]
			if isOpenRootEligible(*it, rec, g.Pin, cfg.OrganizeLocal, currentSession) {
				g.OpenRootCount++
				state.OpenRootCount++
			}
		}

		switch g.Pin {
		case PinDriveOnly:
			g.FolderStatus = FolderDriveOnly
			g.AutoExpanded = false
		case PinLocalOnly:
			g.FolderStatus = FolderLocalOnly
			g.AutoExpanded = false
		default:
			if g.OutOfSyncCount > 0 {
				g.FolderStatus = FolderOutOfSync
				g.AutoExpanded = true
			} else {
				g.FolderStatus = FolderSynced
				g.AutoExpanded = false
			}
		}

		sort.Slice(g.Items, func(i, j int) bool {
			if g.Items[i].Kind != g.Items[j].Kind {
				return g.Items[i].Kind == "notes"
			}
			if g.Items[i].ModifiedUnix != g.Items[j].ModifiedUnix {
				return g.Items[i].ModifiedUnix > g.Items[j].ModifiedUnix
			}
			if g.Items[i].FileName != g.Items[j].FileName {
				return g.Items[i].FileName < g.Items[j].FileName
			}
			return g.Items[i].Key < g.Items[j].Key
		})
		groups = append(groups, *g)
	}

	sort.Slice(groups, func(i, j int) bool {
		iOut := groups[i].FolderStatus == FolderOutOfSync
		jOut := groups[j].FolderStatus == FolderOutOfSync
		if iOut != jOut {
			return iOut
		}
		return groups[i].SessionDate > groups[j].SessionDate
	})
	state.Sessions = groups
	return state
}

func (m *Manager) scanLocalFolder(
	cleanLocal string,
	currentSession string,
	now time.Time,
	loc *time.Location,
	out map[string]*localRecord,
) error {
	info, err := os.Stat(cleanLocal)
	if err != nil {
		return fmt.Errorf("Cannot open %s: %w", cleanLocal, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a folder", cleanLocal)
	}
	entries, err := os.ReadDir(cleanLocal)
	if err != nil {
		return fmt.Errorf("Failed to list %s: %w", cleanLocal, err)
	}

	// 1. Scan organized YYYY-MM-DD subfolders first so root duplicates detect cleanly.
	for _, ent := range entries {
		name := ent.Name()
		if !ent.IsDir() || strings.HasPrefix(name, ".") || !dateFolderRegex.MatchString(name) {
			continue
		}
		fullDir := filepath.Join(cleanLocal, name)
		subEntries, sErr := os.ReadDir(fullDir)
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
			subPath := filepath.Join(fullDir, sub.Name())
			st, stErr := os.Stat(subPath)
			if stErr != nil || (kind == "video" && st.Size() == 0) {
				continue
			}
			key := name + "/" + sub.Name()
			out[key] = &localRecord{
				key:            key,
				sessionDate:    name,
				fileName:       sub.Name(),
				kind:           kind,
				sourcePath:     subPath,
				organizedPath:  subPath,
				atRoot:         false,
				isActiveWriter: m.isPathBusy(subPath, st, now),
				sizeBytes:      st.Size(),
				modTime:        st.ModTime(),
				modUnix:        st.ModTime().Unix(),
			}
		}
	}

	// 2. Scan loose root clips and stream notes.
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		kind, ok := classifyOBSFile(name)
		if !ok {
			continue
		}
		fullPath := filepath.Join(cleanLocal, name)
		st, stErr := os.Stat(fullPath)
		if stErr != nil || (kind == "video" && st.Size() == 0) {
			continue
		}
		sessDate := SessionDateForTime(st.ModTime(), loc)
		baseKey := sessDate + "/" + name
		rootBusy := m.isPathBusy(fullPath, st, now)

		if prev, exists := out[baseKey]; exists {
			if kind == "notes" {
				// Today's live .txt intentionally exists at root AND copied into <YYYY-MM-DD>/; merge cleanly.
				sameLocal := prev.sizeBytes == st.Size() && absInt64(prev.modUnix-st.ModTime().Unix()) <= 2
				prev.rootPath = fullPath
				prev.atRoot = true
				prev.alreadySyncedL = sameLocal
				prev.isActiveWriter = prev.isActiveWriter || rootBusy
				if st.ModTime().Unix() > prev.modUnix || (st.ModTime().Unix() == prev.modUnix && st.Size() >= prev.sizeBytes) {
					prev.sourcePath = fullPath
					prev.sizeBytes = st.Size()
					prev.modTime = st.ModTime()
					prev.modUnix = st.ModTime().Unix()
				}
				continue
			}
			// Distinct local video file at root colliding with organized video -> surface both explicitly
			// without claiming ownership of the organized copy's DriveFileID or OrganizedPath.
			rootKey := baseKey + "@root"
			out[rootKey] = &localRecord{
				key:            rootKey,
				sessionDate:    sessDate,
				fileName:       name,
				kind:           kind,
				sourcePath:     fullPath,
				rootPath:       fullPath,
				atRoot:         true,
				isActiveWriter: rootBusy,
				sizeBytes:      st.Size(),
				modTime:        st.ModTime(),
				modUnix:        st.ModTime().Unix(),
			}
			continue
		}

		out[baseKey] = &localRecord{
			key:            baseKey,
			sessionDate:    sessDate,
			fileName:       name,
			kind:           kind,
			sourcePath:     fullPath,
			rootPath:       fullPath,
			organizedPath:  filepath.Join(cleanLocal, sessDate, name),
			atRoot:         true,
			isActiveWriter: rootBusy,
			sizeBytes:      st.Size(),
			modTime:        st.ModTime(),
			modUnix:        st.ModTime().Unix(),
		}
	}
	_ = currentSession
	return nil
}

func fetchDateFolderChildren(
	ctx context.Context,
	cli drive.Client,
	folders []drive.Item,
) (map[string][]drive.Item, error) {
	out := make(map[string][]drive.Item, len(folders))
	if len(folders) == 0 {
		return out, nil
	}
	var mu sync.Mutex
	var firstErr error
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup

	for _, folder := range folders {
		wg.Add(1)
		go func(f drive.Item) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			children, err := cli.ListChildren(ctx, f.ID)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				return
			}
			out[f.Name] = children
		}(folder)
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

func pickDriveCandidate(candidates []drive.Item, entry LedgerEntry, hasLedger bool, localSize int64) drive.Item {
	if hasLedger && entry.DriveFileID != "" {
		for _, c := range candidates {
			if c.ID == entry.DriveFileID {
				return c
			}
		}
	}
	if localSize >= 0 {
		for _, c := range candidates {
			if c.SizeBytes == localSize {
				return c
			}
		}
	}
	best := candidates[0]
	bestUnix := parseDriveTimeUnix(best.ModifiedTime)
	for _, c := range candidates[1:] {
		if u := parseDriveTimeUnix(c.ModifiedTime); u > bestUnix {
			best = c
			bestUnix = u
		}
	}
	return best
}

func applyItemCapabilities(item *ClipItem, pin FolderPin, driveScanned bool) {
	if item.IsActiveWriter {
		item.CanUpload = false
		item.CanDownload = false
		item.CanRename = false
		item.CanTrash = false
		return
	}
	item.CanTrash = item.LocalExists || item.DriveExists
	item.CanRename = item.LocalExists || item.DriveExists
	item.CanUpload = item.LocalExists && pin != PinLocalOnly &&
		(item.Status == StatusLocalOnly || item.Status == StatusModified || item.Status == StatusConflict)
	item.CanDownload = driveScanned && item.DriveExists &&
		(item.Status == StatusDriveOnly || item.Status == StatusModified || item.Status == StatusConflict)
}

func isOpenRootEligible(it ClipItem, rec *localRecord, pin FolderPin, organizeLocal bool, currentSession string) bool {
	if !it.AtRoot || it.IsActiveWriter {
		return false
	}
	if pin == PinLocalOnly {
		if !organizeLocal {
			return false
		}
		if it.Kind == "notes" && it.SessionDate == currentSession && rec != nil && rec.alreadySyncedL {
			return false
		}
		return true
	}
	if pin == PinDriveOnly {
		if it.Kind == "notes" && it.SessionDate == currentSession && it.Status == StatusSynced {
			return false
		}
		return true
	}
	return it.Status != StatusSynced || (organizeLocal && (it.Kind == "video" || it.SessionDate < currentSession || (rec != nil && !rec.alreadySyncedL)))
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

// ReadRemoteNotePreview reads up to 64 KB of a Drive-only time-range .txt file for inline preview.
func ReadRemoteNotePreview(ctx context.Context, cli drive.Client, driveFileID string) (string, error) {
	if cli == nil {
		return "", errors.New("Google Drive client is not connected")
	}
	if strings.TrimSpace(driveFileID) == "" {
		return "", errors.New("Drive file ID is empty")
	}
	raw, err := cli.ReadFile(ctx, driveFileID)
	if err != nil {
		return "", err
	}
	if len(raw) > 64*1024 {
		raw = raw[:64*1024]
	}
	return string(raw), nil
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
		FolderPins:   make(map[string]FolderPin, len(in.FolderPins)),
	}
	for k, v := range in.Entries {
		out.Entries[k] = v
	}
	for k, v := range in.FolderPins {
		out.FolderPins[k] = v
	}
	return out
}

func pinKey(driveRootID, sessionDate string) string {
	return strings.TrimSpace(driveRootID) + "::" + strings.TrimSpace(sessionDate)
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

func nextAvailableNameBoth(localDir string, driveChildren []drive.Item, name string) string {
	used := make(map[string]bool, len(driveChildren))
	for _, c := range driveChildren {
		used[strings.ToLower(c.Name)] = true
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 2; ; i++ {
		alt := fmt.Sprintf("%s_%d%s", stem, i, ext)
		if used[strings.ToLower(alt)] {
			continue
		}
		if localDir != "" {
			if _, err := os.Stat(filepath.Join(localDir, alt)); err == nil {
				continue
			}
		}
		return alt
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

func parseDriveTimeUnix(raw string) int64 {
	if raw == "" {
		return 0
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t.Unix()
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.Unix()
	}
	return 0
}

func formatBytesShort(b int64) string {
	if b >= 1024*1024 {
		return fmt.Sprintf("%.1f MB", float64(b)/(1024*1024))
	}
	if b >= 1024 {
		return fmt.Sprintf("%.1f KB", float64(b)/1024)
	}
	return fmt.Sprintf("%d B", b)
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
