package assets

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"short-flow/internal/drive"
	"short-flow/internal/sync2way"
	"short-flow/internal/tasks"
	"strings"
	"time"
)

// PushLocal uploads missing/modified local assets (selected keys or all eligible items) to Google Drive.
func (m *Manager) PushLocal(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	itemKeys []string,
	resolutions map[string]ConflictResolution,
	onState func(ScanState),
) (ActionResult, error) {
	if err := validateLiveConfig(cli, cfg); err != nil {
		return ActionResult{}, err
	}
	live := m.ScanWithDrive(ctx, cli, cfg)
	if !live.DriveScanned {
		return ActionResult{State: live}, errors.New(live.ScanError)
	}

	selected := keySet(itemKeys)
	type queueEntry struct {
		item   AssetItem
		effPin FolderPin
	}
	var queue []queueEntry
	var warnings []string

	for _, grp := range allGroups(live) {
		for _, it := range grp.Items {
			if len(selected) > 0 && !selected[it.Key] {
				continue
			}
			if it.IsActiveWriter {
				if len(selected) > 0 || it.LocalExists {
					warnings = append(warnings, fmt.Sprintf("%s is currently locked — skipped", it.FileName))
				}
				continue
			}
			if !it.CanUpload {
				continue
			}
			queue = append(queue, queueEntry{item: it, effPin: grp.EffectivePin})
		}
	}

	if len(queue) == 0 {
		return ActionResult{State: live, Warnings: warnings}, nil
	}

	var totalBytes int64
	for _, q := range queue {
		totalBytes += q.item.LocalSizeBytes
	}

	taskID, taskCtx := m.startTask(ctx, tasks.KindUpload, fmt.Sprintf("Pushing local assets (%d files)", len(queue)))
	driveFolders := map[string]string{"": cfg.DriveFolderID}
	remoteChildren := map[string][]drive.Item{}
	var conflicts []ConflictItem
	var doneBytes int64

	for idx, q := range queue {
		if taskCtx.Err() != nil {
			m.failTask(taskID, taskCtx.Err())
			return ActionResult{State: m.ScanWithDrive(ctx, cli, cfg), Warnings: warnings}, taskCtx.Err()
		}
		mode := ConflictAsk
		if resolutions != nil {
			if r, ok := resolutions[q.item.Key]; ok {
				mode = r
			}
		}
		conflict, warn, err := m.uploadOneAsset(
			taskCtx, cli, cfg, q.item, q.effPin, mode, driveFolders, remoteChildren,
			func(cur int64) {
				if m.tracker != nil && taskID != "" {
					pct := sync2way.CalcPct(doneBytes+cur, totalBytes)
					m.tracker.UpdateProgress(taskID, pct, fmt.Sprintf("[%d/%d] %s", idx+1, len(queue), q.item.FileName))
				}
			},
		)
		if err != nil {
			m.failTask(taskID, err)
			return ActionResult{State: m.ScanWithDrive(ctx, cli, cfg), Warnings: warnings}, err
		}
		if warn != "" {
			warnings = append(warnings, warn)
		}
		if conflict != nil {
			conflicts = append(conflicts, *conflict)
		} else {
			doneBytes += q.item.LocalSizeBytes
		}
	}

	finalState := m.ScanWithDrive(ctx, cli, cfg)
	if m.tracker != nil && taskID != "" {
		m.tracker.Complete(taskID, fmt.Sprintf("Pushed assets (%d synced)", finalState.SyncedCount))
	}
	if onState != nil {
		onState(finalState)
	}
	res := ActionResult{State: finalState, Warnings: warnings, Conflicts: conflicts}
	if len(conflicts) > 0 {
		res.NeedsConfirm = true
		res.ConfirmReason = "drive_collision"
		res.Message = fmt.Sprintf("%d file(s) already exist on Drive with a different size", len(conflicts))
	}
	return res, nil
}

// PullDrive downloads missing or updated Drive assets locally (selected keys or all eligible Drive files).
func (m *Manager) PullDrive(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	confirmOverwrite bool,
	itemKeys []string,
	onState func(ScanState),
) (ActionResult, error) {
	if err := validateLiveConfig(cli, cfg); err != nil {
		return ActionResult{}, err
	}
	live := m.ScanWithDrive(ctx, cli, cfg)
	if !live.DriveScanned {
		return ActionResult{State: live}, errors.New(live.ScanError)
	}

	selected := keySet(itemKeys)
	var targets []AssetItem
	var warnings []string
	overwriteCount := 0

	for _, grp := range allGroups(live) {
		for _, it := range grp.Items {
			if len(selected) > 0 && !selected[it.Key] {
				continue
			}
			if it.IsGoogleDoc {
				if len(selected) > 0 {
					warnings = append(warnings, fmt.Sprintf("%s is a Google Doc — open in browser instead", it.FileName))
				}
				continue
			}
			if !it.DriveExists || it.DriveFileID == "" {
				continue
			}
			if len(selected) == 0 && !it.CanDownload {
				continue
			}
			if it.LocalExists && len(selected) == 0 && it.Status == StatusSynced {
				continue
			}
			if it.IsActiveWriter {
				warnings = append(warnings, fmt.Sprintf("%s is currently locked — skipped", it.FileName))
				continue
			}
			targets = append(targets, it)
			if it.LocalExists {
				overwriteCount++
			}
		}
	}

	if len(targets) == 0 {
		return ActionResult{State: live, Warnings: warnings}, nil
	}
	if overwriteCount > 0 && !confirmOverwrite {
		return ActionResult{
			State:         live,
			NeedsConfirm:  true,
			ConfirmReason: "overwrite_local",
			Message:       fmt.Sprintf("%d asset(s) already exist locally. Move existing local copies to Windows Recycle Bin and download the Drive version (Source of Truth)?", overwriteCount),
		}, nil
	}

	taskID, taskCtx := m.startTask(ctx, tasks.KindCache, fmt.Sprintf("Pulling assets from Drive (%d files)", len(targets)))
	for idx, it := range targets {
		if taskCtx.Err() != nil {
			m.failTask(taskID, taskCtx.Err())
			return ActionResult{State: m.ScanWithDrive(ctx, cli, cfg), Warnings: warnings}, taskCtx.Err()
		}
		if m.tracker != nil && taskID != "" {
			m.tracker.UpdateProgress(taskID, sync2way.CalcPct(int64(idx), int64(len(targets))), fmt.Sprintf("[%d/%d] %s", idx+1, len(targets), it.FileName))
		}
		if err := m.downloadOneAsset(taskCtx, cli, cfg, it); err != nil {
			m.failTask(taskID, err)
			return ActionResult{State: m.ScanWithDrive(ctx, cli, cfg), Warnings: warnings}, err
		}
	}

	finalState := m.ScanWithDrive(ctx, cli, cfg)
	if m.tracker != nil && taskID != "" {
		m.tracker.Complete(taskID, fmt.Sprintf("Pulled %d asset(s) from Drive", len(targets)))
	}
	if onState != nil {
		onState(finalState)
	}
	return ActionResult{State: finalState, Warnings: warnings}, nil
}

