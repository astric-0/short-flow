package assets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/cache"
	"short-flow/internal/drive"
	"short-flow/internal/logs"
	"short-flow/internal/media"
	"short-flow/internal/store"
	"short-flow/internal/sync2way"
	"short-flow/internal/tasks"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	googleShortcutMime = "application/vnd.google-apps.shortcut"
	googleAppsPrefix   = "application/vnd.google-apps."
)

type ledgerDoc struct {
	LastSyncedAt string                 `json:"lastSyncedAt,omitempty"`
	Entries      map[string]LedgerEntry `json:"entries"`
	FolderPins   map[string]FolderPin   `json:"folderPins,omitempty"`
}

// Manager coordinates recursive Local <-> Google Drive Asset syncing, the drafts gateway,
// Move-to-Category organization, folder pins, Free Up Local Space, and inline previews.
type Manager struct {
	mu         sync.Mutex
	baseDir    string
	ledgerPath string
	ledger     ledgerDoc
	cache      *cache.Manager
	media      *media.Server
	tracker    *tasks.Tracker
	logger     *logs.Logger
	skills     *store.SkillStore
	runner     ai.Runner
	cancelOrg  context.CancelFunc
	now        func() time.Time
	checkBusy  func(path string) bool
	trashLocal func(path string) error
}

// NewManager loads or initializes baseDir/assets_sync_ledger.json.
func NewManager(
	baseDir string,
	cacheMgr *cache.Manager,
	mediaSrv *media.Server,
	tracker *tasks.Tracker,
	logger *logs.Logger,
) (*Manager, error) {
	m := &Manager{
		baseDir:    baseDir,
		ledgerPath: filepath.Join(baseDir, "assets_sync_ledger.json"),
		ledger: ledgerDoc{
			Entries:    map[string]LedgerEntry{},
			FolderPins: map[string]FolderPin{},
		},
		cache:      cacheMgr,
		media:      mediaSrv,
		tracker:    tracker,
		logger:     logger,
		now:        time.Now,
		checkBusy:  sync2way.IsFileWriteLocked,
		trashLocal: sync2way.MoveToRecycleBin,
	}
	raw, err := os.ReadFile(m.ledgerPath)
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read assets ledger: %w", err)
	}
	var doc ledgerDoc
	if len(strings.TrimSpace(string(raw))) > 0 {
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, fmt.Errorf("parse assets ledger %s: %w", m.ledgerPath, err)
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

// ConfigureAI connects SkillStore and the active AI runner for intelligent Draft triage and categorization.
func (m *Manager) ConfigureAI(skills *store.SkillStore, runner ai.Runner) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.skills = skills
	m.runner = runner
}

// CancelDraftAnalysis cancels any in-flight AI draft inspection immediately.
func (m *Manager) CancelDraftAnalysis() bool {
	m.mu.Lock()
	cancel := m.cancelOrg
	m.mu.Unlock()
	if cancel != nil {
		cancel()
		return true
	}
	return false
}

// Scan inspects cfg.LocalDir locally without calling Google Drive.
func (m *Manager) Scan(cfg Config) ScanState {
	return m.scanInternal(context.Background(), nil, cfg, false)
}

// ScanWithDrive traverses Local Assets and Google Drive Assets recursively using bounded worker concurrency.
func (m *Manager) ScanWithDrive(ctx context.Context, cli drive.Client, cfg Config) ScanState {
	if cli == nil || strings.TrimSpace(cfg.DriveFolderID) == "" {
		return m.scanInternal(ctx, nil, cfg, false)
	}
	return m.scanInternal(ctx, cli, cfg, true)
}

func (m *Manager) isPathBusy(path string) bool {
	if m.checkBusy != nil {
		return m.checkBusy(path)
	}
	return sync2way.IsFileWriteLocked(path)
}

type localFileRec struct {
	key        string
	normDir    string
	relDir     string
	fileName   string
	fullPath   string
	sizeBytes  int64
	modTime    time.Time
	modUnix    int64
	busy       bool
}

type remoteFileRec struct {
	key         string
	normDir     string
	relDir      string
	folderID    string
	item        drive.Item
	isGoogleDoc bool
}

