package skillsync

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"short-flow/internal/drive"
	"sort"
	"strings"
	"sync"
	"time"
)

type localFileRecord struct {
	Key       string
	SkillKey  string
	RelPath   string
	FileName  string
	LocalPath string
	SizeBytes int64
	ModUnix   int64
}

type driveFileRecord struct {
	Key           string
	SkillKey      string
	RelPath       string
	FileName      string
	DriveFolderID string
	DriveFileID   string
	DriveURL      string
	MimeType      string
	SizeBytes     int64
	ModUnix       int64
	IsGoogleDoc   bool
}

type localSkillBucket struct {
	SourceID  string
	AgentType string
	SkillName string
	LocalDir  string
	Files     map[string]localFileRecord
}

type driveSkillBucket struct {
	SourceID      string
	SkillName     string
	DriveFolderID string
	DriveURL      string
	Files         map[string]driveFileRecord
}

type driveCustomDepInfo struct {
	ID            string
	DriveFolderID string
	DriveURL      string
	Files         map[string]driveFileRecord // key: lower relPath
}

// Scan inspects all enabled local agent sources + Brand Brain + _custom-deps and reconciles against Google Drive.
func (m *Manager) Scan(ctx context.Context, cli drive.Client, cfg Config) ScanState {
	cfg.DriveFolderID = strings.TrimSpace(cfg.DriveFolderID)
	cfg.DriveFolderName = strings.TrimSpace(cfg.DriveFolderName)
	cfg.PipelineRootID = strings.TrimSpace(cfg.PipelineRootID)

	state := ScanState{
		Config:         cfg,
		DriveFolderURL: drive.FolderURL(cfg.DriveFolderID),
		Sources:        make([]SkillSourceState, 0, len(cfg.Sources)),
		Skills:         []SkillEntry{},
		CustomDeps:     []CustomDependency{},
	}

	if cfg.DriveFolderID != "" && cfg.PipelineRootID != "" {
		if strings.EqualFold(cfg.DriveFolderID, cfg.PipelineRootID) {
			state.DriveRootWarning = "Skills backup is pointing directly at your main ShortFlow Drive root, which may be shared with editors. Pick a private folder outside ShortFlow/ for personal skills & Brand Brain."
		} else if cli != nil {
			warnKey := strings.ToLower(cfg.DriveFolderID + "::" + cfg.PipelineRootID)
			m.mu.Lock()
			cachedKey := m.rootWarnKey
			cachedWarn := m.cachedRootWarning
			m.mu.Unlock()
			if cachedKey == warnKey {
				state.DriveRootWarning = cachedWarn
			} else if subs, err := cli.ListSubfolders(ctx, cfg.PipelineRootID); err == nil {
				foundInside := ""
				for _, sub := range subs {
					if strings.EqualFold(sub.ID, cfg.DriveFolderID) {
						foundInside = "Skills backup folder sits inside your ShortFlow Drive root, which may be shared with editors. Move it outside ShortFlow/ if these skills are private."
						break
					}
				}
				m.mu.Lock()
				m.rootWarnKey = warnKey
				m.cachedRootWarning = foundInside
				m.mu.Unlock()
				state.DriveRootWarning = foundInside
			}
		}
	}

	// Build source map and local skill scan per enabled source.
	localSkills := map[string]*localSkillBucket{}
	sourceByID := map[string]SkillSourceState{}
	sourceOrder := make([]string, 0, len(cfg.Sources))

	for _, src := range cfg.Sources {
		dirClean := strings.TrimSpace(src.LocalDir)
		if dirClean != "" {
			dirClean = filepath.Clean(dirClean)
		}
		stInfo, statErr := os.Stat(dirClean)
		localExists := dirClean != "" && statErr == nil && stInfo.IsDir()

		srcState := SkillSourceState{
			ID:          src.ID,
			Label:       src.Label,
			AgentType:   src.AgentType,
			LocalDir:    dirClean,
			LocalExists: localExists,
			Enabled:     src.Enabled,
			BuiltIn:     src.BuiltIn,
		}
		sourceOrder = append(sourceOrder, src.ID)
		sourceByID[src.ID] = srcState

		if !src.Enabled || !localExists {
			continue
		}

		if strings.EqualFold(src.AgentType, "brand") {
			skKey := skillKeyFor(src.ID, brandSkillName)
			bucket := &localSkillBucket{
				SourceID:  src.ID,
				AgentType: src.AgentType,
				SkillName: brandSkillName,
				LocalDir:  dirClean,
				Files:     map[string]localFileRecord{},
			}
			entries, err := os.ReadDir(dirClean)
			if err == nil {
				for _, ent := range entries {
					if ent.IsDir() || ShouldExclude(ent.Name(), false, "brand", cfg.IncludeEnv) {
						continue
					}
					full := filepath.Join(dirClean, ent.Name())
					info, err := ent.Info()
					if err != nil {
						continue
					}
					fKey := fileKeyFor(skKey, ent.Name())
					bucket.Files[fKey] = localFileRecord{
						Key:       fKey,
						SkillKey:  skKey,
						RelPath:   ent.Name(),
						FileName:  ent.Name(),
						LocalPath: full,
						SizeBytes: info.Size(),
						ModUnix:   info.ModTime().Unix(),
					}
				}
			}
			if len(bucket.Files) > 0 {
				localSkills[skKey] = bucket
			}
			continue
		}

		entries, err := os.ReadDir(dirClean)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if !ent.IsDir() {
				continue
			}
			skillName := ent.Name()
			if IsEmbeddedCoreSkill(skillName) || strings.HasPrefix(skillName, ".") || strings.EqualFold(skillName, customDepsDirName) {
				continue
			}
			skillDir := filepath.Join(dirClean, skillName)
			if IsSymlinkOrJunction(skillDir) {
				continue
			}
			skKey := skillKeyFor(src.ID, skillName)
			bucket := &localSkillBucket{
				SourceID:  src.ID,
				AgentType: src.AgentType,
				SkillName: skillName,
				LocalDir:  skillDir,
				Files:     map[string]localFileRecord{},
			}
			_ = walkLocalSkillFiles(skillDir, skKey, src.AgentType, cfg.IncludeEnv, bucket.Files)
			localSkills[skKey] = bucket
		}
	}

	// Scan Drive root concurrently if configured & client connected.
	driveSkills := map[string]*driveSkillBucket{}
	driveDeps := map[string]*driveCustomDepInfo{}

	if cli != nil && cfg.DriveFolderID != "" {
		topChildren, err := cli.ListChildren(ctx, cfg.DriveFolderID)
		if err != nil {
			state.ScanError = fmt.Sprintf("Drive scan failed: %v", err)
		} else {
			state.DriveScanned = true
			m.fetchDriveTreeConcurrent(ctx, cli, cfg, topChildren, &sourceByID, driveSkills, driveDeps)
			m.mergeRemoteManifest(ctx, cli, topChildren)
			m.reconcileManifestCustomDeps(cfg.Sources, driveDeps)
		}
	} else {
		m.reconcileManifestCustomDeps(cfg.Sources, nil)
	}

	m.mu.Lock()
	ledgerSnapshot := m.ledger
	manifestSnapshot := m.manifest
	m.mu.Unlock()

	// Reconcile Custom Dependencies first so skills can reference live dependency states.
	depMap := map[string]CustomDependency{}
	allDepIDs := map[string]bool{}
	for id := range manifestSnapshot.CustomDeps {
		allDepIDs[id] = true
	}
	for id := range driveDeps {
		allDepIDs[id] = true
	}

	depIDList := make([]string, 0, len(allDepIDs))
	for id := range allDepIDs {
		depIDList = append(depIDList, id)
	}
	sort.Strings(depIDList)

	for _, depID := range depIDList {
		rec := manifestSnapshot.CustomDeps[depID]
		dInfo := driveDeps[depID]
		cd := m.buildCustomDepState(depID, rec, dInfo, ledgerSnapshot, cfg.IncludeEnv)
		depMap[depID] = cd
		state.CustomDeps = append(state.CustomDeps, cd)
		if cd.Status != StatusSynced {
			state.CustomDepsOutOfSync++
		}
		if cd.LocalExists && (cd.Status == StatusLocalOnly || cd.Status == StatusModified || cd.Status == StatusConflict) {
			state.PushLocalCount++
		}
	}

	// Build unified skill list across local & Drive.
	allSkillKeys := map[string]bool{}
	for k := range localSkills {
		allSkillKeys[k] = true
	}
	for k := range driveSkills {
		allSkillKeys[k] = true
	}

	sortedSkillKeys := make([]string, 0, len(allSkillKeys))
	for k := range allSkillKeys {
		sortedSkillKeys = append(sortedSkillKeys, k)
	}
	sort.Strings(sortedSkillKeys)

	for _, skKey := range sortedSkillKeys {
		lb := localSkills[skKey]
		db := driveSkills[skKey]

		sourceID := ""
		skillName := ""
		if lb != nil {
			sourceID = lb.SourceID
			skillName = lb.SkillName
		} else if db != nil {
			sourceID = db.SourceID
			skillName = db.SkillName
		}
		srcMeta := sourceByID[sourceID]
		pin := m.getSkillPinLockedFromSnap(ledgerSnapshot, cfg.DriveFolderID, skKey)

		entry := SkillEntry{
			Key:         skKey,
			SourceID:    sourceID,
			SourceLabel: srcMeta.Label,
			AgentType:   srcMeta.AgentType,
			SkillName:   skillName,
			LocalExists: lb != nil,
			Pin:         pin,
			CLIDeps:     []CLIDependency{},
			CustomDeps:  []CustomDependency{},
			Files:       []SkillFileItem{},
		}
		if lb != nil {
			entry.LocalDir = lb.LocalDir
		} else if srcMeta.LocalDir != "" {
			if strings.EqualFold(srcMeta.AgentType, "brand") {
				entry.LocalDir = srcMeta.LocalDir
			} else {
				entry.LocalDir = filepath.Join(srcMeta.LocalDir, skillName)
			}
		}
		if db != nil {
			entry.DriveFolderID = db.DriveFolderID
			entry.DriveURL = db.DriveURL
		}

		// Merge files across local & Drive.
		fileKeySet := map[string]bool{}
		if lb != nil {
			for fk := range lb.Files {
				fileKeySet[fk] = true
			}
		}
		if db != nil {
			for fk := range db.Files {
				fileKeySet[fk] = true
			}
		}
		fileKeys := make([]string, 0, len(fileKeySet))
		for fk := range fileKeySet {
			fileKeys = append(fileKeys, fk)
		}
		sort.Strings(fileKeys)

		for _, fk := range fileKeys {
			var lf *localFileRecord
			var df *driveFileRecord
			if lb != nil {
				if v, ok := lb.Files[fk]; ok {
					lf = &v
				}
			}
			if db != nil {
				if v, ok := db.Files[fk]; ok {
					df = &v
				}
			}
			item := reconcileSkillFile(fk, skKey, lf, df, ledgerSnapshot)
			if strings.EqualFold(item.RelPath, "skill.md") {
				entry.HasSkillMD = true
				if lf != nil {
					if raw, err := os.ReadFile(lf.LocalPath); err == nil {
						_, desc := ParseSkillFrontmatter(string(raw))
						entry.Description = desc
					}
				}
			}
			switch item.Status {
			case StatusSynced:
				entry.SyncedCount++
				if item.LocalExists && item.DriveExists {
					entry.FreeableLocalCount++
					entry.FreeableLocalBytes += item.LocalSizeBytes
					entry.FreeableDriveCount++
					entry.FreeableDriveBytes += item.DriveSizeBytes
				}
			case StatusLocalOnly:
				entry.LocalOnlyCount++
			case StatusDriveOnly:
				entry.DriveOnlyCount++
			case StatusModified:
				entry.ModifiedCount++
			case StatusConflict:
				entry.ConflictCount++
			}
			entry.Files = append(entry.Files, item)
		}

		entry.OutOfSyncCount = entry.LocalOnlyCount + entry.DriveOnlyCount + entry.ModifiedCount + entry.ConflictCount
		entry.FolderStatus = computeSkillFolderStatus(pin, entry)

		// Enrich with manifest record (CLI deps checked live via LookPath + custom deps).
		if rec, ok := manifestSnapshot.Skills[skKey]; ok {
			if entry.Description == "" {
				entry.Description = rec.Description
			}
			entry.Summary = rec.Summary
			entry.Warnings = append([]string{}, rec.Warnings...)
			entry.AnalyzedAt = rec.AnalyzedAt
			entry.CLIDeps = ResolveCLIStatuses(rec.CLIDeps, m.lookPath)
			for _, d := range entry.CLIDeps {
				if d.Required && !d.Installed {
					entry.MissingCLICount++
				}
			}
			entry.CustomDepIDs = append([]string{}, rec.CustomDepIDs...)
			for _, depID := range rec.CustomDepIDs {
				if cd, ok := depMap[depID]; ok {
					entry.CustomDeps = append(entry.CustomDeps, cd)
				}
			}
		} else if strings.EqualFold(entry.AgentType, "brand") {
			entry.Description = "ShortFlow Channel Brand Brain, hook presets, and title learnings."
		}

		if entry.MissingCLICount > 0 {
			state.MissingCLISkillsCount++
		}
		if entry.FolderStatus == FolderOutOfSync {
			state.OutOfSyncCount++
		} else if entry.FolderStatus == FolderSynced {
			state.SyncedCount++
		}
		if entry.Pin != PinLocalOnly && entry.Pin != PinDriveOnly {
			state.PushLocalCount += entry.LocalOnlyCount + entry.ModifiedCount + entry.ConflictCount
			if entry.LocalDir != "" {
				state.PullDriveCount += entry.DriveOnlyCount + entry.ModifiedCount + entry.ConflictCount
			}
		}

		ss := sourceByID[sourceID]
		ss.SkillCount++
		if entry.FolderStatus == FolderOutOfSync {
			ss.OutOfSyncCount++
		}
		sourceByID[sourceID] = ss
		state.Skills = append(state.Skills, entry)
	}

	state.TotalSkillsCount = len(state.Skills)
	for _, id := range sourceOrder {
		state.Sources = append(state.Sources, sourceByID[id])
	}
	state.LastScannedAt = m.now().UTC().Format(time.RFC3339)

	m.mu.Lock()
	if state.DriveScanned || !m.hasLastScan {
		m.lastScan = state
		m.hasLastScan = true
	}
	m.mu.Unlock()
	return state
}