// CreateCategoryFolder creates a nested local category folder and corresponding Drive folder when connected.
func (m *Manager) CreateCategoryFolder(ctx context.Context, cli drive.Client, cfg Config, rawRelPath string) (ScanState, error) {
	if strings.TrimSpace(cfg.LocalDir) == "" && strings.TrimSpace(cfg.DriveFolderID) == "" {
		return ScanState{}, errors.New("configure local or Google Drive assets folder first")
	}
	cleanRel, err := sync2way.ValidateCategoryRelPath(rawRelPath)
	if err != nil {
		return ScanState{}, err
	}
	if strings.TrimSpace(cfg.LocalDir) != "" {
		localPath := filepath.Join(filepath.Clean(cfg.LocalDir), filepath.FromSlash(cleanRel))
		if err := os.MkdirAll(localPath, 0o755); err != nil {
			return ScanState{}, fmt.Errorf("create local category %q: %w", cleanRel, err)
		}
	}
	if cli != nil && strings.TrimSpace(cfg.DriveFolderID) != "" {
		cacheMap := map[string]string{"": cfg.DriveFolderID}
		if _, err := ensureDriveFolderPath(ctx, cli, cfg.DriveFolderID, cleanRel, cacheMap); err != nil {
			return m.ScanWithDrive(ctx, cli, cfg), fmt.Errorf("create Drive category %q: %w", cleanRel, err)
		}
	}
	return m.ScanWithDrive(ctx, cli, cfg), nil
}

