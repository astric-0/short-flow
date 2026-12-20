package notes

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"short-flow/internal/drive"
	"short-flow/internal/logs"
	"short-flow/internal/media"
	"short-flow/internal/store"
	"short-flow/internal/sync2way"
	"sort"
	"strings"
	"sync"
	"time"
)

const noteMarkdownFilename = "note.md"

// DefaultSections are seeded inside the user's Notes workspace on initial setup.
var DefaultSections = []string{"streams", "clip-caption"}

type ledgerDoc struct {
	LastSyncedAt string                 `json:"lastSyncedAt,omitempty"`
	Entries      map[string]LedgerEntry `json:"entries"`
	SectionPins  map[string]SectionPin  `json:"sectionPins,omitempty"`
	NotePins     map[string]SectionPin  `json:"notePins,omitempty"`
}

type driveSnapshot struct {
	rootID       string
	sections     map[string]drive.Item
	sectionNames map[string]string
	notes        map[string]driveNoteFolder
}

// Manager coordinates local Markdown+image note folders, Google Keep-style scanning, and 2-way Drive sync.
type Manager struct {
	mu         sync.Mutex
	ledgerPath string
	ledger     ledgerDoc
	media      *media.Server
	logger     *logs.Logger
	now        func() time.Time
	trashLocal func(path string) error
	mdCache    map[string]string // "<driveFileID>@<modifiedTime>" -> raw note.md
	lastDrive  driveSnapshot
}

// NewManager initializes the Notes ledger under baseDir/notes_sync_ledger.json.
func NewManager(baseDir string, mediaSrv *media.Server, logger *logs.Logger) (*Manager, error) {
	m := &Manager{
		ledgerPath: filepath.Join(baseDir, "notes_sync_ledger.json"),
		ledger: ledgerDoc{
			Entries:     map[string]LedgerEntry{},
			SectionPins: map[string]SectionPin{},
			NotePins:    map[string]SectionPin{},
		},
		media:      mediaSrv,
		logger:     logger,
		now:        time.Now,
		trashLocal: sync2way.MoveToRecycleBin,
		mdCache:    map[string]string{},
	}
	raw, err := os.ReadFile(m.ledgerPath)
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read notes ledger: %w", err)
	}
	if len(strings.TrimSpace(string(raw))) > 0 {
		if err := json.Unmarshal(raw, &m.ledger); err != nil {
			return nil, fmt.Errorf("parse notes ledger: %w", err)
		}
	}
	if m.ledger.Entries == nil {
		m.ledger.Entries = map[string]LedgerEntry{}
	}
	if m.ledger.SectionPins == nil {
		m.ledger.SectionPins = map[string]SectionPin{}
	}
	if m.ledger.NotePins == nil {
		m.ledger.NotePins = map[string]SectionPin{}
	}
	return m, nil
}

// EnsureDefaultSections creates default section directories ("streams", "clip-caption") when localDir is set.
func (m *Manager) EnsureDefaultSections(localDir string) error {
	clean := strings.TrimSpace(localDir)
	if clean == "" {
		return nil
	}
	for _, sec := range DefaultSections {
		if err := os.MkdirAll(filepath.Join(clean, sec), 0o755); err != nil {
			return err
		}
	}
	return nil
}

// ScanLocal scans only the local Notes directory without network calls.
func (m *Manager) ScanLocal(cfg Config) ScanState {
	return m.scan(context.Background(), nil, cfg, false)
}

// ScanWithCachedDrive scans live local Notes and merges cached Google Drive state cleanly without network roundtrips.
func (m *Manager) ScanWithCachedDrive(cfg Config) ScanState {
	return m.scan(context.Background(), nil, cfg, true)
}

// ScanWithDrive scans local Note folders and merges Google Drive state cleanly.
func (m *Manager) ScanWithDrive(ctx context.Context, cli drive.Client, cfg Config) ScanState {
	return m.scan(ctx, cli, cfg, false)
}

type localNoteFolder struct {
	section    string
	folderName string
	dirPath    string
	rawMD      string
	hasMD      bool
	mdSize     int64
	mdModUnix  int64
	images     map[string]localImgFile
	imgOrder   []string
}

type localImgFile struct {
	fileName  string
	path      string
	sizeBytes int64
	modAt     string
	modUnix   int64
}

type driveNoteFolder struct {
	section       string
	folderName    string
	driveFolderID string
	driveURL      string
	hasMD         bool
	mdItem        drive.Item
	images        map[string]drive.Item
	imgOrder      []string
}