func (m *Manager) fetchDriveTreeConcurrent(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	topChildren []drive.Item,
	sourceByID *map[string]SkillSourceState,
	driveSkills map[string]*driveSkillBucket,
	driveDeps map[string]*driveCustomDepInfo,
) {
	type folderTask struct {
		folderID  string
		kind      string // "source" | "brand" | "skill" | "depsRoot" | "depDir"
		sourceID  string
		agentType string
		skKey     string
		relPrefix string
		depID     string
	}

	var queue []folderTask
	for _, child := range topChildren {
		if child.MimeType != drive.FolderMimeType {
			continue
		}
		if strings.EqualFold(child.Name, customDepsDirName) {
			queue = append(queue, folderTask{folderID: child.ID, kind: "depsRoot"})
			continue
		}
		var matched *SkillSourceState
		for id, ss := range *sourceByID {
			if strings.EqualFold(id, child.Name) {
				copySS := ss
				copySS.DriveFolderID = child.ID
				copySS.DriveURL = drive.FolderURL(child.ID)
				(*sourceByID)[id] = copySS
				matched = &copySS
				break
			}
		}
		if matched == nil || !matched.Enabled {
			continue
		}
		if strings.EqualFold(matched.AgentType, "brand") {
			queue = append(queue, folderTask{
				folderID:  child.ID,
				kind:      "brand",
				sourceID:  matched.ID,
				agentType: matched.AgentType,
				skKey:     skillKeyFor(matched.ID, brandSkillName),
			})
		} else {
			queue = append(queue, folderTask{
				folderID:  child.ID,
				kind:      "source",
				sourceID:  matched.ID,
				agentType: matched.AgentType,
			})
		}
	}

	var mu sync.Mutex
	for len(queue) > 0 {
		batch := queue
		queue = nil
		sem := make(chan struct{}, 8)
		var wg sync.WaitGroup
		var nextQueue []folderTask

		for _, job := range batch {
			wg.Add(1)
			go func(j folderTask) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				children, err := cli.ListChildren(ctx, j.folderID)
				if err != nil {
					return
				}

				mu.Lock()
				defer mu.Unlock()
				switch j.kind {
				case "brand":
					if len(children) == 0 {
						return
					}
					bucket := &driveSkillBucket{
						SourceID:      j.sourceID,
						SkillName:     brandSkillName,
						DriveFolderID: j.folderID,
						DriveURL:      drive.FolderURL(j.folderID),
						Files:         map[string]driveFileRecord{},
					}
					for _, bk := range children {
						if bk.MimeType == drive.FolderMimeType || ShouldExclude(bk.Name, false, "brand", cfg.IncludeEnv) {
							continue
						}
						fk := fileKeyFor(j.skKey, bk.Name)
						bucket.Files[fk] = toDriveFileRecord(fk, j.skKey, bk.Name, j.folderID, bk)
					}
					if len(bucket.Files) > 0 {
						driveSkills[j.skKey] = bucket
					}

				case "source":
					for _, sf := range children {
						if sf.MimeType != drive.FolderMimeType || IsEmbeddedCoreSkill(sf.Name) || strings.HasPrefix(sf.Name, ".") || strings.EqualFold(sf.Name, customDepsDirName) {
							continue
						}
						skKey := skillKeyFor(j.sourceID, sf.Name)
						driveSkills[skKey] = &driveSkillBucket{
							SourceID:      j.sourceID,
							SkillName:     sf.Name,
							DriveFolderID: sf.ID,
							DriveURL:      drive.FolderURL(sf.ID),
							Files:         map[string]driveFileRecord{},
						}
						nextQueue = append(nextQueue, folderTask{
							folderID:  sf.ID,
							kind:      "skill",
							sourceID:  j.sourceID,
							agentType: j.agentType,
							skKey:     skKey,
						})
					}

				case "skill":
					bucket := driveSkills[j.skKey]
					if bucket == nil {
						return
					}
					for _, ch := range children {
						rel := ch.Name
						if j.relPrefix != "" {
							rel = j.relPrefix + "/" + ch.Name
						}
						if ch.MimeType == drive.FolderMimeType {
							if ShouldExclude(rel, true, j.agentType, cfg.IncludeEnv) {
								continue
							}
							nextQueue = append(nextQueue, folderTask{
								folderID:  ch.ID,
								kind:      "skill",
								sourceID:  j.sourceID,
								agentType: j.agentType,
								skKey:     j.skKey,
								relPrefix: rel,
							})
							continue
						}
						if ShouldExclude(rel, false, j.agentType, cfg.IncludeEnv) {
							continue
						}
						fk := fileKeyFor(j.skKey, rel)
						bucket.Files[fk] = toDriveFileRecord(fk, j.skKey, rel, j.folderID, ch)
					}

				case "depsRoot":
					for _, sf := range children {
						if sf.MimeType != drive.FolderMimeType {
							continue
						}
						id := strings.ToLower(strings.TrimSpace(sf.Name))
						driveDeps[id] = &driveCustomDepInfo{
							ID:            id,
							DriveFolderID: sf.ID,
							DriveURL:      drive.FolderURL(sf.ID),
							Files:         map[string]driveFileRecord{},
						}
						nextQueue = append(nextQueue, folderTask{
							folderID: sf.ID,
							kind:     "depDir",
							depID:    id,
						})
					}

				case "depDir":
					info := driveDeps[j.depID]
					if info == nil {
						return
					}
					for _, ch := range children {
						rel := ch.Name
						if j.relPrefix != "" {
							rel = j.relPrefix + "/" + ch.Name
						}
						if ch.MimeType == drive.FolderMimeType {
							nextQueue = append(nextQueue, folderTask{
								folderID:  ch.ID,
								kind:      "depDir",
								depID:     j.depID,
								relPrefix: rel,
							})
							continue
						}
						info.Files[strings.ToLower(rel)] = toDriveFileRecord(strings.ToLower(rel), "", rel, j.folderID, ch)
					}
				}
			}(job)
		}
		wg.Wait()
		queue = nextQueue
	}
}