// MoveItemsToCategory moves selected items from drafts, root, or any folder into targetRelDir cleanly across Local and Drive.
func (m *Manager) MoveItemsToCategory(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	itemKeys []string,
	rawTargetRelDir string,
	conflictMode ConflictResolution,
	syncAfterMove bool,
	onState func(ScanState),
) (ActionResult, error) {
	if len(itemKeys) == 0 {
		return ActionResult{State: m.ScanWithDrive(ctx, cli, cfg)}, nil
	}
	cleanTarget, err := validateMoveTargetPath(rawTargetRelDir)
	if err != nil {
		return ActionResult{}, err
	}

	live := m.ScanWithDrive(ctx, cli, cfg)
	if !live.DriveScanned && cli != nil && strings.TrimSpace(cfg.DriveFolderID) != "" {
		return ActionResult{State: live}, errors.New(live.ScanError)
	}

	var targets []AssetItem
	var warnings []string
	needDrive := syncAfterMove

	for _, key := range itemKeys {
		_, it, ok := findAssetInState(live, key)
		if !ok {
			warnings = append(warnings, fmt.Sprintf("%q no longer exists", key))
			continue
		}
		if it.IsGoogleDoc {
			warnings = append(warnings, fmt.Sprintf("%s is a Google Doc — move inside Google Drive", it.FileName))
			continue
		}
		if it.IsActiveWriter {
			warnings = append(warnings, fmt.Sprintf("%s is currently locked — skipped", it.FileName))
			continue
		}
		if strings.EqualFold(it.RelDir, cleanTarget) {
			continue
		}
		if it.DriveExists {
			needDrive = true
		}
		targets = append(targets, it)
	}

	if len(targets) == 0 {
		return ActionResult{State: live, Warnings: warnings}, nil
	}
	if needDrive && (cli == nil || strings.TrimSpace(cfg.DriveFolderID) == "") {
		return ActionResult{State: live}, errors.New("connect and map a Google Drive Assets folder first")
	}

	driveFolders := map[string]string{"": cfg.DriveFolderID}
	var destDriveFolderID string
	var destDriveChildren []drive.Item

	if cli != nil && strings.TrimSpace(cfg.DriveFolderID) != "" {
		var err error
		destDriveFolderID, err = ensureDriveFolderPath(ctx, cli, cfg.DriveFolderID, cleanTarget, driveFolders)
		if err != nil {
			return ActionResult{State: live}, err
		}
		destDriveChildren, err = cli.ListChildren(ctx, destDriveFolderID)
		if err != nil {
			return ActionResult{State: live}, fmt.Errorf("inspect target Drive folder %q: %w", cleanTarget, err)
		}
	}

	destLocalDir := ""
	if strings.TrimSpace(cfg.LocalDir) != "" {
		destLocalDir = filepath.Join(filepath.Clean(cfg.LocalDir), filepath.FromSlash(cleanTarget))
		if err := os.MkdirAll(destLocalDir, 0o755); err != nil {
			return ActionResult{State: live}, fmt.Errorf("create destination folder %s: %w", destLocalDir, err)
		}
	}

	var conflicts []ConflictItem
	for _, it := range targets {
		destName := it.FileName
		var existingLocalPath string
		if destLocalDir != "" {
			cand := filepath.Join(destLocalDir, destName)
			if _, sErr := os.Stat(cand); sErr == nil {
				existingLocalPath = cand
			}
		}
		var existingDrive *drive.Item
		for i := range destDriveChildren {
			c := destDriveChildren[i]
			if c.MimeType != drive.FolderMimeType && strings.EqualFold(c.Name, destName) {
				existingDrive = &c
				break
			}
		}

		if existingLocalPath != "" || existingDrive != nil {
			switch conflictMode {
			case ConflictSkip:
				continue
			case ConflictAsk:
				var driveSz int64
				var driveID string
				if existingDrive != nil {
					driveSz = existingDrive.SizeBytes
					driveID = existingDrive.ID
				}
				conflicts = append(conflicts, ConflictItem{
					Key:            it.Key,
					RelDir:         cleanTarget,
					FileName:       it.FileName,
					LocalSizeBytes: it.LocalSizeBytes,
					DriveSizeBytes: driveSz,
					DriveFileID:    driveID,
					Reason:         fmt.Sprintf("%s already contains %q", cleanTarget, it.FileName),
				})
				continue
			case ConflictReplace:
				if existingLocalPath != "" {
					if rErr := m.trashFilePath(existingLocalPath); rErr != nil {
						return ActionResult{State: m.ScanWithDrive(ctx, cli, cfg), Warnings: warnings}, rErr
					}
				}
				if existingDrive != nil && cli != nil {
					if tErr := cli.TrashFile(ctx, existingDrive.ID); tErr != nil {
						return ActionResult{State: m.ScanWithDrive(ctx, cli, cfg), Warnings: warnings}, tErr
					}
					destDriveChildren = removeRemoteChild(destDriveChildren, existingDrive.ID)
				}
			case ConflictKeepBoth:
				destName = sync2way.NextAvailableNameBoth(destLocalDir, destDriveChildren, it.FileName)
			}
		}

		// Perform atomic move across Local and Drive (rolling back Local if Drive fails).
		oldLocal := it.LocalPath
		newLocal := ""
		movedLocal := false
		if it.LocalExists && destLocalDir != "" {
			newLocal = filepath.Join(destLocalDir, destName)
			if err := os.Rename(oldLocal, newLocal); err != nil {
				return ActionResult{State: m.ScanWithDrive(ctx, cli, cfg), Warnings: warnings}, fmt.Errorf("move local %s failed: %w", it.FileName, err)
			}
			movedLocal = true
		}

		movedDriveID := it.DriveFileID
		if it.DriveExists && cli != nil && it.DriveFileID != "" {
			updated, dErr := cli.MoveFile(ctx, it.DriveFileID, it.DriveFolderID, destDriveFolderID, destName)
			if dErr != nil {
				if movedLocal {
					_ = os.Rename(newLocal, oldLocal)
				}
				return ActionResult{State: m.ScanWithDrive(ctx, cli, cfg), Warnings: warnings}, fmt.Errorf("Drive move failed (local rolled back): %w", dErr)
			}
			movedDriveID = updated.ID
			destDriveChildren = appendOrReplaceRemoteChild(destDriveChildren, updated)
		}

		normDest := strings.ToLower(cleanTarget)
		newKey := normalizeAssetKey(normDest, destName)
		m.mu.Lock()
		if ent, ok := m.ledger.Entries[it.Key]; ok {
			delete(m.ledger.Entries, it.Key)
			ent.Key = newKey
			ent.RelDir = cleanTarget
			ent.FileName = destName
			if destDriveFolderID != "" {
				ent.DriveFolderID = destDriveFolderID
			}
			if movedDriveID != "" {
				ent.DriveFileID = movedDriveID
			}
			m.ledger.Entries[newKey] = ent
			_ = m.saveLedgerLocked()
		}
		m.mu.Unlock()

		// Optional mirror sync after moving (push local-only or pull drive-only into destination).
		if syncAfterMove && cli != nil && strings.TrimSpace(cfg.DriveFolderID) != "" {
			movedItem := it
			movedItem.Key = newKey
			movedItem.RelDir = cleanTarget
			movedItem.FileName = destName
			if newLocal != "" {
				movedItem.LocalPath = newLocal
			}
			movedItem.DriveFolderID = destDriveFolderID
			movedItem.DriveFileID = movedDriveID

			destPin := PinNone
			if grp, ok := findFolderInState(live, cleanTarget); ok {
				destPin = grp.EffectivePin
			}
			if movedItem.LocalExists && !movedItem.DriveExists && destPin != PinLocalOnly {
				remoteMap := map[string][]drive.Item{cleanTarget: destDriveChildren}
				_, _, _ = m.uploadOneAsset(ctx, cli, cfg, movedItem, destPin, ConflictKeepBoth, driveFolders, remoteMap, nil)
				destDriveChildren = remoteMap[cleanTarget]
			} else if movedItem.DriveExists && !movedItem.LocalExists && destLocalDir != "" && destPin != PinDriveOnly {
				_ = m.downloadOneAsset(ctx, cli, cfg, movedItem)
			}
		}
	}

	finalState := m.ScanWithDrive(ctx, cli, cfg)
	if onState != nil {
		onState(finalState)
	}
	res := ActionResult{State: finalState, Warnings: warnings, Conflicts: conflicts}
	if len(conflicts) > 0 {
		res.NeedsConfirm = true
		res.ConfirmReason = "drive_collision"
		res.Message = fmt.Sprintf("%d file(s) already exist in %q", len(conflicts), cleanTarget)
	}
	return res, nil
}

