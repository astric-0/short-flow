package obs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"short-flow/internal/cache"
	"short-flow/internal/drive"
	"short-flow/internal/sync2way"
	"short-flow/internal/tasks"
	"strings"
	"time"
)

// Sync preserves the direct 1-call sync signature for open loose OBS clips and notes.
func (m *Manager) Sync(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	onState func(ScanState),
) (ScanState, error) {
	res, err := m.SyncOpenClips(ctx, cli, cfg, nil, onState)
	return res.State, err
}

// SyncOpenClips processes ONLY loose root OBS files (atRoot == true), honoring active writer
// locks, folder pins (DriveOnly / LocalOnly), and Drive name collisions.
func (m *Manager) SyncOpenClips(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	resolutions map[string]ConflictResolution,
	onState func(ScanState),
) (ActionResult, error) {
	if err := validateSyncConfig(cli, cfg); err != nil {
		return ActionResult{}, err
	}

	scan := m.ScanWithDrive(ctx, cli, cfg)
	if scan.ScanError != "" && !scan.DriveScanned {
		return ActionResult{State: scan}, errors.New(scan.ScanError)
	}

	var result ActionResult
	type queuedItem struct {
		item ClipItem
		pin  FolderPin
	}
	var queue []queuedItem

	for _, grp := range scan.Sessions {
		for _, it := range grp.Items {
			if !it.AtRoot {
				continue
			}
			if it.IsActiveWriter {
				result.Warnings = append(result.Warnings, fmt.Sprintf("%s is being written by OBS — skipped", it.FileName))
				continue
			}
			// Skip already-synced open root today notes unless pin/organize requires work.
			if it.Status == StatusSynced {
				if grp.Pin == PinDriveOnly && (it.Kind == "video" || it.SessionDate < scan.CurrentSessionDate) {
					queue = append(queue, queuedItem{item: it, pin: grp.Pin})
				} else if grp.Pin != PinDriveOnly && cfg.OrganizeLocal && (it.Kind == "video" || it.SessionDate < scan.CurrentSessionDate) {
					queue = append(queue, queuedItem{item: it, pin: grp.Pin})
				}
				continue
			}
			if grp.Pin == PinLocalOnly && !cfg.OrganizeLocal {
				continue
			}
			queue = append(queue, queuedItem{item: it, pin: grp.Pin})
		}
	}

	if len(queue) == 0 {
		result.State = scan
		if len(result.Warnings) > 0 {
			result.Message = strings.Join(result.Warnings, "; ")
		}
		return result, nil
	}

	var totalBytes int64
	for _, q := range queue {
		if q.pin != PinLocalOnly {
			totalBytes += q.item.LocalSizeBytes
		}
	}

	taskID, taskCtx := m.startTask(ctx, tasks.KindUpload, fmt.Sprintf("Syncing open OBS clips (%d items)", len(queue)))
	dateFolders := make(map[string]drive.Item)
	remoteChildren := make(map[string][]drive.Item)
	warningsByKey := make(map[string]string)
	var doneBytes int64

	for idx, q := range queue {
		if taskCtx.Err() != nil {
			m.failTask(taskID, taskCtx.Err())
			result.State = m.ScanWithDrive(ctx, cli, cfg)
			return result, taskCtx.Err()
		}

		resMode := ConflictAsk
		if resolutions != nil {
			if r, ok := resolutions[q.item.Key]; ok {
				resMode = r
			} else if r, ok := resolutions[q.item.SessionDate+"/"+q.item.FileName]; ok {
				resMode = r
			}
		}

		conflict, warn, err := m.uploadOneItem(
			taskCtx,
			cli,
			cfg,
			q.item,
			q.pin,
			scan.CurrentSessionDate,
			resMode,
			true,
			dateFolders,
			remoteChildren,
			func(cur int64) {
				if m.tracker != nil && taskID != "" {
					pct := calcPct(doneBytes+cur, totalBytes)
					detail := fmt.Sprintf("[%d/%d] %s (%.1f/%.1f MB)", idx+1, len(queue), q.item.FileName, toMB(cur), toMB(q.item.LocalSizeBytes))
					m.tracker.UpdateProgress(taskID, pct, detail)
				}
			},
		)
		if err != nil {
			m.failTask(taskID, err)
			result.State = m.ScanWithDrive(ctx, cli, cfg)
			return result, err
		}
		if warn != "" {
			warningsByKey[q.item.Key] = warn
			result.Warnings = append(result.Warnings, warn)
		}
		if conflict != nil {
			result.Conflicts = append(result.Conflicts, *conflict)
		} else if warn == "" {
			doneBytes += q.item.LocalSizeBytes
		}
		if onState != nil {
			onState(m.scanInternal(ctx, cli, cfg, true, warningsByKey))
		}
	}

	finalState := m.scanInternal(ctx, cli, cfg, true, warningsByKey)
	if len(result.Conflicts) > 0 {
		result.NeedsConfirm = true
		result.ConfirmReason = "drive_collision"
		result.Message = fmt.Sprintf("%d file(s) already exist on Drive with a different size", len(result.Conflicts))
	}
	if m.tracker != nil && taskID != "" {
		msg := fmt.Sprintf("Synced open clips (%d synced)", finalState.SyncedCount)
		if len(result.Conflicts) > 0 {
			msg += fmt.Sprintf(", %d conflict(s) need confirmation", len(result.Conflicts))
		}
		m.tracker.Complete(taskID, msg)
	}
	result.State = finalState
	if onState != nil {
		onState(finalState)
	}
	return result, nil
}

// UploadItem validates live state and uploads one specific local OBS clip or note to Drive.
func (m *Manager) UploadItem(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	itemKey string,
	conflictMode ConflictResolution,
	onState func(ScanState),
) (ActionResult, error) {
	if err := validateSyncConfig(cli, cfg); err != nil {
		return ActionResult{}, err
	}
	live := m.ScanWithDrive(ctx, cli, cfg)
	if live.ScanError != "" && !live.DriveScanned {
		return ActionResult{State: live}, errors.New(live.ScanError)
	}
	grp, item, found := findClipInState(live, itemKey)
	if !found {
		return ActionResult{State: live}, fmt.Errorf("file %q no longer exists", itemKey)
	}
	if item.IsActiveWriter {
		return ActionResult{State: live}, fmt.Errorf("%s is currently being written by OBS", item.FileName)
	}
	if !item.LocalExists {
		return ActionResult{State: live}, fmt.Errorf("%s does not exist locally", item.FileName)
	}
	if grp.Pin == PinLocalOnly {
		return ActionResult{State: live}, fmt.Errorf("folder %s is marked Local Only — click Mark for Syncing first", grp.SessionDate)
	}

	taskID, taskCtx := m.startTask(ctx, tasks.KindUpload, fmt.Sprintf("Uploading %s", item.FileName))
	dateFolders := make(map[string]drive.Item)
	remoteChildren := make(map[string][]drive.Item)
	conflict, warn, err := m.uploadOneItem(
		taskCtx,
		cli,
		cfg,
		item,
		grp.Pin,
		live.CurrentSessionDate,
		conflictMode,
		false,
		dateFolders,
		remoteChildren,
		func(cur int64) {
			if m.tracker != nil && taskID != "" {
				m.tracker.UpdateProgress(taskID, calcPct(cur, item.LocalSizeBytes), fmt.Sprintf("%s (%.1f/%.1f MB)", item.FileName, toMB(cur), toMB(item.LocalSizeBytes)))
			}
		},
	)
	if err != nil {
		m.failTask(taskID, err)
		return ActionResult{State: m.ScanWithDrive(ctx, cli, cfg)}, err
	}

	var res ActionResult
	if warn != "" {
		res.Warnings = []string{warn}
		res.Message = warn
	}
	if conflict != nil {
		res.NeedsConfirm = true
		res.ConfirmReason = "drive_collision"
		res.Conflicts = []ConflictItem{*conflict}
		res.Message = conflict.Reason
		if m.tracker != nil && taskID != "" {
			m.tracker.Complete(taskID, "Waiting for collision confirmation")
		}
		res.State = m.ScanWithDrive(ctx, cli, cfg)
		return res, nil
	}

	if m.tracker != nil && taskID != "" {
		m.tracker.Complete(taskID, "Uploaded "+item.FileName)
	}
	res.State = m.ScanWithDrive(ctx, cli, cfg)
	if onState != nil {
		onState(res.State)
	}
	return res, nil
}