func (m *Manager) getSkillPinLockedFromSnap(snap ledgerDoc, driveFolderID, skillKey string) FolderPin {
	norm := strings.ToLower(strings.TrimSpace(skillKey))
	if driveFolderID != "" {
		if p, ok := snap.SkillPins[pinStorageKey(driveFolderID, norm)]; ok && p != "" {
			return p
		}
	}
	if p, ok := snap.SkillPins[norm]; ok && p != "" {
		return p
	}
	return PinTwoWay
}

func computeSkillFolderStatus(pin FolderPin, e SkillEntry) FolderStatus {
	switch pin {
	case PinDriveOnly:
		return FolderDriveOnly
	case PinLocalOnly:
		return FolderLocalOnly
	default:
		if e.OutOfSyncCount > 0 {
			return FolderOutOfSync
		}
		return FolderSynced
	}
}

func walkLocalSkillFiles(skillDir, skKey, agentType string, includeEnv bool, out map[string]localFileRecord) error {
	return filepath.WalkDir(skillDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if path == skillDir {
			return nil
		}
		if IsSymlinkOrJunction(path) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(skillDir, path)
		if err != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if d.IsDir() {
			if ShouldExclude(relSlash, true, agentType, includeEnv) {
				return filepath.SkipDir
			}
			return nil
		}
		if ShouldExclude(relSlash, false, agentType, includeEnv) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		fKey := fileKeyFor(skKey, relSlash)
		out[fKey] = localFileRecord{
			Key:       fKey,
			SkillKey:  skKey,
			RelPath:   relSlash,
			FileName:  d.Name(),
			LocalPath: path,
			SizeBytes: info.Size(),
			ModUnix:   info.ModTime().Unix(),
		}
		return nil
	})
}