// RenameItem validates collisions on both Local & Drive (allowing Windows case-only renames) with automatic rollback.
func (m *Manager) RenameItem(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	itemKey string,
	rawNewName string,
	onState func(ScanState),
) (ActionResult, error) {
	live := m.ScanWithDrive(ctx, cli, cfg)
	if !live.DriveScanned && cli != nil && strings.TrimSpace(cfg.DriveFolderID) != "" {
		return ActionResult{State: live}, errors.New(live.ScanError)
	}
	_, item, ok := findAssetInState(live, itemKey)
	if !ok {
		return ActionResult{State: live}, fmt.Errorf("asset %q no longer exists", itemKey)
	}
	if item.IsActiveWriter {
		return ActionResult{State: live}, fmt.Errorf("%s is currently locked by another app", item.FileName)
	}
	if item.IsGoogleDoc {
		return ActionResult{State: live}, errors.New("rename native Google Docs directly in Google Drive")
	}
	if item.DriveExists && cli == nil {
		return ActionResult{State: live}, errors.New("connect Google Drive before renaming a Drive asset")
	}

	finalName, err := sync2way.ValidateFilename(item.FileName, rawNewName, true)
	if err != nil {
		return ActionResult{State: live}, err
	}
	if finalName == item.FileName {
		return ActionResult{State: live}, nil
	}

	newLocal := ""
	if item.LocalExists {
		if m.isPathBusy(item.LocalPath) {
			return ActionResult{State: live}, fmt.Errorf("%s is currently locked by another app", item.FileName)
		}
		newLocal = filepath.Join(filepath.Dir(item.LocalPath), finalName)
		if !strings.EqualFold(filepath.Base(item.LocalPath), finalName) {
			if _, err := os.Stat(newLocal); err == nil {
				return ActionResult{State: live}, fmt.Errorf("local file %q already exists in %s", finalName, item.RelDir)
			}
		}
	}

	if item.DriveExists && item.DriveFolderID != "" {
		children, err := cli.ListChildren(ctx, item.DriveFolderID)
		if err != nil {
			return ActionResult{State: live}, fmt.Errorf("verify Drive folder before rename: %w", err)
		}
		for _, c := range children {
			if c.MimeType != drive.FolderMimeType && c.ID != item.DriveFileID && strings.EqualFold(c.Name, finalName) {
				return ActionResult{State: live}, fmt.Errorf("Google Drive already has %q in %s", finalName, item.RelDir)
			}
		}
	}

	if item.LocalExists {
		if err := os.Rename(item.LocalPath, newLocal); err != nil {
			return ActionResult{State: live}, fmt.Errorf("local rename failed: %w", err)
		}
	}
	if item.DriveExists && item.DriveFileID != "" {
		if _, err := cli.MoveFile(ctx, item.DriveFileID, item.DriveFolderID, item.DriveFolderID, finalName); err != nil {
			if item.LocalExists {
				_ = os.Rename(newLocal, item.LocalPath)
			}
			return ActionResult{State: live}, fmt.Errorf("Drive rename failed (local rolled back): %w", err)
		}
	}

	newKey := normalizeAssetKey(strings.ToLower(item.RelDir), finalName)
	m.mu.Lock()
	if ent, exists := m.ledger.Entries[item.Key]; exists {
		delete(m.ledger.Entries, item.Key)
		ent.Key = newKey
		ent.FileName = finalName
		m.ledger.Entries[newKey] = ent
		_ = m.saveLedgerLocked()
	}
	m.mu.Unlock()

	finalState := m.ScanWithDrive(ctx, cli, cfg)
	if onState != nil {
		onState(finalState)
	}
	return ActionResult{State: finalState}, nil
}

// TrashItems moves selected asset(s) to Windows Recycle Bin and/or Google Drive Trash recoverably.
func (m *Manager) TrashItems(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	itemKeys []string,
	target TrashTarget,
	onState func(ScanState),
) (ActionResult, error) {
	if target != TrashLocal && target != TrashDrive && target != TrashBoth {
		return ActionResult{}, fmt.Errorf("invalid trash target %q", target)
	}
	live := m.ScanWithDrive(ctx, cli, cfg)
	if !live.DriveScanned && cli != nil && strings.TrimSpace(cfg.DriveFolderID) != "" {
		return ActionResult{State: live}, errors.New(live.ScanError)
	}

	var warnings []string
	doLocal := target == TrashLocal || target == TrashBoth
	doDrive := target == TrashDrive || target == TrashBoth

	for _, key := range itemKeys {
		_, item, ok := findAssetInState(live, key)
		if !ok {
			warnings = append(warnings, fmt.Sprintf("%q no longer exists", key))
			continue
		}
		if item.IsActiveWriter {
			warnings = append(warnings, fmt.Sprintf("%s is currently locked — skipped", item.FileName))
			continue
		}
		if doLocal && !item.LocalExists && len(itemKeys) == 1 {
			return ActionResult{State: live}, fmt.Errorf("%s does not exist locally", item.FileName)
		}
		if doDrive && (!item.DriveExists || item.DriveFileID == "") && len(itemKeys) == 1 {
			return ActionResult{State: live}, fmt.Errorf("%s does not exist on Google Drive", item.FileName)
		}
		if doLocal && item.LocalExists {
			if m.isPathBusy(item.LocalPath) {
				warnings = append(warnings, fmt.Sprintf("%s became locked — skipped", item.FileName))
				continue
			}
			if err := m.trashFilePath(item.LocalPath); err != nil {
				warnings = append(warnings, fmt.Sprintf("%s local trash failed: %v", item.FileName, err))
				continue
			}
		}
		if doDrive && item.DriveExists && item.DriveFileID != "" {
			if cli == nil {
				return ActionResult{State: live}, errors.New("connect Google Drive before trashing Drive assets")
			}
			if err := cli.TrashFile(ctx, item.DriveFileID); err != nil {
				warnings = append(warnings, fmt.Sprintf("%s Drive trash failed: %v", item.FileName, err))
				continue
			}
		}
		m.mu.Lock()
		delete(m.ledger.Entries, item.Key)
		_ = m.saveLedgerLocked()
		m.mu.Unlock()
	}

	finalState := m.ScanWithDrive(ctx, cli, cfg)
	if onState != nil {
		onState(finalState)
	}
	return ActionResult{State: finalState, Warnings: warnings}, nil
}