func (m *Manager) scanInternal(ctx context.Context, cli drive.Client, cfg Config, useDrive bool) ScanState {
	m.mu.Lock()
	ledger := cloneLedger(m.ledger)
	m.mu.Unlock()

	cleanLocal := strings.TrimSpace(cfg.LocalDir)
	if cleanLocal != "" {
		cleanLocal = filepath.Clean(cleanLocal)
	}
	driveRootID := strings.TrimSpace(cfg.DriveFolderID)

	state := ScanState{
		LocalDir:        cleanLocal,
		DriveFolderID:   driveRootID,
		DriveFolderName: strings.TrimSpace(cfg.DriveFolderName),
		LastSyncedAt:    ledger.LastSyncedAt,
		Categories:      []string{},
		Drafts:          []FolderGroup{},
		Folders:         []FolderGroup{},
	}

	dirDisplay := map[string]string{"drafts": "drafts"}
	dirHasLocal := map[string]bool{}
	localFiles := make(map[string]localFileRec)

	if cleanLocal != "" {
		if err := m.scanLocalTree(cleanLocal, dirDisplay, dirHasLocal, localFiles); err != nil {
			state.ScanError = err.Error()
		}
	}

	remoteFolderIDs := make(map[string]string) // normDir -> Drive folder ID
	remoteFiles := make(map[string][]remoteFileRec)
	driveScanned := false

	if useDrive && cli != nil && driveRootID != "" {
		remoteFolderIDs[""] = driveRootID
		if rErr := m.fetchDriveTree(ctx, cli, driveRootID, dirDisplay, remoteFolderIDs, remoteFiles); rErr != nil {
			msg := fmt.Sprintf("Drive scan failed: %v", rErr)
			if state.ScanError != "" {
				state.ScanError += "; " + msg
			} else {
				state.ScanError = msg
			}
		} else {
			driveScanned = true
		}
	}
	state.DriveScanned = driveScanned

	// Build FolderGroups for every discovered directory (keeping empty category folders and drafts visible).
	groups := make(map[string]*FolderGroup, len(dirDisplay)+1)
	ensureGroup := func(normDir string) *FolderGroup {
		if g, ok := groups[normDir]; ok {
			return g
		}
		rel := dirDisplay[normDir]
		if rel == "" && normDir != "" {
			rel = normDir
		}
		isDrafts := isDraftsDir(normDir)
		isRoot := normDir == ""
		display := rel
		depth := 0
		if isRoot {
			display = "Unsorted Root"
		} else if normDir == "drafts" {
			display = "Drafts & Inbox"
		} else {
			parts := strings.Split(rel, "/")
			depth = len(parts) - 1
			if isDrafts && depth > 0 {
				depth--
			}
			display = parts[len(parts)-1]
		}
		var pin, effPin FolderPin
		var inheritedFrom string
		if !isDrafts && !isRoot {
			pin = ledger.FolderPins[sync2way.PinKey(driveRootID, normDir)]
			effPin, inheritedFrom = resolveCascadingPin(normDir, ledger.FolderPins, driveRootID, dirDisplay)
		}
		var dfID, dURL string
		if id := remoteFolderIDs[normDir]; id != "" && normDir != "" {
			dfID = id
			dURL = drive.FolderURL(id)
		}
		g := &FolderGroup{
			RelPath:       rel,
			DisplayName:   display,
			Depth:         depth,
			IsDrafts:      isDrafts,
			IsRoot:        isRoot,
			LocalExists:   dirHasLocal[normDir],
			DriveFolderID: dfID,
			DriveURL:      dURL,
			Pin:           pin,
			EffectivePin:  effPin,
			InheritedFrom: inheritedFrom,
			Items:         []AssetItem{},
		}
		groups[normDir] = g
		return g
	}

	// Ensure drafts gateway and all discovered directories exist as groups even if empty.
	ensureGroup("drafts")
	for normDir := range dirDisplay {
		ensureGroup(normDir)
	}

	matchedRemote := make(map[string]bool)

	for key, loc := range localFiles {
		grp := ensureGroup(loc.normDir)
		entry, hasLedger := ledger.Entries[key]
		if hasLedger && (driveRootID == "" || entry.DriveRootID != driveRootID) {
			hasLedger = false
		}

		var remoteMatch *remoteFileRec
		if driveScanned {
			if cands := remoteFiles[key]; len(cands) > 0 {
				chosen := pickAssetCandidate(cands, entry, hasLedger, loc.sizeBytes)
				remoteMatch = &chosen
				matchedRemote[key] = true
			}
		}

		mimeType := sync2way.DetectMimeType(loc.fileName)
		item := AssetItem{
			Key:            key,
			RelDir:         grp.RelPath,
			FileName:       loc.fileName,
			PreviewKind:    classifyPreviewKind(loc.fileName),
			MimeType:       mimeType,
			LocalPath:      loc.fullPath,
			LocalExists:    true,
			IsActiveWriter: loc.busy,
			LocalSizeBytes: loc.sizeBytes,
			SizeBytes:      loc.sizeBytes,
			ModifiedAt:     loc.modTime.Format(time.RFC3339),
			ModifiedUnix:   loc.modUnix,
		}

		if remoteMatch != nil {
			item.DriveExists = true
			item.DriveSizeBytes = remoteMatch.item.SizeBytes
			item.DriveFolderID = remoteMatch.folderID
			item.DriveFileID = remoteMatch.item.ID
			item.DriveURL = drive.FolderURL(remoteMatch.folderID)
		} else if !driveScanned && hasLedger {
			item.DriveFolderID = entry.DriveFolderID
			item.DriveFileID = entry.DriveFileID
			item.DriveURL = drive.FolderURL(entry.DriveFolderID)
			item.SyncedAt = entry.SyncedAt
		}
		if hasLedger && item.SyncedAt == "" {
			item.SyncedAt = entry.SyncedAt
		}
		if m.media != nil {
			if item.PreviewKind == "image" && item.LocalPath != "" {
				item.ThumbnailURL = m.media.RegisterSafe("assets_thumb", key+"|"+strconv.FormatInt(loc.modUnix, 10), item.LocalPath)
			} else if remoteMatch != nil && remoteMatch.item.ID != "" && (remoteMatch.item.ThumbnailLink != "" || item.PreviewKind == "video" || item.PreviewKind == "pdf") {
				item.ThumbnailURL = m.media.RegisterDriveThumbnail(remoteMatch.item.ID, remoteMatch.item.ThumbnailLink, strconv.FormatInt(loc.modUnix, 10))
			}
		}

		switch {
		case loc.busy:
			item.Status = StatusActive
			item.NoteError = "File currently locked by another app"
		case driveScanned && remoteMatch != nil:
			if loc.sizeBytes == remoteMatch.item.SizeBytes {
				item.Status = StatusSynced
			} else if hasLedger && entry.DriveFileID == remoteMatch.item.ID && entry.SizeBytes == remoteMatch.item.SizeBytes {
				item.Status = StatusModified
			} else {
				item.Status = StatusConflict
				item.NoteError = fmt.Sprintf("Size differs: Local %s vs Drive %s", sync2way.FormatBytesShort(loc.sizeBytes), sync2way.FormatBytesShort(remoteMatch.item.SizeBytes))
			}
		case driveScanned && remoteMatch == nil:
			item.Status = StatusLocalOnly
		case !driveScanned && hasLedger:
			if entry.SizeBytes == loc.sizeBytes && sync2way.AbsInt64(entry.ModifiedUnix-loc.modUnix) <= 2 {
				item.Status = StatusSynced
			} else {
				item.Status = StatusModified
			}
		default:
			item.Status = StatusLocalOnly
		}

		applyAssetCapabilities(&item, grp.EffectivePin, driveScanned)
		grp.Items = append(grp.Items, item)
	}

	if driveScanned {
		for key, cands := range remoteFiles {
			if matchedRemote[key] {
				continue
			}
			chosen := pickAssetCandidate(cands, LedgerEntry{}, false, -1)
			grp := ensureGroup(chosen.normDir)
			modUnix := sync2way.ParseDriveTimeUnix(chosen.item.ModifiedTime)
			modAt := chosen.item.ModifiedTime
			if modAt == "" {
				modAt = chosen.item.CreatedTime
			}
			localDest := filepath.Join(cleanLocal, filepath.FromSlash(chosen.relDir), chosen.item.Name)
			if cleanLocal == "" {
				localDest = ""
			}
			item := AssetItem{
				Key:            key,
				RelDir:         grp.RelPath,
				FileName:       chosen.item.Name,
				PreviewKind:    classifyPreviewKind(chosen.item.Name),
				MimeType:       chosen.item.MimeType,
				LocalPath:      localDest,
				LocalExists:    false,
				DriveExists:    true,
				IsGoogleDoc:    chosen.isGoogleDoc,
				DriveSizeBytes: chosen.item.SizeBytes,
				SizeBytes:      chosen.item.SizeBytes,
				ModifiedAt:     modAt,
				ModifiedUnix:   modUnix,
				Status:         StatusDriveOnly,
				DriveFolderID:  chosen.folderID,
				DriveFileID:    chosen.item.ID,
				DriveURL:       drive.FolderURL(chosen.folderID),
			}
			if chosen.isGoogleDoc {
				item.PreviewKind = "google_doc"
				item.Status = StatusGoogleDoc
				item.DriveURL = chosen.item.WebViewLink
				if item.DriveURL == "" {
					item.DriveURL = drive.FolderURL(chosen.folderID)
				}
				item.NoteError = "Native Google Doc — open in browser"
			} else if item.MimeType == "" {
				item.MimeType = sync2way.DetectMimeType(chosen.item.Name)
			}
			if m.media != nil && item.DriveFileID != "" && (chosen.item.ThumbnailLink != "" || item.PreviewKind == "image" || item.PreviewKind == "video" || item.PreviewKind == "pdf" || item.IsGoogleDoc) {
				item.ThumbnailURL = m.media.RegisterDriveThumbnail(item.DriveFileID, chosen.item.ThumbnailLink, strconv.FormatInt(modUnix, 10))
			}
			applyAssetCapabilities(&item, grp.EffectivePin, driveScanned)
			grp.Items = append(grp.Items, item)
		}
	}

	catSet := make(map[string]string)
	for normDir, grp := range groups {
		for i := range grp.Items {
			it := &grp.Items[i]
			switch it.Status {
			case StatusLocalOnly:
				grp.LocalOnlyCount++
				grp.OutOfSyncCount++
				state.LocalOnlyCount++
			case StatusDriveOnly:
				grp.DriveOnlyCount++
				grp.OutOfSyncCount++
				state.DriveOnlyCount++
				if grp.IsDrafts {
					state.DraftsNewDriveCount++
				}
			case StatusModified:
				grp.ModifiedCount++
				grp.OutOfSyncCount++
				state.ModifiedCount++
				if grp.IsDrafts {
					state.DraftsNewDriveCount++
				}
			case StatusConflict:
				grp.ConflictCount++
				grp.OutOfSyncCount++
				state.ConflictCount++
			case StatusActive:
				grp.ActiveCount++
				grp.OutOfSyncCount++
				state.ActiveCount++
			case StatusSynced:
				grp.SyncedCount++
				state.SyncedCount++
				if driveScanned && it.LocalExists && it.DriveExists && !it.IsGoogleDoc && it.LocalSizeBytes == it.DriveSizeBytes {
					if !grp.IsDrafts && !grp.IsRoot {
						grp.FreeableLocalCount++
						grp.FreeableLocalBytes += it.LocalSizeBytes
						if grp.EffectivePin != PinLocalOnly {
							state.FreeableLocalCount++
							state.FreeableLocalBytes += it.LocalSizeBytes
						}
					}
					grp.FreeableDriveCount++
					grp.FreeableDriveBytes += it.DriveSizeBytes
				}
			}

			if it.CanUpload {
				state.PushLocalCount++
			}
			if it.CanDownload {
				state.PullDriveCount++
			}
		}

		if grp.IsDrafts || grp.IsRoot {
			if grp.OutOfSyncCount > 0 {
				grp.FolderStatus = FolderOutOfSync
				state.OutOfSyncCount += grp.OutOfSyncCount
			} else {
				grp.FolderStatus = FolderSynced
			}
			grp.AutoExpanded = len(grp.Items) > 0 && (grp.OutOfSyncCount > 0 || grp.IsDrafts || grp.IsRoot)
			if grp.IsDrafts {
				state.DraftsCount += len(grp.Items)
			}
		} else {
			catSet[normDir] = grp.RelPath
			switch grp.EffectivePin {
			case PinDriveOnly:
				grp.FolderStatus = FolderDriveOnly
				grp.AutoExpanded = false
			case PinLocalOnly:
				grp.FolderStatus = FolderLocalOnly
				grp.AutoExpanded = false
			default:
				if grp.OutOfSyncCount > 0 {
					grp.FolderStatus = FolderOutOfSync
					grp.AutoExpanded = true
					state.OutOfSyncCount += grp.OutOfSyncCount
				} else {
					grp.FolderStatus = FolderSynced
					grp.AutoExpanded = false
				}
			}
		}

		sort.Slice(grp.Items, func(i, j int) bool {
			if grp.Items[i].FileName != grp.Items[j].FileName {
				return strings.ToLower(grp.Items[i].FileName) < strings.ToLower(grp.Items[j].FileName)
			}
			return grp.Items[i].Key < grp.Items[j].Key
		})

		if grp.IsDrafts || grp.IsRoot {
			if !grp.IsRoot || len(grp.Items) > 0 {
				state.Drafts = append(state.Drafts, *grp)
			}
		} else {
			state.Folders = append(state.Folders, *grp)
		}
	}

	for _, rel := range catSet {
		state.Categories = append(state.Categories, rel)
	}
	sort.Slice(state.Categories, func(i, j int) bool {
		return strings.ToLower(state.Categories[i]) < strings.ToLower(state.Categories[j])
	})

	sort.Slice(state.Drafts, func(i, j int) bool {
		if state.Drafts[i].IsRoot != state.Drafts[j].IsRoot {
			return state.Drafts[i].IsRoot
		}
		return strings.ToLower(state.Drafts[i].RelPath) < strings.ToLower(state.Drafts[j].RelPath)
	})
	sort.Slice(state.Folders, func(i, j int) bool {
		return strings.ToLower(state.Folders[i].RelPath) < strings.ToLower(state.Folders[j].RelPath)
	})

	return state
}