func walkDriveDepTree(ctx context.Context, cli drive.Client, folderID, prefix string, out map[string]driveFileRecord) error {
	children, err := cli.ListChildren(ctx, folderID)
	if err != nil {
		return err
	}
	for _, ch := range children {
		rel := ch.Name
		if prefix != "" {
			rel = prefix + "/" + ch.Name
		}
		if ch.MimeType == drive.FolderMimeType {
			_ = walkDriveDepTree(ctx, cli, ch.ID, rel, out)
			continue
		}
		out[strings.ToLower(rel)] = toDriveFileRecord(strings.ToLower(rel), "", rel, folderID, ch)
	}
	return nil
}

func toDriveFileRecord(key, skKey, relPath, parentFolderID string, item drive.Item) driveFileRecord {
	var modUnix int64
	if item.ModifiedTime != "" {
		if t, err := time.Parse(time.RFC3339, item.ModifiedTime); err == nil {
			modUnix = t.Unix()
		}
	}
	isDoc := strings.HasPrefix(item.MimeType, googleAppsPrefix) && item.MimeType != drive.FolderMimeType && item.MimeType != googleShortcutMime
	return driveFileRecord{
		Key:           key,
		SkillKey:      skKey,
		RelPath:       relPath,
		FileName:      item.Name,
		DriveFolderID: parentFolderID,
		DriveFileID:   item.ID,
		DriveURL:      item.WebViewLink,
		MimeType:      item.MimeType,
		SizeBytes:     item.SizeBytes,
		ModUnix:       modUnix,
		IsGoogleDoc:   isDoc,
	}
}