func (m *Manager) scan(ctx context.Context, cli drive.Client, cfg Config, useCachedDrive bool) ScanState {
	nowStr := m.now().UTC().Format(time.RFC3339)
	localDir := strings.TrimSpace(cfg.LocalDir)
	if localDir != "" {
		_ = m.EnsureDefaultSections(localDir)
	}

	m.mu.Lock()
	lastSynced := m.ledger.LastSyncedAt
	pinsCopy := make(map[string]SectionPin, len(m.ledger.SectionPins))
	for k, v := range m.ledger.SectionPins {
		pinsCopy[k] = v
	}
	notePinsCopy := make(map[string]SectionPin, len(m.ledger.NotePins))
	for k, v := range m.ledger.NotePins {
		notePinsCopy[k] = v
	}
	entriesCopy := make(map[string]LedgerEntry, len(m.ledger.Entries))
	for k, v := range m.ledger.Entries {
		entriesCopy[k] = v
	}
	cachedSnap := m.lastDrive
	m.mu.Unlock()

	driveConnected := cli != nil && strings.TrimSpace(cfg.DriveFolderID) != ""
	if !driveConnected && useCachedDrive && strings.TrimSpace(cfg.DriveFolderID) != "" && cachedSnap.rootID == strings.TrimSpace(cfg.DriveFolderID) {
		driveConnected = true
	}

	state := ScanState{
		LocalDir:        localDir,
		DriveFolderID:   strings.TrimSpace(cfg.DriveFolderID),
		DriveFolderName: strings.TrimSpace(cfg.DriveFolderName),
		DriveConnected:  driveConnected,
		DriveURL:        drive.FolderURL(strings.TrimSpace(cfg.DriveFolderID)),
		ScannedAt:       nowStr,
		LastSyncedAt:    lastSynced,
	}

	localSections := map[string]bool{}
	localNotes := map[string]localNoteFolder{} // key: lower("<section>/<folderName>")
	if localDir != "" {
		if st, err := os.Stat(localDir); err == nil && st.IsDir() {
			state.LocalExists = true
			secEntries, _ := os.ReadDir(localDir)
			for _, secEnt := range secEntries {
				if !secEnt.IsDir() || strings.HasPrefix(secEnt.Name(), ".") {
					continue
				}
				secName := secEnt.Name()
				localSections[strings.ToLower(secName)] = true
				secPath := filepath.Join(localDir, secName)
				noteEntries, _ := os.ReadDir(secPath)
				for _, noteEnt := range noteEntries {
					if !noteEnt.IsDir() || strings.HasPrefix(noteEnt.Name(), ".") {
						continue
					}
					folderName := noteEnt.Name()
					noteDir := filepath.Join(secPath, folderName)
					ln := readLocalNoteFolder(secName, folderName, noteDir)
					if !ln.hasMD && len(ln.images) == 0 {
						continue
					}
					localNotes[strings.ToLower(secName+"/"+folderName)] = ln
				}
			}
		}
	}

	driveSections := map[string]drive.Item{}     // lower(sec) -> Item
	driveSectionNames := map[string]string{}     // lower(sec) -> actual Name
	driveNotes := map[string]driveNoteFolder{}   // lower("<section>/<folderName>")
	if cli != nil && state.DriveFolderID != "" {
		secFolders, err := cli.ListSubfolders(ctx, state.DriveFolderID)
		if err != nil {
			state.Error = err.Error()
		} else {
			for _, secItem := range secFolders {
				if strings.HasPrefix(secItem.Name, ".") {
					continue
				}
				lSec := strings.ToLower(secItem.Name)
				driveSections[lSec] = secItem
				driveSectionNames[lSec] = secItem.Name
				noteFolders, nErr := cli.ListSubfolders(ctx, secItem.ID)
				if nErr != nil {
					if state.Error == "" {
						state.Error = nErr.Error()
					}
					continue
				}
				for _, nf := range noteFolders {
					if strings.HasPrefix(nf.Name, ".") {
						continue
					}
					dn := driveNoteFolder{
						section:       secItem.Name,
						folderName:    nf.Name,
						driveFolderID: nf.ID,
						driveURL:      noteDriveURL(nf),
						images:        map[string]drive.Item{},
					}
					children, cErr := cli.ListChildren(ctx, nf.ID)
					if cErr == nil {
						for _, ch := range children {
							if ch.MimeType == drive.FolderMimeType || strings.HasPrefix(ch.Name, ".") {
								continue
							}
							if strings.EqualFold(ch.Name, noteMarkdownFilename) {
								dn.hasMD = true
								dn.mdItem = ch
							} else if isImageFilename(ch.Name) {
								lImg := strings.ToLower(ch.Name)
								dn.images[lImg] = ch
								dn.imgOrder = append(dn.imgOrder, lImg)
							}
						}
						sort.Strings(dn.imgOrder)
					}
					driveNotes[strings.ToLower(secItem.Name+"/"+nf.Name)] = dn
				}
			}
			m.mu.Lock()
			m.lastDrive = driveSnapshot{
				rootID:       state.DriveFolderID,
				sections:     driveSections,
				sectionNames: driveSectionNames,
				notes:        driveNotes,
			}
			m.mu.Unlock()
		}
	} else if useCachedDrive && state.DriveFolderID != "" && cachedSnap.rootID == state.DriveFolderID {
		if cachedSnap.sections != nil {
			driveSections = cachedSnap.sections
		}
		if cachedSnap.sectionNames != nil {
			driveSectionNames = cachedSnap.sectionNames
		}
		if cachedSnap.notes != nil {
			driveNotes = cachedSnap.notes
		}
	}

	sectionSet := map[string]string{} // lower -> display name
	for _, d := range DefaultSections {
		sectionSet[strings.ToLower(d)] = d
	}
	if localDir != "" {
		if entries, err := os.ReadDir(localDir); err == nil {
			for _, ent := range entries {
				if ent.IsDir() && !strings.HasPrefix(ent.Name(), ".") {
					sectionSet[strings.ToLower(ent.Name())] = ent.Name()
				}
			}
		}
	}
	for lSec, disp := range driveSectionNames {
		if _, ok := sectionSet[lSec]; !ok {
			sectionSet[lSec] = disp
		}
	}

	// Merge notes from Local + Drive.
	allNoteKeysMap := map[string]bool{}
	for k := range localNotes {
		allNoteKeysMap[k] = true
	}
	for k := range driveNotes {
		allNoteKeysMap[k] = true
	}
	allNoteKeys := make([]string, 0, len(allNoteKeysMap))
	for k := range allNoteKeysMap {
		allNoteKeys = append(allNoteKeys, k)
	}
	sort.Strings(allNoteKeys)

	sectionStats := map[string]struct {
		total     int
		outOfSync int
	}{}

	cards := make([]NoteCard, 0, len(allNoteKeys))
	for _, noteKey := range allNoteKeys {
		ln, hasL := localNotes[noteKey]
		dn, hasD := driveNotes[noteKey]
		secName := ln.section
		folderName := ln.folderName
		if !hasL {
			secName = dn.section
			folderName = dn.folderName
		}
		lSec := strings.ToLower(secName)
		secPin := m.sectionPinFromMap(pinsCopy, state.DriveFolderID, lSec)
		notePin := PinNone
		if state.DriveFolderID != "" {
			notePin = NormalizePin(notePinsCopy[sync2way.PinKey(state.DriveFolderID, noteKey)])
		}
		effPin := secPin
		inheritedFrom := ""
		if effPin != PinNone {
			inheritedFrom = secName
		}
		if notePin != PinNone {
			effPin = notePin
			inheritedFrom = ""
		}

		rawMD := ln.rawMD
		if (!hasL || !ln.hasMD) && hasD && dn.hasMD {
			rawMD = m.readRemoteMarkdownCached(ctx, cli, dn.mdItem)
		}
		meta, body := ParseNoteMarkdown(rawMD, folderName)

		card := NoteCard{
			ID:            secName + "/" + folderName,
			Section:       secName,
			FolderName:    folderName,
			LocalDir:      ln.dirPath,
			DriveFolderID: dn.driveFolderID,
			DriveURL:      dn.driveURL,
			Title:         meta.Title,
			Context:       meta.Context,
			Status:        NormalizeStatus(meta.Status),
			DateTime:      meta.DateTime,
			CreatedAt:     meta.CreatedAt,
			UpdatedAt:     meta.UpdatedAt,
			CoverImage:    meta.CoverImage,
			BodyMarkdown:  body,
			Snippet:       ExtractSnippet(body),
			CopyBlocks:    ExtractCopyBlocks(body),
			SessionID:     meta.SessionID,
			Pin:           notePin,
			EffectivePin:  effPin,
			InheritedFrom: inheritedFrom,
			HasLocal:      hasL,
			HasDrive:      hasD,
		}
		if hasL && ln.hasMD {
			card.NoteFilePath = filepath.Join(ln.dirPath, noteMarkdownFilename)
		}

		// Merge image files inside this note folder.
		imgKeySet := map[string]bool{}
		for k := range ln.images {
			imgKeySet[k] = true
		}
		for k := range dn.images {
			imgKeySet[k] = true
		}
		imgKeys := make([]string, 0, len(imgKeySet))
		for k := range imgKeySet {
			imgKeys = append(imgKeys, k)
		}
		sort.Strings(imgKeys)

		outFiles := 0
		if syncState, out := m.compareFileSync(state.DriveFolderID, entriesCopy, noteKey+"/"+noteMarkdownFilename, ln.hasMD, ln.mdSize, dn.hasMD, dn.mdItem.SizeBytes); !out && syncState == SyncSynced {
			// note.md synced
		} else if ln.hasMD || dn.hasMD {
			outFiles++
		}

		images := make([]NoteImage, 0, len(imgKeys))
		for _, lk := range imgKeys {
			li, okL := ln.images[lk]
			di, okD := dn.images[lk]
			fName := li.fileName
			if !okL {
				fName = di.Name
			}
			fStatus, fOut := m.compareFileSync(state.DriveFolderID, entriesCopy, noteKey+"/"+lk, okL, li.sizeBytes, okD, di.SizeBytes)
			if fOut {
				outFiles++
			}
			previewURL := ""
			if okL && m.media != nil {
				previewURL = m.media.Register("notes::"+noteKey+"/"+lk, li.path)
			}
			sizeBytes := li.sizeBytes
			modAt := li.modAt
			if !okL {
				sizeBytes = di.SizeBytes
				modAt = di.ModifiedTime
			}
			isCover := strings.EqualFold(fName, card.CoverImage)
			images = append(images, NoteImage{
				FileName:    fName,
				LocalPath:   li.path,
				PreviewURL:  previewURL,
				SizeBytes:   sizeBytes,
				ModifiedAt:  modAt,
				DriveFileID: di.ID,
				LocalExists: okL,
				DriveExists: okD,
				Status:      fStatus,
				IsCover:     isCover,
			})
		}
		// Pick fallback cover if unset or missing.
		if len(images) > 0 {
			foundCover := false
			for i := range images {
				if images[i].IsCover {
					foundCover = true
					card.CoverURL = images[i].PreviewURL
					break
				}
			}
			if !foundCover {
				images[0].IsCover = true
				card.CoverImage = images[0].FileName
				card.CoverURL = images[0].PreviewURL
			}
		}
		card.Images = images
		card.OutOfSyncFiles = outFiles
		card.SyncStatus = summarizeFolderSync(hasL, hasD, outFiles)

		// Effective pin (per-note or section-inherited) suppresses false out-of-sync alerts.
		countsAsOutOfSync := outFiles > 0
		if effPin == PinLocalOnly && hasL && !hasD {
			countsAsOutOfSync = false
		}
		if effPin == PinDriveOnly && hasD && !hasL {
			countsAsOutOfSync = false
		}

		st := sectionStats[lSec]
		st.total++
		if countsAsOutOfSync {
			st.outOfSync++
		}
		sectionStats[lSec] = st

		if card.Status == StatusUsed {
			state.UsedCount++
		}
		switch card.SyncStatus {
		case SyncLocalOnly:
			if countsAsOutOfSync {
				state.LocalOnlyCount++
			}
		case SyncDriveOnly:
			if countsAsOutOfSync {
				state.DriveOnlyCount++
			}
		case SyncModified, SyncConflict:
			if countsAsOutOfSync {
				state.ModifiedCount++
			}
		}
		if countsAsOutOfSync {
			state.OutOfSyncCount++
		}
		cards = append(cards, card)
	}

	// Sort newest DateTime/UpdatedAt first cleanly.
	sort.Slice(cards, func(i, j int) bool {
		if cards[i].DateTime != cards[j].DateTime {
			return cards[i].DateTime > cards[j].DateTime
		}
		if cards[i].UpdatedAt != cards[j].UpdatedAt {
			return cards[i].UpdatedAt > cards[j].UpdatedAt
		}
		return cards[i].FolderName > cards[j].FolderName
	})

	state.Notes = cards
	state.TotalNotes = len(cards)
	state.Sections = buildSortedSections(sectionSet, localSections, driveSections, pinsCopy, state.DriveFolderID, sectionStats)
	return state
}

