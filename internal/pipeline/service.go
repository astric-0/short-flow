package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"short-flow/internal/ai"
	"short-flow/internal/cache"
	"short-flow/internal/drive"
	"short-flow/internal/media"
	"short-flow/internal/store"
	"short-flow/internal/tasks"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	versionRegex = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])v(\d+)(?:[^a-z0-9]|$)`)
	slugRegex    = regexp.MustCompile(`[^a-z0-9-]+`)
)

// Service orchestrates Drive layout bootstrap, pipeline sync, on-demand video caching,
// timestamped revision feedback, draft promotion, and SHOW-4 AI packaging.
type Service struct {
	mu            sync.Mutex
	indexPath     string
	cacheMgr      *cache.Manager
	mediaSrv      *media.Server
	tracker       *tasks.Tracker
	skillStore    *store.SkillStore
	agentRunner   ai.Runner
	onStateChange func(Snapshot)
	snapshot      Snapshot
	now           func() time.Time
}

// ConfigureAI attaches Skill memory, local agent runner, and optional UI emission callback.
func (s *Service) ConfigureAI(skillStore *store.SkillStore, runner ai.Runner, onStateChange func(Snapshot)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.skillStore = skillStore
	s.agentRunner = runner
	s.onStateChange = onStateChange
}

// NewService loads any cached pipeline index from baseDir/pipeline_index.json.
func NewService(baseDir string, cacheMgr *cache.Manager, mediaSrv *media.Server, tracker *tasks.Tracker) (*Service, error) {
	s := &Service{
		indexPath: filepath.Join(baseDir, "pipeline_index.json"),
		cacheMgr:  cacheMgr,
		mediaSrv:  mediaSrv,
		tracker:   tracker,
		now:       time.Now,
		snapshot:  emptySnapshot(),
	}
	raw, err := readFileIfExists(s.indexPath)
	if err != nil {
		return nil, err
	}
	if len(raw) > 0 {
		var loaded Snapshot
		if json.Unmarshal(raw, &loaded) == nil {
			s.snapshot = normalizeSnapshot(loaded)
		}
	}
	s.refreshCacheFlagsLocked()
	return s, nil
}

// Snapshot returns a copy of the latest locally indexed pipeline state.
func (s *Service) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refreshCacheFlagsLocked()
	return cloneSnapshot(s.snapshot)
}

// BootstrapRoot ensures the ShortFlow Drive hierarchy exists under rootID (or finds/creates rootName in Drive root).
func (s *Service) BootstrapRoot(ctx context.Context, cli drive.Client, rootID, rootName, initialEditor string) (drive.RootLayout, error) {
	if cli == nil {
		return drive.RootLayout{}, errors.New("Google Drive client is not connected")
	}
	if strings.TrimSpace(rootName) == "" {
		rootName = "ShortFlow"
	}
	if strings.TrimSpace(initialEditor) == "" {
		initialEditor = "editor-1"
	}
	if strings.TrimSpace(rootID) == "" {
		rootItem, err := cli.EnsureFolder(ctx, "root", rootName)
		if err != nil {
			return drive.RootLayout{}, fmt.Errorf("ensure Drive root %q: %w", rootName, err)
		}
		rootID = rootItem.ID
		rootName = rootItem.Name
	}

	dumpFolder, err := cli.EnsureFolder(ctx, rootID, "dump")
	if err != nil {
		return drive.RootLayout{}, err
	}
	draftsFolder, err := cli.EnsureFolder(ctx, rootID, "drafts")
	if err != nil {
		return drive.RootLayout{}, err
	}
	editorFolder, err := cli.EnsureFolder(ctx, draftsFolder.ID, initialEditor)
	if err != nil {
		return drive.RootLayout{}, err
	}
	toBeUploadedFolder, err := cli.EnsureFolder(ctx, rootID, "ToBeUploaded")
	if err != nil {
		return drive.RootLayout{}, err
	}
	archiveFolder, err := cli.EnsureFolder(ctx, rootID, "_archive")
	if err != nil {
		return drive.RootLayout{}, err
	}
	archiveDraftsFolder, err := cli.EnsureFolder(ctx, archiveFolder.ID, "drafts")
	if err != nil {
		return drive.RootLayout{}, err
	}
	uploadedFolder, err := cli.EnsureFolder(ctx, rootID, "Uploaded")
	if err != nil {
		return drive.RootLayout{}, err
	}

	layout := drive.RootLayout{
		RootID:          rootID,
		RootName:        rootName,
		DumpID:          dumpFolder.ID,
		DraftsID:        draftsFolder.ID,
		EditorIDs:       map[string]string{initialEditor: editorFolder.ID},
		ToBeUploadedID:  toBeUploadedFolder.ID,
		ArchiveID:       archiveFolder.ID,
		ArchiveDraftsID: archiveDraftsFolder.ID,
		UploadedID:      uploadedFolder.ID,
	}

	s.mu.Lock()
	s.snapshot.Layout = layout
	_ = s.saveIndexLocked()
	s.mu.Unlock()
	return layout, nil
}

// SyncAll scans Drive drafts, ToBeUploaded, and Uploaded, reconciles new editor uploads into state.json, and saves snapshot.
func (s *Service) SyncAll(ctx context.Context, cli drive.Client, rootID, rootName, initialEditor string) (Snapshot, error) {
	taskID, taskCtx := s.startTask(ctx, tasks.KindSync, "Syncing Google Drive", "Checking folders & new drafts", "", "", -1, true)
	layout, err := s.BootstrapRoot(taskCtx, cli, rootID, rootName, initialEditor)
	if err != nil {
		s.failTask(taskID, err)
		return Snapshot{}, err
	}

	editorItems, err := cli.ListChildren(taskCtx, layout.DraftsID)
	if err != nil {
		s.failTask(taskID, err)
		return Snapshot{}, err
	}

	var drafts []ShortState
	var looseDrafts []LooseFile

	for _, edItem := range editorItems {
		if edItem.MimeType != drive.FolderMimeType {
			continue
		}
		layout.EditorIDs[edItem.Name] = edItem.ID
		children, err := cli.ListChildren(taskCtx, edItem.ID)
		if err != nil {
			s.failTask(taskID, err)
			return Snapshot{}, err
		}
		for _, child := range children {
			if child.MimeType != drive.FolderMimeType {
				if isVideoFile(child.Name) {
					looseDrafts = append(looseDrafts, LooseFile{
						DriveFileID:  child.ID,
						Name:         child.Name,
						Editor:       edItem.Name,
						ParentID:     edItem.ID,
						SizeBytes:    child.SizeBytes,
						ModifiedTime: child.ModifiedTime,
						WebViewLink:  child.WebViewLink,
					})
				}
				continue
			}

			st, err := s.reconcileDraftFolder(taskCtx, cli, edItem.Name, child)
			if err != nil {
				s.failTask(taskID, err)
				return Snapshot{}, err
			}
			drafts = append(drafts, st)
		}
	}

	toBeUploaded, err := s.scanPublishedStage(taskCtx, cli, layout.ToBeUploadedID, StageToBeUploaded)
	if err != nil {
		s.failTask(taskID, err)
		return Snapshot{}, err
	}
	uploaded, err := s.scanPublishedStage(taskCtx, cli, layout.UploadedID, StageUploaded)
	if err != nil {
		s.failTask(taskID, err)
		return Snapshot{}, err
	}

	sortShorts(drafts)
	sortShorts(toBeUploaded)
	sortShorts(uploaded)
	sort.Slice(looseDrafts, func(i, j int) bool {
		return looseDrafts[i].ModifiedTime > looseDrafts[j].ModifiedTime
	})

	snap := Snapshot{
		Layout:       layout,
		Drafts:       drafts,
		ToBeUploaded: toBeUploaded,
		Uploaded:     uploaded,
		LooseDrafts:  looseDrafts,
		LastSyncedAt: s.now().UTC().Format(time.RFC3339),
	}

	s.mu.Lock()
	s.snapshot = snap
	s.refreshCacheFlagsLocked()
	_ = s.saveIndexLocked()
	out := cloneSnapshot(s.snapshot)
	s.mu.Unlock()

	s.completeTask(taskID, fmt.Sprintf("%d drafts · %d ready", len(drafts), len(toBeUploaded)))
	return out, nil
}

// WrapLooseAsNewShort turns a loose video file in drafts/<editor>/ into a clean <slug>/v1.mp4 bundle.
func (s *Service) WrapLooseAsNewShort(ctx context.Context, cli drive.Client, looseFileID, editor, desiredSlug string) (Snapshot, error) {
	if cli == nil {
		return Snapshot{}, errors.New("Google Drive client is not connected")
	}
	s.mu.Lock()
	snap := cloneSnapshot(s.snapshot)
	s.mu.Unlock()

	var target *LooseFile
	for i := range snap.LooseDrafts {
		if snap.LooseDrafts[i].DriveFileID == looseFileID {
			target = &snap.LooseDrafts[i]
			break
		}
	}
	if target == nil {
		return Snapshot{}, errors.New("loose draft file not found in latest sync")
	}
	if editor == "" {
		editor = target.Editor
	}
	slug := normalizeSlug(desiredSlug)
	if slug == "" {
		slug = normalizeSlug(strings.TrimSuffix(target.Name, filepath.Ext(target.Name)))
	}
	if slug == "" {
		slug = "short-" + s.now().UTC().Format("20060102-150405")
	}

	editorFolderID := snap.Layout.EditorIDs[editor]
	if editorFolderID == "" {
		editorFolderID = target.ParentID
	}
	shortFolder, err := cli.EnsureFolder(ctx, editorFolderID, slug)
	if err != nil {
		return Snapshot{}, err
	}
	ext := strings.ToLower(filepath.Ext(target.Name))
	if ext == "" {
		ext = ".mp4"
	}
	moved, err := cli.MoveFile(ctx, target.DriveFileID, target.ParentID, shortFolder.ID, "v1"+ext)
	if err != nil {
		return Snapshot{}, err
	}
	st := ShortState{
		SchemaVersion: 1,
		ShortID:       slug,
		Editor:        editor,
		Stage:         StageDraftNeedsReview,
		AIStatus:      AINone,
		LatestVersion: 1,
		Versions: []VersionInfo{{
			Version:      1,
			FileName:     moved.Name,
			DriveFileID:  moved.ID,
			SizeBytes:    target.SizeBytes,
			ModifiedTime: moved.ModifiedTime,
			UploadedAt:   s.now().UTC().Format(time.RFC3339),
		}},
		DriveFolderID:  shortFolder.ID,
		DriveFolderURL: drive.FolderURL(shortFolder.ID),
		UpdatedAt:      s.now().UTC().Format(time.RFC3339),
	}
	if err := s.writeStateToDrive(ctx, cli, shortFolder.ID, st); err != nil {
		return Snapshot{}, err
	}
	return s.SyncAll(ctx, cli, snap.Layout.RootID, snap.Layout.RootName, editor)
}

// AttachLooseToShort moves a loose video file into an existing Short folder as the next version v(N+1).
func (s *Service) AttachLooseToShort(ctx context.Context, cli drive.Client, looseFileID, targetShortID string) (Snapshot, error) {
	if cli == nil {
		return Snapshot{}, errors.New("Google Drive client is not connected")
	}
	s.mu.Lock()
	snap := cloneSnapshot(s.snapshot)
	s.mu.Unlock()

	var targetLoose *LooseFile
	for i := range snap.LooseDrafts {
		if snap.LooseDrafts[i].DriveFileID == looseFileID {
			targetLoose = &snap.LooseDrafts[i]
			break
		}
	}
	if targetLoose == nil {
		return Snapshot{}, errors.New("loose draft file not found")
	}
	var targetShort *ShortState
	for i := range snap.Drafts {
		if snap.Drafts[i].ShortID == targetShortID {
			targetShort = &snap.Drafts[i]
			break
		}
	}
	if targetShort == nil || targetShort.DriveFolderID == "" {
		return Snapshot{}, fmt.Errorf("target draft %q not found", targetShortID)
	}

	nextVer := targetShort.LatestVersion + 1
	ext := strings.ToLower(filepath.Ext(targetLoose.Name))
	if ext == "" {
		ext = ".mp4"
	}
	newName := fmt.Sprintf("v%d%s", nextVer, ext)
	if _, err := cli.MoveFile(ctx, targetLoose.DriveFileID, targetLoose.ParentID, targetShort.DriveFolderID, newName); err != nil {
		return Snapshot{}, err
	}
	return s.SyncAll(ctx, cli, snap.Layout.RootID, snap.Layout.RootName, targetShort.Editor)
}

// EnsureVideoPlayable caches the selected video cut on demand and registers a 127.0.0.1 HTTP Range URL.
func (s *Service) EnsureVideoPlayable(ctx context.Context, cli drive.Client, stageStage, shortID string, version int) (PlaybackResult, error) {
	if s.cacheMgr == nil || s.mediaSrv == nil {
		return PlaybackResult{}, errors.New("cache or media server unavailable")
	}
	st, ver, cacheStage, err := s.findShortVersion(stageStage, shortID, version)
	if err != nil {
		return PlaybackResult{}, err
	}
	spec := cache.Spec{
		Stage:        cacheStage,
		ShortID:      st.ShortID,
		FileName:     ver.FileName,
		DriveFileID:  ver.DriveFileID,
		ModifiedTime: ver.ModifiedTime,
		SizeBytes:    ver.SizeBytes,
	}

	if path, ok := s.cacheMgr.Lookup(spec); ok {
		key := fmt.Sprintf("%s/%s/%s", cacheStage, st.ShortID, ver.FileName)
		return PlaybackResult{
			URL:       s.mediaSrv.Register(key, path),
			LocalPath: path,
			CacheHit:  true,
			FileName:  ver.FileName,
			SizeBytes: ver.SizeBytes,
		}, nil
	}
	if cli == nil {
		return PlaybackResult{}, errors.New("video is not cached locally and Google Drive is not connected")
	}

	taskID, taskCtx := s.startTask(
		ctx,
		tasks.KindCache,
		fmt.Sprintf("Caching %s (%s)", st.ShortID, ver.FileName),
		formatBytesProgress(0, ver.SizeBytes),
		st.ShortID,
		string(st.Stage),
		0,
		true,
	)

	path, hit, err := s.cacheMgr.EnsureCached(taskCtx, spec, cli.DownloadFile, func(downloaded, total int64) {
		pct := -1
		if total > 0 {
			pct = int((downloaded * 100) / total)
		}
		s.updateTask(taskID, pct, formatBytesProgress(downloaded, total))
	})
	if err != nil {
		s.failTask(taskID, err)
		return PlaybackResult{}, err
	}
	s.completeTask(taskID, "Cached locally")

	s.mu.Lock()
	s.refreshCacheFlagsLocked()
	s.mu.Unlock()

	key := fmt.Sprintf("%s/%s/%s", cacheStage, st.ShortID, ver.FileName)
	return PlaybackResult{
		URL:       s.mediaSrv.Register(key, path),
		LocalPath: path,
		CacheHit:  hit,
		FileName:  ver.FileName,
		SizeBytes: ver.SizeBytes,
	}, nil
}

// RequestChanges records timestamped feedback on a draft, writes state.json & feedback.md to Drive, and builds a chat copy message.
func (s *Service) RequestChanges(ctx context.Context, cli drive.Client, shortID string, version int, summary string, notes []FeedbackNote) (FeedbackResult, error) {
	if cli == nil {
		return FeedbackResult{}, errors.New("Google Drive client is not connected")
	}
	summary = strings.TrimSpace(summary)
	cleanedNotes := make([]FeedbackNote, 0, len(notes))
	for _, n := range notes {
		txt := strings.TrimSpace(n.Text)
		if txt == "" {
			continue
		}
		lbl := strings.TrimSpace(n.TimestampLabel)
		if lbl == "" {
			lbl = FormatTimestamp(n.TimestampSec)
		}
		cleanedNotes = append(cleanedNotes, FeedbackNote{
			TimestampSec:   n.TimestampSec,
			TimestampLabel: lbl,
			Text:           txt,
		})
	}
	if summary == "" && len(cleanedNotes) == 0 {
		return FeedbackResult{}, errors.New("enter a feedback summary or at least one timestamp note")
	}

	s.mu.Lock()
	idx := -1
	for i := range s.snapshot.Drafts {
		if s.snapshot.Drafts[i].ShortID == shortID {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.mu.Unlock()
		return FeedbackResult{}, fmt.Errorf("draft %q not found", shortID)
	}
	st := cloneShort(s.snapshot.Drafts[idx])
	s.mu.Unlock()

	if version <= 0 {
		version = st.LatestVersion
	}
	nowStr := s.now().UTC().Format(time.RFC3339)
	round := FeedbackRound{
		Version:   version,
		CreatedAt: nowStr,
		Summary:   summary,
		Notes:     cleanedNotes,
	}
	st.FeedbackRounds = append(st.FeedbackRounds, round)
	st.Stage = StageDraftChangesRequested
	st.UpdatedAt = nowStr
	if st.DriveFolderURL == "" {
		st.DriveFolderURL = drive.FolderURL(st.DriveFolderID)
	}

	if err := s.writeStateToDrive(ctx, cli, st.DriveFolderID, st); err != nil {
		return FeedbackResult{}, err
	}
	fbMD := renderFeedbackMarkdown(st)
	if _, err := cli.UpsertTextFile(ctx, st.DriveFolderID, "feedback.md", "text/markdown", []byte(fbMD)); err != nil {
		return FeedbackResult{}, err
	}

	s.mu.Lock()
	for i := range s.snapshot.Drafts {
		if s.snapshot.Drafts[i].ShortID == shortID {
			s.snapshot.Drafts[i] = st
			break
		}
	}
	_ = s.saveIndexLocked()
	s.mu.Unlock()

	return FeedbackResult{
		State:       st,
		CopyMessage: formatCopyFeedbackMessage(st, round),
	}, nil
}

// ApproveDraft promotes winningVersion into ToBeUploaded/<short>/<YYYY-MM-DD>_<short>.mp4 and archives older draft cuts.
func (s *Service) ApproveDraft(ctx context.Context, cli drive.Client, shortID string, winningVersion int) (Snapshot, error) {
	if cli == nil {
		return Snapshot{}, errors.New("Google Drive client is not connected")
	}
	s.mu.Lock()
	snap := cloneSnapshot(s.snapshot)
	s.mu.Unlock()

	var draft *ShortState
	for i := range snap.Drafts {
		if snap.Drafts[i].ShortID == shortID {
			d := cloneShort(snap.Drafts[i])
			draft = &d
			break
		}
	}
	if draft == nil {
		return Snapshot{}, fmt.Errorf("draft %q not found", shortID)
	}
	if winningVersion <= 0 {
		winningVersion = draft.LatestVersion
	}
	var winningCut *VersionInfo
	for i := range draft.Versions {
		if draft.Versions[i].Version == winningVersion {
			v := draft.Versions[i]
			winningCut = &v
			break
		}
	}
	if winningCut == nil {
		return Snapshot{}, fmt.Errorf("version v%d not found in %q", winningVersion, shortID)
	}

	taskID, taskCtx := s.startTask(ctx, tasks.KindSync, fmt.Sprintf("Promoting %s (v%d)", shortID, winningVersion), "Creating ToBeUploaded bundle", shortID, string(StageToBeUploaded), -1, false)

	tbuFolder, err := cli.EnsureFolder(taskCtx, snap.Layout.ToBeUploadedID, shortID)
	if err != nil {
		s.failTask(taskID, err)
		return Snapshot{}, err
	}
	ext := strings.ToLower(filepath.Ext(winningCut.FileName))
	if ext == "" {
		ext = ".mp4"
	}
	finalName := fmt.Sprintf("%s_%s%s", s.now().UTC().Format("2006-01-02"), shortID, ext)
	copied, err := cli.CopyFile(taskCtx, winningCut.DriveFileID, tbuFolder.ID, finalName)
	if err != nil {
		s.failTask(taskID, err)
		return Snapshot{}, err
	}

	nowStr := s.now().UTC().Format(time.RFC3339)
	promotedState := ShortState{
		SchemaVersion:   1,
		ShortID:         shortID,
		DisplayName:     draft.DisplayName,
		Editor:          draft.Editor,
		Stage:           StageToBeUploaded,
		AIStatus:        AIPending,
		LatestVersion:   1,
		ApprovedVersion: winningVersion,
		Versions: []VersionInfo{{
			Version:      1,
			FileName:     finalName,
			DriveFileID:  copied.ID,
			SizeBytes:    winningCut.SizeBytes,
			ModifiedTime: copied.ModifiedTime,
			UploadedAt:   nowStr,
		}},
		FeedbackRounds: draft.FeedbackRounds,
		DriveFolderID:  tbuFolder.ID,
		DriveFolderURL: drive.FolderURL(tbuFolder.ID),
		UpdatedAt:      nowStr,
	}
	if err := s.writeStateToDrive(taskCtx, cli, tbuFolder.ID, promotedState); err != nil {
		s.failTask(taskID, err)
		return Snapshot{}, err
	}

	// Archive the entire old drafts/<editor>/<short>/ folder under _archive/drafts/<editor>/.
	editorParentID := snap.Layout.EditorIDs[draft.Editor]
	if editorParentID != "" && draft.DriveFolderID != "" {
		archiveEditor, err := cli.EnsureFolder(taskCtx, snap.Layout.ArchiveDraftsID, draft.Editor)
		if err != nil {
			s.failTask(taskID, err)
			return Snapshot{}, err
		}
		if _, err := cli.MoveFile(taskCtx, draft.DriveFolderID, editorParentID, archiveEditor.ID, shortID); err != nil {
			s.failTask(taskID, err)
			return Snapshot{}, err
		}
	}

	// Mirror locally cached video cut if already downloaded so SHOW-4 AI / preview skips re-downloading.
	if s.cacheMgr != nil {
		srcSpec := cache.Spec{
			Stage:        "drafts",
			ShortID:      shortID,
			FileName:     winningCut.FileName,
			DriveFileID:  winningCut.DriveFileID,
			ModifiedTime: winningCut.ModifiedTime,
			SizeBytes:    winningCut.SizeBytes,
		}
		if srcPath, ok := s.cacheMgr.Lookup(srcSpec); ok {
			_, _ = s.cacheMgr.PromoteCopy(srcPath, cache.Spec{
				Stage:        "to_be_uploaded",
				ShortID:      shortID,
				FileName:     finalName,
				DriveFileID:  copied.ID,
				ModifiedTime: copied.ModifiedTime,
				SizeBytes:    winningCut.SizeBytes,
			})
		}
	}

	s.completeTask(taskID, "Promoted to ToBeUploaded")
	return s.SyncAll(ctx, cli, snap.Layout.RootID, snap.Layout.RootName, draft.Editor)
}

// ReturnToDrafts moves a Short from ToBeUploaded back into Drafts (restoring archived cuts if available) without deleting files.
func (s *Service) ReturnToDrafts(ctx context.Context, cli drive.Client, shortID, reason string) (Snapshot, error) {
	if cli == nil {
		return Snapshot{}, errors.New("Google Drive client is not connected")
	}
	s.mu.Lock()
	snap := cloneSnapshot(s.snapshot)
	s.mu.Unlock()

	var target *ShortState
	for i := range snap.ToBeUploaded {
		if snap.ToBeUploaded[i].ShortID == shortID {
			c := cloneShort(snap.ToBeUploaded[i])
			target = &c
			break
		}
	}
	if target == nil || target.DriveFolderID == "" {
		return Snapshot{}, fmt.Errorf("short %q not found in ToBeUploaded", shortID)
	}
	if snap.Layout.DraftsID == "" || snap.Layout.ToBeUploadedID == "" || snap.Layout.ArchiveID == "" {
		return Snapshot{}, errors.New("Drive layout incomplete; sync Google Drive first")
	}

	taskID, taskCtx := s.startTask(ctx, tasks.KindSync, "Returning "+shortID+" to Drafts", "Moving Drive bundle back to drafts", shortID, string(StageDraftNeedsReview), -1, false)

	editor := strings.TrimSpace(target.Editor)
	if editor == "" {
		editor = "editor-1"
	}
	draftsEditorFolder, err := cli.EnsureFolder(taskCtx, snap.Layout.DraftsID, editor)
	if err != nil {
		s.failTask(taskID, err)
		return Snapshot{}, err
	}

	findSubfolder := func(parentID, name string) (*drive.Item, error) {
		children, lErr := cli.ListChildren(taskCtx, parentID)
		if lErr != nil {
			return nil, lErr
		}
		for i := range children {
			if children[i].MimeType == drive.FolderMimeType && children[i].Name == name {
				cp := children[i]
				return &cp, nil
			}
		}
		return nil, nil
	}

	existingInDrafts, err := findSubfolder(draftsEditorFolder.ID, target.ShortID)
	if err != nil {
		s.failTask(taskID, err)
		return Snapshot{}, err
	}

	var archivedDraftFolder *drive.Item
	var archivedEditorID string
	if snap.Layout.ArchiveDraftsID != "" {
		if archEd, aErr := findSubfolder(snap.Layout.ArchiveDraftsID, editor); aErr == nil && archEd != nil {
			archivedEditorID = archEd.ID
			if archShort, sErr := findSubfolder(archEd.ID, target.ShortID); sErr == nil && archShort != nil {
				archivedDraftFolder = archShort
			}
		}
	}

	destName := target.ShortID
	if existingInDrafts != nil {
		destName = uniqueDraftSlug(snap.Drafts, target.ShortID+"-rework")
	}

	var restoredFolder drive.Item
	if archivedDraftFolder != nil {
		restoredFolder, err = cli.MoveFile(taskCtx, archivedDraftFolder.ID, archivedEditorID, draftsEditorFolder.ID, destName)
		if err != nil {
			s.failTask(taskID, err)
			return Snapshot{}, err
		}
		// Archive the promoted ToBeUploaded bundle under _archive/to_be_uploaded/ safely without deleting files.
		archiveTBU, err := cli.EnsureFolder(taskCtx, snap.Layout.ArchiveID, "to_be_uploaded")
		if err != nil {
			s.failTask(taskID, err)
			return Snapshot{}, err
		}
		archiveName := target.ShortID
		if clash, _ := findSubfolder(archiveTBU.ID, archiveName); clash != nil {
			archiveName = fmt.Sprintf("%s-%s", target.ShortID, s.now().UTC().Format("20060102-150405"))
		}
		if _, err := cli.MoveFile(taskCtx, target.DriveFolderID, snap.Layout.ToBeUploadedID, archiveTBU.ID, archiveName); err != nil {
			s.failTask(taskID, err)
			return Snapshot{}, err
		}
	} else {
		restoredFolder, err = cli.MoveFile(taskCtx, target.DriveFolderID, snap.Layout.ToBeUploadedID, draftsEditorFolder.ID, destName)
		if err != nil {
			s.failTask(taskID, err)
			return Snapshot{}, err
		}
		if s.cacheMgr != nil {
			for _, v := range target.Versions {
				_ = s.cacheMgr.MoveCachedFile("to_be_uploaded", target.ShortID, v.FileName, "drafts", destName, v.FileName, v.DriveFileID, v.ModifiedTime, v.SizeBytes)
			}
		}
	}

	restored, err := s.reconcileDraftFolder(taskCtx, cli, editor, restoredFolder)
	if err != nil {
		s.failTask(taskID, err)
		return Snapshot{}, err
	}
	if restored.DisplayName == "" && target.DisplayName != "" {
		restored.DisplayName = target.DisplayName
	}
	if len(restored.FeedbackRounds) == 0 && len(target.FeedbackRounds) > 0 {
		restored.FeedbackRounds = target.FeedbackRounds
	}

	nowStr := s.now().UTC().Format(time.RFC3339)
	restored.AIStatus = AINone
	restored.AIError = ""
	restored.UpdatedAt = nowStr

	trimmedReason := strings.TrimSpace(reason)
	if trimmedReason != "" {
		restored.FeedbackRounds = append(restored.FeedbackRounds, FeedbackRound{
			Version:   restored.LatestVersion,
			CreatedAt: nowStr,
			Summary:   trimmedReason,
			Notes:     []FeedbackNote{},
		})
		restored.Stage = StageDraftChangesRequested
		fbMD := renderFeedbackMarkdown(restored)
		if _, err := cli.UpsertTextFile(taskCtx, restored.DriveFolderID, "feedback.md", "text/markdown", []byte(fbMD)); err != nil {
			s.failTask(taskID, err)
			return Snapshot{}, err
		}
	} else {
		restored.Stage = StageDraftNeedsReview
	}

	if err := s.writeStateToDrive(taskCtx, cli, restored.DriveFolderID, restored); err != nil {
		s.failTask(taskID, err)
		return Snapshot{}, err
	}

	s.completeTask(taskID, "Returned to Drafts")
	return s.SyncAll(ctx, cli, snap.Layout.RootID, snap.Layout.RootName, editor)
}

// UploadFileToFolder streams a local file into any Google Drive folder with live task progress.
func (s *Service) UploadFileToFolder(
	ctx context.Context,
	cli drive.Client,
	parentFolderID, folderDisplayName, localFilePath, targetFileName string,
) (drive.Item, error) {
	if cli == nil {
		return drive.Item{}, errors.New("Google Drive client is not connected")
	}
	if strings.TrimSpace(parentFolderID) == "" {
		return drive.Item{}, errors.New("target Google Drive folder is required")
	}
	cleanPath := filepath.Clean(localFilePath)
	f, err := os.Open(cleanPath)
	if err != nil {
		return drive.Item{}, fmt.Errorf("open local file %s: %w", cleanPath, err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return drive.Item{}, err
	}
	if info.IsDir() {
		return drive.Item{}, fmt.Errorf("%s is a folder; select files to upload", cleanPath)
	}
	if strings.TrimSpace(targetFileName) == "" {
		targetFileName = filepath.Base(cleanPath)
	}
	if strings.TrimSpace(folderDisplayName) == "" {
		folderDisplayName = "Google Drive"
	}

	sizeBytes := info.Size()
	taskID, taskCtx := s.startTask(
		ctx,
		tasks.KindUpload,
		fmt.Sprintf("Uploading %s → %s", targetFileName, folderDisplayName),
		formatBytesProgress(0, sizeBytes),
		"",
		"",
		0,
		true,
	)

	mimeType := detectMimeType(targetFileName)
	uploaded, err := cli.UploadFile(taskCtx, parentFolderID, targetFileName, mimeType, f, sizeBytes, func(done, total int64) {
		if total <= 0 {
			total = sizeBytes
		}
		pct := -1
		if total > 0 {
			pct = int((done * 100) / total)
		}
		s.updateTask(taskID, pct, formatBytesProgress(done, total))
	})
	if err != nil {
		s.failTask(taskID, err)
		return drive.Item{}, err
	}
	s.completeTask(taskID, fmt.Sprintf("Uploaded to %s", folderDisplayName))
	return uploaded, nil
}

// RenameShort updates displayName and/or renames the Short's Drive folder slug and local cache directory.
func (s *Service) RenameShort(ctx context.Context, cli drive.Client, stageKey, shortID, newDisplayName, newSlug string) (Snapshot, error) {
	if cli == nil {
		return Snapshot{}, errors.New("Google Drive client is not connected")
	}
	s.mu.Lock()
	snap := cloneSnapshot(s.snapshot)
	s.mu.Unlock()

	list, cacheStage := stageSliceAndCache(&snap, stageKey)
	idx := -1
	for i := range *list {
		if (*list)[i].ShortID == shortID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Snapshot{}, fmt.Errorf("short %q not found", shortID)
	}
	st := cloneShort((*list)[idx])
	st.DisplayName = strings.TrimSpace(newDisplayName)

	cleanedSlug := normalizeSlug(newSlug)
	if cleanedSlug != "" && cleanedSlug != st.ShortID {
		for _, other := range *list {
			if other.ShortID == cleanedSlug {
				return Snapshot{}, fmt.Errorf("a short named %q already exists in this stage", cleanedSlug)
			}
		}
		parentID := parentFolderForShort(snap.Layout, stageKey, st.Editor)
		if parentID == "" || st.DriveFolderID == "" {
			return Snapshot{}, errors.New("Drive folder metadata missing; sync Drive first")
		}
		if _, err := cli.MoveFile(ctx, st.DriveFolderID, parentID, parentID, cleanedSlug); err != nil {
			return Snapshot{}, err
		}
		if s.cacheMgr != nil {
			if err := s.cacheMgr.RenameShortDir(cacheStage, st.ShortID, cleanedSlug); err != nil {
				return Snapshot{}, err
			}
		}

		// Keep promoted <YYYY-MM-DD>_<slug>.<ext> filename consistent in ToBeUploaded/Uploaded.
		if (cacheStage == "to_be_uploaded" || cacheStage == "uploaded") && len(st.Versions) > 0 {
			oldPrefix := "_" + st.ShortID
			for vi := range st.Versions {
				v := &st.Versions[vi]
				ext := filepath.Ext(v.FileName)
				base := strings.TrimSuffix(v.FileName, ext)
				if strings.HasSuffix(base, oldPrefix) {
					newName := strings.TrimSuffix(base, oldPrefix) + "_" + cleanedSlug + ext
					moved, err := cli.MoveFile(ctx, v.DriveFileID, st.DriveFolderID, st.DriveFolderID, newName)
					if err != nil {
						return Snapshot{}, err
					}
					if s.cacheMgr != nil {
						_ = s.cacheMgr.MoveCachedFile(cacheStage, cleanedSlug, v.FileName, cacheStage, cleanedSlug, moved.Name, moved.ID, moved.ModifiedTime, v.SizeBytes)
					}
					v.FileName = moved.Name
					if moved.ModifiedTime != "" {
						v.ModifiedTime = moved.ModifiedTime
					}
				}
			}
		}
		st.ShortID = cleanedSlug
	}

	st.UpdatedAt = s.now().UTC().Format(time.RFC3339)
	if st.DriveFolderID != "" {
		if err := s.writeStateToDrive(ctx, cli, st.DriveFolderID, st); err != nil {
			return Snapshot{}, err
		}
	}

	(*list)[idx] = st
	sortShorts(*list)

	s.mu.Lock()
	s.snapshot = snap
	s.refreshCacheFlagsLocked()
	_ = s.saveIndexLocked()
	out := cloneSnapshot(s.snapshot)
	s.mu.Unlock()
	return out, nil
}

// RenameVideoFile renames an individual cut inside Drive, state.json, and local cache without losing its version index.
func (s *Service) RenameVideoFile(ctx context.Context, cli drive.Client, stageKey, shortID string, version int, newFileName string) (Snapshot, error) {
	if cli == nil {
		return Snapshot{}, errors.New("Google Drive client is not connected")
	}
	cleanName := sanitizeFileRename(newFileName)
	if cleanName == "" {
		return Snapshot{}, errors.New("file name cannot be empty")
	}

	s.mu.Lock()
	snap := cloneSnapshot(s.snapshot)
	s.mu.Unlock()

	list, cacheStage := stageSliceAndCache(&snap, stageKey)
	idx := -1
	for i := range *list {
		if (*list)[i].ShortID == shortID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Snapshot{}, fmt.Errorf("short %q not found", shortID)
	}
	st := cloneShort((*list)[idx])

	vIdx := -1
	for i := range st.Versions {
		if st.Versions[i].Version == version {
			vIdx = i
			break
		}
	}
	if vIdx < 0 {
		return Snapshot{}, fmt.Errorf("version v%d not found in %q", version, shortID)
	}
	orig := st.Versions[vIdx]
	if filepath.Ext(cleanName) == "" {
		ext := filepath.Ext(orig.FileName)
		if ext == "" {
			ext = ".mp4"
		}
		cleanName += ext
	}
	if cleanName == orig.FileName {
		return snap, nil
	}

	moved, err := cli.MoveFile(ctx, orig.DriveFileID, st.DriveFolderID, st.DriveFolderID, cleanName)
	if err != nil {
		return Snapshot{}, err
	}
	if s.cacheMgr != nil {
		if err := s.cacheMgr.MoveCachedFile(cacheStage, st.ShortID, orig.FileName, cacheStage, st.ShortID, moved.Name, moved.ID, moved.ModifiedTime, orig.SizeBytes); err != nil {
			return Snapshot{}, err
		}
	}
	st.Versions[vIdx].FileName = moved.Name
	if moved.ModifiedTime != "" {
		st.Versions[vIdx].ModifiedTime = moved.ModifiedTime
	}
	st.HasDistinctGroups = !st.SingleShortConfirmed && hasDistinctVideoStems(st.Versions)
	st.UpdatedAt = s.now().UTC().Format(time.RFC3339)

	if err := s.writeStateToDrive(ctx, cli, st.DriveFolderID, st); err != nil {
		return Snapshot{}, err
	}

	(*list)[idx] = st
	s.mu.Lock()
	s.snapshot = snap
	s.refreshCacheFlagsLocked()
	_ = s.saveIndexLocked()
	out := cloneSnapshot(s.snapshot)
	s.mu.Unlock()
	return out, nil
}

// SplitVideoToNewShort extracts a single cut from a multi-file Draft folder into its own <newSlug>/ bundle.
func (s *Service) SplitVideoToNewShort(ctx context.Context, cli drive.Client, sourceShortID string, version int, newSlug string) (Snapshot, error) {
	if cli == nil {
		return Snapshot{}, errors.New("Google Drive client is not connected")
	}
	s.mu.Lock()
	snap := cloneSnapshot(s.snapshot)
	s.mu.Unlock()

	srcIdx := -1
	for i := range snap.Drafts {
		if snap.Drafts[i].ShortID == sourceShortID {
			srcIdx = i
			break
		}
	}
	if srcIdx < 0 {
		return Snapshot{}, fmt.Errorf("draft %q not found", sourceShortID)
	}
	src := cloneShort(snap.Drafts[srcIdx])
	if len(src.Versions) < 2 {
		return Snapshot{}, errors.New("this Short only has one video; use Rename instead")
	}

	var cut *VersionInfo
	remaining := make([]VersionInfo, 0, len(src.Versions)-1)
	for i := range src.Versions {
		if src.Versions[i].Version == version && cut == nil {
			v := src.Versions[i]
			cut = &v
		} else {
			remaining = append(remaining, src.Versions[i])
		}
	}
	if cut == nil {
		return Snapshot{}, fmt.Errorf("version v%d not found in %q", version, sourceShortID)
	}

	targetSlug := normalizeSlug(newSlug)
	if targetSlug == "" {
		stem := batchStem(cut.FileName)
		if stem == "" {
			stem = sourceShortID + "-split"
		}
		targetSlug = uniqueDraftSlug(snap.Drafts, stem)
	} else {
		for _, d := range snap.Drafts {
			if d.ShortID == targetSlug {
				return Snapshot{}, fmt.Errorf("draft %q already exists", targetSlug)
			}
		}
	}

	editorID := snap.Layout.EditorIDs[src.Editor]
	if editorID == "" {
		return Snapshot{}, fmt.Errorf("editor lane %q missing", src.Editor)
	}
	newFolder, err := cli.EnsureFolder(ctx, editorID, targetSlug)
	if err != nil {
		return Snapshot{}, err
	}
	moved, err := cli.MoveFile(ctx, cut.DriveFileID, src.DriveFolderID, newFolder.ID, cut.FileName)
	if err != nil {
		return Snapshot{}, err
	}
	if s.cacheMgr != nil {
		_ = s.cacheMgr.MoveCachedFile("drafts", src.ShortID, cut.FileName, "drafts", targetSlug, moved.Name, moved.ID, moved.ModifiedTime, cut.SizeBytes)
	}

	nowStr := s.now().UTC().Format(time.RFC3339)
	newState := ShortState{
		SchemaVersion: 1,
		ShortID:       targetSlug,
		Editor:        src.Editor,
		Stage:         StageDraftNeedsReview,
		AIStatus:      AINone,
		LatestVersion: 1,
		Versions: []VersionInfo{{
			Version:      1,
			FileName:     moved.Name,
			DriveFileID:  moved.ID,
			SizeBytes:    cut.SizeBytes,
			ModifiedTime: moved.ModifiedTime,
			UploadedAt:   cut.UploadedAt,
		}},
		DriveFolderID:  newFolder.ID,
		DriveFolderURL: drive.FolderURL(newFolder.ID),
		UpdatedAt:      nowStr,
	}
	if err := s.writeStateToDrive(ctx, cli, newFolder.ID, newState); err != nil {
		return Snapshot{}, err
	}

	src.Versions = remaining
	if len(remaining) > 0 {
		src.LatestVersion = remaining[len(remaining)-1].Version
	}
	src.HasDistinctGroups = !src.SingleShortConfirmed && hasDistinctVideoStems(src.Versions)
	src.UpdatedAt = nowStr
	if err := s.writeStateToDrive(ctx, cli, src.DriveFolderID, src); err != nil {
		return Snapshot{}, err
	}

	return s.SyncAll(ctx, cli, snap.Layout.RootID, snap.Layout.RootName, src.Editor)
}

// SplitBatchFolderByName groups videos inside a batch Draft folder by filename stem (preserving _v1/_v2 together) into separate Short folders.
func (s *Service) SplitBatchFolderByName(ctx context.Context, cli drive.Client, sourceShortID string) (Snapshot, error) {
	if cli == nil {
		return Snapshot{}, errors.New("Google Drive client is not connected")
	}
	s.mu.Lock()
	snap := cloneSnapshot(s.snapshot)
	s.mu.Unlock()

	var src *ShortState
	for i := range snap.Drafts {
		if snap.Drafts[i].ShortID == sourceShortID {
			d := cloneShort(snap.Drafts[i])
			src = &d
			break
		}
	}
	if src == nil {
		return Snapshot{}, fmt.Errorf("draft %q not found", sourceShortID)
	}

	groups := groupVersionsByStem(src.Versions, sourceShortID)
	if len(groups) < 2 {
		return Snapshot{}, errors.New("videos in this folder do not form multiple distinct Short groups")
	}
	editorID := snap.Layout.EditorIDs[src.Editor]
	if editorID == "" {
		return Snapshot{}, fmt.Errorf("editor lane %q missing", src.Editor)
	}

	stems := make([]string, 0, len(groups))
	for stem := range groups {
		stems = append(stems, stem)
	}
	sort.Strings(stems)

	usedSlugs := append([]ShortState(nil), snap.Drafts...)
	for _, stem := range stems {
		cuts := groups[stem]
		targetSlug := uniqueDraftSlug(usedSlugs, stem)
		usedSlugs = append(usedSlugs, ShortState{ShortID: targetSlug})

		folder, err := cli.EnsureFolder(ctx, editorID, targetSlug)
		if err != nil {
			return Snapshot{}, err
		}
		for _, c := range cuts {
			moved, err := cli.MoveFile(ctx, c.DriveFileID, src.DriveFolderID, folder.ID, c.FileName)
			if err != nil {
				return Snapshot{}, err
			}
			if s.cacheMgr != nil {
				_ = s.cacheMgr.MoveCachedFile("drafts", src.ShortID, c.FileName, "drafts", targetSlug, moved.Name, moved.ID, moved.ModifiedTime, c.SizeBytes)
			}
		}
	}

	// Archive the emptied batch container under _archive/drafts/<editor>/ without deleting anything.
	if snap.Layout.ArchiveDraftsID != "" && src.DriveFolderID != "" {
		archEd, err := cli.EnsureFolder(ctx, snap.Layout.ArchiveDraftsID, src.Editor)
		if err == nil {
			_, _ = cli.MoveFile(ctx, src.DriveFolderID, editorID, archEd.ID, src.ShortID+"-batch")
		}
	}

	return s.SyncAll(ctx, cli, snap.Layout.RootID, snap.Layout.RootName, src.Editor)
}

// ConfirmSingleShort dismisses batch-split warnings for a folder whose files truly belong to one Short.
func (s *Service) ConfirmSingleShort(ctx context.Context, cli drive.Client, shortID string) (Snapshot, error) {
	if cli == nil {
		return Snapshot{}, errors.New("Google Drive client is not connected")
	}
	s.mu.Lock()
	snap := cloneSnapshot(s.snapshot)
	s.mu.Unlock()

	idx := -1
	for i := range snap.Drafts {
		if snap.Drafts[i].ShortID == shortID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Snapshot{}, fmt.Errorf("draft %q not found", shortID)
	}
	st := cloneShort(snap.Drafts[idx])
	st.SingleShortConfirmed = true
	st.HasDistinctGroups = false
	st.UpdatedAt = s.now().UTC().Format(time.RFC3339)

	if err := s.writeStateToDrive(ctx, cli, st.DriveFolderID, st); err != nil {
		return Snapshot{}, err
	}
	snap.Drafts[idx] = st

	s.mu.Lock()
	s.snapshot = snap
	_ = s.saveIndexLocked()
	out := cloneSnapshot(s.snapshot)
	s.mu.Unlock()
	return out, nil
}

// UploadNewShortDraft creates drafts/<editor>/<slug>/v1.<ext> from a local video file and mirrors it to cache.
func (s *Service) UploadNewShortDraft(
	ctx context.Context,
	cli drive.Client,
	rootID, rootName, editor, desiredSlug, localFilePath string,
) (Snapshot, error) {
	if cli == nil {
		return Snapshot{}, errors.New("Google Drive client is not connected")
	}
	if strings.TrimSpace(editor) == "" {
		editor = "editor-1"
	}
	layout, err := s.BootstrapRoot(ctx, cli, rootID, rootName, editor)
	if err != nil {
		return Snapshot{}, err
	}
	editorFolder, err := cli.EnsureFolder(ctx, layout.DraftsID, editor)
	if err != nil {
		return Snapshot{}, err
	}
	baseName := filepath.Base(localFilePath)
	ext := strings.ToLower(filepath.Ext(baseName))
	if ext == "" {
		ext = ".mp4"
	}
	slug := normalizeSlug(desiredSlug)
	if slug == "" {
		slug = normalizeSlug(strings.TrimSuffix(baseName, filepath.Ext(baseName)))
	}
	if slug == "" {
		slug = "short-" + s.now().UTC().Format("20060102-150405")
	}
	shortFolder, err := cli.EnsureFolder(ctx, editorFolder.ID, slug)
	if err != nil {
		return Snapshot{}, err
	}
	targetName := "v1" + ext
	uploaded, err := s.UploadFileToFolder(ctx, cli, shortFolder.ID, "drafts/"+editor+"/"+slug, localFilePath, targetName)
	if err != nil {
		return Snapshot{}, err
	}
	if s.cacheMgr != nil {
		_, _ = s.cacheMgr.PromoteCopy(localFilePath, cache.Spec{
			Stage:        "drafts",
			ShortID:      slug,
			FileName:     uploaded.Name,
			DriveFileID:  uploaded.ID,
			ModifiedTime: uploaded.ModifiedTime,
			SizeBytes:    uploaded.SizeBytes,
		})
	}
	return s.SyncAll(ctx, cli, layout.RootID, layout.RootName, editor)
}

// UploadNextDraftVersion uploads a local cut into an existing Short's Drive folder as v(N+1) and mirrors it to cache.
func (s *Service) UploadNextDraftVersion(ctx context.Context, cli drive.Client, shortID, localFilePath string) (Snapshot, error) {
	if cli == nil {
		return Snapshot{}, errors.New("Google Drive client is not connected")
	}
	s.mu.Lock()
	snap := cloneSnapshot(s.snapshot)
	s.mu.Unlock()

	var target *ShortState
	for i := range snap.Drafts {
		if snap.Drafts[i].ShortID == shortID {
			d := cloneShort(snap.Drafts[i])
			target = &d
			break
		}
	}
	if target == nil || target.DriveFolderID == "" {
		return Snapshot{}, fmt.Errorf("draft %q not found", shortID)
	}
	ext := strings.ToLower(filepath.Ext(localFilePath))
	if ext == "" {
		ext = ".mp4"
	}
	nextName := fmt.Sprintf("v%d%s", target.LatestVersion+1, ext)
	uploaded, err := s.UploadFileToFolder(ctx, cli, target.DriveFolderID, "drafts/"+target.Editor+"/"+shortID, localFilePath, nextName)
	if err != nil {
		return Snapshot{}, err
	}
	if s.cacheMgr != nil {
		_, _ = s.cacheMgr.PromoteCopy(localFilePath, cache.Spec{
			Stage:        "drafts",
			ShortID:      shortID,
			FileName:     uploaded.Name,
			DriveFileID:  uploaded.ID,
			ModifiedTime: uploaded.ModifiedTime,
			SizeBytes:    uploaded.SizeBytes,
		})
	}
	return s.SyncAll(ctx, cli, snap.Layout.RootID, snap.Layout.RootName, target.Editor)
}

func (s *Service) reconcileDraftFolder(ctx context.Context, cli drive.Client, editor string, folder drive.Item) (ShortState, error) {
	children, err := cli.ListChildren(ctx, folder.ID)
	if err != nil {
		return ShortState{}, err
	}

	var stateFile *drive.Item
	var videos []drive.Item
	for i := range children {
		c := children[i]
		if c.Name == "state.json" {
			stateFile = &c
		} else if c.MimeType != drive.FolderMimeType && isVideoFile(c.Name) {
			videos = append(videos, c)
		}
	}

	var st ShortState
	stateExists := false
	if stateFile != nil {
		if raw, err := cli.ReadFile(ctx, stateFile.ID); err == nil && json.Unmarshal(raw, &st) == nil {
			stateExists = true
		}
	}
	if !stateExists {
		st = ShortState{
			SchemaVersion: 1,
			ShortID:       folder.Name,
			Editor:        editor,
			Stage:         StageDraftNeedsReview,
			AIStatus:      AINone,
		}
	}
	st.ShortID = folder.Name
	st.Editor = editor
	st.DriveFolderID = folder.ID
	st.DriveFolderURL = drive.FolderURL(folder.ID)
	if st.Stage == "" {
		st.Stage = StageDraftNeedsReview
	}

	byID := make(map[string]VersionInfo, len(st.Versions))
	maxVer := 0
	for _, v := range st.Versions {
		byID[v.DriveFileID] = v
		if v.Version > maxVer {
			maxVer = v.Version
		}
	}

	sort.Slice(videos, func(i, j int) bool {
		vi, oki := parseVersionNumber(videos[i].Name)
		vj, okj := parseVersionNumber(videos[j].Name)
		if oki && okj && vi != vj {
			return vi < vj
		}
		if videos[i].CreatedTime != videos[j].CreatedTime {
			return videos[i].CreatedTime < videos[j].CreatedTime
		}
		return videos[i].Name < videos[j].Name
	})

	changed := !stateExists
	updatedVersions := make([]VersionInfo, 0, len(videos))
	newCutAdded := false
	for _, vid := range videos {
		if existing, ok := byID[vid.ID]; ok {
			if existing.FileName != vid.Name || existing.ModifiedTime != vid.ModifiedTime || existing.SizeBytes != vid.SizeBytes {
				existing.FileName = vid.Name
				existing.ModifiedTime = vid.ModifiedTime
				existing.SizeBytes = vid.SizeBytes
				changed = true
			}
			updatedVersions = append(updatedVersions, existing)
			continue
		}
		verNum, ok := parseVersionNumber(vid.Name)
		if !ok || versionUsed(updatedVersions, verNum) {
			maxVer++
			verNum = maxVer
		} else if verNum > maxVer {
			maxVer = verNum
		}
		uploadedAt := vid.CreatedTime
		if uploadedAt == "" {
			uploadedAt = vid.ModifiedTime
		}
		if uploadedAt == "" {
			uploadedAt = s.now().UTC().Format(time.RFC3339)
		}
		updatedVersions = append(updatedVersions, VersionInfo{
			Version:      verNum,
			FileName:     vid.Name,
			DriveFileID:  vid.ID,
			SizeBytes:    vid.SizeBytes,
			ModifiedTime: vid.ModifiedTime,
			UploadedAt:   uploadedAt,
		})
		newCutAdded = true
		changed = true
	}

	sort.Slice(updatedVersions, func(i, j int) bool {
		return updatedVersions[i].Version < updatedVersions[j].Version
	})
	st.Versions = updatedVersions
	if len(updatedVersions) > 0 {
		st.LatestVersion = updatedVersions[len(updatedVersions)-1].Version
	}
	if len(st.FeedbackRounds) > 0 {
		st.SingleShortConfirmed = true
	}
	st.HasDistinctGroups = !st.SingleShortConfirmed && hasDistinctVideoStems(updatedVersions)
	if newCutAdded {
		st.Stage = StageDraftNeedsReview
	}
	if changed {
		st.UpdatedAt = s.now().UTC().Format(time.RFC3339)
		if err := s.writeStateToDrive(ctx, cli, folder.ID, st); err != nil {
			return ShortState{}, err
		}
	}
	return st, nil
}

func (s *Service) scanPublishedStage(ctx context.Context, cli drive.Client, parentID string, stage Stage) ([]ShortState, error) {
	items, err := cli.ListChildren(ctx, parentID)
	if err != nil {
		return nil, err
	}
	var out []ShortState
	for _, folder := range items {
		if folder.MimeType != drive.FolderMimeType {
			continue
		}
		children, err := cli.ListChildren(ctx, folder.ID)
		if err != nil {
			return nil, err
		}
		var stateFile *drive.Item
		var metaFile *drive.Item
		var videos []drive.Item
		for i := range children {
			c := children[i]
			switch {
			case c.Name == "state.json":
				stateFile = &c
			case c.Name == "meta.json":
				metaFile = &c
			case c.MimeType != drive.FolderMimeType && isVideoFile(c.Name):
				videos = append(videos, c)
			}
		}
		var st ShortState
		if stateFile != nil {
			if raw, err := cli.ReadFile(ctx, stateFile.ID); err == nil {
				_ = json.Unmarshal(raw, &st)
			}
		}
		if st.ShortID == "" {
			st.SchemaVersion = 1
			st.ShortID = folder.Name
			st.Stage = stage
			if stage == StageToBeUploaded {
				st.AIStatus = AIPending
			} else {
				st.AIStatus = AIReady
			}
			for idx, v := range videos {
				st.Versions = append(st.Versions, VersionInfo{
					Version:      idx + 1,
					FileName:     v.Name,
					DriveFileID:  v.ID,
					SizeBytes:    v.SizeBytes,
					ModifiedTime: v.ModifiedTime,
					UploadedAt:   v.CreatedTime,
				})
			}
			if len(st.Versions) > 0 {
				st.LatestVersion = st.Versions[len(st.Versions)-1].Version
			}
		}
		st.Stage = stage
		st.ShortID = folder.Name
		st.DriveFolderID = folder.ID
		st.DriveFolderURL = drive.FolderURL(folder.ID)
		if metaFile != nil {
			if rawMeta, mErr := cli.ReadFile(ctx, metaFile.ID); mErr == nil {
				if parsedMeta, pErr := ai.ParseAndNormalizeMeta(rawMeta, "", folder.Name, nil, s.now()); pErr == nil {
					st.Meta = &parsedMeta
					if st.AIStatus == "" || st.AIStatus == AIPending || st.AIStatus == AINone {
						st.AIStatus = AIDone
					}
				}
			}
		}
		if st.Versions == nil {
			st.Versions = []VersionInfo{}
		}
		if st.FeedbackRounds == nil {
			st.FeedbackRounds = []FeedbackRound{}
		}
		if st.AIBrief != nil && st.AIBrief.StyleChips == nil {
			st.AIBrief.StyleChips = []string{}
		}
		out = append(out, st)
	}
	return out, nil
}

func (s *Service) findShortVersion(stageKey, shortID string, version int) (ShortState, VersionInfo, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var list []ShortState
	cacheStage := "drafts"
	switch stageKey {
	case "to_be_uploaded":
		list = s.snapshot.ToBeUploaded
		cacheStage = "to_be_uploaded"
	case "uploaded":
		list = s.snapshot.Uploaded
		cacheStage = "uploaded"
	default:
		list = s.snapshot.Drafts
		cacheStage = "drafts"
	}

	for _, st := range list {
		if st.ShortID != shortID {
			continue
		}
		if len(st.Versions) == 0 {
			return ShortState{}, VersionInfo{}, "", fmt.Errorf("short %q has no video versions", shortID)
		}
		if version <= 0 {
			version = st.LatestVersion
		}
		for _, v := range st.Versions {
			if v.Version == version {
				return st, v, cacheStage, nil
			}
		}
		return st, st.Versions[len(st.Versions)-1], cacheStage, nil
	}
	return ShortState{}, VersionInfo{}, "", fmt.Errorf("short %q not found in %s", shortID, cacheStage)
}

func (s *Service) refreshCacheFlagsLocked() {
	if s.cacheMgr == nil {
		return
	}
	mark := func(list []ShortState, stage string) {
		for i := range list {
			for j := range list[i].Versions {
				v := &list[i].Versions[j]
				_, ok := s.cacheMgr.Lookup(cache.Spec{
					Stage:        stage,
					ShortID:      list[i].ShortID,
					FileName:     v.FileName,
					DriveFileID:  v.DriveFileID,
					ModifiedTime: v.ModifiedTime,
					SizeBytes:    v.SizeBytes,
				})
				v.Cached = ok
			}
		}
	}
	mark(s.snapshot.Drafts, "drafts")
	mark(s.snapshot.ToBeUploaded, "to_be_uploaded")
	mark(s.snapshot.Uploaded, "uploaded")
}

// RefreshCacheFlags recomputes local cache presence badges across all stages and notifies the UI.
func (s *Service) RefreshCacheFlags() Snapshot {
	s.mu.Lock()
	s.refreshCacheFlagsLocked()
	_ = s.saveIndexLocked()
	snap := cloneSnapshot(s.snapshot)
	cb := s.onStateChange
	s.mu.Unlock()
	if cb != nil {
		cb(snap)
	}
	return snap
}

func (s *Service) writeStateToDrive(ctx context.Context, cli drive.Client, folderID string, st ShortState) error {
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	_, err = cli.UpsertTextFile(ctx, folderID, "state.json", "application/json", append(raw, '\n'))
	return err
}

func (s *Service) saveIndexLocked() error {
	raw, err := json.MarshalIndent(s.snapshot, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteAtomic(s.indexPath, append(raw, '\n'))
}

func (s *Service) startTask(ctx context.Context, kind tasks.Kind, title, detail, shortID, stage string, progress int, cancellable bool) (string, context.Context) {
	if s.tracker == nil {
		if ctx == nil {
			ctx = context.Background()
		}
		return "", ctx
	}
	return s.tracker.Start(ctx, kind, title, detail, shortID, stage, progress, cancellable)
}

func (s *Service) updateTask(id string, progress int, detail string) {
	if s.tracker != nil && id != "" {
		s.tracker.UpdateProgress(id, progress, detail)
	}
}

func (s *Service) completeTask(id, detail string) {
	if s.tracker != nil && id != "" {
		s.tracker.Complete(id, detail)
	}
}

func (s *Service) failTask(id string, err error) {
	if s.tracker != nil && id != "" {
		s.tracker.Fail(id, err)
	}
}

// FormatTimestamp renders integer seconds as M:SS (or H:MM:SS).
func FormatTimestamp(sec int) string {
	if sec < 0 {
		sec = 0
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

func renderFeedbackMarkdown(st ShortState) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("# Feedback — %s\n\n", st.ShortID))
	for i := len(st.FeedbackRounds) - 1; i >= 0; i-- {
		r := st.FeedbackRounds[i]
		label := "Latest Round"
		if i < len(st.FeedbackRounds)-1 {
			label = "Previous Round"
		}
		b.WriteString(fmt.Sprintf("## %s (v%d — %s)\n\n", label, r.Version, r.CreatedAt))
		if r.Summary != "" {
			b.WriteString(fmt.Sprintf("**Summary:** %s\n\n", r.Summary))
		}
		for _, n := range r.Notes {
			b.WriteString(fmt.Sprintf("- `%s` — %s\n", n.TimestampLabel, n.Text))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func formatCopyFeedbackMessage(st ShortState, r FeedbackRound) string {
	var lines []string
	lines = append(lines, fmt.Sprintf("*ShortFlow Feedback — %s (v%d)*", st.ShortID, r.Version))
	if r.Summary != "" {
		lines = append(lines, "Summary: "+r.Summary)
	}
	if len(r.Notes) > 0 {
		lines = append(lines, "Notes:")
		for _, n := range r.Notes {
			lines = append(lines, fmt.Sprintf("- %s — %s", n.TimestampLabel, n.Text))
		}
	}
	if st.DriveFolderURL != "" {
		lines = append(lines, "Drive folder: "+st.DriveFolderURL)
	}
	return strings.Join(lines, "\n")
}

func stageSliceAndCache(snap *Snapshot, stageKey string) (*[]ShortState, string) {
	switch stageKey {
	case "to_be_uploaded":
		return &snap.ToBeUploaded, "to_be_uploaded"
	case "uploaded":
		return &snap.Uploaded, "uploaded"
	default:
		return &snap.Drafts, "drafts"
	}
}

func parentFolderForShort(layout drive.RootLayout, stageKey, editor string) string {
	switch stageKey {
	case "to_be_uploaded":
		return layout.ToBeUploadedID
	case "uploaded":
		return layout.UploadedID
	default:
		return layout.EditorIDs[editor]
	}
}

func sanitizeFileRename(in string) string {
	cleaned := strings.TrimSpace(filepath.Base(strings.ReplaceAll(in, "\\", "/")))
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return ""
	}
	return cleaned
}

func batchStem(fileName string) string {
	base := strings.TrimSuffix(fileName, filepath.Ext(fileName))
	stripped := versionRegex.ReplaceAllString(base, " ")
	return normalizeSlug(stripped)
}

func hasDistinctVideoStems(versions []VersionInfo) bool {
	if len(versions) < 2 {
		return false
	}
	stems := make(map[string]struct{})
	for _, v := range versions {
		stem := batchStem(v.FileName)
		if stem != "" {
			stems[stem] = struct{}{}
		}
	}
	return len(stems) >= 2
}

func groupVersionsByStem(versions []VersionInfo, fallback string) map[string][]VersionInfo {
	groups := make(map[string][]VersionInfo)
	for _, v := range versions {
		stem := batchStem(v.FileName)
		if stem == "" {
			stem = fallback
		}
		groups[stem] = append(groups[stem], v)
	}
	return groups
}

func uniqueDraftSlug(existing []ShortState, desired string) string {
	base := normalizeSlug(desired)
	if base == "" {
		base = "short"
	}
	used := make(map[string]bool, len(existing))
	for _, d := range existing {
		used[d.ShortID] = true
	}
	if !used[base] {
		return base
	}
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s-%d", base, i)
		if !used[candidate] {
			return candidate
		}
	}
}

func detectMimeType(fileName string) string {
	switch strings.ToLower(filepath.Ext(fileName)) {
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".mov":
		return "video/quicktime"
	case ".webm":
		return "video/webm"
	case ".mkv":
		return "video/x-matroska"
	case ".md":
		return "text/markdown"
	case ".json":
		return "application/json"
	default:
		if mt := mime.TypeByExtension(filepath.Ext(fileName)); mt != "" {
			return mt
		}
		return "application/octet-stream"
	}
}

func isVideoFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mp4", ".mov", ".mkv", ".webm", ".m4v":
		return true
	default:
		return false
	}
}

func parseVersionNumber(name string) (int, bool) {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	m := versionRegex.FindStringSubmatch(base)
	if len(m) < 2 {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func versionUsed(list []VersionInfo, v int) bool {
	for _, item := range list {
		if item.Version == v {
			return true
		}
	}
	return false
}

func normalizeSlug(in string) string {
	s := strings.ToLower(strings.TrimSpace(in))
	s = strings.ReplaceAll(s, "_", "-")
	s = strings.ReplaceAll(s, " ", "-")
	s = slugRegex.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	return s
}

func formatBytesProgress(done, total int64) string {
	toMB := func(b int64) float64 {
		return float64(b) / (1024.0 * 1024.0)
	}
	if total > 0 {
		return fmt.Sprintf("%.1f / %.1f MB", toMB(done), toMB(total))
	}
	return fmt.Sprintf("%.1f MB", toMB(done))
}

func sortShorts(list []ShortState) {
	sort.Slice(list, func(i, j int) bool {
		if list[i].UpdatedAt != list[j].UpdatedAt {
			return list[i].UpdatedAt > list[j].UpdatedAt
		}
		return list[i].ShortID < list[j].ShortID
	})
}

func cloneShort(in ShortState) ShortState {
	out := in
	out.Versions = make([]VersionInfo, len(in.Versions))
	copy(out.Versions, in.Versions)
	out.FeedbackRounds = make([]FeedbackRound, len(in.FeedbackRounds))
	for i, r := range in.FeedbackRounds {
		rc := r
		rc.Notes = make([]FeedbackNote, len(r.Notes))
		copy(rc.Notes, r.Notes)
		out.FeedbackRounds[i] = rc
	}
	if in.AIBrief != nil {
		b := *in.AIBrief
		b.StyleChips = append([]string(nil), in.AIBrief.StyleChips...)
		if b.StyleChips == nil {
			b.StyleChips = []string{}
		}
		out.AIBrief = &b
	}
	if in.Meta != nil {
		m := *in.Meta
		m.Titles = append([]string(nil), in.Meta.Titles...)
		if m.Titles == nil {
			m.Titles = []string{}
		}
		m.Tags = append([]string(nil), in.Meta.Tags...)
		if m.Tags == nil {
			m.Tags = []string{}
		}
		m.RegenerationFeedback = append([]string(nil), in.Meta.RegenerationFeedback...)
		if m.RegenerationFeedback == nil {
			m.RegenerationFeedback = []string{}
		}
		out.Meta = &m
	}
	return out
}

func emptySnapshot() Snapshot {
	return Snapshot{
		Layout:       drive.RootLayout{EditorIDs: map[string]string{}},
		Drafts:       []ShortState{},
		ToBeUploaded: []ShortState{},
		Uploaded:     []ShortState{},
		LooseDrafts:  []LooseFile{},
	}
}

func normalizeSnapshot(in Snapshot) Snapshot {
	return cloneSnapshot(in)
}

func cloneSnapshot(in Snapshot) Snapshot {
	out := in
	out.Layout.EditorIDs = make(map[string]string, len(in.Layout.EditorIDs))
	for k, v := range in.Layout.EditorIDs {
		out.Layout.EditorIDs[k] = v
	}
	out.Drafts = make([]ShortState, len(in.Drafts))
	for i := range in.Drafts {
		out.Drafts[i] = cloneShort(in.Drafts[i])
	}
	out.ToBeUploaded = make([]ShortState, len(in.ToBeUploaded))
	for i := range in.ToBeUploaded {
		out.ToBeUploaded[i] = cloneShort(in.ToBeUploaded[i])
	}
	out.Uploaded = make([]ShortState, len(in.Uploaded))
	for i := range in.Uploaded {
		out.Uploaded[i] = cloneShort(in.Uploaded[i])
	}
	out.LooseDrafts = make([]LooseFile, len(in.LooseDrafts))
	copy(out.LooseDrafts, in.LooseDrafts)
	return out
}

func readFileIfExists(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return data, err
}