func reconcileSkillFile(fk, skKey string, lf *localFileRecord, df *driveFileRecord, ledger ledgerDoc) SkillFileItem {
	var relPath, fileName string
	if lf != nil {
		relPath = lf.RelPath
		fileName = lf.FileName
	} else if df != nil {
		relPath = df.RelPath
		fileName = df.FileName
	}
	pKind, mType := PreviewKindForPath(fileName)
	item := SkillFileItem{
		Key:         fk,
		SkillKey:    skKey,
		RelPath:     relPath,
		FileName:    fileName,
		PreviewKind: pKind,
		MimeType:    mType,
	}
	if lf != nil {
		item.LocalExists = true
		item.LocalPath = lf.LocalPath
		item.LocalSizeBytes = lf.SizeBytes
		item.SizeBytes = lf.SizeBytes
		item.ModifiedUnix = lf.ModUnix
	}
	if df != nil {
		item.DriveExists = true
		item.DriveFolderID = df.DriveFolderID
		item.DriveFileID = df.DriveFileID
		item.DriveURL = df.DriveURL
		item.DriveSizeBytes = df.SizeBytes
		if item.SizeBytes == 0 {
			item.SizeBytes = df.SizeBytes
		}
		if df.ModUnix > item.ModifiedUnix {
			item.ModifiedUnix = df.ModUnix
		}
	}
	if item.ModifiedUnix > 0 {
		item.ModifiedAt = time.Unix(item.ModifiedUnix, 0).Format("2006-01-02 15:04")
	}

	if df != nil && df.IsGoogleDoc {
		item.Status = StatusGoogleDoc
		return item
	}

	led, hasLed := ledger.Entries[fk]
	if hasLed {
		item.SyncedAt = led.SyncedAt
	}

	switch {
	case lf != nil && df == nil:
		item.Status = StatusLocalOnly
	case lf == nil && df != nil:
		item.Status = StatusDriveOnly
	case lf != nil && df != nil:
		if hasLed && led.DriveFileID == df.DriveFileID {
			localChanged := lf.SizeBytes != led.LocalSizeBytes || abs64(lf.ModUnix-led.LocalModUnix) > 2
			driveChanged := df.SizeBytes != led.DriveSizeBytes || abs64(df.ModUnix-led.DriveModUnix) > 2
			switch {
			case !localChanged && !driveChanged:
				item.Status = StatusSynced
			case localChanged && driveChanged:
				item.Status = StatusConflict
			default:
				item.Status = StatusModified
			}
		} else if lf.SizeBytes == df.SizeBytes {
			item.Status = StatusSynced
		} else {
			item.Status = StatusConflict
		}
	}
	return item
}