func buildSortedSections(
	sectionSet map[string]string,
	localSections map[string]bool,
	driveSections map[string]drive.Item,
	pins map[string]SectionPin,
	driveRootID string,
	stats map[string]struct {
		total     int
		outOfSync int
	},
) []NoteSection {
	orderedKeys := make([]string, 0, len(sectionSet))
	defaultSet := map[string]bool{}
	for _, d := range DefaultSections {
		ld := strings.ToLower(d)
		defaultSet[ld] = true
		if _, ok := sectionSet[ld]; ok {
			orderedKeys = append(orderedKeys, ld)
		}
	}
	var custom []string
	for k := range sectionSet {
		if !defaultSet[k] {
			custom = append(custom, k)
		}
	}
	sort.Strings(custom)
	orderedKeys = append(orderedKeys, custom...)

	out := make([]NoteSection, 0, len(orderedKeys))
	for _, lSec := range orderedKeys {
		disp := sectionSet[lSec]
		dItem, hasD := driveSections[lSec]
		pin := PinNone
		if driveRootID != "" {
			if p, ok := pins[sync2way.PinKey(driveRootID, lSec)]; ok {
				pin = NormalizePin(p)
			}
		}
		st := stats[lSec]
		out = append(out, NoteSection{
			Name:           disp,
			DisplayName:    disp,
			IsDefault:      defaultSet[lSec],
			LocalExists:    localSections[lSec],
			DriveFolderID:  dItem.ID,
			DriveURL:       noteDriveURL(dItem),
			Pin:            pin,
			NoteCount:      st.total,
			OutOfSyncCount: st.outOfSync,
		})
		_ = hasD
	}
	return out
}

func (m *Manager) sectionPinFromMap(pins map[string]SectionPin, driveRootID, lSec string) SectionPin {
	if driveRootID == "" {
		return PinNone
	}
	return NormalizePin(pins[sync2way.PinKey(driveRootID, lSec)])
}

func (m *Manager) compareFileSync(
	driveRootID string,
	entries map[string]LedgerEntry,
	fileRelKey string,
	hasLocal bool,
	localSize int64,
	hasDrive bool,
	driveSize int64,
) (SyncStatus, bool) {
	if !hasLocal && !hasDrive {
		return SyncSynced, false
	}
	if hasLocal && !hasDrive {
		return SyncLocalOnly, true
	}
	if !hasLocal && hasDrive {
		return SyncDriveOnly, true
	}
	if driveRootID != "" {
		if ent, ok := entries[sync2way.PinKey(driveRootID, strings.ToLower(fileRelKey))]; ok {
			if ent.LocalSizeBytes == localSize && ent.DriveSizeBytes == driveSize {
				return SyncSynced, false
			}
			if ent.LocalSizeBytes != localSize && ent.DriveSizeBytes != driveSize {
				return SyncConflict, true
			}
			return SyncModified, true
		}
	}
	if localSize == driveSize {
		return SyncSynced, false
	}
	return SyncModified, true
}

func summarizeFolderSync(hasL, hasD bool, outFiles int) SyncStatus {
	if hasL && !hasD {
		return SyncLocalOnly
	}
	if !hasL && hasD {
		return SyncDriveOnly
	}
	if outFiles == 0 {
		return SyncSynced
	}
	return SyncModified
}

func (m *Manager) readRemoteMarkdownCached(ctx context.Context, cli drive.Client, item drive.Item) string {
	key := item.ID + "@" + item.ModifiedTime
	m.mu.Lock()
	if cached, ok := m.mdCache[key]; ok {
		m.mu.Unlock()
		return cached
	}
	m.mu.Unlock()
	if cli == nil {
		return ""
	}
	raw, err := cli.ReadFile(ctx, item.ID)
	if err != nil {
		return ""
	}
	str := string(raw)
	m.mu.Lock()
	m.mdCache[key] = str
	m.mu.Unlock()
	return str
}

func readLocalNoteFolder(section, folderName, dirPath string) localNoteFolder {
	ln := localNoteFolder{
		section:    section,
		folderName: folderName,
		dirPath:    dirPath,
		images:     map[string]localImgFile{},
	}
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return ln
	}
	for _, ent := range entries {
		if ent.IsDir() || strings.HasPrefix(ent.Name(), ".") {
			continue
		}
		name := ent.Name()
		full := filepath.Join(dirPath, name)
		info, err := ent.Info()
		if err != nil {
			continue
		}
		if strings.EqualFold(name, noteMarkdownFilename) {
			if raw, rErr := os.ReadFile(full); rErr == nil {
				ln.rawMD = string(raw)
				ln.hasMD = true
				ln.mdSize = info.Size()
				ln.mdModUnix = info.ModTime().UTC().Unix()
			}
		} else if isImageFilename(name) {
			lk := strings.ToLower(name)
			ln.images[lk] = localImgFile{
				fileName:  name,
				path:      full,
				sizeBytes: info.Size(),
				modAt:     info.ModTime().UTC().Format(time.RFC3339),
				modUnix:   info.ModTime().UTC().Unix(),
			}
			ln.imgOrder = append(ln.imgOrder, lk)
		}
	}
	sort.Strings(ln.imgOrder)
	return ln
}