// SetFolderPin configures a category folder's sync mode ("", "drive_only", "local_only") cascading to nested children.
func (m *Manager) SetFolderPin(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	relPath string,
	pin FolderPin,
	confirm bool,
	onState func(ScanState),
) (ActionResult, error) {
	if pin != PinNone && pin != PinTwoWay && pin != PinDriveOnly && pin != PinLocalOnly {
		return ActionResult{}, fmt.Errorf("invalid folder pin %q", pin)
	}
	norm := strings.ToLower(strings.Trim(strings.ReplaceAll(strings.TrimSpace(relPath), `\`, `/`), "/"))
	if norm == "" || isDraftsDir(norm) {
		return ActionResult{}, errors.New("Drafts and Root cannot be pinned single-sided")
	}

	live := m.ScanWithDrive(ctx, cli, cfg)
	if !confirm {
		if grp, ok := findFolderInState(live, relPath); ok {
			if pin == PinDriveOnly {
				unbacked := grp.LocalOnlyCount + grp.ModifiedCount + grp.ConflictCount + grp.ActiveCount
				if unbacked > 0 {
					return ActionResult{
						State:         live,
						NeedsConfirm:  true,
						ConfirmReason: "pin_drive_only_unbacked",
						Message:       fmt.Sprintf("Category %q still has %d unuploaded/modified local asset(s). Marking Drive Only silences alerts (including subfolders). Continue?", grp.RelPath, unbacked),
					}, nil
				}
			}
			if pin == PinLocalOnly && grp.DriveOnlyCount > 0 {
				return ActionResult{
					State:         live,
					NeedsConfirm:  true,
					ConfirmReason: "pin_local_only_remote",
					Message:       fmt.Sprintf("Category %q has %d Drive-only asset(s) missing locally. Marking Local Only collapses it and hides upload controls until unmarked. Continue?", grp.RelPath, grp.DriveOnlyCount),
				}, nil
			}
		}
	}

	m.mu.Lock()
	if m.ledger.FolderPins == nil {
		m.ledger.FolderPins = map[string]FolderPin{}
	}
	k := sync2way.PinKey(cfg.DriveFolderID, norm)
	if pin == PinNone || pin == PinTwoWay {
		parentNorm := ""
		if idx := strings.LastIndex(norm, "/"); idx > 0 {
			parentNorm = norm[:idx]
		}
		ancPin, _ := resolveCascadingPin(parentNorm, m.ledger.FolderPins, cfg.DriveFolderID, map[string]string{})
		if ancPin != PinNone {
			m.ledger.FolderPins[k] = PinTwoWay
		} else {
			delete(m.ledger.FolderPins, k)
		}
	} else {
		m.ledger.FolderPins[k] = pin
	}
	// Clean up any PinTwoWay child overrides whose ancestors no longer pin anything.
	prefix := strings.TrimSpace(cfg.DriveFolderID) + "::"
	for pk, pv := range m.ledger.FolderPins {
		if pv != PinTwoWay || !strings.HasPrefix(pk, prefix) {
			continue
		}
		childNorm := strings.TrimPrefix(pk, prefix)
		pNorm := ""
		if idx := strings.LastIndex(childNorm, "/"); idx > 0 {
			pNorm = childNorm[:idx]
		}
		anc, _ := resolveCascadingPin(pNorm, m.ledger.FolderPins, cfg.DriveFolderID, map[string]string{})
		if anc == PinNone {
			delete(m.ledger.FolderPins, pk)
		}
	}
	err := m.saveLedgerLocked()
	m.mu.Unlock()
	if err != nil {
		return ActionResult{}, err
	}

	finalState := m.ScanWithDrive(ctx, cli, cfg)
	if onState != nil {
		onState(finalState)
	}
	return ActionResult{State: finalState}, nil
}

// FreeUpSyncedLocal moves verified-synced local asset copies to Windows Recycle Bin while preserving Drive copies.
// Global calls (relPath == "") automatically skip Drafts/Root and Local Only pinned category trees.
func (m *Manager) FreeUpSyncedLocal(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	relPath string,
	autoPinDriveOnly bool,
	onState func(ScanState),
) (FreeUpResult, error) {
	if err := validateLiveConfig(cli, cfg); err != nil {
		return FreeUpResult{}, err
	}
	live := m.ScanWithDrive(ctx, cli, cfg)
	if !live.DriveScanned {
		return FreeUpResult{State: live}, errors.New(live.ScanError)
	}

	targetNorm := strings.ToLower(strings.Trim(strings.ReplaceAll(strings.TrimSpace(relPath), `\`, `/`), "/"))
	var targets []AssetItem
	groupPins := map[string]FolderPin{}

	for _, grp := range live.Folders {
		norm := strings.ToLower(grp.RelPath)
		if targetNorm != "" && norm != targetNorm {
			continue
		}
		if grp.EffectivePin == PinLocalOnly {
			if targetNorm != "" {
				return FreeUpResult{State: live}, fmt.Errorf("folder %q is Local Only — unpin it first", grp.RelPath)
			}
			continue
		}
		groupPins[norm] = grp.EffectivePin
		for _, it := range grp.Items {
			if it.Status == StatusSynced && it.LocalExists && it.DriveExists && !it.IsActiveWriter && !it.IsGoogleDoc {
				targets = append(targets, it)
			}
		}
	}

	var res FreeUpResult
	if len(targets) == 0 {
		res.State = live
		return res, nil
	}

	taskID, taskCtx := m.startTask(ctx, tasks.KindCache, fmt.Sprintf("Freeing local asset space (%d files)", len(targets)))
	freedFolders := map[string]string{}

	for idx, it := range targets {
		if m.tracker != nil && taskID != "" {
			m.tracker.UpdateProgress(taskID, sync2way.CalcPct(int64(idx), int64(len(targets))), fmt.Sprintf("[%d/%d] Recycling %s", idx+1, len(targets), it.FileName))
		}
		if reason, ok := m.verifySyncedPairMatch(taskCtx, cli, it); !ok {
			res.Warnings = append(res.Warnings, reason)
			continue
		}
		if err := m.trashFilePath(it.LocalPath); err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: %v", it.FileName, err))
			continue
		}
		m.mu.Lock()
		delete(m.ledger.Entries, it.Key)
		_ = m.saveLedgerLocked()
		m.mu.Unlock()
		res.FreedCount++
		res.FreedBytes += it.LocalSizeBytes
		freedFolders[strings.ToLower(it.RelDir)] = it.RelDir
	}

	if autoPinDriveOnly && len(freedFolders) > 0 {
		m.mu.Lock()
		if m.ledger.FolderPins == nil {
			m.ledger.FolderPins = map[string]FolderPin{}
		}
		for norm, disp := range freedFolders {
			if groupPins[norm] == PinNone {
				m.ledger.FolderPins[sync2way.PinKey(cfg.DriveFolderID, norm)] = PinDriveOnly
				res.PinnedPaths = append(res.PinnedPaths, disp)
			}
		}
		_ = m.saveLedgerLocked()
		m.mu.Unlock()
	}

	finalState := m.ScanWithDrive(ctx, cli, cfg)
	if m.tracker != nil && taskID != "" {
		m.tracker.Complete(taskID, fmt.Sprintf("Freed %s (%d asset(s)) to Recycle Bin", sync2way.FormatBytesShort(res.FreedBytes), res.FreedCount))
	}
	res.State = finalState
	if onState != nil {
		onState(finalState)
	}
	return res, nil
}

// TrashSyncedDrive moves verified-synced Drive copies inside one category folder to Google Drive Trash.
func (m *Manager) TrashSyncedDrive(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	relPath string,
	autoPinLocalOnly bool,
	onState func(ScanState),
) (FreeUpResult, error) {
	if err := validateLiveConfig(cli, cfg); err != nil {
		return FreeUpResult{}, err
	}
	live := m.ScanWithDrive(ctx, cli, cfg)
	if !live.DriveScanned {
		return FreeUpResult{State: live}, errors.New(live.ScanError)
	}
	grp, ok := findFolderInState(live, relPath)
	if !ok {
		return FreeUpResult{State: live}, fmt.Errorf("folder %q not found", relPath)
	}
	if grp.EffectivePin == PinDriveOnly {
		return FreeUpResult{State: live}, fmt.Errorf("folder %q is Drive Only — unpin it first", grp.RelPath)
	}

	var targets []AssetItem
	for _, it := range grp.Items {
		if it.Status == StatusSynced && it.LocalExists && it.DriveExists && !it.IsActiveWriter && !it.IsGoogleDoc {
			targets = append(targets, it)
		}
	}
	var res FreeUpResult
	if len(targets) == 0 {
		res.State = live
		return res, nil
	}

	taskID, taskCtx := m.startTask(ctx, tasks.KindCache, fmt.Sprintf("Trashing Drive asset copies in %s (%d)", grp.RelPath, len(targets)))
	for idx, it := range targets {
		if m.tracker != nil && taskID != "" {
			m.tracker.UpdateProgress(taskID, sync2way.CalcPct(int64(idx), int64(len(targets))), fmt.Sprintf("[%d/%d] Trashing %s on Drive", idx+1, len(targets), it.FileName))
		}
		if reason, ok := m.verifySyncedPairMatch(taskCtx, cli, it); !ok {
			res.Warnings = append(res.Warnings, reason)
			continue
		}
		if err := cli.TrashFile(taskCtx, it.DriveFileID); err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: %v", it.FileName, err))
			continue
		}
		m.mu.Lock()
		delete(m.ledger.Entries, it.Key)
		_ = m.saveLedgerLocked()
		m.mu.Unlock()
		res.FreedCount++
		res.FreedBytes += it.DriveSizeBytes
	}

	norm := strings.ToLower(grp.RelPath)
	if autoPinLocalOnly && res.FreedCount > 0 && !grp.IsDrafts && !grp.IsRoot && grp.EffectivePin == PinNone {
		m.mu.Lock()
		if m.ledger.FolderPins == nil {
			m.ledger.FolderPins = map[string]FolderPin{}
		}
		m.ledger.FolderPins[sync2way.PinKey(cfg.DriveFolderID, norm)] = PinLocalOnly
		_ = m.saveLedgerLocked()
		m.mu.Unlock()
		res.PinnedPaths = []string{grp.RelPath}
	}

	finalState := m.ScanWithDrive(ctx, cli, cfg)
	if m.tracker != nil && taskID != "" {
		m.tracker.Complete(taskID, fmt.Sprintf("Trashed %d Drive copy(ies) (%s) — kept locally", res.FreedCount, sync2way.FormatBytesShort(res.FreedBytes)))
	}
	res.State = finalState
	if onState != nil {
		onState(finalState)
	}
	return res, nil
}

// GetMigrationInfo reports stored ledger records & folder pins for oldDriveFolderID.
func (m *Manager) GetMigrationInfo(oldDriveFolderID string) MigrationInfo {
	oldID := strings.TrimSpace(oldDriveFolderID)
	info := MigrationInfo{OldDriveFolderID: oldID}
	if oldID == "" {
		return info
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, ent := range m.ledger.Entries {
		if ent.DriveRootID == oldID {
			info.EntryCount++
		}
	}
	prefix := oldID + "::"
	for k := range m.ledger.FolderPins {
		if strings.HasPrefix(k, prefix) {
			info.PinCount++
		}
	}
	info.HasData = info.EntryCount > 0 || info.PinCount > 0
	return info
}

// MigrateDriveRoot copies category folder pins from oldDriveFolderID to newDriveFolderID.
func (m *Manager) MigrateDriveRoot(oldDriveFolderID, newDriveFolderID string, copyPins bool) error {
	oldID := strings.TrimSpace(oldDriveFolderID)
	newID := strings.TrimSpace(newDriveFolderID)
	if oldID == "" || newID == "" || oldID == newID || !copyPins {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ledger.FolderPins == nil {
		m.ledger.FolderPins = map[string]FolderPin{}
	}
	oldPrefix := oldID + "::"
	updates := map[string]FolderPin{}
	for k, pin := range m.ledger.FolderPins {
		if strings.HasPrefix(k, oldPrefix) {
			relNorm := strings.TrimPrefix(k, oldPrefix)
			updates[sync2way.PinKey(newID, relNorm)] = pin
		}
	}
	for k, pin := range updates {
		m.ledger.FolderPins[k] = pin
	}
	return m.saveLedgerLocked()
}

func (m *Manager) uploadOneAsset(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	it AssetItem,
	effPin FolderPin,
	conflictMode ConflictResolution,
	driveFolders map[string]string,
	remoteChildren map[string][]drive.Item,
	onProgress func(uploaded int64),
) (*ConflictItem, string, error) {
	if _, err := os.Stat(it.LocalPath); err != nil {
		return nil, fmt.Sprintf("%s is no longer accessible: %v", it.FileName, err), nil
	}
	if m.isPathBusy(it.LocalPath) {
		return nil, fmt.Sprintf("%s is currently locked — skipped", it.FileName), nil
	}
	if effPin == PinLocalOnly {
		return nil, "", nil
	}

	destFolderID, err := ensureDriveFolderPath(ctx, cli, cfg.DriveFolderID, it.RelDir, driveFolders)
	if err != nil {
		return nil, "", err
	}
	children, loaded := remoteChildren[it.RelDir]
	if !loaded {
		children, err = cli.ListChildren(ctx, destFolderID)
		if err != nil {
			return nil, "", err
		}
		remoteChildren[it.RelDir] = children
	}

	stNow, err := os.Stat(it.LocalPath)
	if err != nil {
		return nil, err.Error(), nil
	}
	targetName := it.FileName
	var replaceDriveID string

	var existingRemote *drive.Item
	for i := range children {
		c := children[i]
		if c.MimeType != drive.FolderMimeType && strings.EqualFold(c.Name, it.FileName) {
			existingRemote = &c
			break
		}
	}

	if existingRemote != nil {
		if existingRemote.SizeBytes == stNow.Size() && it.PreviewKind != "text" {
			m.recordLedger(cfg.DriveFolderID, destFolderID, existingRemote.ID, it.RelDir, targetName, stNow.Size(), stNow.ModTime().Unix())
			if effPin == PinDriveOnly {
				_ = m.trashFilePath(it.LocalPath)
			}
			return nil, "", nil
		}
		switch conflictMode {
		case ConflictSkip:
			return nil, "", nil
		case ConflictAsk:
			// Modified known Drive baseline replaces directly; unknown divergence prompts user.
			if it.Status != StatusModified {
				return &ConflictItem{
					Key:            it.Key,
					RelDir:         it.RelDir,
					FileName:       it.FileName,
					LocalSizeBytes: stNow.Size(),
					DriveSizeBytes: existingRemote.SizeBytes,
					DriveFileID:    existingRemote.ID,
					Reason:         fmt.Sprintf("Drive %q already has %s (%s vs local %s)", it.RelDir, existingRemote.Name, sync2way.FormatBytesShort(existingRemote.SizeBytes), sync2way.FormatBytesShort(stNow.Size())),
				}, "", nil
			}
			replaceDriveID = existingRemote.ID
			targetName = existingRemote.Name
		case ConflictReplace:
			replaceDriveID = existingRemote.ID
			targetName = existingRemote.Name
		case ConflictKeepBoth:
			targetName = sync2way.NextAvailableNameBoth(filepath.Dir(it.LocalPath), children, it.FileName)
			newLocalPath := filepath.Join(filepath.Dir(it.LocalPath), targetName)
			if rErr := os.Rename(it.LocalPath, newLocalPath); rErr == nil {
				it.LocalPath = newLocalPath
			}
		}
	}

	f, oErr := os.Open(it.LocalPath)
	if oErr != nil {
		return nil, fmt.Sprintf("File busy: %v", oErr), nil
	}
	mimeType := sync2way.DetectMimeType(targetName)
	var uploaded drive.Item
	if replaceDriveID != "" {
		uploaded, err = cli.ReplaceFile(ctx, replaceDriveID, mimeType, f, stNow.Size(), func(cur, tot int64) {
			if onProgress != nil {
				onProgress(cur)
			}
		})
	} else {
		uploaded, err = cli.UploadFile(ctx, destFolderID, targetName, mimeType, f, stNow.Size(), func(cur, tot int64) {
			if onProgress != nil {
				onProgress(cur)
			}
		})
	}
	_ = f.Close()
	if err != nil {
		return nil, "", err
	}
	if uploaded.ID == "" {
		return nil, "", fmt.Errorf("Drive upload for %s returned empty file ID", targetName)
	}
	remoteChildren[it.RelDir] = appendOrReplaceRemoteChild(children, uploaded)
	m.recordLedger(cfg.DriveFolderID, destFolderID, uploaded.ID, it.RelDir, targetName, stNow.Size(), stNow.ModTime().Unix())

	if effPin == PinDriveOnly {
		if tErr := m.trashFilePath(it.LocalPath); tErr != nil {
			return nil, fmt.Sprintf("Uploaded to Drive, but Recycle Bin cleanup failed: %v", tErr), nil
		}
	}
	return nil, "", nil
}

func (m *Manager) downloadOneAsset(ctx context.Context, cli drive.Client, cfg Config, item AssetItem) error {
	targetDir := filepath.Join(filepath.Clean(cfg.LocalDir), filepath.FromSlash(item.RelDir))
	written, err := sync2way.DownloadToDirAtomic(
		ctx,
		cli,
		item.DriveFileID,
		targetDir,
		item.FileName,
		item.DriveSizeBytes,
		item.ModifiedUnix,
		m.trashFilePath,
		func() error {
			if item.LocalExists && item.LocalPath != "" {
				if m.isPathBusy(item.LocalPath) {
					return fmt.Errorf("%s is currently locked by another app", item.FileName)
				}
				return m.trashFilePath(item.LocalPath)
			}
			return nil
		},
	)
	if err != nil {
		return err
	}
	destPath := filepath.Join(targetDir, item.FileName)
	stFinal, _ := os.Stat(destPath)
	modUnix := item.ModifiedUnix
	sizeBytes := written
	if stFinal != nil {
		modUnix = stFinal.ModTime().Unix()
		sizeBytes = stFinal.Size()
	}
	m.recordLedger(cfg.DriveFolderID, item.DriveFolderID, item.DriveFileID, item.RelDir, item.FileName, sizeBytes, modUnix)
	return nil
}

func (m *Manager) verifySyncedPairMatch(ctx context.Context, cli drive.Client, it AssetItem) (string, bool) {
	if it.DriveFileID == "" || !it.LocalExists || !it.DriveExists || it.IsGoogleDoc {
		return fmt.Sprintf("%s skipped: invalid synced state", it.FileName), false
	}
	st, err := os.Stat(it.LocalPath)
	if err != nil {
		return fmt.Sprintf("%s skipped: %v", it.FileName, err), false
	}
	if m.isPathBusy(it.LocalPath) {
		return fmt.Sprintf("%s skipped: currently locked by another app", it.FileName), false
	}
	if st.Size() != it.DriveSizeBytes {
		return fmt.Sprintf("%s skipped: local size (%d) differs from Drive (%d)", it.FileName, st.Size(), it.DriveSizeBytes), false
	}
	if it.PreviewKind == "text" {
		localRaw, rErr := os.ReadFile(it.LocalPath)
		if rErr != nil {
			return fmt.Sprintf("%s skipped: read local failed: %v", it.FileName, rErr), false
		}
		remoteRaw, dErr := cli.ReadFile(ctx, it.DriveFileID)
		if dErr != nil {
			return fmt.Sprintf("%s skipped: read Drive failed: %v", it.FileName, dErr), false
		}
		if !bytes.Equal(localRaw, remoteRaw) {
			return fmt.Sprintf("%s skipped: text contents differ between local and Drive", it.FileName), false
		}
	}
	return "", true
}

func (m *Manager) recordLedger(driveRootID, driveFolderID, driveFileID, relDir, fileName string, sizeBytes, modUnix int64) {
	key := normalizeAssetKey(strings.ToLower(relDir), fileName)
	syncedNow := m.now().UTC().Format(time.RFC3339)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ledger.Entries == nil {
		m.ledger.Entries = map[string]LedgerEntry{}
	}
	m.ledger.LastSyncedAt = syncedNow
	m.ledger.Entries[key] = LedgerEntry{
		Key:           key,
		RelDir:        relDir,
		FileName:      fileName,
		SizeBytes:     sizeBytes,
		ModifiedUnix:  modUnix,
		DriveRootID:   driveRootID,
		DriveFolderID: driveFolderID,
		DriveFileID:   driveFileID,
		SyncedAt:      syncedNow,
	}
	_ = m.saveLedgerLocked()
}

func (m *Manager) trashFilePath(path string) error {
	if m.trashLocal != nil {
		return m.trashLocal(path)
	}
	return sync2way.MoveToRecycleBin(path)
}

func (m *Manager) startTask(ctx context.Context, kind tasks.Kind, title string) (string, context.Context) {
	if m.tracker == nil {
		return "", ctx
	}
	return m.tracker.Start(ctx, kind, title, "Preparing...", "", "assets", 0, true)
}

func (m *Manager) failTask(taskID string, err error) {
	if m.tracker != nil && taskID != "" {
		m.tracker.Fail(taskID, err)
	}
}

func ensureDriveFolderPath(ctx context.Context, cli drive.Client, rootID, relDir string, cacheMap map[string]string) (string, error) {
	clean := strings.Trim(strings.ReplaceAll(strings.TrimSpace(relDir), `\`, `/`), "/")
	if clean == "" {
		return rootID, nil
	}
	normFull := strings.ToLower(clean)
	if id, ok := cacheMap[normFull]; ok && id != "" {
		return id, nil
	}

	parentID := rootID
	prefix := ""
	for _, seg := range strings.Split(clean, "/") {
		if prefix == "" {
			prefix = strings.ToLower(seg)
		} else {
			prefix += "/" + strings.ToLower(seg)
		}
		if cached, ok := cacheMap[prefix]; ok && cached != "" {
			parentID = cached
			continue
		}
		// Match existing Drive folder case-insensitively first so Windows paths don't spawn duplicate folders.
		subs, lErr := cli.ListSubfolders(ctx, parentID)
		var matchedID string
		if lErr == nil {
			for _, sub := range subs {
				if strings.EqualFold(sub.Name, seg) {
					matchedID = sub.ID
					break
				}
			}
		}
		if matchedID == "" {
			created, cErr := cli.EnsureFolder(ctx, parentID, seg)
			if cErr != nil {
				return "", cErr
			}
			matchedID = created.ID
		}
		cacheMap[prefix] = matchedID
		parentID = matchedID
	}
	return parentID, nil
}

func validateLiveConfig(cli drive.Client, cfg Config) error {
	if cli == nil {
		return errors.New("Google Drive client is not connected")
	}
	if strings.TrimSpace(cfg.LocalDir) == "" {
		return errors.New("choose a local Assets folder first")
	}
	if strings.TrimSpace(cfg.DriveFolderID) == "" {
		return errors.New("choose a destination Google Drive Assets folder first")
	}
	return nil
}

func validateMoveTargetPath(raw string) (string, error) {
	norm := strings.Trim(strings.ReplaceAll(strings.TrimSpace(raw), `\`, `/`), "/")
	if strings.EqualFold(norm, "drafts") || strings.HasPrefix(strings.ToLower(norm), "drafts/") {
		return sync2way.ValidateCategoryRelPath(norm)
	}
	return sync2way.ValidateCategoryRelPath(norm)
}

func allGroups(s ScanState) []FolderGroup {
	out := make([]FolderGroup, 0, len(s.Drafts)+len(s.Folders))
	out = append(out, s.Drafts...)
	out = append(out, s.Folders...)
	return out
}

func findAssetInState(state ScanState, itemKey string) (FolderGroup, AssetItem, bool) {
	for _, grp := range allGroups(state) {
		for _, it := range grp.Items {
			if it.Key == itemKey {
				return grp, it, true
			}
		}
	}
	return FolderGroup{}, AssetItem{}, false
}

func findFolderInState(state ScanState, relPath string) (FolderGroup, bool) {
	targetNorm := strings.ToLower(strings.Trim(strings.ReplaceAll(strings.TrimSpace(relPath), `\`, `/`), "/"))
	for _, grp := range allGroups(state) {
		if strings.ToLower(grp.RelPath) == targetNorm {
			return grp, true
		}
	}
	return FolderGroup{}, false
}

func keySet(keys []string) map[string]bool {
	out := make(map[string]bool, len(keys))
	for _, k := range keys {
		if k != "" {
			out[k] = true
		}
	}
	return out
}

func appendOrReplaceRemoteChild(children []drive.Item, updated drive.Item) []drive.Item {
	for i := range children {
		if children[i].ID == updated.ID {
			children[i] = updated
			return children
		}
	}
	return append(children, updated)
}

func removeRemoteChild(children []drive.Item, id string) []drive.Item {
	out := make([]drive.Item, 0, len(children))
	for _, c := range children {
		if c.ID != id {
			out = append(out, c)
		}
	}
	return out
}