func (m *Manager) buildCustomDepState(
	depID string,
	rec CustomDepRecord,
	dInfo *driveCustomDepInfo,
	ledger ledgerDoc,
	includeEnv bool,
) CustomDependency {
	name := rec.Name
	if name == "" {
		name = depID
	}
	kind := rec.Kind
	if kind == "" {
		kind = "file"
	}
	cd := CustomDependency{
		ID:            depID,
		Name:          name,
		LocalPath:     rec.LocalPath,
		DriveRelPath:  customDepsDirName + "/" + depID,
		Kind:          kind,
		RestoreTarget: rec.RestoreTarget,
		Notes:         rec.Notes,
		SkillKeys:     append([]string{}, rec.SkillKeys...),
	}
	if cd.RestoreTarget == "" {
		cd.RestoreTarget = rec.LocalPath
	}

	localFiles := map[string]localFileRecord{}
	if rec.LocalPath != "" {
		if st, err := os.Stat(rec.LocalPath); err == nil {
			cd.LocalExists = true
			if st.IsDir() {
				cd.Kind = "dir"
				_ = filepath.WalkDir(rec.LocalPath, func(p string, d fs.DirEntry, wErr error) error {
					if wErr != nil || d.IsDir() || IsSymlinkOrJunction(p) {
						return nil
					}
					rel, rErr := filepath.Rel(rec.LocalPath, p)
					if rErr != nil {
						return nil
					}
					relSlash := filepath.ToSlash(rel)
					if ShouldExclude(relSlash, false, "custom", includeEnv) {
						return nil
					}
					info, iErr := d.Info()
					if iErr != nil {
						return nil
					}
					localFiles[strings.ToLower(relSlash)] = localFileRecord{
						RelPath:   relSlash,
						FileName:  d.Name(),
						LocalPath: p,
						SizeBytes: info.Size(),
						ModUnix:   info.ModTime().Unix(),
					}
					cd.LocalBytes += info.Size()
					return nil
				})
			} else {
				cd.Kind = "file"
				cd.LocalBytes = st.Size()
				fname := filepath.Base(rec.LocalPath)
				localFiles[strings.ToLower(fname)] = localFileRecord{
					RelPath:   fname,
					FileName:  fname,
					LocalPath: rec.LocalPath,
					SizeBytes: st.Size(),
					ModUnix:   st.ModTime().Unix(),
				}
			}
		}
	}

	if dInfo != nil && len(dInfo.Files) > 0 {
		cd.DriveExists = true
		cd.DriveFolderID = dInfo.DriveFolderID
		cd.DriveURL = dInfo.DriveURL
		for _, df := range dInfo.Files {
			cd.DriveBytes += df.SizeBytes
		}
	}

	allRels := map[string]bool{}
	for k := range localFiles {
		allRels[k] = true
	}
	if dInfo != nil {
		for k := range dInfo.Files {
			allRels[k] = true
		}
	}
	cd.FileCount = len(allRels)

	switch {
	case cd.LocalExists && !cd.DriveExists:
		cd.Status = StatusLocalOnly
	case !cd.LocalExists && cd.DriveExists:
		cd.Status = StatusDriveOnly
	case !cd.LocalExists && !cd.DriveExists:
		cd.Status = StatusConflict
	default:
		allSynced := true
		for relKey := range allRels {
			lf, hasL := localFiles[relKey]
			var df driveFileRecord
			var hasD bool
			if dInfo != nil {
				df, hasD = dInfo.Files[relKey]
			}
			if hasL != hasD {
				allSynced = false
				break
			}
			lKey := customDepLedgerKey(depID, relKey)
			if led, ok := ledger.Entries[lKey]; ok && led.DriveFileID == df.DriveFileID {
				if lf.SizeBytes != led.LocalSizeBytes || df.SizeBytes != led.DriveSizeBytes {
					allSynced = false
					break
				}
			} else if lf.SizeBytes != df.SizeBytes {
				allSynced = false
				break
			}
		}
		if allSynced {
			cd.Status = StatusSynced
		} else {
			cd.Status = StatusModified
		}
	}
	return cd
}