func isImageFilename(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp":
		return true
	default:
		return false
	}
}

func noteDriveURL(it drive.Item) string {
	if it.WebViewLink != "" {
		return it.WebViewLink
	}
	return drive.FolderURL(it.ID)
}

// CreateSection creates a custom section folder under NotesLocalDir.
func (m *Manager) CreateSection(cfg Config, name string) (ScanState, error) {
	if strings.TrimSpace(cfg.LocalDir) == "" {
		return ScanState{}, errors.New("configure local Notes directory first")
	}
	clean, err := sync2way.ValidateFilename("", name, false)
	if err != nil {
		return ScanState{}, err
	}
	if err := os.MkdirAll(filepath.Join(cfg.LocalDir, clean), 0o755); err != nil {
		return ScanState{}, err
	}
	return m.ScanLocal(cfg), nil
}

// SetSectionPin sets per-section Drive sync pin ("", "2way", "drive_only", "local_only").
func (m *Manager) SetSectionPin(cfg Config, section string, pin SectionPin) error {
	driveID := strings.TrimSpace(cfg.DriveFolderID)
	if driveID == "" {
		return errors.New("connect Drive Notes folder before setting sync pin")
	}
	lSec := strings.ToLower(strings.TrimSpace(section))
	if lSec == "" {
		return errors.New("section name cannot be empty")
	}
	norm := NormalizePin(pin)
	m.mu.Lock()
	if norm == PinNone {
		delete(m.ledger.SectionPins, sync2way.PinKey(driveID, lSec))
	} else {
		m.ledger.SectionPins[sync2way.PinKey(driveID, lSec)] = norm
	}
	err := m.saveLedgerLocked()
	m.mu.Unlock()
	return err
}

// SetNotePin sets a per-note 3-way sync mode ("", "2way", "drive_only", "local_only") and
// optionally syncs and clears the unused opposite side cleanly.
func (m *Manager) SetNotePin(ctx context.Context, cli drive.Client, cfg Config, noteID string, pin SectionPin, cleanupOppositeSide bool) (ActionResult, error) {
	driveID := strings.TrimSpace(cfg.DriveFolderID)
	if driveID == "" {
		return ActionResult{}, errors.New("connect Drive Notes folder before setting per-note sync mode")
	}
	norm := NormalizePin(pin)
	res := ActionResult{Action: "pin"}

	snap := m.ScanWithDrive(ctx, cli, cfg)
	var found *NoteCard
	for i := range snap.Notes {
		if strings.EqualFold(snap.Notes[i].ID, noteID) {
			found = &snap.Notes[i]
			break
		}
	}
	if found == nil {
		return res, fmt.Errorf("note %q not found", noteID)
	}

	details := []string{}
	if cleanupOppositeSide {
		switch norm {
		case PinDriveOnly:
			if cli == nil {
				return res, errors.New("Google Drive connection required to keep note Drive Only")
			}
			if found.HasLocal && (!found.HasDrive || found.SyncStatus == SyncModified || found.SyncStatus == SyncConflict) {
				pushRes := m.PushNotes(ctx, cli, cfg, []string{found.ID})
				if pushRes.Failed > 0 || pushRes.Succeeded == 0 {
					return pushRes, fmt.Errorf("upload before clearing local note failed: %s", pushRes.Message)
				}
				details = append(details, "backed up to Drive")
			}
			if found.HasLocal && found.LocalDir != "" {
				if err := m.trashLocal(found.LocalDir); err != nil && !errors.Is(err, os.ErrNotExist) {
					return res, fmt.Errorf("move local folder to Recycle Bin: %w", err)
				}
				details = append(details, "moved local copy to Recycle Bin")
			}
		case PinLocalOnly:
			if !found.HasLocal && found.HasDrive {
				if cli == nil {
					return res, errors.New("Google Drive connection required to download note locally")
				}
				pullRes := m.PullNotes(ctx, cli, cfg, []string{found.ID}, true)
				if pullRes.Failed > 0 || pullRes.Succeeded == 0 {
					return pullRes, fmt.Errorf("download before clearing Drive note failed: %s", pullRes.Message)
				}
				details = append(details, "downloaded locally")
			}
			if found.HasDrive && found.DriveFolderID != "" && cli != nil {
				if err := cli.TrashFile(ctx, found.DriveFolderID); err != nil {
					return res, fmt.Errorf("move Drive folder to Trash: %w", err)
				}
				m.clearLedgerPrefix(driveID, strings.ToLower(found.ID)+"/")
				details = append(details, "moved Drive copy to Trash")
			}
		}
	}

	m.mu.Lock()
	if m.ledger.NotePins == nil {
		m.ledger.NotePins = map[string]SectionPin{}
	}
	notePinKey := sync2way.PinKey(driveID, strings.ToLower(found.ID))
	secPin := NormalizePin(m.ledger.SectionPins[sync2way.PinKey(driveID, strings.ToLower(found.Section))])
	if norm == PinNone || norm == PinTwoWay {
		if secPin == PinDriveOnly || secPin == PinLocalOnly {
			m.ledger.NotePins[notePinKey] = PinTwoWay
		} else {
			delete(m.ledger.NotePins, notePinKey)
		}
	} else {
		m.ledger.NotePins[notePinKey] = norm
	}
	saveErr := m.saveLedgerLocked()
	m.mu.Unlock()
	if saveErr != nil {
		return res, saveErr
	}

	res.Succeeded = 1
	res.State = m.ScanWithDrive(ctx, cli, cfg)
	modeLabel := "2-Way Sync"
	if norm == PinDriveOnly {
		modeLabel = "Drive Only"
	} else if norm == PinLocalOnly {
		modeLabel = "Local Only"
	}
	if len(details) > 0 {
		res.Message = fmt.Sprintf("%q set to %s (%s)", found.Title, modeLabel, strings.Join(details, ", "))
	} else {
		res.Message = fmt.Sprintf("%q set to %s", found.Title, modeLabel)
	}
	return res, nil
}

// CreateNote creates "<section>/<YYYY-MM-DD_HH-mm> - <slug> - <context>/note.md" and copies any attached images.
func (m *Manager) CreateNote(cfg Config, req CreateNoteRequest) (NoteCard, error) {
	if strings.TrimSpace(cfg.LocalDir) == "" {
		return NoteCard{}, errors.New("configure local Notes directory first")
	}
	sec := strings.TrimSpace(req.Section)
	if sec == "" {
		sec = "streams"
	}
	validSec, err := sync2way.ValidateFilename("", sec, false)
	if err != nil {
		return NoteCard{}, fmt.Errorf("invalid section: %w", err)
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "Untitled Note"
	}
	when := m.now()
	folderName := FormatFolderName(when, title, req.Context)
	secDir := filepath.Join(cfg.LocalDir, validSec)
	if err := os.MkdirAll(secDir, 0o755); err != nil {
		return NoteCard{}, err
	}
	noteDir, _ := sync2way.NextAvailablePath(secDir, folderName)
	folderName = filepath.Base(noteDir)
	if err := os.MkdirAll(noteDir, 0o755); err != nil {
		return NoteCard{}, err
	}

	var coverImage string
	for _, src := range req.AttachImagePaths {
		copiedName, cErr := copyImageIntoFolder(src, noteDir)
		if cErr == nil && coverImage == "" {
			coverImage = copiedName
		}
	}

	body := strings.TrimSpace(req.BodyMarkdown)
	if body == "" {
		body = DefaultNoteTemplate(validSec)
	}
	dateTime := strings.TrimSpace(req.DateTime)
	if dateTime == "" {
		dateTime = when.Local().Format("2006-01-02 15:04")
	}
	nowISO := when.UTC().Format(time.RFC3339)
	meta := NoteMeta{
		Title:      title,
		Status:     NormalizeStatus(req.Status),
		Context:    strings.TrimSpace(req.Context),
		DateTime:   dateTime,
		CreatedAt:  nowISO,
		UpdatedAt:  nowISO,
		CoverImage: coverImage,
		SessionID:  strings.TrimSpace(req.SessionID),
	}
	notePath := filepath.Join(noteDir, noteMarkdownFilename)
	if err := store.WriteAtomic(notePath, []byte(FormatNoteMarkdown(meta, body))); err != nil {
		return NoteCard{}, err
	}
	return m.buildSingleCard(validSec, folderName, noteDir), nil
}

