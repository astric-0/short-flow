package obs

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"short-flow/internal/cache"
	"short-flow/internal/drive"
	"short-flow/internal/media"
	"short-flow/internal/tasks"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeOBSDrive struct {
	mu          sync.Mutex
	seq         int
	uploadCount int
	upsertCount int
	moveErr     error
	truncateDL  bool
	nodes       map[string]struct {
		item drive.Item
		data []byte
	}
}

func newFakeOBSDrive() *fakeOBSDrive {
	return &fakeOBSDrive{
		nodes: map[string]struct {
			item drive.Item
			data []byte
		}{
			"root": {item: drive.Item{ID: "root", Name: "My Drive", MimeType: drive.FolderMimeType}},
		},
	}
}

func (f *fakeOBSDrive) nextID() string {
	f.seq++
	return fmt.Sprintf("obs-%d", f.seq)
}

func (f *fakeOBSDrive) ListTopFolders(ctx context.Context) ([]drive.Item, error) {
	return f.ListSubfolders(ctx, "root")
}

func (f *fakeOBSDrive) ListSubfolders(ctx context.Context, parentID string) ([]drive.Item, error) {
	items, _ := f.ListChildren(ctx, parentID)
	var out []drive.Item
	for _, it := range items {
		if it.MimeType == drive.FolderMimeType {
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (f *fakeOBSDrive) EnsureFolder(ctx context.Context, parentID, name string) (drive.Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, n := range f.nodes {
		if n.item.MimeType == drive.FolderMimeType && n.item.Name == name && len(n.item.Parents) > 0 && n.item.Parents[0] == parentID {
			return n.item, nil
		}
	}
	id := f.nextID()
	it := drive.Item{ID: id, Name: name, MimeType: drive.FolderMimeType, Parents: []string{parentID}}
	f.nodes[id] = struct {
		item drive.Item
		data []byte
	}{item: it}
	return it, nil
}

func (f *fakeOBSDrive) ListChildren(ctx context.Context, folderID string) ([]drive.Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []drive.Item
	for _, n := range f.nodes {
		if len(n.item.Parents) > 0 && n.item.Parents[0] == folderID {
			out = append(out, n.item)
		}
	}
	return out, nil
}

func (f *fakeOBSDrive) ReadFile(ctx context.Context, fileID string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.nodes[fileID]
	if !ok {
		return nil, fmt.Errorf("missing %s", fileID)
	}
	return append([]byte(nil), n.data...), nil
}

func (f *fakeOBSDrive) DownloadFile(ctx context.Context, fileID string, w io.Writer) error {
	raw, err := f.ReadFile(ctx, fileID)
	if err != nil {
		return err
	}
	f.mu.Lock()
	trunc := f.truncateDL
	f.mu.Unlock()
	if trunc && len(raw) > 2 {
		raw = raw[:len(raw)-2]
	}
	_, err = w.Write(raw)
	return err
}

func (f *fakeOBSDrive) UploadFile(ctx context.Context, parentID, name, mimeType string, r io.Reader, sizeBytes int64, onProgress func(uploaded, total int64)) (drive.Item, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return drive.Item{}, err
	}
	if onProgress != nil {
		onProgress(int64(len(raw)), int64(len(raw)))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.uploadCount++
	id := f.nextID()
	it := drive.Item{
		ID:        id,
		Name:      name,
		MimeType:  mimeType,
		SizeBytes: int64(len(raw)),
		Parents:   []string{parentID},
	}
	f.nodes[id] = struct {
		item drive.Item
		data []byte
	}{item: it, data: raw}
	return it, nil
}

func (f *fakeOBSDrive) UpsertTextFile(ctx context.Context, parentID, name, mimeType string, data []byte) (drive.Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.upsertCount++
	for id, n := range f.nodes {
		if n.item.MimeType != drive.FolderMimeType && n.item.Name == name && len(n.item.Parents) > 0 && n.item.Parents[0] == parentID {
			n.data = append([]byte(nil), data...)
			n.item.SizeBytes = int64(len(data))
			f.nodes[id] = n
			return n.item, nil
		}
	}
	id := f.nextID()
	it := drive.Item{
		ID:        id,
		Name:      name,
		MimeType:  mimeType,
		SizeBytes: int64(len(data)),
		Parents:   []string{parentID},
	}
	f.nodes[id] = struct {
		item drive.Item
		data []byte
	}{item: it, data: append([]byte(nil), data...)}
	return it, nil
}

func (f *fakeOBSDrive) MoveFile(ctx context.Context, fileID, fromParentID, toParentID, newName string) (drive.Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.moveErr != nil {
		return drive.Item{}, f.moveErr
	}
	n, ok := f.nodes[fileID]
	if !ok {
		return drive.Item{}, fmt.Errorf("missing %s", fileID)
	}
	if newName != "" {
		n.item.Name = newName
	}
	if toParentID != "" && toParentID != fromParentID {
		n.item.Parents = []string{toParentID}
	}
	f.nodes[fileID] = n
	return n.item, nil
}

func (f *fakeOBSDrive) CopyFile(ctx context.Context, fileID, toParentID, newName string) (drive.Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	src, ok := f.nodes[fileID]
	if !ok {
		return drive.Item{}, fmt.Errorf("missing %s", fileID)
	}
	id := f.nextID()
	it := drive.Item{
		ID:        id,
		Name:      newName,
		MimeType:  src.item.MimeType,
		SizeBytes: src.item.SizeBytes,
		Parents:   []string{toParentID},
	}
	f.nodes[id] = struct {
		item drive.Item
		data []byte
	}{item: it, data: append([]byte(nil), src.data...)}
	return it, nil
}

func (f *fakeOBSDrive) ReplaceFile(ctx context.Context, fileID, mimeType string, r io.Reader, sizeBytes int64, onProgress func(uploaded, total int64)) (drive.Item, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return drive.Item{}, err
	}
	if onProgress != nil {
		onProgress(int64(len(raw)), int64(len(raw)))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.nodes[fileID]
	if !ok {
		return drive.Item{}, fmt.Errorf("missing %s", fileID)
	}
	f.uploadCount++
	n.data = raw
	n.item.SizeBytes = int64(len(raw))
	if mimeType != "" {
		n.item.MimeType = mimeType
	}
	f.nodes[fileID] = n
	return n.item, nil
}

func (f *fakeOBSDrive) TrashFile(ctx context.Context, fileID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.nodes[fileID]; !ok {
		return fmt.Errorf("missing %s", fileID)
	}
	delete(f.nodes, fileID)
	return nil
}

func TestSessionDate4AMRolloverAndManualSyncWorkflow(t *testing.T) {
	loc := time.FixedZone("IST", 5*3600+1800)
	lateNight := time.Date(2026, 12, 13, 1, 45, 0, 0, loc) // before 4:00 AM -> belongs to 2026-12-12 session!
	morning := time.Date(2026, 12, 13, 13, 20, 0, 0, loc)

	if got := SessionDateForTime(lateNight, loc); got != "2026-12-12" {
		t.Fatalf("expected 4 AM rollover to 2026-12-12, got %s", got)
	}
	if got := SessionDateForTime(morning, loc); got != "2026-12-13" {
		t.Fatalf("expected daytime session 2026-12-13, got %s", got)
	}

	baseDir := t.TempDir()
	obsDir := t.TempDir()
	trashDir := t.TempDir()
	var recycled []string
	tracker := tasks.NewTracker(nil)
	mgr, err := NewManager(baseDir, tracker, nil)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	mgr.loc = loc
	mgr.now = func() time.Time { return morning }
	mgr.trashLocal = func(path string) error {
		recycled = append(recycled, path)
		return os.Rename(path, filepath.Join(trashDir, fmt.Sprintf("%d_%s", len(recycled), filepath.Base(path))))
	}

	// Seed clips + txt from prior ended session (2026-12-12 via 01:45 AM) and today's active session (2026-12-13).
	writeClip := func(name string, content []byte, mod time.Time) {
		p := filepath.Join(obsDir, name)
		if err := os.WriteFile(p, content, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	writeClip("old-clip.mkv", []byte("MKV_OLD_BYTES"), lateNight)
	writeClip("old-stream.txt", []byte("[00:12] funny moment\n"), lateNight)
	writeClip("today-clip.mp4", []byte("MP4_TODAY_BYTES"), morning.Add(-2*time.Minute))
	writeClip("today-stream.txt", []byte("[00:05] clutch play\n"), morning.Add(-time.Minute))

	fd := newFakeOBSDrive()
	dest, err := fd.EnsureFolder(context.Background(), "root", "OBS-Raw")
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{
		LocalDir:        obsDir,
		DriveFolderID:   dest.ID,
		DriveFolderName: "OBS-Raw",
		OrganizeLocal:   true,
	}

	// Scan detects 4 local_only items across 2 session dates, both auto-expanded as Out of Sync.
	scan := mgr.ScanWithDrive(context.Background(), fd, cfg)
	if scan.LocalOnlyCount != 4 || scan.OpenRootCount != 4 || len(scan.Sessions) != 2 {
		t.Fatalf("expected 4 local_only & open_root across 2 sessions, got %+v", scan)
	}
	if !scan.Sessions[0].AutoExpanded || scan.Sessions[0].FolderStatus != FolderOutOfSync {
		t.Fatalf("expected out-of-sync session auto-expanded, got %+v", scan.Sessions[0])
	}

	// Manual sync moves videos + ended-day txt into date subfolders, COPIES today's active txt (keeps root intact for OBS!), and uploads.
	synced, err := mgr.Sync(context.Background(), fd, cfg, nil)
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if synced.SyncedCount != 4 || synced.LocalOnlyCount != 0 || synced.OpenRootCount != 0 {
		t.Fatalf("expected all 4 synced & 0 open root, got %+v", synced)
	}
	if synced.Sessions[0].AutoExpanded {
		t.Fatalf("expected synced folder to auto-collapse, got %+v", synced.Sessions[0])
	}
	if _, err := os.Stat(filepath.Join(obsDir, "2026-12-12", "old-clip.mkv")); err != nil {
		t.Fatalf("expected old-clip.mkv moved to 2026-12-12/: %v", err)
	}
	if _, err := os.Stat(filepath.Join(obsDir, "2026-12-12", "old-stream.txt")); err != nil {
		t.Fatalf("expected old-stream.txt moved to 2026-12-12/: %v", err)
	}
	if _, err := os.Stat(filepath.Join(obsDir, "2026-12-13", "today-clip.mp4")); err != nil {
		t.Fatalf("expected today-clip.mp4 moved to 2026-12-13/: %v", err)
	}
	// Active stream .txt MUST still exist at root so OBS keeps appending safely, AND copy exists in 2026-12-13/.
	if _, err := os.Stat(filepath.Join(obsDir, "today-stream.txt")); err != nil {
		t.Fatalf("expected active today-stream.txt kept at root for OBS writes: %v", err)
	}
	if _, err := os.Stat(filepath.Join(obsDir, "2026-12-13", "today-stream.txt")); err != nil {
		t.Fatalf("expected today-stream.txt copied to 2026-12-13/: %v", err)
	}

	// Second scan & sync with no file changes -> 0 uploads.
	prevUploads, prevUpserts := fd.uploadCount, fd.upsertCount
	if _, err := mgr.Sync(context.Background(), fd, cfg, nil); err != nil {
		t.Fatal(err)
	}
	if fd.uploadCount != prevUploads || fd.upsertCount != prevUpserts {
		t.Fatalf("expected 0 redundant uploads on re-sync, got uploads=%d->%d upserts=%d->%d", prevUploads, fd.uploadCount, prevUpserts, fd.upsertCount)
	}

	// Simulate OBS appending new markers to today-stream.txt -> ScanWithDrive flags 1 Modified, Sync upserts cleanly in place!
	writeClip("today-stream.txt", []byte("[00:05] clutch play\n[01:40] epic win\n"), morning.Add(3*time.Minute))
	scanUpdated := mgr.ScanWithDrive(context.Background(), fd, cfg)
	if scanUpdated.ModifiedCount != 1 || scanUpdated.SyncedCount != 3 || scanUpdated.OpenRootCount != 1 {
		t.Fatalf("expected 1 Modified, 3 Synced, 1 OpenRoot after txt append, got %+v", scanUpdated)
	}
	// Advance clock by 6s so txt modtime is past active window, then sync.
	mgr.now = func() time.Time { return morning.Add(3*time.Minute + 6*time.Second) }
	synced2, err := mgr.Sync(context.Background(), fd, cfg, nil)
	if err != nil || synced2.SyncedCount != 4 || fd.upsertCount != prevUpserts+1 || fd.uploadCount != prevUploads {
		t.Fatalf("expected in-place txt upsert without re-uploading videos: %+v uploads=%d upserts=%d err=%v", synced2, fd.uploadCount, fd.upsertCount, err)
	}
	if len(recycled) != 0 {
		t.Fatalf("unexpected local recycle during standard sync: %v", recycled)
	}

	// Empty 0-byte today .txt note must still be discovered, copied to <today>/, kept at root for OBS, and synced!
	emptyTxt := filepath.Join(obsDir, "abc.txt")
	if err := os.WriteFile(emptyTxt, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(emptyTxt, morning, morning)
	scanEmpty := mgr.ScanWithDrive(context.Background(), fd, cfg)
	if scanEmpty.LocalOnlyCount != 1 || scanEmpty.OpenRootCount != 1 {
		t.Fatalf("expected 0-byte abc.txt discovered as 1 LocalOnly/OpenRoot, got %+v", scanEmpty)
	}
	syncEmpty, err := mgr.SyncOpenClips(context.Background(), fd, cfg, nil, nil)
	if err != nil || syncEmpty.State.SyncedCount != 5 || syncEmpty.State.OpenRootCount != 0 {
		t.Fatalf("expected 0-byte abc.txt synced cleanly, got %+v err=%v", syncEmpty, err)
	}
	if _, err := os.Stat(emptyTxt); err != nil {
		t.Fatalf("expected root abc.txt kept open for OBS writes: %v", err)
	}
	if _, err := os.Stat(filepath.Join(obsDir, "2026-12-13", "abc.txt")); err != nil {
		t.Fatalf("expected 0-byte abc.txt copied into 2026-12-13/: %v", err)
	}
}

func newTestOBSManager(t *testing.T, now time.Time) (*Manager, string, string, *[]string) {
	t.Helper()
	baseDir := t.TempDir()
	obsDir := t.TempDir()
	trashDir := t.TempDir()
	recycled := []string{}
	mgr, err := NewManager(baseDir, tasks.NewTracker(nil), nil)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	mgr.loc = time.FixedZone("IST", 5*3600+1800)
	mgr.now = func() time.Time { return now }
	mgr.trashLocal = func(path string) error {
		recycled = append(recycled, path)
		return os.Rename(path, filepath.Join(trashDir, fmt.Sprintf("%d_%s", len(recycled), filepath.Base(path))))
	}
	return mgr, obsDir, trashDir, &recycled
}

func TestOBSActiveWriterLockProtection(t *testing.T) {
	now := time.Date(2026, 12, 13, 15, 0, 0, 0, time.FixedZone("IST", 5*3600+1800))
	mgr, obsDir, _, _ := newTestOBSManager(t, now)
	fd := newFakeOBSDrive()
	dest, _ := fd.EnsureFolder(context.Background(), "root", "OBS-Dest")
	cfg := Config{LocalDir: obsDir, DriveFolderID: dest.ID, DriveFolderName: "OBS-Dest", OrganizeLocal: true}

	// Case 1: Recent modtime (< 5s).
	recentClip := filepath.Join(obsDir, "recording-live.mkv")
	if err := os.WriteFile(recentClip, []byte("LIVE_STREAM"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(recentClip, now.Add(-2*time.Second), now.Add(-2*time.Second))

	// Case 2: Older modtime, but open OS write handle held!
	handleClip := filepath.Join(obsDir, "obs-open-handle.mkv")
	fh, err := os.OpenFile(handleClip, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fh.Write([]byte("OPEN_HANDLE_BYTES"))
	_ = fh.Sync()
	_ = os.Chtimes(handleClip, now.Add(-2*time.Minute), now.Add(-2*time.Minute))

	scan := mgr.ScanWithDrive(context.Background(), fd, cfg)
	if scan.ActiveCount != 2 || scan.OpenRootCount != 0 {
		t.Fatalf("expected both active clips flagged and excluded from OpenRootCount, got %+v", scan)
	}
	for _, it := range scan.Sessions[0].Items {
		if it.CanUpload || it.CanRename || it.CanTrash || it.Status != StatusActive {
			t.Fatalf("expected active item capabilities disabled: %+v", it)
		}
	}

	// Attempting SyncOpenClips skips active files cleanly without moving or uploading.
	syncRes, err := mgr.SyncOpenClips(context.Background(), fd, cfg, nil, nil)
	if err != nil || len(syncRes.Warnings) < 2 || fd.uploadCount != 0 {
		t.Fatalf("expected warnings & 0 uploads for active clips, got res=%+v err=%v uploads=%d", syncRes, err, fd.uploadCount)
	}
	if _, err := mgr.RenameItem(context.Background(), fd, cfg, "2026-12-13/obs-open-handle.mkv", "renamed.mkv", nil); err == nil {
		t.Fatal("expected RenameItem to refuse active OBS file")
	}
	if _, err := mgr.TrashItem(context.Background(), fd, cfg, "2026-12-13/recording-live.mkv", TrashLocal, nil); err == nil {
		t.Fatal("expected TrashItem to refuse active OBS file")
	}

	// Close handle and settle mtime -> now uploads cleanly!
	_ = fh.Close()
	_ = os.Chtimes(recentClip, now.Add(-10*time.Second), now.Add(-10*time.Second))
	syncDone, err := mgr.SyncOpenClips(context.Background(), fd, cfg, nil, nil)
	if err != nil || syncDone.State.SyncedCount != 2 || fd.uploadCount != 2 {
		t.Fatalf("expected settled clips to upload cleanly, got state=%+v err=%v uploads=%d", syncDone.State, err, fd.uploadCount)
	}
}

func TestOBSDriveCollisionDownloadRenameTrashPinsAndMigration(t *testing.T) {
	now := time.Date(2026, 12, 13, 16, 0, 0, 0, time.FixedZone("IST", 5*3600+1800))
	mgr, obsDir, _, recycled := newTestOBSManager(t, now)
	fd := newFakeOBSDrive()
	dest, _ := fd.EnsureFolder(context.Background(), "root", "OBS-Root")
	cfg := Config{LocalDir: obsDir, DriveFolderID: dest.ID, DriveFolderName: "OBS-Root", OrganizeLocal: true}

	// Seed Drive folders:
	// - "NotADateFolder" + loose root file (should be ignored!)
	// - "2026-12-10" empty folder (should be hidden!)
	// - "2026-12-11" synced clip + Drive-only clip + Drive collision clip
	_, _ = fd.EnsureFolder(context.Background(), dest.ID, "NotADateFolder")
	_, _ = fd.EnsureFolder(context.Background(), dest.ID, "2026-12-10")
	_, _ = fd.UploadFile(context.Background(), dest.ID, "stray-at-root.mkv", "video/x-matroska", bytesReader("STRAY"), 5, nil)
	d11, _ := fd.EnsureFolder(context.Background(), dest.ID, "2026-12-11")
	_, _ = fd.UploadFile(context.Background(), d11.ID, "synced.mkv", "video/x-matroska", bytesReader("SAME_10B!!"), 10, nil)
	_, _ = fd.UploadFile(context.Background(), d11.ID, "remote-only.mkv", "video/x-matroska", bytesReader("REMOTE_ONLY_BYTES"), 17, nil)
	_, _ = fd.UploadFile(context.Background(), d11.ID, "clash.mkv", "video/x-matroska", bytesReader("OLD_REMOTE"), 10, nil)

	// Matching local organized 2026-12-11 synced.mkv + newer local root clash.mkv
	oldDay := time.Date(2026, 12, 11, 14, 0, 0, 0, mgr.loc)
	if err := os.MkdirAll(filepath.Join(obsDir, "2026-12-11"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(obsDir, "2026-12-11", "synced.mkv"), []byte("SAME_10B!!"), 0o644)
	_ = os.Chtimes(filepath.Join(obsDir, "2026-12-11", "synced.mkv"), oldDay, oldDay)
	_ = os.WriteFile(filepath.Join(obsDir, "clash.mkv"), []byte("NEW_LOCAL_LONGER"), 0o644)
	_ = os.Chtimes(filepath.Join(obsDir, "clash.mkv"), oldDay, oldDay)

	scan := mgr.ScanWithDrive(context.Background(), fd, cfg)
	if len(scan.Sessions) != 1 || scan.Sessions[0].SessionDate != "2026-12-11" {
		t.Fatalf("expected only non-empty valid date session 2026-12-11, got %+v", scan.Sessions)
	}
	if scan.SyncedCount != 1 || scan.DriveOnlyCount != 1 || scan.ConflictCount != 1 {
		t.Fatalf("unexpected merged counts: %+v", scan)
	}

	// 1. SyncOpenClips pauses/flags Drive size conflict cleanly without overwriting Drive!
	res, err := mgr.SyncOpenClips(context.Background(), fd, cfg, nil, nil)
	if err != nil || !res.NeedsConfirm || res.ConfirmReason != "drive_collision" || len(res.Conflicts) != 1 {
		t.Fatalf("expected drive_collision prompt, got %+v err=%v", res, err)
	}

	// Resolve with Keep Both -> creates clash_2.mkv on BOTH local & Drive!
	res2, err := mgr.SyncOpenClips(context.Background(), fd, cfg, map[string]ConflictResolution{
		"2026-12-11/clash.mkv": ConflictKeepBoth,
	}, nil)
	if err != nil || res2.NeedsConfirm {
		t.Fatalf("ConflictKeepBoth failed: %+v err=%v", res2, err)
	}
	if _, err := os.Stat(filepath.Join(obsDir, "2026-12-11", "clash_2.mkv")); err != nil {
		t.Fatalf("expected clash_2.mkv locally: %v", err)
	}

	// 2. Test ConflictReplace too: put a modified clash.mkv locally and replace Drive ID in place!
	_ = os.WriteFile(filepath.Join(obsDir, "2026-12-11", "clash.mkv"), []byte("LOCAL_REPLACE_20B!!!"), 0o644)
	_ = os.Chtimes(filepath.Join(obsDir, "2026-12-11", "clash.mkv"), oldDay, oldDay)
	upAsk, err := mgr.UploadItem(context.Background(), fd, cfg, "2026-12-11/clash.mkv", ConflictAsk, nil)
	if err != nil || !upAsk.NeedsConfirm {
		t.Fatalf("expected collision prompt on UploadItem, got %+v err=%v", upAsk, err)
	}
	upRep, err := mgr.UploadItem(context.Background(), fd, cfg, "2026-12-11/clash.mkv", ConflictReplace, nil)
	if err != nil || upRep.NeedsConfirm || upRep.State.ConflictCount != 0 {
		t.Fatalf("expected ConflictReplace to resolve clash cleanly, got %+v err=%v", upRep, err)
	}

	// 3. Download remote-only.mkv locally!
	dlRes, err := mgr.DownloadItem(context.Background(), fd, cfg, "2026-12-11/remote-only.mkv", false, nil)
	if err != nil || dlRes.NeedsConfirm {
		t.Fatalf("DownloadItem failed: %+v err=%v", dlRes, err)
	}
	gotDL, err := os.ReadFile(filepath.Join(obsDir, "2026-12-11", "remote-only.mkv"))
	if err != nil || string(gotDL) != "REMOTE_ONLY_BYTES" {
		t.Fatalf("unexpected downloaded file contents: %q err=%v", gotDL, err)
	}

	// Overwrite local with changed bytes asks confirmation FIRST, then sends old local to Recycle Bin cleanly!
	_ = os.WriteFile(filepath.Join(obsDir, "2026-12-11", "remote-only.mkv"), []byte("LOCAL_DIFF"), 0o644)
	_ = os.Chtimes(filepath.Join(obsDir, "2026-12-11", "remote-only.mkv"), oldDay, oldDay)
	dlConfirm, err := mgr.DownloadItem(context.Background(), fd, cfg, "2026-12-11/remote-only.mkv", false, nil)
	if err != nil || !dlConfirm.NeedsConfirm || dlConfirm.ConfirmReason != "overwrite_local" {
		t.Fatalf("expected overwrite_local prompt, got %+v err=%v", dlConfirm, err)
	}
	prevRecycled := len(*recycled)
	dlForce, err := mgr.DownloadItem(context.Background(), fd, cfg, "2026-12-11/remote-only.mkv", true, nil)
	if err != nil || dlForce.NeedsConfirm || len(*recycled) != prevRecycled+1 {
		t.Fatalf("expected overwrite download to recycle old copy and restore Drive bytes, got %+v err=%v recycled=%v", dlForce, err, *recycled)
	}

	// 4. 2-way Rename: extension auto-preserved, pre-collision rejected, rollback on Drive failure!
	if _, err := mgr.RenameItem(context.Background(), fd, cfg, "2026-12-11/synced.mkv", "bad/name", nil); err == nil {
		t.Fatal("expected invalid slash rejected in RenameItem")
	}
	if _, err := mgr.RenameItem(context.Background(), fd, cfg, "2026-12-11/synced.mkv", "clash_2", nil); err == nil {
		t.Fatal("expected pre-collision rejected when target name exists on Local & Drive")
	}
	renRes, err := mgr.RenameItem(context.Background(), fd, cfg, "2026-12-11/synced.mkv", "Best Highlight", nil)
	if err != nil {
		t.Fatalf("RenameItem failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(obsDir, "2026-12-11", "Best Highlight.mkv")); err != nil {
		t.Fatalf("expected renamed local file Best Highlight.mkv: %v", err)
	}
	foundRemoteRenamed := false
	for _, grp := range renRes.State.Sessions {
		for _, it := range grp.Items {
			if it.FileName == "Best Highlight.mkv" && it.Status == StatusSynced {
				foundRemoteRenamed = true
			}
		}
	}
	if !foundRemoteRenamed {
		t.Fatalf("expected renamed item synced on BOTH Local and Drive, got %+v", renRes.State.Sessions)
	}

	// Rollback test: inject Drive MoveFile error -> local file stays "Best Highlight.mkv"!
	fd.moveErr = fmt.Errorf("simulated Drive 503")
	if _, err := mgr.RenameItem(context.Background(), fd, cfg, "2026-12-11/Best Highlight.mkv", "Should Rollback", nil); err == nil {
		t.Fatal("expected simulated Drive rename error")
	}
	fd.moveErr = nil
	if _, err := os.Stat(filepath.Join(obsDir, "2026-12-11", "Best Highlight.mkv")); err != nil {
		t.Fatalf("expected local rename rolled back to Best Highlight.mkv: %v", err)
	}

	// 5. Folder Pins & Warnings & DriveOnly upload-then-recycle vs LocalOnly suppression!
	d12 := time.Date(2026, 12, 12, 18, 0, 0, 0, mgr.loc)
	unbacked := filepath.Join(obsDir, "drive-only-loose.mkv")
	_ = os.WriteFile(unbacked, []byte("DRIVE_ONLY_BYTES"), 0o644)
	_ = os.Chtimes(unbacked, d12, d12)

	// Warn first because unuploaded local file exists for 2026-12-12!
	pinAsk, err := mgr.SetFolderPin(context.Background(), fd, cfg, "2026-12-12", PinDriveOnly, false, nil)
	if err != nil || !pinAsk.NeedsConfirm || pinAsk.ConfirmReason != "pin_drive_only_unbacked" {
		t.Fatalf("expected pin_drive_only_unbacked warning, got %+v err=%v", pinAsk, err)
	}
	pinSet, err := mgr.SetFolderPin(context.Background(), fd, cfg, "2026-12-12", PinDriveOnly, true, nil)
	if err != nil {
		t.Fatalf("SetFolderPin failed: %v", err)
	}
	for _, g := range pinSet.State.Sessions {
		if g.SessionDate == "2026-12-12" && (g.FolderStatus != FolderDriveOnly || g.AutoExpanded) {
			t.Fatalf("expected 2026-12-12 FolderDriveOnly and auto-collapsed, got %+v", g)
		}
	}

	// SyncOpenClips uploads drive-only-loose.mkv -> verifies DriveFileID -> sends local file to Recycle Bin!
	syncDO, err := mgr.SyncOpenClips(context.Background(), fd, cfg, nil, nil)
	if err != nil || syncDO.State.DriveOnlyCount == 0 {
		t.Fatalf("DriveOnly SyncOpenClips failed: %+v err=%v", syncDO, err)
	}
	for _, g := range syncDO.State.Sessions {
		if g.SessionDate == "2026-12-12" {
			for _, it := range g.Items {
				if it.CanDownload {
					t.Fatalf("expected CanDownload=false inside Drive Only pinned folder, got %+v", it)
				}
			}
		}
	}
	if _, statErr := os.Stat(unbacked); !os.IsNotExist(statErr) {
		t.Fatalf("expected DriveOnly loose file moved to Recycle Bin after verified Drive upload")
	}

	// LocalOnly pin hides CanUpload and refuses manual UploadItem.
	if _, err := mgr.SetFolderPin(context.Background(), fd, cfg, "2026-12-11", PinLocalOnly, true, nil); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(obsDir, "local-only-new.mkv"), []byte("LOCAL_ONLY_VIDEO"), 0o644)
	_ = os.Chtimes(filepath.Join(obsDir, "local-only-new.mkv"), oldDay, oldDay)
	scanLO := mgr.ScanWithDrive(context.Background(), fd, cfg)
	for _, g := range scanLO.Sessions {
		if g.SessionDate == "2026-12-11" {
			for _, it := range g.Items {
				if it.CanUpload {
					t.Fatalf("expected CanUpload=false inside Local Only pinned folder, got %+v", it)
				}
			}
		}
	}
	if _, err := mgr.UploadItem(context.Background(), fd, cfg, "2026-12-11/local-only-new.mkv", ConflictAsk, nil); err == nil {
		t.Fatal("expected UploadItem refused while folder pinned Local Only")
	}

	// TrashBoth recovers cleanly from both sides.
	if _, err := mgr.TrashItem(context.Background(), fd, cfg, "2026-12-11/clash_2.mkv", TrashBoth, nil); err != nil {
		t.Fatalf("TrashBoth failed: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(obsDir, "2026-12-11", "clash_2.mkv")); !os.IsNotExist(statErr) {
		t.Fatal("expected clash_2.mkv trashed locally")
	}

	// Today's .txt copied to both root & 2026-12-13/: TrashLocal recycles BOTH local copies cleanly!
	rootTxt := filepath.Join(obsDir, "live-markers.txt")
	_ = os.WriteFile(rootTxt, []byte("[00:12] live\n"), 0o644)
	_ = os.Chtimes(rootTxt, now.Add(-1*time.Minute), now.Add(-1*time.Minute))
	if _, err := mgr.SyncOpenClips(context.Background(), fd, cfg, nil, nil); err != nil {
		t.Fatalf("Sync today txt failed: %v", err)
	}
	dailyTxt := filepath.Join(obsDir, "2026-12-13", "live-markers.txt")
	if _, err := os.Stat(dailyTxt); err != nil {
		t.Fatalf("expected daily copy at %s: %v", dailyTxt, err)
	}
	trashLocalRes, err := mgr.TrashItem(context.Background(), fd, cfg, "2026-12-13/live-markers.txt", TrashLocal, nil)
	if err != nil {
		t.Fatalf("TrashLocal on today txt failed: %v", err)
	}
	if _, sErr := os.Stat(rootTxt); !os.IsNotExist(sErr) {
		t.Fatal("expected root live-markers.txt recycled")
	}
	if _, sErr := os.Stat(dailyTxt); !os.IsNotExist(sErr) {
		t.Fatal("expected daily live-markers.txt recycled")
	}
	_ = trashLocalRes

	// Migration info & MigrateDriveRoot copies pins cleanly to a new Drive destination.
	mig := mgr.GetMigrationInfo(dest.ID)
	if !mig.HasData || mig.PinCount < 2 {
		t.Fatalf("expected migration info to detect existing pins & entries, got %+v", mig)
	}
	destNew, _ := fd.EnsureFolder(context.Background(), "root", "OBS-NewDest")
	d12New, _ := fd.EnsureFolder(context.Background(), destNew.ID, "2026-12-12")
	_, _ = fd.UploadFile(context.Background(), d12New.ID, "migrated-clip.mkv", "video/x-matroska", bytesReader("MIGRATED"), 8, nil)
	if err := mgr.MigrateDriveRoot(dest.ID, destNew.ID, true); err != nil {
		t.Fatal(err)
	}
	scanMigrated := mgr.ScanWithDrive(context.Background(), fd, Config{
		LocalDir: obsDir, DriveFolderID: destNew.ID, DriveFolderName: "OBS-NewDest", OrganizeLocal: true,
	})
	hasMigratedDrivePin := false
	hasMigratedLocalPin := false
	for _, g := range scanMigrated.Sessions {
		if g.SessionDate == "2026-12-12" && g.Pin == PinDriveOnly {
			hasMigratedDrivePin = true
		}
		if g.SessionDate == "2026-12-11" && g.Pin == PinLocalOnly {
			hasMigratedLocalPin = true
		}
	}
	if !hasMigratedDrivePin || !hasMigratedLocalPin {
		t.Fatalf("expected migrated pins on new Drive destination, got %+v", scanMigrated.Sessions)
	}
}

func TestOBSFreeUpLocalSpaceAndTrashSyncedDrive(t *testing.T) {
	now := time.Date(2026, 12, 13, 17, 0, 0, 0, time.FixedZone("IST", 5*3600+1800))
	mgr, obsDir, _, recycled := newTestOBSManager(t, now)
	fd := newFakeOBSDrive()
	dest, _ := fd.EnsureFolder(context.Background(), "root", "OBS-Cleanup")
	cfg := Config{LocalDir: obsDir, DriveFolderID: dest.ID, DriveFolderName: "OBS-Cleanup", OrganizeLocal: true}

	// Seed clips across 3 days:
	// - 2026-12-11 (will pin LocalOnly -> MUST be skipped by global FreeUpSyncedLocal)
	// - 2026-12-12 (normal video + same-byte-length edited .txt trap!)
	// - 2026-12-13 (today video + today live .txt -> video freed, today .txt MUST remain untouched)
	d11 := time.Date(2026, 12, 11, 15, 0, 0, 0, mgr.loc)
	d12 := time.Date(2026, 12, 12, 15, 0, 0, 0, mgr.loc)
	d13 := now.Add(-2 * time.Minute)

	writeAt := func(name string, body string, ts time.Time) {
		p := filepath.Join(obsDir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		_ = os.Chtimes(p, ts, ts)
	}
	writeAt("keep-local.mkv", "LOCAL_ONLY_VIDEO", d11)
	writeAt("free-me.mkv", "FREE_ME_15BYTES", d12)
	writeAt("past-notes.txt", "[00:05] v1", d12) // 10 bytes
	writeAt("today-clip.mkv", "TODAY_VIDEO_18BYTE", d13)
	writeAt("today-notes.txt", "[01:00] ok", d13)

	if _, err := mgr.SyncOpenClips(context.Background(), fd, cfg, nil, nil); err != nil {
		t.Fatalf("initial sync failed: %v", err)
	}
	// Pin 2026-12-11 as Local Only BEFORE global FreeUpSyncedLocal.
	if _, err := mgr.SetFolderPin(context.Background(), fd, cfg, "2026-12-11", PinLocalOnly, true, nil); err != nil {
		t.Fatal(err)
	}
	// Overwrite past-notes.txt locally with SAME byte count (10 B) to ensure content-verification blocks cleanup!
	if err := os.WriteFile(filepath.Join(obsDir, "2026-12-12", "past-notes.txt"), []byte("[00:09] v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(filepath.Join(obsDir, "2026-12-12", "past-notes.txt"), d12, d12)

	scan := mgr.ScanWithDrive(context.Background(), fd, cfg)
	// FreeableLocalCount globally excludes 2026-12-11 (LocalOnly) & 2026-12-13/today-notes.txt (today live note):
	// so candidates reported = 2026-12-12/free-me.mkv, 2026-12-12/past-notes.txt, 2026-12-13/today-clip.mkv = 3.
	if scan.FreeableLocalCount != 3 {
		t.Fatalf("expected 3 global freeable candidates before byte check, got %d (%+v)", scan.FreeableLocalCount, scan)
	}

	res, err := mgr.FreeUpSyncedLocal(context.Background(), fd, cfg, "", true, nil)
	if err != nil {
		t.Fatalf("FreeUpSyncedLocal failed: %v", err)
	}
	// Should recycle ONLY free-me.mkv + today-clip.mkv (2), warn & skip past-notes.txt due to byte mismatch!
	if res.FreedCount != 2 || len(res.Warnings) != 1 || len(*recycled) != 2 {
		t.Fatalf("expected 2 freed and 1 text-diff warning, got res=%+v recycled=%v", res, *recycled)
	}
	// LocalOnly folder video MUST still exist!
	if _, err := os.Stat(filepath.Join(obsDir, "2026-12-11", "keep-local.mkv")); err != nil {
		t.Fatalf("LocalOnly folder video was touched: %v", err)
	}
	// Today live notes MUST still exist at root & daily folder!
	if _, err := os.Stat(filepath.Join(obsDir, "today-notes.txt")); err != nil {
		t.Fatalf("today root notes should not be touched: %v", err)
	}
	// 2026-12-12 and 2026-12-13 should now be auto-pinned DriveOnly!
	pinnedMap := map[string]FolderPin{}
	for _, g := range res.State.Sessions {
		pinnedMap[g.SessionDate] = g.Pin
	}
	if pinnedMap["2026-12-12"] != PinDriveOnly || pinnedMap["2026-12-13"] != PinDriveOnly {
		t.Fatalf("expected cleaned folders auto-pinned DriveOnly, got %+v", pinnedMap)
	}
	if res.State.OutOfSyncCount != 0 {
		t.Fatalf("expected OutOfSyncCount=0 when all non-synced folders are pinned DriveOnly/LocalOnly, got %d", res.State.OutOfSyncCount)
	}

	// Now test TrashSyncedDrive on LocalOnly folder 2026-12-11 -> trashes Drive copy while keeping local file intact!
	trRes, err := mgr.TrashSyncedDrive(context.Background(), fd, cfg, "2026-12-11", true, nil)
	if err != nil || trRes.FreedCount != 1 {
		t.Fatalf("TrashSyncedDrive failed: %+v err=%v", trRes, err)
	}
	if _, err := os.Stat(filepath.Join(obsDir, "2026-12-11", "keep-local.mkv")); err != nil {
		t.Fatalf("expected local copy kept intact after TrashSyncedDrive: %v", err)
	}
	for _, g := range trRes.State.Sessions {
		if g.SessionDate == "2026-12-11" && (g.LocalOnlyCount != 1 || g.SyncedCount != 0) {
			t.Fatalf("expected 2026-12-11 file to show LocalOnly after Drive trash, got %+v", g)
		}
	}
}

func TestOBSEdgeCasesMultiStreamCaseRenameTruncatedDLAndRootCollision(t *testing.T) {
	loc := time.FixedZone("IST", 5*3600+1800)
	day1Afternoon := time.Date(2026, 12, 13, 15, 0, 0, 0, loc)
	day1LateNight := time.Date(2026, 12, 14, 2, 30, 0, 0, loc) // before 4:00 AM -> still 2026-12-13!
	day2Morning := time.Date(2026, 12, 14, 9, 0, 0, 0, loc)    // after 4:00 AM -> 2026-12-14!

	mgr, obsDir, _, recycled := newTestOBSManager(t, day1Afternoon)
	fd := newFakeOBSDrive()
	dest, _ := fd.EnsureFolder(context.Background(), "root", "OBS-Scenarios")
	cfg := Config{LocalDir: obsDir, DriveFolderID: dest.ID, DriveFolderName: "OBS-Scenarios", OrganizeLocal: true}

	// 1. Two separate streams in one session day (stream1 at 15:00 + stream2 at 02:30 AM before 4 AM).
	s1Txt := filepath.Join(obsDir, "stream1.txt")
	_ = os.WriteFile(s1Txt, []byte("[00:10] stream 1"), 0o644)
	_ = os.Chtimes(s1Txt, day1Afternoon.Add(-2*time.Minute), day1Afternoon.Add(-2*time.Minute))
	res1, err := mgr.SyncOpenClips(context.Background(), fd, cfg, nil, nil)
	if err != nil || res1.State.SyncedCount != 1 {
		t.Fatalf("stream1 sync failed: %+v err=%v", res1, err)
	}

	mgr.now = func() time.Time { return day1LateNight }
	s2Txt := filepath.Join(obsDir, "stream2.txt")
	_ = os.WriteFile(s2Txt, []byte("[01:05] stream 2"), 0o644)
	_ = os.Chtimes(s2Txt, day1LateNight.Add(-2*time.Minute), day1LateNight.Add(-2*time.Minute))
	res2, err := mgr.SyncOpenClips(context.Background(), fd, cfg, nil, nil)
	if err != nil || res2.State.SyncedCount != 2 || len(res2.State.Sessions) != 1 || res2.State.Sessions[0].SessionDate != "2026-12-13" {
		t.Fatalf("expected both stream logs in single 2026-12-13 session, got %+v err=%v", res2, err)
	}

	// Case 1b: Renaming today's copied .txt (present at both root AND 2026-12-13/) renames BOTH + Drive, and rolls back BOTH on Drive error!
	fd.moveErr = fmt.Errorf("simulated Drive error")
	if _, err := mgr.RenameItem(context.Background(), fd, cfg, "2026-12-13/stream1.txt", "renamed1", nil); err == nil {
		t.Fatal("expected rollback error on Drive rename failure")
	}
	fd.moveErr = nil
	if _, err := os.Stat(filepath.Join(obsDir, "stream1.txt")); err != nil {
		t.Fatalf("expected root stream1.txt rolled back: %v", err)
	}
	if _, err := os.Stat(filepath.Join(obsDir, "2026-12-13", "stream1.txt")); err != nil {
		t.Fatalf("expected daily stream1.txt rolled back: %v", err)
	}
	if _, err := mgr.RenameItem(context.Background(), fd, cfg, "2026-12-13/stream1.txt", "stream1_clean", nil); err != nil {
		t.Fatalf("rename copied today txt failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(obsDir, "stream1_clean.txt")); err != nil {
		t.Fatalf("expected root stream1_clean.txt: %v", err)
	}
	if _, err := os.Stat(filepath.Join(obsDir, "2026-12-13", "stream1_clean.txt")); err != nil {
		t.Fatalf("expected daily stream1_clean.txt: %v", err)
	}

	// After 04:00 AM rollover, SyncOpenClips moves BOTH stream logs completely off root!
	mgr.now = func() time.Time { return day2Morning }
	resRoll, err := mgr.SyncOpenClips(context.Background(), fd, cfg, nil, nil)
	if err != nil {
		t.Fatalf("post-rollover sync failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(obsDir, "stream1_clean.txt")); !os.IsNotExist(err) {
		t.Fatal("expected stream1_clean.txt moved off root after 4 AM rollover")
	}
	if _, err := os.Stat(filepath.Join(obsDir, "stream2.txt")); !os.IsNotExist(err) {
		t.Fatal("expected stream2.txt moved off root after 4 AM rollover")
	}
	if _, err := os.Stat(filepath.Join(obsDir, "2026-12-13", "stream1_clean_2.txt")); !os.IsNotExist(err) {
		t.Fatal("unexpected duplicate stream1_clean_2.txt created after rollover")
	}
	if _, err := os.Stat(filepath.Join(obsDir, "2026-12-13", "stream1_clean.txt")); err != nil {
		t.Fatalf("expected settled stream1_clean.txt in 2026-12-13/: %v", err)
	}
	_ = resRoll

	// 2. Root clip colliding with already-organized+synced clip (@root key): rename/trash/replace isolation!
	clipName := "replay.mkv"
	orgPath := filepath.Join(obsDir, "2026-12-14", clipName)
	rootClip := filepath.Join(obsDir, clipName)
	if err := os.MkdirAll(filepath.Dir(orgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(rootClip, []byte("ORG_10BYTE"), 0o644)
	_ = os.Chtimes(rootClip, day2Morning.Add(-3*time.Minute), day2Morning.Add(-3*time.Minute))
	if _, err := mgr.SyncOpenClips(context.Background(), fd, cfg, nil, nil); err != nil {
		t.Fatal(err)
	}
	// Case-only rename: replay.mkv -> Replay.mkv works cleanly on Windows + Drive!
	if _, err := mgr.RenameItem(context.Background(), fd, cfg, "2026-12-14/replay.mkv", "Replay.mkv", nil); err != nil {
		t.Fatalf("case-only rename failed: %v", err)
	}
	// Seed a new root colliding Replay.mkv (14 bytes) alongside existing Replay.mkv (10 bytes)!
	_ = os.WriteFile(filepath.Join(obsDir, "Replay.mkv"), []byte("NEW_ROOT_14BYT"), 0o644)
	_ = os.Chtimes(filepath.Join(obsDir, "Replay.mkv"), day2Morning.Add(-2*time.Minute), day2Morning.Add(-2*time.Minute))

	scanCol := mgr.ScanWithDrive(context.Background(), fd, cfg)
	var foundRootCol, foundOrg bool
	for _, g := range scanCol.Sessions {
		for _, it := range g.Items {
			if it.Key == "2026-12-14/Replay.mkv@root" && it.Status == StatusConflict && !it.CanDownload && it.CanUpload && it.CanRename {
				foundRootCol = true
			}
			if it.Key == "2026-12-14/Replay.mkv" && it.Status == StatusSynced {
				foundOrg = true
			}
		}
	}
	if !foundRootCol || !foundOrg {
		t.Fatalf("expected both @root conflict row and synced organized row, got %+v", scanCol.Sessions)
	}

	// Replace via UploadItem("@root", ConflictReplace) recycles old 10-byte copy, moves root into 2026-12-14/, and replaces Drive!
	prevRec := len(*recycled)
	repOut, err := mgr.UploadItem(context.Background(), fd, cfg, "2026-12-14/Replay.mkv@root", ConflictReplace, nil)
	if err != nil || repOut.NeedsConfirm || len(*recycled) != prevRec+1 || repOut.State.ConflictCount != 0 {
		t.Fatalf("@root ConflictReplace failed: %+v err=%v recycled=%d->%d", repOut, err, prevRec, len(*recycled))
	}

	// 3. Corrupted/truncated DownloadFile must fail byte check and preserve existing local file intact!
	fd.truncateDL = true
	// Modify organized Replay.mkv locally so overwrite is attempted, then verify truncated DL aborts safely!
	orgReplay := filepath.Join(obsDir, "2026-12-14", "Replay.mkv")
	_ = os.WriteFile(orgReplay, []byte("LOCAL_MOD_16BYTE"), 0o644)
	_ = os.Chtimes(orgReplay, day2Morning.Add(-1*time.Minute), day2Morning.Add(-1*time.Minute))
	prevRec2 := len(*recycled)
	if _, dlErr := mgr.DownloadItem(context.Background(), fd, cfg, "2026-12-14/Replay.mkv", true, nil); dlErr == nil {
		t.Fatal("expected byte-size mismatch error on truncated download")
	}
	fd.truncateDL = false
	// Temporary partial download file was discarded cleanly while orgReplay stays untouched.
	if len(*recycled) != prevRec2+1 {
		t.Fatalf("expected only tmp download recycled (count=%d->%d), recycled=%v", prevRec2, len(*recycled), *recycled)
	}
	gotKeep, err := os.ReadFile(orgReplay)
	if err != nil || string(gotKeep) != "LOCAL_MOD_16BYTE" {
		t.Fatalf("expected existing local file preserved when download is truncated: %q err=%v", gotKeep, err)
	}

	// 4. External Drive deletion of an entire date folder flips files immediately to LocalOnly on ScanWithDrive!
	for _, grp := range mgr.ScanWithDrive(context.Background(), fd, cfg).Sessions {
		if grp.SessionDate == "2026-12-13" && grp.DriveFolderID != "" {
			if err := fd.TrashFile(context.Background(), grp.DriveFolderID); err != nil {
				t.Fatal(err)
			}
		}
	}
	afterDriveFolderDeleted := mgr.ScanWithDrive(context.Background(), fd, cfg)
	for _, g := range afterDriveFolderDeleted.Sessions {
		if g.SessionDate == "2026-12-13" && (g.LocalOnlyCount != 2 || g.SyncedCount != 0) {
			t.Fatalf("expected 2026-12-13 files to show LocalOnly after Drive folder deleted externally, got %+v", g)
		}
	}
}

func TestOBSBatchPushPullTrashAndPreview(t *testing.T) {
	now := time.Date(2026, 12, 13, 18, 0, 0, 0, time.FixedZone("IST", 5*3600+1800))
	mgr, obsDir, baseDir, _ := newTestOBSManager(t, now)
	cacheMgr := cache.NewManager(filepath.Join(baseDir, "cache"))
	mediaSrv, err := media.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer mediaSrv.Close()
	mgr.ConfigureMedia(cacheMgr, mediaSrv)

	fd := newFakeOBSDrive()
	dest, _ := fd.EnsureFolder(context.Background(), "root", "OBS-Root")
	cfg := Config{LocalDir: obsDir, DriveFolderID: dest.ID, DriveFolderName: "OBS-Root", OrganizeLocal: true}

	dayDir := filepath.Join(obsDir, "2026-12-12")
	_ = os.MkdirAll(dayDir, 0o755)
	_ = os.WriteFile(filepath.Join(dayDir, "clip1.mp4"), []byte("MP4BYTES_LOCAL"), 0o644)
	_ = os.WriteFile(filepath.Join(dayDir, "ranges.txt"), []byte("00:10 - Highlight\n"), 0o644)
	_ = os.Chtimes(filepath.Join(dayDir, "clip1.mp4"), now.Add(-1*time.Hour), now.Add(-1*time.Hour))
	_ = os.Chtimes(filepath.Join(dayDir, "ranges.txt"), now.Add(-1*time.Hour), now.Add(-1*time.Hour))

	d11, _ := fd.EnsureFolder(context.Background(), dest.ID, "2026-12-11")
	_, _ = fd.UploadFile(context.Background(), d11.ID, "remote_clip.mp4", "video/mp4", bytesReader("REMOTE_VIDEO_BYTES"), 18, nil)

	scan := mgr.ScanWithDrive(context.Background(), fd, cfg)
	if scan.PushLocalCount != 2 || scan.PullDriveCount != 1 {
		t.Fatalf("expected PushLocalCount=2 PullDriveCount=1, got %+v", scan)
	}

	// Global PushItems pushes both local items.
	pushRes, err := mgr.PushItems(context.Background(), fd, cfg, nil, nil, nil)
	if err != nil || pushRes.State.PushLocalCount != 0 {
		t.Fatalf("PushItems failed: err=%v state=%+v", err, pushRes.State)
	}

	// Preview remote-only video (caches into cacheMgr & exposes URL) + local text notes.
	vidPrev, err := mgr.PreparePreview(context.Background(), fd, cfg, "2026-12-11/remote_clip.mp4")
	if err != nil || vidPrev.PreviewKind != "video" || vidPrev.URL == "" {
		t.Fatalf("PreparePreview video failed: err=%v prev=%+v", err, vidPrev)
	}
	notePrev, err := mgr.PreparePreview(context.Background(), fd, cfg, "2026-12-12/ranges.txt")
	if err != nil || notePrev.PreviewKind != "text" || !strings.Contains(notePrev.Text, "Highlight") {
		t.Fatalf("PreparePreview notes failed: err=%v prev=%+v", err, notePrev)
	}

	// Global PullItems downloads remote_clip.mp4 cleanly.
	pullRes, err := mgr.PullItems(context.Background(), fd, cfg, false, nil, nil)
	if err != nil || pullRes.State.PullDriveCount != 0 {
		t.Fatalf("PullItems failed: err=%v state=%+v", err, pullRes.State)
	}

	// Batch TrashItems removes multiple keys recoverably.
	trashRes, err := mgr.TrashItems(context.Background(), fd, cfg, []string{"2026-12-12/clip1.mp4", "2026-12-12/ranges.txt"}, TrashBoth, nil)
	if err != nil || len(trashRes.State.Sessions) != 1 {
		t.Fatalf("TrashItems failed: err=%v sessions=%+v", err, trashRes.State.Sessions)
	}
}

func bytesReader(s string) io.Reader {
	return strings.NewReader(s)
}