func (m *Manager) mergeRemoteManifest(ctx context.Context, cli drive.Client, topChildren []drive.Item) {
	for _, ch := range topChildren {
		if ch.MimeType == drive.FolderMimeType || !strings.EqualFold(ch.Name, manifestFileName) {
			continue
		}
		m.mu.Lock()
		sameManifest := m.remoteManifestMod != "" && m.remoteManifestMod == ch.ID+"::"+ch.ModifiedTime
		m.mu.Unlock()
		if sameManifest {
			return
		}
		raw, err := cli.ReadFile(ctx, ch.ID)
		if err != nil {
			return
		}
		var remote manifestDoc
		if json.Unmarshal(raw, &remote) != nil {
			return
		}
		m.mu.Lock()
		m.remoteManifestMod = ch.ID + "::" + ch.ModifiedTime
		changed := false
		for k, rs := range remote.Skills {
			cur, ok := m.manifest.Skills[k]
			if !ok || (rs.AnalyzedAt != "" && rs.AnalyzedAt > cur.AnalyzedAt) {
				m.manifest.Skills[k] = rs
				changed = true
			}
		}
		for id, rd := range remote.CustomDeps {
			cur, ok := m.manifest.CustomDeps[id]
			if !ok {
				// Preserve remote definition cleanly without assuming Drive local path already exists.
				m.manifest.CustomDeps[id] = rd
				changed = true
			} else if len(rd.SkillKeys) > 0 {
				set := map[string]bool{}
				for _, s := range cur.SkillKeys {
					set[s] = true
				}
				before := len(set)
				for _, s := range rd.SkillKeys {
					set[s] = true
				}
				if len(set) > before {
					merged := make([]string, 0, len(set))
					for s := range set {
						merged = append(merged, s)
					}
					sort.Strings(merged)
					cur.SkillKeys = merged
					m.manifest.CustomDeps[id] = cur
					changed = true
				}
			}
		}
		if changed {
			_ = m.saveManifestLocked()
		}
		m.mu.Unlock()
		return
	}
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