// SaveNote updates metadata and note.md inside an existing note folder without renaming the folder.
func (m *Manager) SaveNote(cfg Config, req SaveNoteRequest) (NoteCard, error) {
	sec, folderName, noteDir, err := resolveNoteDir(cfg.LocalDir, req.ID)
	if err != nil {
		return NoteCard{}, err
	}
	notePath := filepath.Join(noteDir, noteMarkdownFilename)
	existingRaw, rErr := os.ReadFile(notePath)
	if errors.Is(rErr, os.ErrNotExist) {
		return NoteCard{}, errors.New("note.md is missing locally — pull this Drive-only note before editing")
	}
	if rErr != nil {
		return NoteCard{}, rErr
	}
	oldMeta, _ := ParseNoteMarkdown(string(existingRaw), folderName)

	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = oldMeta.Title
	}
	now := m.now()
	createdAt := oldMeta.CreatedAt
	if createdAt == "" {
		createdAt = now.UTC().Format(time.RFC3339)
	}
	dateTime := oldMeta.DateTime
	if dateTime == "" {
		dateTime = now.Local().Format("2006-01-02 15:04")
	}
	cover := strings.TrimSpace(req.CoverImage)
	if cover == "" {
		cover = oldMeta.CoverImage
	}
	sessionID := strings.TrimSpace(req.SessionID)
	if sessionID == "" {
		sessionID = oldMeta.SessionID
	}
	meta := NoteMeta{
		Title:      title,
		Status:     NormalizeStatus(req.Status),
		Context:    strings.TrimSpace(req.Context),
		DateTime:   dateTime,
		CreatedAt:  createdAt,
		UpdatedAt:  now.UTC().Format(time.RFC3339),
		CoverImage: filepath.Base(cover),
		SessionID:  sessionID,
	}
	if err := store.WriteAtomic(notePath, []byte(FormatNoteMarkdown(meta, req.BodyMarkdown))); err != nil {
		return NoteCard{}, err
	}
	return m.buildSingleCard(sec, folderName, noteDir), nil
}

// SetNoteStatus toggles a note's status ("draft" | "ready" | "used") safely on local disk or directly on Drive when Drive-only.
func (m *Manager) SetNoteStatus(ctx context.Context, cli drive.Client, cfg Config, noteID string, status NoteStatus) (NoteCard, error) {
	sec, folderName, noteDir, err := resolveNoteDir(cfg.LocalDir, noteID)
	if err != nil {
		return NoteCard{}, err
	}
	notePath := filepath.Join(noteDir, noteMarkdownFilename)
	raw, rErr := os.ReadFile(notePath)
	if rErr == nil {
		meta, body := ParseNoteMarkdown(string(raw), folderName)
		meta.Status = NormalizeStatus(status)
		meta.UpdatedAt = m.now().UTC().Format(time.RFC3339)
		if meta.CreatedAt == "" {
			meta.CreatedAt = meta.UpdatedAt
		}
		if meta.DateTime == "" {
			meta.DateTime = m.now().Local().Format("2006-01-02 15:04")
		}
		if err := store.WriteAtomic(notePath, []byte(FormatNoteMarkdown(meta, body))); err != nil {
			return NoteCard{}, err
		}
		return m.buildSingleCard(sec, folderName, noteDir), nil
	}
	if !errors.Is(rErr, os.ErrNotExist) {
		return NoteCard{}, rErr
	}

	// Drive-only path: never fabricate an empty local note.md; update note.md directly on Google Drive.
	if cli == nil || strings.TrimSpace(cfg.DriveFolderID) == "" {
		return NoteCard{}, errors.New("cannot update status: note is Drive-only and Google Drive is offline")
	}
	noteKey := strings.ToLower(sec + "/" + folderName)
	dn, ok := m.lookupDriveNote(ctx, cli, cfg.DriveFolderID, noteKey, sec, folderName)
	if !ok || !dn.hasMD || dn.mdItem.ID == "" {
		return NoteCard{}, errors.New("note.md not found locally or on Google Drive")
	}
	remoteRaw, err := cli.ReadFile(ctx, dn.mdItem.ID)
	if err != nil {
		return NoteCard{}, fmt.Errorf("read Drive note.md: %w", err)
	}
	meta, body := ParseNoteMarkdown(string(remoteRaw), folderName)
	meta.Status = NormalizeStatus(status)
	meta.UpdatedAt = m.now().UTC().Format(time.RFC3339)
	if meta.CreatedAt == "" {
		meta.CreatedAt = meta.UpdatedAt
	}
	if meta.DateTime == "" {
		meta.DateTime = m.now().Local().Format("2006-01-02 15:04")
	}
	nextMD := FormatNoteMarkdown(meta, body)
	up, err := cli.ReplaceFile(ctx, dn.mdItem.ID, "text/markdown", strings.NewReader(nextMD), int64(len(nextMD)), nil)
	if err != nil {
		return NoteCard{}, fmt.Errorf("update Drive note.md: %w", err)
	}

	m.mu.Lock()
	if m.mdCache == nil {
		m.mdCache = map[string]string{}
	}
	m.mdCache[up.ID+"@"+up.ModifiedTime] = nextMD
	if m.lastDrive.rootID == strings.TrimSpace(cfg.DriveFolderID) && m.lastDrive.notes != nil {
		cur := m.lastDrive.notes[noteKey]
		cur.mdItem = up
		cur.hasMD = true
		m.lastDrive.notes[noteKey] = cur
	}
	m.mu.Unlock()

	card := NoteCard{
		ID:            sec + "/" + folderName,
		Section:       sec,
		FolderName:    folderName,
		DriveFolderID: dn.driveFolderID,
		DriveURL:      dn.driveURL,
		Title:         meta.Title,
		Context:       meta.Context,
		Status:        NormalizeStatus(meta.Status),
		DateTime:      meta.DateTime,
		CreatedAt:     meta.CreatedAt,
		UpdatedAt:     meta.UpdatedAt,
		CoverImage:    meta.CoverImage,
		BodyMarkdown:  body,
		Snippet:       ExtractSnippet(body),
		CopyBlocks:    ExtractCopyBlocks(body),
		SessionID:     meta.SessionID,
		SyncStatus:    SyncDriveOnly,
		HasDrive:      true,
	}
	return card, nil
}

