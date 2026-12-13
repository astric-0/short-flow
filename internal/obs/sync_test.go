package obs

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"short-flow/internal/drive"
	"short-flow/internal/tasks"
	"sort"
	"sync"
	"testing"
	"time"
)

type fakeOBSDrive struct {
	mu          sync.Mutex
	seq         int
	uploadCount int
	upsertCount int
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
	return drive.Item{}, nil
}

func (f *fakeOBSDrive) CopyFile(ctx context.Context, fileID, toParentID, newName string) (drive.Item, error) {
	return drive.Item{}, nil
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
	tracker := tasks.NewTracker(nil)
	mgr, err := NewManager(baseDir, tracker, nil)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	mgr.loc = loc
	mgr.now = func() time.Time { return morning }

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

	// Scan detects 4 pending items across 2 session dates.
	scan := mgr.Scan(cfg)
	if scan.PendingCount != 4 || len(scan.Sessions) != 2 {
		t.Fatalf("expected 4 pending across 2 sessions, got pending=%d sessions=%d", scan.PendingCount, len(scan.Sessions))
	}

	// Manual sync moves videos + ended-day txt into date subfolders, COPIES today's active txt (keeps root intact for OBS!), and uploads.
	synced, err := mgr.Sync(context.Background(), fd, cfg, nil)
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if synced.SyncedCount != 4 || synced.PendingCount != 0 {
		t.Fatalf("expected all 4 synced, got %+v", synced)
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

	// Second scan & sync with no file changes -> 0 uploads (no duplicates even if Drive folder was moved by editor!).
	prevUploads, prevUpserts := fd.uploadCount, fd.upsertCount
	if _, err := mgr.Sync(context.Background(), fd, cfg, nil); err != nil {
		t.Fatal(err)
	}
	if fd.uploadCount != prevUploads || fd.upsertCount != prevUpserts {
		t.Fatalf("expected 0 redundant uploads on re-sync, got uploads=%d->%d upserts=%d->%d", prevUploads, fd.uploadCount, prevUpserts, fd.upsertCount)
	}

	// Simulate OBS appending new markers to today-stream.txt -> Scan flags 1 Updated, Sync upserts cleanly in place!
	writeClip("today-stream.txt", []byte("[00:05] clutch play\n[01:40] epic win\n"), morning.Add(3*time.Minute))
	scanUpdated := mgr.Scan(cfg)
	if scanUpdated.UpdatedCount != 1 || scanUpdated.SyncedCount != 3 {
		t.Fatalf("expected 1 Updated and 3 Synced after txt append, got %+v", scanUpdated)
	}
	synced2, err := mgr.Sync(context.Background(), fd, cfg, nil)
	if err != nil || synced2.SyncedCount != 4 || fd.upsertCount != prevUpserts+1 || fd.uploadCount != prevUploads {
		t.Fatalf("expected in-place txt upsert without re-uploading videos: %+v uploads=%d upserts=%d err=%v", synced2, fd.uploadCount, fd.upsertCount, err)
	}
}