func (m *Manager) scanLocalTree(
	cleanLocal string,
	dirDisplay map[string]string,
	dirHasLocal map[string]bool,
	outFiles map[string]localFileRec,
) error {
	info, err := os.Stat(cleanLocal)
	if err != nil {
		return fmt.Errorf("Cannot open %s: %w", cleanLocal, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a folder", cleanLocal)
	}
	dirHasLocal[""] = true

	return filepath.WalkDir(cleanLocal, func(fullPath string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if fullPath == cleanLocal {
			return nil
		}
		name := d.Name()
		if shouldIgnoreAssetName(name) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(cleanLocal, fullPath)
		if err != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if d.IsDir() {
			norm := strings.ToLower(relSlash)
			dirHasLocal[norm] = true
			if _, exists := dirDisplay[norm]; !exists {
				dirDisplay[norm] = relSlash
			}
			return nil
		}

		st, stErr := d.Info()
		if stErr != nil {
			return nil
		}
		relDir := filepath.ToSlash(filepath.Dir(rel))
		if relDir == "." {
			relDir = ""
		}
		normDir := strings.ToLower(relDir)
		dirHasLocal[normDir] = true
		if relDir != "" {
			if _, exists := dirDisplay[normDir]; !exists {
				dirDisplay[normDir] = relDir
			}
		}
		key := normalizeAssetKey(normDir, name)
		outFiles[key] = localFileRec{
			key:       key,
			normDir:   normDir,
			relDir:    relDir,
			fileName:  name,
			fullPath:  fullPath,
			sizeBytes: st.Size(),
			modTime:   st.ModTime(),
			modUnix:   st.ModTime().Unix(),
			busy:      m.isPathBusy(fullPath),
		}
		return nil
	})
}

func (m *Manager) fetchDriveTree(
	ctx context.Context,
	cli drive.Client,
	rootID string,
	dirDisplay map[string]string,
	remoteFolderIDs map[string]string,
	outFiles map[string][]remoteFileRec,
) error {
	type folderJob struct {
		id      string
		relDir  string
		normDir string
	}

	var mu sync.Mutex
	visited := map[string]bool{rootID: true}
	queue := []folderJob{{id: rootID, relDir: "", normDir: ""}}
	var firstErr error

	for len(queue) > 0 {
		batch := queue
		queue = nil

		sem := make(chan struct{}, 4)
		var wg sync.WaitGroup
		var nextJobs []folderJob

		for _, job := range batch {
			wg.Add(1)
			go func(j folderJob) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				children, err := cli.ListChildren(ctx, j.id)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					if firstErr == nil {
						firstErr = err
					}
					return
				}
				for _, child := range children {
					if shouldIgnoreAssetName(child.Name) || child.MimeType == googleShortcutMime {
						continue
					}
					if child.MimeType == drive.FolderMimeType {
						if visited[child.ID] {
							continue
						}
						visited[child.ID] = true
						childRel := child.Name
						if j.relDir != "" {
							childRel = j.relDir + "/" + child.Name
						}
						childNorm := strings.ToLower(childRel)
						if _, exists := dirDisplay[childNorm]; !exists {
							dirDisplay[childNorm] = childRel
						}
						if _, exists := remoteFolderIDs[childNorm]; !exists {
							remoteFolderIDs[childNorm] = child.ID
						}
						nextJobs = append(nextJobs, folderJob{
							id:      child.ID,
							relDir:  childRel,
							normDir: childNorm,
						})
						continue
					}
					key := normalizeAssetKey(j.normDir, child.Name)
					outFiles[key] = append(outFiles[key], remoteFileRec{
						key:         key,
						normDir:     j.normDir,
						relDir:      j.relDir,
						folderID:    j.id,
						item:        child,
						isGoogleDoc: strings.HasPrefix(child.MimeType, googleAppsPrefix),
					})
				}
			}(job)
		}
		wg.Wait()
		if firstErr != nil {
			return firstErr
		}
		queue = nextJobs
	}
	return nil
}