func (m *Manager) lookupDriveNote(ctx context.Context, cli drive.Client, rootID, noteKey, sec, folderName string) (driveNoteFolder, bool) {
	m.mu.Lock()
	if m.lastDrive.rootID == strings.TrimSpace(rootID) && m.lastDrive.notes != nil {
		if dn, ok := m.lastDrive.notes[noteKey]; ok && dn.hasMD {
			m.mu.Unlock()
			return dn, true
		}
	}
	m.mu.Unlock()

	secFolders, err := cli.ListSubfolders(ctx, rootID)
	if err != nil {
		return driveNoteFolder{}, false
	}
	for _, secItem := range secFolders {
		if !strings.EqualFold(secItem.Name, sec) {
			continue
		}
		noteFolders, err := cli.ListSubfolders(ctx, secItem.ID)
		if err != nil {
			return driveNoteFolder{}, false
		}
		for _, nf := range noteFolders {
			if !strings.EqualFold(nf.Name, folderName) {
				continue
			}
			dn := driveNoteFolder{
				section:       secItem.Name,
				folderName:    nf.Name,
				driveFolderID: nf.ID,
				driveURL:      noteDriveURL(nf),
				images:        map[string]drive.Item{},
			}
			if children, cErr := cli.ListChildren(ctx, nf.ID); cErr == nil {
				for _, ch := range children {
					if ch.MimeType == drive.FolderMimeType || strings.HasPrefix(ch.Name, ".") {
						continue
					}
					if strings.EqualFold(ch.Name, noteMarkdownFilename) {
						dn.hasMD = true
						dn.mdItem = ch
					} else if isImageFilename(ch.Name) {
						lk := strings.ToLower(ch.Name)
						dn.images[lk] = ch
						dn.imgOrder = append(dn.imgOrder, lk)
					}
				}
				sort.Strings(dn.imgOrder)
			}
			return dn, true
		}
	}
	return driveNoteFolder{}, false
}

// AttachImages copies selected local image files into the note folder cleanly.
func (m *Manager) AttachImages(cfg Config, noteID string, paths []string) (NoteCard, error) {
	sec, folderName, noteDir, err := resolveNoteDir(cfg.LocalDir, noteID)
	if err != nil {
		return NoteCard{}, err
	}
	if _, stErr := os.Stat(filepath.Join(noteDir, noteMarkdownFilename)); errors.Is(stErr, os.ErrNotExist) {
		return NoteCard{}, errors.New("pull this Drive-only note locally before attaching images")
	}
	var firstAdded string
	for _, p := range paths {
		added, cErr := copyImageIntoFolder(p, noteDir)
		if cErr == nil && firstAdded == "" {
			firstAdded = added
		}
	}
	if firstAdded != "" {
		m.ensureCoverSet(noteDir, folderName, firstAdded)
	}
	return m.buildSingleCard(sec, folderName, noteDir), nil
}

// SavePastedImage decodes a clipboard-pasted base64 image directly into the note folder.
func (m *Manager) SavePastedImage(cfg Config, noteID, fileName, base64Data string) (NoteCard, error) {
	sec, folderName, noteDir, err := resolveNoteDir(cfg.LocalDir, noteID)
	if err != nil {
		return NoteCard{}, err
	}
	if _, stErr := os.Stat(filepath.Join(noteDir, noteMarkdownFilename)); errors.Is(stErr, os.ErrNotExist) {
		return NoteCard{}, errors.New("pull this Drive-only note locally before pasting images")
	}
	cleanPayload := strings.TrimSpace(base64Data)
	if idx := strings.Index(cleanPayload, ","); idx >= 0 && strings.HasPrefix(cleanPayload, "data:") {
		cleanPayload = cleanPayload[idx+1:]
	}
	decoded, err := base64.StdEncoding.DecodeString(cleanPayload)
	if err != nil {
		return NoteCard{}, fmt.Errorf("decode pasted image: %w", err)
	}
	if len(decoded) == 0 || len(decoded) > 25*1024*1024 {
		return NoteCard{}, errors.New("pasted image size out of bounds (max 25 MB)")
	}
	name := strings.TrimSpace(filepath.Base(fileName))
	if !isImageFilename(name) {
		name = fmt.Sprintf("pasted-%s.png", m.now().Format("150405"))
	}
	dest, _ := sync2way.NextAvailablePath(noteDir, name)
	if err := store.WriteAtomic(dest, decoded); err != nil {
		return NoteCard{}, err
	}
	m.ensureCoverSet(noteDir, folderName, filepath.Base(dest))
	return m.buildSingleCard(sec, folderName, noteDir), nil
}

// RemoveImage moves a single attached image inside a note folder to Windows Recycle Bin.
func (m *Manager) RemoveImage(cfg Config, noteID, fileName string) (NoteCard, error) {
	sec, folderName, noteDir, err := resolveNoteDir(cfg.LocalDir, noteID)
	if err != nil {
		return NoteCard{}, err
	}
	target := filepath.Join(noteDir, filepath.Base(strings.TrimSpace(fileName)))
	if target == noteDir || !isImageFilename(target) {
		return NoteCard{}, errors.New("invalid image filename")
	}
	if err := m.trashLocal(target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return NoteCard{}, err
	}
	notePath := filepath.Join(noteDir, noteMarkdownFilename)
	if raw, rErr := os.ReadFile(notePath); rErr == nil {
		meta, body := ParseNoteMarkdown(string(raw), folderName)
		if strings.EqualFold(meta.CoverImage, filepath.Base(target)) {
			meta.CoverImage = ""
			meta.UpdatedAt = m.now().UTC().Format(time.RFC3339)
			_ = store.WriteAtomic(notePath, []byte(FormatNoteMarkdown(meta, body)))
		}
	}
	return m.buildSingleCard(sec, folderName, noteDir), nil
}

// SetCoverImage updates frontmatter coverImage to one of the images in the note folder.
func (m *Manager) SetCoverImage(cfg Config, noteID, fileName string) (NoteCard, error) {
	sec, folderName, noteDir, err := resolveNoteDir(cfg.LocalDir, noteID)
	if err != nil {
		return NoteCard{}, err
	}
	notePath := filepath.Join(noteDir, noteMarkdownFilename)
	raw, rErr := os.ReadFile(notePath)
	if rErr != nil {
		return NoteCard{}, fmt.Errorf("read note.md: %w", rErr)
	}
	meta, body := ParseNoteMarkdown(string(raw), folderName)
	meta.CoverImage = filepath.Base(strings.TrimSpace(fileName))
	meta.UpdatedAt = m.now().UTC().Format(time.RFC3339)
	if err := store.WriteAtomic(notePath, []byte(FormatNoteMarkdown(meta, body))); err != nil {
		return NoteCard{}, err
	}
	return m.buildSingleCard(sec, folderName, noteDir), nil
}

// DeleteNote moves the entire note folder (note.md + attached images) to local Recycle Bin and/or Drive Trash.
func (m *Manager) DeleteNote(ctx context.Context, cli drive.Client, cfg Config, noteID string, target TrashTarget) ActionResult {
	res := ActionResult{Action: "delete"}
	stBefore := m.ScanWithDrive(ctx, cli, cfg)
	var found *NoteCard
	for i := range stBefore.Notes {
		if strings.EqualFold(stBefore.Notes[i].ID, noteID) {
			found = &stBefore.Notes[i]
			break
		}
	}
	if found == nil {
		res.Failed = 1
		res.Message = "Note not found"
		res.State = stBefore
		return res
	}

	if (target == TrashLocal || target == TrashBoth) && found.HasLocal && found.LocalDir != "" {
		if err := m.trashLocal(found.LocalDir); err != nil && !errors.Is(err, os.ErrNotExist) {
			res.Failed++
			res.Details = append(res.Details, err.Error())
		} else {
			res.Succeeded++
		}
	}
	if (target == TrashDrive || target == TrashBoth) && found.HasDrive && found.DriveFolderID != "" && cli != nil {
		if err := cli.TrashFile(ctx, found.DriveFolderID); err != nil {
			res.Failed++
			res.Details = append(res.Details, err.Error())
		} else {
			res.Succeeded++
		}
	}
	m.clearLedgerPrefix(cfg.DriveFolderID, strings.ToLower(found.ID)+"/")
	res.State = m.ScanWithDrive(ctx, cli, cfg)
	if res.Failed > 0 {
		res.Message = "Deleted with warnings: " + strings.Join(res.Details, "; ")
	} else {
		res.Message = fmt.Sprintf("Removed note folder %q", found.Title)
	}
	return res
}