// UploadFolder uploads all upload-eligible files inside one session date folder.
func (m *Manager) UploadFolder(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	sessionDate string,
	conflictMode ConflictResolution,
	onState func(ScanState),
) (ActionResult, error) {
	if err := validateSyncConfig(cli, cfg); err != nil {
		return ActionResult{}, err
	}
	live := m.ScanWithDrive(ctx, cli, cfg)
	if live.ScanError != "" && !live.DriveScanned {
		return ActionResult{State: live}, errors.New(live.ScanError)
	}
	grp, ok := findGroupInState(live, sessionDate)
	if !ok {
		return ActionResult{State: live}, fmt.Errorf("folder %s not found", sessionDate)
	}
	if grp.Pin == PinLocalOnly {
		return ActionResult{State: live}, fmt.Errorf("folder %s is marked Local Only — click Mark for Syncing first", sessionDate)
	}

	var targets []ClipItem
	var totalBytes int64
	var warnings []string
	for _, it := range grp.Items {
		if it.IsActiveWriter {
			warnings = append(warnings, fmt.Sprintf("%s is being written by OBS — skipped", it.FileName))
			continue
		}
		if it.CanUpload {
			targets = append(targets, it)
			totalBytes += it.LocalSizeBytes
		}
	}
	if len(targets) == 0 {
		return ActionResult{State: live, Warnings: warnings}, nil
	}

	taskID, taskCtx := m.startTask(ctx, tasks.KindUpload, fmt.Sprintf("Uploading %s (%d files)", sessionDate, len(targets)))
	dateFolders := make(map[string]drive.Item)
	remoteChildren := make(map[string][]drive.Item)
	var conflicts []ConflictItem
	var doneBytes int64

	for idx, it := range targets {
		conflict, warn, err := m.uploadOneItem(
			taskCtx,
			cli,
			cfg,
			it,
			grp.Pin,
			live.CurrentSessionDate,
			conflictMode,
			false,
			dateFolders,
			remoteChildren,
			func(cur int64) {
				if m.tracker != nil && taskID != "" {
					m.tracker.UpdateProgress(taskID, calcPct(doneBytes+cur, totalBytes), fmt.Sprintf("[%d/%d] %s", idx+1, len(targets), it.FileName))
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
			doneBytes += it.LocalSizeBytes
		}
	}

	finalState := m.ScanWithDrive(ctx, cli, cfg)
	if m.tracker != nil && taskID != "" {
		m.tracker.Complete(taskID, fmt.Sprintf("Uploaded %s", sessionDate))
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

// DownloadItem downloads one Drive file into <LocalDir>/<YYYY-MM-DD>/, moving any existing local copy to Recycle Bin first if confirmed.
func (m *Manager) DownloadItem(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	itemKey string,
	confirmOverwrite bool,
	onState func(ScanState),
) (ActionResult, error) {
	if err := validateSyncConfig(cli, cfg); err != nil {
		return ActionResult{}, err
	}
	live := m.ScanWithDrive(ctx, cli, cfg)
	if live.ScanError != "" && !live.DriveScanned {
		return ActionResult{State: live}, errors.New(live.ScanError)
	}
	_, item, found := findClipInState(live, itemKey)
	if !found {
		return ActionResult{State: live}, fmt.Errorf("file %q no longer exists", itemKey)
	}
	if item.IsActiveWriter {
		return ActionResult{State: live}, fmt.Errorf("%s is currently being written by OBS", item.FileName)
	}
	if !item.DriveExists || item.DriveFileID == "" {
		return ActionResult{State: live}, fmt.Errorf("%s does not exist on Google Drive", item.FileName)
	}
	if item.LocalExists && !confirmOverwrite {
		return ActionResult{
			State:         live,
			NeedsConfirm:  true,
			ConfirmReason: "overwrite_local",
			Message:       fmt.Sprintf("%s already exists locally (%s vs Drive %s). Move the local file to Windows Recycle Bin and download Drive copy?", item.FileName, formatBytesShort(item.LocalSizeBytes), formatBytesShort(item.DriveSizeBytes)),
		}, nil
	}

	taskID, taskCtx := m.startTask(ctx, tasks.KindCache, "Downloading "+item.FileName)
	if m.tracker != nil && taskID != "" {
		m.tracker.UpdateProgress(taskID, 15, "Streaming from Google Drive...")
	}
	if err := m.downloadOneItem(taskCtx, cli, cfg, item); err != nil {
		m.failTask(taskID, err)
		return ActionResult{State: m.ScanWithDrive(ctx, cli, cfg)}, err
	}
	if m.tracker != nil && taskID != "" {
		m.tracker.Complete(taskID, "Downloaded "+item.FileName)
	}
	finalState := m.ScanWithDrive(ctx, cli, cfg)
	if onState != nil {
		onState(finalState)
	}
	return ActionResult{State: finalState}, nil
}

// DownloadFolder downloads all Drive files inside one session folder to <LocalDir>/<YYYY-MM-DD>/.
func (m *Manager) DownloadFolder(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	sessionDate string,
	confirmOverwrite bool,
	onState func(ScanState),
) (ActionResult, error) {
	if err := validateSyncConfig(cli, cfg); err != nil {
		return ActionResult{}, err
	}
	live := m.ScanWithDrive(ctx, cli, cfg)
	if live.ScanError != "" && !live.DriveScanned {
		return ActionResult{State: live}, errors.New(live.ScanError)
	}
	grp, ok := findGroupInState(live, sessionDate)
	if !ok {
		return ActionResult{State: live}, fmt.Errorf("folder %s not found", sessionDate)
	}

	var targets []ClipItem
	var warnings []string
	overwriteCount := 0
	for _, it := range grp.Items {
		if !it.DriveExists || it.DriveFileID == "" {
			continue
		}
		if it.IsActiveWriter {
			warnings = append(warnings, fmt.Sprintf("%s is being written by OBS — skipped", it.FileName))
			continue
		}
		if !it.LocalExists || it.Status == StatusModified || it.Status == StatusConflict {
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
			Message:       fmt.Sprintf("%d file(s) in %s already exist locally with different sizes. Move existing local copies to Windows Recycle Bin and replace them from Drive?", overwriteCount, sessionDate),
		}, nil
	}

	taskID, taskCtx := m.startTask(ctx, tasks.KindCache, fmt.Sprintf("Downloading %s (%d files)", sessionDate, len(targets)))
	for idx, it := range targets {
		if m.tracker != nil && taskID != "" {
			m.tracker.UpdateProgress(taskID, calcPct(int64(idx), int64(len(targets))), fmt.Sprintf("[%d/%d] %s", idx+1, len(targets), it.FileName))
		}
		if err := m.downloadOneItem(taskCtx, cli, cfg, it); err != nil {
			m.failTask(taskID, err)
			return ActionResult{State: m.ScanWithDrive(ctx, cli, cfg), Warnings: warnings}, err
		}
	}
	if m.tracker != nil && taskID != "" {
		m.tracker.Complete(taskID, fmt.Sprintf("Downloaded %s", sessionDate))
	}
	finalState := m.ScanWithDrive(ctx, cli, cfg)
	if onState != nil {
		onState(finalState)
	}
	return ActionResult{State: finalState, Warnings: warnings}, nil
}

// PushItems uploads selected item keys (or all upload-eligible session items when itemKeys is empty) to Google Drive.
func (m *Manager) PushItems(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	itemKeys []string,
	resolutions map[string]ConflictResolution,
	onState func(ScanState),
) (ActionResult, error) {
	if err := validateSyncConfig(cli, cfg); err != nil {
		return ActionResult{}, err
	}
	live := m.ScanWithDrive(ctx, cli, cfg)
	if live.ScanError != "" && !live.DriveScanned {
		return ActionResult{State: live}, errors.New(live.ScanError)
	}

	wanted := map[string]bool{}
	for _, k := range itemKeys {
		wanted[k] = true
	}

	type targetEntry struct {
		pin  FolderPin
		item ClipItem
	}
	var targets []targetEntry
	var warnings []string
	var totalBytes int64

	for _, grp := range live.Sessions {
		if len(wanted) == 0 && (grp.Pin == PinLocalOnly || grp.Pin == PinDriveOnly) {
			continue
		}
		for _, it := range grp.Items {
			if len(wanted) > 0 && !wanted[it.Key] {
				continue
			}
			if grp.Pin == PinLocalOnly {
				warnings = append(warnings, fmt.Sprintf("%s skipped: folder %s is Local Only", it.FileName, grp.SessionDate))
				continue
			}
			if it.IsActiveWriter {
				warnings = append(warnings, fmt.Sprintf("%s skipped: currently written by OBS", it.FileName))
				continue
			}
			if it.CanUpload {
				targets = append(targets, targetEntry{pin: grp.Pin, item: it})
				totalBytes += it.LocalSizeBytes
			}
		}
	}
	if len(targets) == 0 {
		return ActionResult{State: live, Warnings: warnings, Message: "No upload-eligible clips or notes found."}, nil
	}

	taskID, taskCtx := m.startTask(ctx, tasks.KindUpload, fmt.Sprintf("Pushing %d OBS item(s)", len(targets)))
	dateFolders := make(map[string]drive.Item)
	remoteChildren := make(map[string][]drive.Item)
	var conflicts []ConflictItem
	var doneBytes int64

	for idx, entry := range targets {
		it := entry.item
		mode := ConflictAsk
		if resolutions != nil {
			mode = resolutions[it.Key]
		}
		conflict, warn, err := m.uploadOneItem(
			taskCtx, cli, cfg, it, entry.pin, live.CurrentSessionDate,
			mode, false, dateFolders, remoteChildren,
			func(cur int64) {
				if m.tracker != nil && taskID != "" {
					m.tracker.UpdateProgress(taskID, calcPct(doneBytes+cur, totalBytes), fmt.Sprintf("[%d/%d] %s", idx+1, len(targets), it.FileName))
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
			doneBytes += it.LocalSizeBytes
		}
	}

	finalState := m.ScanWithDrive(ctx, cli, cfg)
	if m.tracker != nil && taskID != "" {
		m.tracker.Complete(taskID, fmt.Sprintf("Uploaded %d OBS item(s)", len(targets)-len(conflicts)))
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

// PullItems downloads selected item keys (or all download-eligible items across sessions when itemKeys is empty).
func (m *Manager) PullItems(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	confirmOverwrite bool,
	itemKeys []string,
	onState func(ScanState),
) (ActionResult, error) {
	if err := validateSyncConfig(cli, cfg); err != nil {
		return ActionResult{}, err
	}
	live := m.ScanWithDrive(ctx, cli, cfg)
	if live.ScanError != "" && !live.DriveScanned {
		return ActionResult{State: live}, errors.New(live.ScanError)
	}

	wanted := map[string]bool{}
	for _, k := range itemKeys {
		wanted[k] = true
	}

	var targets []ClipItem
	var warnings []string
	overwriteCount := 0
	for _, grp := range live.Sessions {
		if len(wanted) == 0 && grp.Pin == PinDriveOnly {
			continue
		}
		for _, it := range grp.Items {
			if len(wanted) > 0 && !wanted[it.Key] {
				continue
			}
			if !it.DriveExists || it.DriveFileID == "" {
				continue
			}
			if it.IsActiveWriter {
				warnings = append(warnings, fmt.Sprintf("%s skipped: currently written by OBS", it.FileName))
				continue
			}
			if !it.LocalExists || it.Status == StatusModified || it.Status == StatusConflict {
				targets = append(targets, it)
				if it.LocalExists {
					overwriteCount++
				}
			}
		}
	}
	if len(targets) == 0 {
		return ActionResult{State: live, Warnings: warnings, Message: "No Drive updates to download."}, nil
	}
	if overwriteCount > 0 && !confirmOverwrite {
		return ActionResult{
			State:         live,
			NeedsConfirm:  true,
			ConfirmReason: "overwrite_local",
			Message:       fmt.Sprintf("%d file(s) already exist locally with different sizes. Move existing local copies to Windows Recycle Bin and replace from Drive?", overwriteCount),
		}, nil
	}

	taskID, taskCtx := m.startTask(ctx, tasks.KindCache, fmt.Sprintf("Pulling %d OBS item(s)", len(targets)))
	for idx, it := range targets {
		if m.tracker != nil && taskID != "" {
			m.tracker.UpdateProgress(taskID, calcPct(int64(idx), int64(len(targets))), fmt.Sprintf("[%d/%d] %s", idx+1, len(targets), it.FileName))
		}
		if err := m.downloadOneItem(taskCtx, cli, cfg, it); err != nil {
			m.failTask(taskID, err)
			return ActionResult{State: m.ScanWithDrive(ctx, cli, cfg), Warnings: warnings}, err
		}
	}
	if m.tracker != nil && taskID != "" {
		m.tracker.Complete(taskID, fmt.Sprintf("Pulled %d OBS item(s)", len(targets)))
	}
	finalState := m.ScanWithDrive(ctx, cli, cfg)
	if onState != nil {
		onState(finalState)
	}
	return ActionResult{State: finalState, Warnings: warnings}, nil
}

// TrashItems recoverably moves multiple selected OBS items to Recycle Bin, Drive Trash, or both.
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
	wanted := map[string]bool{}
	for _, k := range itemKeys {
		wanted[k] = true
	}
	if len(wanted) == 0 {
		return ActionResult{}, errors.New("no OBS items selected")
	}

	var live ScanState
	if cli != nil && strings.TrimSpace(cfg.DriveFolderID) != "" {
		live = m.ScanWithDrive(ctx, cli, cfg)
		if live.ScanError != "" && !live.DriveScanned {
			return ActionResult{State: live}, errors.New(live.ScanError)
		}
	} else {
		live = m.Scan(cfg)
	}

	doLocal := target == TrashLocal || target == TrashBoth
	doDrive := target == TrashDrive || target == TrashBoth
	if doDrive && cli == nil {
		return ActionResult{State: live}, errors.New("connect Google Drive before trashing Drive files")
	}

	var warnings []string
	var removeLedger []string
	for _, grp := range live.Sessions {
		for _, it := range grp.Items {
			if !wanted[it.Key] {
				continue
			}
			if it.IsActiveWriter {
				warnings = append(warnings, fmt.Sprintf("%s skipped: currently written by OBS", it.FileName))
				continue
			}
			if doLocal && it.LocalExists {
				if err := m.recycleItemPaths(it); err != nil {
					warnings = append(warnings, fmt.Sprintf("%s local trash: %v", it.FileName, err))
					continue
				}
			}
			if doDrive && it.DriveExists && it.DriveFileID != "" {
				if err := cli.TrashFile(ctx, it.DriveFileID); err != nil {
					warnings = append(warnings, fmt.Sprintf("%s Drive trash: %v", it.FileName, err))
					continue
				}
			}
			removeLedger = append(removeLedger, it.Key)
		}
	}

	if len(removeLedger) > 0 {
		m.mu.Lock()
		for _, k := range removeLedger {
			delete(m.ledger.Entries, k)
		}
		_ = m.saveLedgerLocked()
		m.mu.Unlock()
	}

	var finalState ScanState
	if cli != nil && strings.TrimSpace(cfg.DriveFolderID) != "" {
		finalState = m.ScanWithDrive(ctx, cli, cfg)
	} else {
		finalState = m.Scan(cfg)
	}
	if onState != nil {
		onState(finalState)
	}
	return ActionResult{State: finalState, Warnings: warnings}, nil
}

// PreparePreview prepares inline text (time ranges) or cached loopback Range stream video preview for any OBS item.
func (m *Manager) PreparePreview(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	itemKey string,
) (PreviewData, error) {
	var live ScanState
	if cli != nil && strings.TrimSpace(cfg.DriveFolderID) != "" {
		live = m.ScanWithDrive(ctx, cli, cfg)
	} else {
		live = m.Scan(cfg)
	}
	_, item, ok := findClipInState(live, itemKey)
	if !ok {
		return PreviewData{}, fmt.Errorf("OBS item %q no longer exists", itemKey)
	}
	pKind := "video"
	if item.Kind == "notes" {
		pKind = "text"
	}
	var reg sync2way.MediaRegistrar
	if m.media != nil {
		reg = m.media
	}
	res, err := sync2way.PreparePreview(ctx, cli, func(c context.Context, stage, fileID, fileName, modifiedAt string, sizeBytes int64, dl func(context.Context, string, io.Writer) error) (string, error) {
		if m.cache == nil {
			return "", errors.New("preview cache manager unavailable")
		}
		p, _, err := m.cache.EnsureCached(c, cache.Spec{
			Stage: stage, ShortID: fileID, FileName: fileName, DriveFileID: fileID, ModifiedTime: modifiedAt, SizeBytes: sizeBytes,
		}, dl, nil)
		return p, err
	}, reg, sync2way.PreviewRequest{
		Stage:          "obs_preview",
		MediaPrefix:    "obs",
		Key:            item.Key,
		FileName:       item.FileName,
		PreviewKind:    pKind,
		MimeType:       sync2way.DetectMimeType(item.FileName),
		LocalExists:    item.LocalExists,
		LocalPath:      item.SourcePath,
		DriveExists:    item.DriveExists,
		DriveFileID:    item.DriveFileID,
		DriveSizeBytes: item.DriveSizeBytes,
		DriveURL:       item.DriveURL,
		ModifiedAt:     item.ModifiedAt,
		SizeBytes:      item.SizeBytes,
	})
	if err != nil {
		return PreviewData{}, err
	}
	return PreviewData{
		Key:         res.Key,
		FileName:    res.FileName,
		PreviewKind: res.PreviewKind,
		MimeType:    res.MimeType,
		URL:         res.URL,
		Text:        res.Text,
		ZipEntries:  res.ZipEntries,
		LocalPath:   res.LocalPath,
		DriveURL:    res.DriveURL,
		SizeBytes:   res.SizeBytes,
	}, nil
}

// RenameItem validates collisions on BOTH Local and Drive first, renames locally, renames on Drive,
// and rolls back the local rename automatically if the Drive rename fails.
func (m *Manager) RenameItem(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	itemKey string,
	rawNewName string,
	onState func(ScanState),
) (ActionResult, error) {
	if strings.TrimSpace(cfg.LocalDir) == "" {
		return ActionResult{}, errors.New("choose a local OBS clips folder first")
	}

	var live ScanState
	if cli != nil && strings.TrimSpace(cfg.DriveFolderID) != "" {
		live = m.ScanWithDrive(ctx, cli, cfg)
		if live.ScanError != "" && !live.DriveScanned {
			return ActionResult{State: live}, errors.New(live.ScanError)
		}
	} else {
		live = m.Scan(cfg)
	}

	_, item, found := findClipInState(live, itemKey)
	if !found {
		return ActionResult{State: live}, fmt.Errorf("file %q no longer exists", itemKey)
	}
	if item.IsActiveWriter {
		return ActionResult{State: live}, fmt.Errorf("%s is currently being written by OBS", item.FileName)
	}
	if item.DriveExists && cli == nil {
		return ActionResult{State: live}, errors.New("connect Google Drive before renaming a synced or Drive file")
	}

	finalName, err := validateOBSNewFilename(item.FileName, item.Kind, rawNewName)
	if err != nil {
		return ActionResult{State: live}, err
	}
	if finalName == item.FileName {
		return ActionResult{State: live}, nil
	}

	// Pre-check 1: ensure all target local paths exist and are unlocked, and destination names are free.
	type pathPair struct {
		oldPath string
		newPath string
	}
	var pairs []pathPair
	if item.LocalExists {
		seen := make(map[string]bool)
		candidates := []string{item.SourcePath}
		if item.RootPath != "" {
			candidates = append(candidates, item.RootPath)
		}
		if item.OrganizedPath != "" {
			candidates = append(candidates, item.OrganizedPath)
		}
		for _, p := range candidates {
			if p == "" || seen[p] {
				continue
			}
			seen[p] = true
			st, sErr := os.Stat(p)
			if sErr != nil {
				continue
			}
			if m.isPathBusy(p, st, m.now()) {
				return ActionResult{State: live}, fmt.Errorf("%s is currently being written by OBS", item.FileName)
			}
			dst := filepath.Join(filepath.Dir(p), finalName)
			if !strings.EqualFold(filepath.Base(p), finalName) {
				if _, existsErr := os.Stat(dst); existsErr == nil {
					return ActionResult{State: live}, fmt.Errorf("local file %q already exists in %s", finalName, filepath.Dir(p))
				}
			}
			pairs = append(pairs, pathPair{oldPath: p, newPath: dst})
		}
	}

	// Pre-check 2: verify target name is free on Drive BEFORE touching local filesystem.
	if item.DriveExists && item.DriveFolderID != "" {
		children, lErr := cli.ListChildren(ctx, item.DriveFolderID)
		if lErr != nil {
			return ActionResult{State: live}, fmt.Errorf("verify Drive folder before rename: %w", lErr)
		}
		for _, c := range children {
			if c.MimeType != drive.FolderMimeType && c.ID != item.DriveFileID && strings.EqualFold(c.Name, finalName) {
				return ActionResult{State: live}, fmt.Errorf("Google Drive already has a file named %q in %s", finalName, item.SessionDate)
			}
		}
	}

	// Perform local renames, rolling back already-renamed paths on any failure.
	var renamedLocal []pathPair
	rollbackLocal := func() {
		for i := len(renamedLocal) - 1; i >= 0; i-- {
			_ = os.Rename(renamedLocal[i].newPath, renamedLocal[i].oldPath)
		}
	}
	for _, p := range pairs {
		if rErr := os.Rename(p.oldPath, p.newPath); rErr != nil {
			rollbackLocal()
			return ActionResult{State: live}, fmt.Errorf("local rename failed: %w", rErr)
		}
		renamedLocal = append(renamedLocal, p)
	}

	// Perform Drive rename in the same parent folder; rollback local renames if Drive fails.
	if item.DriveExists && item.DriveFileID != "" {
		if _, dErr := cli.MoveFile(ctx, item.DriveFileID, item.DriveFolderID, item.DriveFolderID, finalName); dErr != nil {
			rollbackLocal()
			return ActionResult{State: live}, fmt.Errorf("Drive rename failed (local rename rolled back): %w", dErr)
		}
	}

	newBaseKey := item.SessionDate + "/" + finalName
	m.mu.Lock()
	if ent, ok := m.ledger.Entries[item.Key]; ok {
		delete(m.ledger.Entries, item.Key)
		ent.Key = newBaseKey
		ent.FileName = finalName
		m.ledger.Entries[newBaseKey] = ent
		_ = m.saveLedgerLocked()
	} else if baseOld := item.SessionDate + "/" + item.FileName; baseOld != item.Key {
		if ent, ok := m.ledger.Entries[baseOld]; ok && ent.DriveFileID == item.DriveFileID {
			delete(m.ledger.Entries, baseOld)
			ent.Key = newBaseKey
			ent.FileName = finalName
			m.ledger.Entries[newBaseKey] = ent
			_ = m.saveLedgerLocked()
		}
	}
	m.mu.Unlock()

	var finalState ScanState
	if cli != nil && strings.TrimSpace(cfg.DriveFolderID) != "" {
		finalState = m.ScanWithDrive(ctx, cli, cfg)
	} else {
		finalState = m.Scan(cfg)
	}
	if onState != nil {
		onState(finalState)
	}
	return ActionResult{State: finalState}, nil
}

// TrashItem sends the selected file to Windows Recycle Bin and/or Google Drive Trash recoverably.
func (m *Manager) TrashItem(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	itemKey string,
	target TrashTarget,
	onState func(ScanState),
) (ActionResult, error) {
	if target != TrashLocal && target != TrashDrive && target != TrashBoth {
		return ActionResult{}, fmt.Errorf("invalid trash target %q", target)
	}

	var live ScanState
	if cli != nil && strings.TrimSpace(cfg.DriveFolderID) != "" {
		live = m.ScanWithDrive(ctx, cli, cfg)
		if live.ScanError != "" && !live.DriveScanned {
			return ActionResult{State: live}, errors.New(live.ScanError)
		}
	} else {
		live = m.Scan(cfg)
	}

	_, item, found := findClipInState(live, itemKey)
	if !found {
		return ActionResult{State: live}, fmt.Errorf("file %q no longer exists", itemKey)
	}
	if item.IsActiveWriter {
		return ActionResult{State: live}, fmt.Errorf("%s is currently being written by OBS", item.FileName)
	}

	doLocal := target == TrashLocal || target == TrashBoth
	doDrive := target == TrashDrive || target == TrashBoth

	if doLocal && !item.LocalExists {
		return ActionResult{State: live}, fmt.Errorf("%s does not exist locally", item.FileName)
	}
	if doDrive {
		if cli == nil {
			return ActionResult{State: live}, errors.New("connect Google Drive before trashing Drive files")
		}
		if !item.DriveExists || item.DriveFileID == "" {
			return ActionResult{State: live}, fmt.Errorf("%s does not exist on Google Drive", item.FileName)
		}
	}

	if doLocal {
		if err := m.recycleItemPaths(item); err != nil {
			return ActionResult{State: m.ScanWithDrive(ctx, cli, cfg)}, err
		}
	}
	if doDrive {
		if err := cli.TrashFile(ctx, item.DriveFileID); err != nil {
			return ActionResult{State: m.ScanWithDrive(ctx, cli, cfg)}, err
		}
	}

	m.mu.Lock()
	delete(m.ledger.Entries, item.Key)
	_ = m.saveLedgerLocked()
	m.mu.Unlock()

	var finalState ScanState
	if cli != nil && strings.TrimSpace(cfg.DriveFolderID) != "" {
		finalState = m.ScanWithDrive(ctx, cli, cfg)
	} else {
		finalState = m.Scan(cfg)
	}
	if onState != nil {
		onState(finalState)
	}
	return ActionResult{State: finalState}, nil
}

// SetFolderPin updates a date folder's pin ("", "drive_only", "local_only") after safety checks.
func (m *Manager) SetFolderPin(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	sessionDate string,
	pin FolderPin,
	confirm bool,
	onState func(ScanState),
) (ActionResult, error) {
	if !dateFolderRegex.MatchString(sessionDate) {
		return ActionResult{}, fmt.Errorf("invalid session date %q", sessionDate)
	}
	if pin != PinNone && pin != PinDriveOnly && pin != PinLocalOnly {
		return ActionResult{}, fmt.Errorf("invalid folder pin %q", pin)
	}

	var live ScanState
	if cli != nil && strings.TrimSpace(cfg.DriveFolderID) != "" {
		live = m.ScanWithDrive(ctx, cli, cfg)
	} else {
		live = m.Scan(cfg)
	}

	if !confirm {
		if grp, ok := findGroupInState(live, sessionDate); ok {
			if pin == PinDriveOnly {
				unbacked := grp.LocalOnlyCount + grp.ModifiedCount + grp.ConflictCount + grp.ActiveCount
				if unbacked > 0 {
					return ActionResult{
						State:         live,
						NeedsConfirm:  true,
						ConfirmReason: "pin_drive_only_unbacked",
						Message:       fmt.Sprintf("Folder %s still has %d unuploaded/modified local file(s). Marking Drive Only hides out-of-sync alarms and next Sync Open Clips will upload loose root videos then move them to Recycle Bin. Continue?", sessionDate, unbacked),
					}, nil
				}
			}
			if pin == PinLocalOnly && grp.DriveOnlyCount > 0 {
				return ActionResult{
					State:         live,
					NeedsConfirm:  true,
					ConfirmReason: "pin_local_only_remote",
					Message:       fmt.Sprintf("Folder %s has %d Drive-only file(s) missing locally. Marking Local Only will collapse the folder and hide upload icons until unmarked. Continue?", sessionDate, grp.DriveOnlyCount),
				}, nil
			}
		}
	}

	m.mu.Lock()
	if m.ledger.FolderPins == nil {
		m.ledger.FolderPins = map[string]FolderPin{}
	}
	k := pinKey(cfg.DriveFolderID, sessionDate)
	if pin == PinNone {
		delete(m.ledger.FolderPins, k)
	} else {
		m.ledger.FolderPins[k] = pin
	}
	err := m.saveLedgerLocked()
	m.mu.Unlock()
	if err != nil {
		return ActionResult{}, err
	}

	var finalState ScanState
	if cli != nil && strings.TrimSpace(cfg.DriveFolderID) != "" {
		finalState = m.ScanWithDrive(ctx, cli, cfg)
	} else {
		finalState = m.Scan(cfg)
	}
	if onState != nil {
		onState(finalState)
	}
	return ActionResult{State: finalState}, nil
}

// GetMigrationInfo reports whether oldDriveFolderID has stored ledger history or folder pins.
func (m *Manager) GetMigrationInfo(oldDriveFolderID string) MigrationInfo {
	oldID := strings.TrimSpace(oldDriveFolderID)
	info := MigrationInfo{OldDriveFolderID: oldID}
	if oldID == "" {
		return info
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	roots := make([]string, 0, len(m.ledger.Entries))
	for _, ent := range m.ledger.Entries {
		roots = append(roots, ent.DriveRootID)
	}
	pins := make([]string, 0, len(m.ledger.FolderPins))
	for k := range m.ledger.FolderPins {
		pins = append(pins, k)
	}
	info.EntryCount, info.PinCount = sync2way.CountPinMigration(oldID, roots, pins)
	info.HasData = info.EntryCount > 0 || info.PinCount > 0
	return info
}

// MigrateDriveRoot optionally copies folder pins (Drive Only / Local Only) from oldDriveFolderID to newDriveFolderID.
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
			sessDate := strings.TrimPrefix(k, oldPrefix)
			updates[pinKey(newID, sessDate)] = pin
		}
	}
	for k, pin := range updates {
		m.ledger.FolderPins[k] = pin
	}
	return m.saveLedgerLocked()
}

// FreeUpSyncedLocal moves verified-synced local copies to Windows Recycle Bin while keeping Google Drive copies.
// When sessionDate == "" (global Free Up Local Space), Local Only pinned folders and today's live notes are excluded.
func (m *Manager) FreeUpSyncedLocal(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	sessionDate string,
	autoPinDriveOnly bool,
	onState func(ScanState),
) (FreeUpResult, error) {
	if err := validateSyncConfig(cli, cfg); err != nil {
		return FreeUpResult{}, err
	}
	if sessionDate != "" && !dateFolderRegex.MatchString(sessionDate) {
		return FreeUpResult{}, fmt.Errorf("invalid session date %q", sessionDate)
	}

	live := m.ScanWithDrive(ctx, cli, cfg)
	if !live.DriveScanned {
		msg := live.ScanError
		if msg == "" {
			msg = "live Google Drive verification is required before freeing local copies"
		}
		return FreeUpResult{State: live}, errors.New(msg)
	}

	var targets []ClipItem
	groupPins := make(map[string]FolderPin)
	for _, grp := range live.Sessions {
		if sessionDate != "" && grp.SessionDate != sessionDate {
			continue
		}
		if grp.Pin == PinLocalOnly {
			if sessionDate != "" {
				return FreeUpResult{State: live}, fmt.Errorf("folder %s is pinned Local Only — mark for syncing first", sessionDate)
			}
			continue
		}
		groupPins[grp.SessionDate] = grp.Pin
		for _, it := range grp.Items {
			if it.Status != StatusSynced || !it.LocalExists || !it.DriveExists || it.IsActiveWriter {
				continue
			}
			if it.Kind == "notes" && it.SessionDate >= live.CurrentSessionDate {
				continue
			}
			targets = append(targets, it)
		}
	}

	var res FreeUpResult
	if len(targets) == 0 {
		res.State = live
		return res, nil
	}

	taskID, taskCtx := m.startTask(ctx, tasks.KindCache, fmt.Sprintf("Freeing local space (%d synced files)", len(targets)))
	freedDates := make(map[string]bool)

	for idx, it := range targets {
		if taskCtx.Err() != nil {
			m.failTask(taskID, taskCtx.Err())
			res.State = m.ScanWithDrive(ctx, cli, cfg)
			return res, taskCtx.Err()
		}
		if m.tracker != nil && taskID != "" {
			m.tracker.UpdateProgress(taskID, calcPct(int64(idx), int64(len(targets))), fmt.Sprintf("[%d/%d] Recycling %s", idx+1, len(targets), it.FileName))
		}
		if reason, ok := m.verifySyncedPairMatch(taskCtx, cli, it); !ok {
			res.Warnings = append(res.Warnings, reason)
			continue
		}
		if err := m.recycleItemPaths(it); err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: %v", it.FileName, err))
			continue
		}
		m.mu.Lock()
		delete(m.ledger.Entries, it.Key)
		_ = m.saveLedgerLocked()
		m.mu.Unlock()

		res.FreedCount++
		res.FreedBytes += it.LocalSizeBytes
		freedDates[it.SessionDate] = true
	}

	if autoPinDriveOnly && len(freedDates) > 0 {
		m.mu.Lock()
		if m.ledger.FolderPins == nil {
			m.ledger.FolderPins = map[string]FolderPin{}
		}
		for date := range freedDates {
			if groupPins[date] == PinNone {
				m.ledger.FolderPins[pinKey(cfg.DriveFolderID, date)] = PinDriveOnly
				res.PinnedDates = append(res.PinnedDates, date)
			}
		}
		_ = m.saveLedgerLocked()
		m.mu.Unlock()
	}

	finalState := m.ScanWithDrive(ctx, cli, cfg)
	if m.tracker != nil && taskID != "" {
		m.tracker.Complete(taskID, fmt.Sprintf("Freed %s (%d file(s)) to Recycle Bin", formatBytesShort(res.FreedBytes), res.FreedCount))
	}
	res.State = finalState
	if onState != nil {
		onState(finalState)
	}
	return res, nil
}

// TrashSyncedDrive moves verified-synced Drive copies inside one date folder to Google Drive Trash while keeping local copies.
func (m *Manager) TrashSyncedDrive(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	sessionDate string,
	autoPinLocalOnly bool,
	onState func(ScanState),
) (FreeUpResult, error) {
	if err := validateSyncConfig(cli, cfg); err != nil {
		return FreeUpResult{}, err
	}
	if !dateFolderRegex.MatchString(sessionDate) {
		return FreeUpResult{}, fmt.Errorf("invalid session date %q", sessionDate)
	}

	live := m.ScanWithDrive(ctx, cli, cfg)
	if !live.DriveScanned {
		msg := live.ScanError
		if msg == "" {
			msg = "live Google Drive verification is required before trashing Drive copies"
		}
		return FreeUpResult{State: live}, errors.New(msg)
	}

	grp, ok := findGroupInState(live, sessionDate)
	if !ok {
		return FreeUpResult{State: live}, fmt.Errorf("folder %s not found", sessionDate)
	}
	if grp.Pin == PinDriveOnly {
		return FreeUpResult{State: live}, fmt.Errorf("folder %s is pinned Drive Only — mark for syncing first", sessionDate)
	}

	var targets []ClipItem
	for _, it := range grp.Items {
		if it.Status == StatusSynced && it.LocalExists && it.DriveExists && !it.IsActiveWriter {
			targets = append(targets, it)
		}
	}

	var res FreeUpResult
	if len(targets) == 0 {
		res.State = live
		return res, nil
	}

	taskID, taskCtx := m.startTask(ctx, tasks.KindCache, fmt.Sprintf("Trashing Drive copies in %s (%d files)", sessionDate, len(targets)))
	for idx, it := range targets {
		if taskCtx.Err() != nil {
			m.failTask(taskID, taskCtx.Err())
			res.State = m.ScanWithDrive(ctx, cli, cfg)
			return res, taskCtx.Err()
		}
		if m.tracker != nil && taskID != "" {
			m.tracker.UpdateProgress(taskID, calcPct(int64(idx), int64(len(targets))), fmt.Sprintf("[%d/%d] Trashing %s on Drive", idx+1, len(targets), it.FileName))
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

	if autoPinLocalOnly && res.FreedCount > 0 && grp.Pin == PinNone {
		m.mu.Lock()
		if m.ledger.FolderPins == nil {
			m.ledger.FolderPins = map[string]FolderPin{}
		}
		m.ledger.FolderPins[pinKey(cfg.DriveFolderID, sessionDate)] = PinLocalOnly
		_ = m.saveLedgerLocked()
		m.mu.Unlock()
		res.PinnedDates = []string{sessionDate}
	}

	finalState := m.ScanWithDrive(ctx, cli, cfg)
	if m.tracker != nil && taskID != "" {
		m.tracker.Complete(taskID, fmt.Sprintf("Trashed %d Drive copy(ies) (%s) — kept locally", res.FreedCount, formatBytesShort(res.FreedBytes)))
	}
	res.State = finalState
	if onState != nil {
		onState(finalState)
	}
	return res, nil
}

func (m *Manager) verifySyncedPairMatch(ctx context.Context, cli drive.Client, it ClipItem) (string, bool) {
	return sync2way.VerifySyncedPair(
		ctx, cli, it.SourcePath, it.FileName, it.DriveFileID, it.DriveSizeBytes,
		it.LocalExists, it.DriveExists, it.Kind == "notes",
		func(path string, st os.FileInfo) bool { return m.isPathBusy(path, st, m.now()) },
	)
}

func (m *Manager) uploadOneItem(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	it ClipItem,
	pin FolderPin,
	currentSession string,
	conflictMode ConflictResolution,
	fromRootSync bool,
	dateFolders map[string]drive.Item,
	remoteChildren map[string][]drive.Item,
	onProgress func(uploaded int64),
) (*ConflictItem, string, error) {
	if st, err := os.Stat(it.SourcePath); err != nil {
		return nil, fmt.Sprintf("%s is no longer accessible: %v", it.FileName, err), nil
	} else if m.isPathBusy(it.SourcePath, st, m.now()) {
		return nil, fmt.Sprintf("%s is currently being written by OBS — skipped", it.FileName), nil
	}

	// Local Only folder: only organize locally during SyncOpenClips; never upload to Drive.
	if pin == PinLocalOnly {
		if fromRootSync && it.AtRoot && cfg.OrganizeLocal {
			if _, _, err := m.organizeLocalRootItem(cfg, it, it.FileName, false); err != nil {
				return nil, err.Error(), nil
			}
		}
		return nil, "", nil
	}

	// Fetch or ensure Drive <YYYY-MM-DD> folder cleanly.
	dateFolder, ok := dateFolders[it.SessionDate]
	if !ok {
		var err error
		dateFolder, err = cli.EnsureFolder(ctx, cfg.DriveFolderID, it.SessionDate)
		if err != nil {
			return nil, "", err
		}
		dateFolders[it.SessionDate] = dateFolder
	}
	if _, loaded := remoteChildren[it.SessionDate]; !loaded {
		children, err := cli.ListChildren(ctx, dateFolder.ID)
		if err != nil {
			return nil, "", err
		}
		remoteChildren[it.SessionDate] = children
	}

	stSource, err := os.Stat(it.SourcePath)
	if err != nil {
		return nil, fmt.Sprintf("Failed to read %s: %v", it.FileName, err), nil
	}

	// Check Drive collision before touching local files or Drive.
	targetName := it.FileName
	var replaceDriveID string
	localCollidesWithOrg := strings.HasSuffix(it.Key, "@root")

	if it.Kind == "video" {
		var existingRemote *drive.Item
		for i := range remoteChildren[it.SessionDate] {
			c := remoteChildren[it.SessionDate][i]
			if c.MimeType != drive.FolderMimeType && strings.EqualFold(c.Name, it.FileName) {
				existingRemote = &c
				break
			}
		}

		if existingRemote != nil {
			if existingRemote.SizeBytes == stSource.Size() && !localCollidesWithOrg {
				m.recordLedger(cfg.DriveFolderID, dateFolder.ID, existingRemote.ID, it.SessionDate, it.FileName, it.Kind, stSource.Size(), stSource.ModTime().Unix())
				if pin == PinDriveOnly {
					_ = m.recycleLocalNonTodayNotes(it, it.SourcePath, currentSession)
				} else if cfg.OrganizeLocal && it.AtRoot {
					_, _, _ = m.organizeLocalRootItem(cfg, it, it.FileName, false)
				}
				return nil, "", nil
			}
			// Size differs OR colliding root clip matches an already-organized clip name -> require explicit resolution.
			switch conflictMode {
			case ConflictSkip:
				return nil, "", nil
			case ConflictAsk:
				reason := fmt.Sprintf("Drive %s/ already contains %s (%s vs local %s)", it.SessionDate, existingRemote.Name, formatBytesShort(existingRemote.SizeBytes), formatBytesShort(stSource.Size()))
				if localCollidesWithOrg {
					reason = fmt.Sprintf("%s already exists in both local %s/ and Drive (%s vs new local %s)", it.FileName, it.SessionDate, formatBytesShort(existingRemote.SizeBytes), formatBytesShort(stSource.Size()))
				}
				return &ConflictItem{
					Key:            it.Key,
					SessionDate:    it.SessionDate,
					FileName:       it.FileName,
					LocalSizeBytes: stSource.Size(),
					DriveSizeBytes: existingRemote.SizeBytes,
					DriveFileID:    existingRemote.ID,
					Reason:         reason,
				}, "", nil
			case ConflictReplace:
				replaceDriveID = existingRemote.ID
				targetName = existingRemote.Name
			case ConflictKeepBoth:
				dateDir := filepath.Join(filepath.Clean(cfg.LocalDir), it.SessionDate)
				targetName = nextAvailableNameBoth(dateDir, remoteChildren[it.SessionDate], it.FileName)
			}
		} else if localCollidesWithOrg {
			// Organized local file exists with same name (Drive doesn't have it yet).
			switch conflictMode {
			case ConflictSkip:
				return nil, "", nil
			case ConflictAsk:
				return &ConflictItem{
					Key:            it.Key,
					SessionDate:    it.SessionDate,
					FileName:       it.FileName,
					LocalSizeBytes: stSource.Size(),
					DriveSizeBytes: 0,
					Reason:         fmt.Sprintf("Local %s/ already contains a different %s", it.SessionDate, it.FileName),
				}, "", nil
			case ConflictKeepBoth:
				dateDir := filepath.Join(filepath.Clean(cfg.LocalDir), it.SessionDate)
				targetName = nextAvailableNameBoth(dateDir, remoteChildren[it.SessionDate], it.FileName)
			case ConflictReplace:
				// Replaces local organized copy safely (via Recycle Bin) cleanly below.
			}
		}
	}

	activePath := it.SourcePath
	// Move/copy locally first ONLY if not Drive Only (Drive Only uploads directly then moves local to Recycle Bin).
	if pin != PinDriveOnly && cfg.OrganizeLocal && it.AtRoot {
		newPath, finalLocalName, oErr := m.organizeLocalRootItem(cfg, it, targetName, conflictMode == ConflictReplace)
		if oErr != nil {
			return nil, fmt.Sprintf("File busy or locked: %v", oErr), nil
		}
		activePath = newPath
		targetName = finalLocalName
	} else if conflictMode == ConflictKeepBoth && targetName != it.FileName && it.LocalExists {
		// Rename local loose file to match keep_both name on Drive so Local + Drive stay 1:1.
		renamedPath := filepath.Join(filepath.Dir(activePath), targetName)
		if rErr := os.Rename(activePath, renamedPath); rErr == nil {
			activePath = renamedPath
		}
	}

	stNow, sErr := os.Stat(activePath)
	if sErr != nil {
		return nil, sErr.Error(), nil
	}
	if m.isPathBusy(activePath, stNow, m.now()) {
		return nil, fmt.Sprintf("%s became active in OBS — skipped", targetName), nil
	}

	var uploaded drive.Item
	if it.Kind == "notes" {
		data, rErr := os.ReadFile(activePath)
		if rErr != nil {
			return nil, fmt.Sprintf("Read notes failed: %v", rErr), nil
		}
		uploaded, err = cli.UpsertTextFile(ctx, dateFolder.ID, targetName, detectMimeType(targetName), data)
		if err != nil {
			return nil, "", err
		}
		if onProgress != nil {
			onProgress(stNow.Size())
		}
	} else {
		f, oErr := os.Open(activePath)
		if oErr != nil {
			return nil, fmt.Sprintf("File busy: %v", oErr), nil
		}
		if replaceDriveID != "" {
			uploaded, err = cli.ReplaceFile(ctx, replaceDriveID, detectMimeType(targetName), f, stNow.Size(), func(cur, tot int64) {
				if onProgress != nil {
					onProgress(cur)
				}
			})
		} else {
			uploaded, err = cli.UploadFile(ctx, dateFolder.ID, targetName, detectMimeType(targetName), f, stNow.Size(), func(cur, tot int64) {
				if onProgress != nil {
					onProgress(cur)
				}
			})
		}
		_ = f.Close()
		if err != nil {
			return nil, "", err
		}
		remoteChildren[it.SessionDate] = appendOrReplaceRemoteChild(remoteChildren[it.SessionDate], uploaded)
	}

	if uploaded.ID == "" {
		return nil, "", fmt.Errorf("Drive upload for %s returned an empty file ID", targetName)
	}

	m.recordLedger(cfg.DriveFolderID, dateFolder.ID, uploaded.ID, it.SessionDate, targetName, it.Kind, stNow.Size(), stNow.ModTime().Unix())

	if pin == PinDriveOnly {
		if tErr := m.recycleLocalNonTodayNotes(it, activePath, currentSession); tErr != nil {
			return nil, fmt.Sprintf("Uploaded to Drive, but Recycle Bin cleanup failed: %v", tErr), nil
		}
	}
	return nil, "", nil
}

func (m *Manager) organizeLocalRootItem(cfg Config, it ClipItem, desiredName string, replaceExisting bool) (string, string, error) {
	targetDir := filepath.Join(filepath.Clean(cfg.LocalDir), it.SessionDate)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "", "", fmt.Errorf("mkdir failed: %w", err)
	}
	destPath := filepath.Join(targetDir, desiredName)

	if it.Kind == "notes" && it.SessionDate >= SessionDateForTime(m.now(), m.loc) {
		if err := copyFileAtomic(it.SourcePath, destPath); err != nil {
			return "", "", fmt.Errorf("copy notes failed: %w", err)
		}
		return destPath, desiredName, nil
	}

	if stDest, err := os.Stat(destPath); err == nil {
		if replaceExisting {
			if tErr := m.trashFilePath(destPath); tErr != nil {
				return "", "", fmt.Errorf("recycle existing %s failed: %w", destPath, tErr)
			}
		} else if it.Kind == "notes" && it.AtRoot && destPath != it.SourcePath {
			// Settling yesterday's root .txt after 4 AM rollover: replace yesterday's mirror copy if root matches or is newer.
			stSrc, sErr := os.Stat(it.SourcePath)
			sameOrNewerRoot := sErr == nil && !stSrc.ModTime().Before(stDest.ModTime().Add(-2*time.Second))
			if !sameOrNewerRoot {
				if srcB, e1 := os.ReadFile(it.SourcePath); e1 == nil {
					if dstB, e2 := os.ReadFile(destPath); e2 == nil && bytes.Equal(srcB, dstB) {
						sameOrNewerRoot = true
					}
				}
			}
			if sameOrNewerRoot {
				if tErr := m.trashFilePath(destPath); tErr != nil {
					return "", "", fmt.Errorf("recycle previous note mirror %s failed: %w", destPath, tErr)
				}
			} else {
				destPath, _ = nextAvailablePath(targetDir, desiredName)
			}
		} else if destPath != it.SourcePath {
			destPath, _ = nextAvailablePath(targetDir, desiredName)
		}
	}
	if err := os.Rename(it.SourcePath, destPath); err != nil {
		return "", "", err
	}
	return destPath, filepath.Base(destPath), nil
}

func (m *Manager) downloadOneItem(ctx context.Context, cli drive.Client, cfg Config, item ClipItem) error {
	targetDir := filepath.Join(filepath.Clean(cfg.LocalDir), item.SessionDate)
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
			if item.LocalExists {
				return m.recycleItemPaths(item)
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
	m.recordLedger(cfg.DriveFolderID, item.DriveFolderID, item.DriveFileID, item.SessionDate, item.FileName, item.Kind, sizeBytes, modUnix)
	return nil
}

func (m *Manager) recycleItemPaths(item ClipItem) error {
	seen := make(map[string]bool)
	for _, p := range []string{item.SourcePath, item.RootPath, item.OrganizedPath} {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		if st, err := os.Stat(p); err == nil {
			if m.isPathBusy(p, st, m.now()) {
				return fmt.Errorf("%s is currently being written by OBS", item.FileName)
			}
			if tErr := m.trashFilePath(p); tErr != nil {
				return tErr
			}
		}
	}
	return nil
}

func (m *Manager) recycleLocalNonTodayNotes(it ClipItem, activePath string, currentSession string) error {
	if it.Kind == "notes" && it.SessionDate == currentSession {
		return nil
	}
	seen := make(map[string]bool)
	for _, p := range []string{activePath, it.RootPath, it.OrganizedPath} {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		if _, err := os.Stat(p); err == nil {
			if tErr := m.trashFilePath(p); tErr != nil {
				return tErr
			}
		}
	}
	return nil
}

func (m *Manager) trashFilePath(path string) error {
	if m.trashLocal != nil {
		return m.trashLocal(path)
	}
	return sync2way.MoveToRecycleBin(path)
}

func (m *Manager) recordLedger(driveRootID, driveFolderID, driveFileID, sessionDate, fileName, kind string, sizeBytes, modUnix int64) {
	key := sessionDate + "/" + fileName
	syncedNow := m.now().UTC().Format(time.RFC3339)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ledger.Entries == nil {
		m.ledger.Entries = map[string]LedgerEntry{}
	}
	m.ledger.LastSyncedAt = syncedNow
	m.ledger.Entries[key] = LedgerEntry{
		Key:           key,
		SessionDate:   sessionDate,
		FileName:      fileName,
		Kind:          kind,
		SizeBytes:     sizeBytes,
		ModifiedUnix:  modUnix,
		DriveRootID:   driveRootID,
		DriveFolderID: driveFolderID,
		DriveFileID:   driveFileID,
		SyncedAt:      syncedNow,
	}
	_ = m.saveLedgerLocked()
}

func (m *Manager) startTask(ctx context.Context, kind tasks.Kind, title string) (string, context.Context) {
	if m.tracker == nil {
		return "", ctx
	}
	return m.tracker.Start(ctx, kind, title, "Preparing...", "", "obs", 0, true)
}

func (m *Manager) failTask(taskID string, err error) {
	if m.tracker != nil && taskID != "" {
		m.tracker.Fail(taskID, err)
	}
}

func validateSyncConfig(cli drive.Client, cfg Config) error {
	if cli == nil {
		return errors.New("Google Drive client is not connected")
	}
	if strings.TrimSpace(cfg.LocalDir) == "" {
		return errors.New("choose a local OBS clips folder first")
	}
	if strings.TrimSpace(cfg.DriveFolderID) == "" {
		return errors.New("choose a destination Google Drive folder first")
	}
	return nil
}

func validateOBSNewFilename(oldName, expectedKind, rawNew string) (string, error) {
	clean, err := sync2way.ValidateFilename(oldName, rawNew, true)
	if err != nil {
		return "", err
	}
	newKind, ok := classifyOBSFile(clean)
	if !ok || (expectedKind != "" && newKind != expectedKind) {
		return "", fmt.Errorf("keep a supported %s file extension (such as %s)", expectedKind, filepath.Ext(oldName))
	}
	return clean, nil
}

func findGroupInState(state ScanState, sessionDate string) (SessionGroup, bool) {
	for _, g := range state.Sessions {
		if g.SessionDate == sessionDate {
			return g, true
		}
	}
	return SessionGroup{}, false
}

func findClipInState(state ScanState, itemKey string) (SessionGroup, ClipItem, bool) {
	for _, g := range state.Sessions {
		for _, it := range g.Items {
			if it.Key == itemKey {
				return g, it, true
			}
		}
	}
	return SessionGroup{}, ClipItem{}, false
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