func resolveCascadingPin(normDir string, pins map[string]FolderPin, driveRootID string, dirDisplay map[string]string) (FolderPin, string) {
	if normDir == "" || isDraftsDir(normDir) {
		return PinNone, ""
	}
	parts := strings.Split(normDir, "/")
	for i := len(parts); i >= 1; i-- {
		cand := strings.Join(parts[:i], "/")
		if p, ok := pins[sync2way.PinKey(driveRootID, cand)]; ok && p != PinNone {
			if p == PinTwoWay {
				// Explicit 2-Way override stops ancestor inheritance for this subtree.
				return PinNone, ""
			}
			if cand == normDir {
				return p, ""
			}
			lbl := dirDisplay[cand]
			if lbl == "" {
				lbl = cand
			}
			return p, lbl
		}
	}
	return PinNone, ""
}

func applyAssetCapabilities(item *AssetItem, effPin FolderPin, driveScanned bool) {
	if item.IsGoogleDoc {
		item.CanTrash = driveScanned && item.DriveExists
		return
	}
	if item.IsActiveWriter {
		return
	}
	item.CanTrash = item.LocalExists || (driveScanned && item.DriveExists)
	item.CanRename = item.LocalExists || (driveScanned && item.DriveExists)
	item.CanCategorize = item.LocalExists || (driveScanned && item.DriveExists)
	item.CanUpload = item.LocalExists && effPin != PinLocalOnly &&
		(item.Status == StatusLocalOnly || item.Status == StatusModified || item.Status == StatusConflict)
	item.CanDownload = driveScanned && item.DriveExists && effPin != PinDriveOnly &&
		(item.Status == StatusDriveOnly || item.Status == StatusModified || item.Status == StatusConflict)
}