// PushNotes uploads local note folders ({note.md + images}) to Google Drive.
func (m *Manager) PushNotes(ctx context.Context, cli drive.Client, cfg Config, noteIDs []string) ActionResult {
	res := ActionResult{Action: "push"}
	if cli == nil || strings.TrimSpace(cfg.DriveFolderID) == "" {
		res.Failed = 1
		res.Message = "Google Drive Notes folder not connected"
		res.State = m.ScanLocal(cfg)
		return res
	}
	snap := m.ScanWithDrive(ctx, cli, cfg)
	wanted := toLowerSet(noteIDs)
	nowISO := m.now().UTC().Format(time.RFC3339)

	for _, card := range snap.Notes {
		if !card.HasLocal || card.LocalDir == "" {
			continue
		}
		if len(wanted) > 0 && !wanted[strings.ToLower(card.ID)] {
			continue
		}
		if len(wanted) == 0 && card.SyncStatus == SyncSynced {
			continue
		}
		if len(wanted) == 0 && (card.EffectivePin == PinLocalOnly || card.EffectivePin == PinDriveOnly) {
			res.Skipped++
			continue
		}
		noteDriveID, err := sync2way.EnsureNestedDriveFolder(ctx, cli, cfg.DriveFolderID, card.Section+"/"+card.FolderName)
		if err != nil {
			res.Failed++
			res.Details = append(res.Details, card.Title+": "+err.Error())
			continue
		}
		existingDrive := map[string]drive.Item{}
		if children, lErr := cli.ListChildren(ctx, noteDriveID); lErr == nil {
			for _, ch := range children {
				existingDrive[strings.ToLower(ch.Name)] = ch
			}
		}
		ln := readLocalNoteFolder(card.Section, card.FolderName, card.LocalDir)
		noteSucceeded := true

		if ln.hasMD {
			mdPath := filepath.Join(card.LocalDir, noteMarkdownFilename)
			ex := existingDrive[noteMarkdownFilename]
			up, uErr := sync2way.UploadOrReplaceLocalFile(ctx, cli, noteDriveID, noteMarkdownFilename, "text/markdown", mdPath, ex.ID, ex.ID != "", nil)
			if uErr != nil {
				noteSucceeded = false
				res.Failed++
				res.Details = append(res.Details, card.Title+"/note.md: "+uErr.Error())
			} else {
				m.recordSyncedFile(cfg.DriveFolderID, strings.ToLower(card.ID)+"/"+noteMarkdownFilename, up.ID, ln.mdSize, up.SizeBytes, up.ModifiedTime, nowISO)
			}
		}
		for _, lk := range ln.imgOrder {
			li := ln.images[lk]
			ex := existingDrive[lk]
			mimeType := mime.TypeByExtension(filepath.Ext(li.fileName))
			if mimeType == "" {
				mimeType = "application/octet-stream"
			}
			up, uErr := sync2way.UploadOrReplaceLocalFile(ctx, cli, noteDriveID, li.fileName, mimeType, li.path, ex.ID, ex.ID != "", nil)
			if uErr != nil {
				noteSucceeded = false
				res.Failed++
				res.Details = append(res.Details, card.Title+"/"+li.fileName+": "+uErr.Error())
			} else {
				m.recordSyncedFile(cfg.DriveFolderID, strings.ToLower(card.ID)+"/"+lk, up.ID, li.sizeBytes, up.SizeBytes, up.ModifiedTime, nowISO)
			}
		}
		if noteSucceeded {
			res.Succeeded++
		}
	}
	m.markLastSynced(nowISO)
	res.State = m.ScanWithDrive(ctx, cli, cfg)
	res.Message = fmt.Sprintf("Pushed %d note(s) to Google Drive", res.Succeeded)
	return res
}

// PullNotes downloads Drive note folders ({note.md + images}) locally.
func (m *Manager) PullNotes(ctx context.Context, cli drive.Client, cfg Config, noteIDs []string, confirmOverwrite bool) ActionResult {
	res := ActionResult{Action: "pull"}
	if cli == nil || strings.TrimSpace(cfg.DriveFolderID) == "" || strings.TrimSpace(cfg.LocalDir) == "" {
		res.Failed = 1
		res.Message = "Configure both local Notes folder and Drive Notes folder first"
		res.State = m.ScanLocal(cfg)
		return res
	}
	snap := m.ScanWithDrive(ctx, cli, cfg)
	wanted := toLowerSet(noteIDs)
	nowISO := m.now().UTC().Format(time.RFC3339)

	for _, card := range snap.Notes {
		if !card.HasDrive || card.DriveFolderID == "" {
			continue
		}
		if len(wanted) > 0 && !wanted[strings.ToLower(card.ID)] {
			continue
		}
		if len(wanted) == 0 && card.SyncStatus == SyncSynced {
			continue
		}
		if len(wanted) == 0 && (card.EffectivePin == PinLocalOnly || card.EffectivePin == PinDriveOnly) {
			res.Skipped++
			continue
		}
		if card.HasLocal && !confirmOverwrite && card.SyncStatus != SyncDriveOnly {
			res.Skipped++
			res.Details = append(res.Details, card.Title+" skipped (confirm overwrite to replace local changes)")
			continue
		}
		localNoteDir := filepath.Join(cfg.LocalDir, card.Section, card.FolderName)
		if err := os.MkdirAll(localNoteDir, 0o755); err != nil {
			res.Failed++
			res.Details = append(res.Details, card.Title+": "+err.Error())
			continue
		}
		children, err := cli.ListChildren(ctx, card.DriveFolderID)
		if err != nil {
			res.Failed++
			res.Details = append(res.Details, card.Title+": "+err.Error())
			continue
		}
		noteOK := true
		for _, ch := range children {
			if ch.MimeType == drive.FolderMimeType || strings.HasPrefix(ch.Name, ".") {
				continue
			}
			if !strings.EqualFold(ch.Name, noteMarkdownFilename) && !isImageFilename(ch.Name) {
				continue
			}
			destPath := filepath.Join(localNoteDir, ch.Name)
			tmpPath := destPath + ".tmp"
			f, fErr := os.Create(tmpPath)
			if fErr != nil {
				noteOK = false
				res.Failed++
				res.Details = append(res.Details, ch.Name+": "+fErr.Error())
				continue
			}
			dErr := cli.DownloadFile(ctx, ch.ID, f)
			cErr := f.Close()
			if dErr != nil || cErr != nil {
				_ = os.Remove(tmpPath)
				noteOK = false
				res.Failed++
				if dErr != nil {
					res.Details = append(res.Details, ch.Name+": "+dErr.Error())
				} else {
					res.Details = append(res.Details, ch.Name+": "+cErr.Error())
				}
				continue
			}
			if rErr := os.Rename(tmpPath, destPath); rErr != nil {
				_ = os.Remove(tmpPath)
				noteOK = false
				res.Failed++
				res.Details = append(res.Details, ch.Name+": "+rErr.Error())
				continue
			}
			if st, stErr := os.Stat(destPath); stErr == nil {
				m.recordSyncedFile(cfg.DriveFolderID, strings.ToLower(card.ID)+"/"+strings.ToLower(ch.Name), ch.ID, st.Size(), ch.SizeBytes, ch.ModifiedTime, nowISO)
			}
		}
		if noteOK {
			res.Succeeded++
		}
	}
	m.markLastSynced(nowISO)
	res.State = m.ScanWithDrive(ctx, cli, cfg)
	res.Message = fmt.Sprintf("Pulled %d note(s) from Google Drive", res.Succeeded)
	return res
}

// SummariesForAI returns lightweight sorted NoteSummary items so AI Studio sessions stay aware of existing notes.
func (m *Manager) SummariesForAI(cfg Config, limit int) []NoteSummary {
	snap := m.ScanLocal(cfg)
	if limit <= 0 {
		limit = 20
	}
	out := make([]NoteSummary, 0, minInt(limit, len(snap.Notes)))
	for _, n := range snap.Notes {
		out = append(out, NoteSummary{
			ID:         n.ID,
			Section:    n.Section,
			FolderName: n.FolderName,
			Title:      n.Title,
			Status:     n.Status,
			Context:    n.Context,
			DateTime:   n.DateTime,
			LocalDir:   n.LocalDir,
			CoverImage: n.CoverImage,
			Snippet:    n.Snippet,
		})
		if len(out) >= limit {
			break
		}
	}
	return out
}

func (m *Manager) buildSingleCard(section, folderName, noteDir string) NoteCard {
	ln := readLocalNoteFolder(section, folderName, noteDir)
	meta, body := ParseNoteMarkdown(ln.rawMD, folderName)
	noteKey := strings.ToLower(section + "/" + folderName)
	imgs := make([]NoteImage, 0, len(ln.imgOrder))
	var coverURL string
	for _, lk := range ln.imgOrder {
		li := ln.images[lk]
		pURL := ""
		if m.media != nil {
			pURL = m.media.Register("notes::"+noteKey+"/"+lk, li.path)
		}
		isCover := strings.EqualFold(li.fileName, meta.CoverImage)
		if isCover {
			coverURL = pURL
		}
		imgs = append(imgs, NoteImage{
			FileName:    li.fileName,
			LocalPath:   li.path,
			PreviewURL:  pURL,
			SizeBytes:   li.sizeBytes,
			ModifiedAt:  li.modAt,
			LocalExists: true,
			Status:      SyncLocalOnly,
			IsCover:     isCover,
		})
	}
	coverImg := meta.CoverImage
	if len(imgs) > 0 && coverURL == "" {
		imgs[0].IsCover = true
		coverImg = imgs[0].FileName
		coverURL = imgs[0].PreviewURL
	}
	return NoteCard{
		ID:           section + "/" + folderName,
		Section:      section,
		FolderName:   folderName,
		LocalDir:     noteDir,
		NoteFilePath: filepath.Join(noteDir, noteMarkdownFilename),
		Title:        meta.Title,
		Context:      meta.Context,
		Status:       NormalizeStatus(meta.Status),
		DateTime:     meta.DateTime,
		CreatedAt:    meta.CreatedAt,
		UpdatedAt:    meta.UpdatedAt,
		CoverImage:   coverImg,
		CoverURL:     coverURL,
		Images:       imgs,
		BodyMarkdown: body,
		Snippet:      ExtractSnippet(body),
		CopyBlocks:   ExtractCopyBlocks(body),
		SessionID:    meta.SessionID,
		SyncStatus:   SyncLocalOnly,
		HasLocal:     true,
	}
}

func (m *Manager) ensureCoverSet(noteDir, folderName, fileName string) {
	notePath := filepath.Join(noteDir, noteMarkdownFilename)
	raw, err := os.ReadFile(notePath)
	if err != nil {
		return
	}
	meta, body := ParseNoteMarkdown(string(raw), folderName)
	if meta.CoverImage != "" {
		return
	}
	meta.CoverImage = filepath.Base(fileName)
	meta.UpdatedAt = m.now().UTC().Format(time.RFC3339)
	_ = store.WriteAtomic(notePath, []byte(FormatNoteMarkdown(meta, body)))
}

func resolveNoteDir(rootDir, noteID string) (section, folderName, noteDir string, err error) {
	cleanRoot := strings.TrimSpace(rootDir)
	if cleanRoot == "" {
		return "", "", "", errors.New("configure local Notes directory first")
	}
	rel := strings.Trim(strings.ReplaceAll(strings.TrimSpace(noteID), `\`, `/`), "/")
	parts := strings.Split(rel, "/")
	if len(parts) != 2 {
		return "", "", "", fmt.Errorf("invalid note ID %q", noteID)
	}
	sec, err := sync2way.ValidateFilename("", parts[0], false)
	if err != nil {
		return "", "", "", err
	}
	fld, err := sync2way.ValidateFilename("", parts[1], false)
	if err != nil {
		return "", "", "", err
	}
	return sec, fld, filepath.Join(cleanRoot, sec, fld), nil
}

func copyImageIntoFolder(srcPath, noteDir string) (string, error) {
	clean := strings.TrimSpace(srcPath)
	if clean == "" || !isImageFilename(clean) {
		return "", errors.New("unsupported image path")
	}
	in, err := os.Open(clean)
	if err != nil {
		return "", err
	}
	defer in.Close()
	dest, _ := sync2way.NextAvailablePath(noteDir, filepath.Base(clean))
	tmp := dest + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	_, cpErr := io.Copy(out, in)
	clErr := out.Close()
	if cpErr != nil || clErr != nil {
		_ = os.Remove(tmp)
		if cpErr != nil {
			return "", cpErr
		}
		return "", clErr
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return filepath.Base(dest), nil
}

func (m *Manager) getSectionPin(driveRootID, section string) SectionPin {
	if driveRootID == "" {
		return PinNone
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return NormalizePin(m.ledger.SectionPins[sync2way.PinKey(driveRootID, strings.ToLower(section))])
}

func (m *Manager) recordSyncedFile(driveRootID, relKey, driveFileID string, localSize, driveSize int64, modTime, syncedAt string) {
	if driveRootID == "" {
		return
	}
	key := sync2way.PinKey(driveRootID, relKey)
	m.mu.Lock()
	m.ledger.Entries[key] = LedgerEntry{
		RelKey:         relKey,
		DriveRootID:    driveRootID,
		DriveFileID:    driveFileID,
		LocalSizeBytes: localSize,
		DriveSizeBytes: driveSize,
		DriveModTime:   modTime,
		SyncedAt:       syncedAt,
	}
	_ = m.saveLedgerLocked()
	m.mu.Unlock()
}

func (m *Manager) clearLedgerPrefix(driveRootID, relPrefix string) {
	if driveRootID == "" {
		return
	}
	fullPrefix := sync2way.PinKey(driveRootID, relPrefix)
	m.mu.Lock()
	changed := false
	for k := range m.ledger.Entries {
		if strings.HasPrefix(k, fullPrefix) {
			delete(m.ledger.Entries, k)
			changed = true
		}
	}
	if changed {
		_ = m.saveLedgerLocked()
	}
	m.mu.Unlock()
}

func (m *Manager) markLastSynced(nowISO string) {
	m.mu.Lock()
	m.ledger.LastSyncedAt = nowISO
	_ = m.saveLedgerLocked()
	m.mu.Unlock()
}

func (m *Manager) saveLedgerLocked() error {
	raw, err := json.MarshalIndent(m.ledger, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteAtomic(m.ledgerPath, append(raw, '\n'))
}

func toLowerSet(items []string) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, s := range items {
		trimmed := strings.ToLower(strings.TrimSpace(s))
		if trimmed != "" {
			out[trimmed] = true
		}
	}
	return out
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