func pickAssetCandidate(cands []remoteFileRec, entry LedgerEntry, hasLedger bool, localSize int64) remoteFileRec {
	if hasLedger && entry.DriveFileID != "" {
		for _, c := range cands {
			if c.item.ID == entry.DriveFileID {
				return c
			}
		}
	}
	if localSize >= 0 {
		for _, c := range cands {
			if c.item.SizeBytes == localSize {
				return c
			}
		}
	}
	best := cands[0]
	bestUnix := sync2way.ParseDriveTimeUnix(best.item.ModifiedTime)
	for _, c := range cands[1:] {
		if u := sync2way.ParseDriveTimeUnix(c.item.ModifiedTime); u > bestUnix {
			best = c
			bestUnix = u
		}
	}
	return best
}

func shouldIgnoreAssetName(name string) bool {
	if name == "" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "~$") {
		return true
	}
	lower := strings.ToLower(name)
	if lower == "desktop.ini" || lower == "thumbs.db" || strings.HasSuffix(lower, ".tmp") {
		return true
	}
	return false
}

func isDraftsDir(normDir string) bool {
	return normDir == "drafts" || strings.HasPrefix(normDir, "drafts/")
}

func normalizeAssetKey(normDir, fileName string) string {
	fn := strings.ToLower(fileName)
	if normDir == "" {
		return fn
	}
	return normDir + "/" + fn
}

func classifyPreviewKind(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".svg", ".ico":
		return "image"
	case ".mp4", ".m4v", ".webm", ".mov", ".mkv":
		return "video"
	case ".mp3", ".wav", ".ogg", ".flac", ".m4a", ".aac":
		return "audio"
	case ".ttf", ".otf", ".woff", ".woff2":
		return "font"
	case ".txt", ".md", ".json", ".csv", ".srt", ".cube", ".log", ".yaml", ".yml", ".xml":
		return "text"
	case ".pdf":
		return "pdf"
	case ".zip":
		return "zip"
	default:
		return "binary"
	}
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
