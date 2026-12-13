package pipeline

import (
	"context"
	"fmt"
	"io"
	"net/http"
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

type mockNode struct {
	item    drive.Item
	content []byte
}

type mockDrive struct {
	mu    sync.Mutex
	seq   int
	nodes map[string]*mockNode
}

func newMockDrive() *mockDrive {
	return &mockDrive{
		nodes: map[string]*mockNode{
			"root": {item: drive.Item{ID: "root", Name: "My Drive", MimeType: drive.FolderMimeType}},
		},
	}
}

func (m *mockDrive) nextID() string {
	m.seq++
	return fmt.Sprintf("id-%d", m.seq)
}

func (m *mockDrive) putFolder(parentID, name string) drive.Item {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := m.nextID()
	it := drive.Item{
		ID:           id,
		Name:         name,
		MimeType:     drive.FolderMimeType,
		Parents:      []string{parentID},
		ModifiedTime: "2026-12-12T10:00:00Z",
		CreatedTime:  "2026-12-12T10:00:00Z",
	}
	m.nodes[id] = &mockNode{item: it}
	return it
}

func (m *mockDrive) putFile(parentID, name string, data []byte) drive.Item {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := m.nextID()
	it := drive.Item{
		ID:           id,
		Name:         name,
		MimeType:     "video/mp4",
		SizeBytes:    int64(len(data)),
		Parents:      []string{parentID},
		ModifiedTime: "2026-12-12T10:00:00Z",
		CreatedTime:  "2026-12-12T10:00:00Z",
		WebViewLink:  "https://drive.google.com/file/d/" + id,
	}
	m.nodes[id] = &mockNode{item: it, content: append([]byte(nil), data...)}
	return it
}

func (m *mockDrive) ListTopFolders(ctx context.Context) ([]drive.Item, error) {
	return m.ListSubfolders(ctx, "root")
}

func (m *mockDrive) ListSubfolders(ctx context.Context, parentID string) ([]drive.Item, error) {
	if parentID == "" {
		parentID = "root"
	}
	items, err := m.ListChildren(ctx, parentID)
	if err != nil {
		return nil, err
	}
	out := []drive.Item{}
	for _, it := range items {
		if it.MimeType == drive.FolderMimeType {
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (m *mockDrive) EnsureFolder(ctx context.Context, parentID, name string) (drive.Item, error) {
	m.mu.Lock()
	for _, n := range m.nodes {
		if n.item.MimeType == drive.FolderMimeType && n.item.Name == name && hasParent(n.item.Parents, parentID) {
			m.mu.Unlock()
			return n.item, nil
		}
	}
	m.mu.Unlock()
	return m.putFolder(parentID, name), nil
}

func (m *mockDrive) ListChildren(ctx context.Context, folderID string) ([]drive.Item, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []drive.Item
	for _, n := range m.nodes {
		if hasParent(n.item.Parents, folderID) {
			out = append(out, n.item)
		}
	}
	return out, nil
}

func (m *mockDrive) ReadFile(ctx context.Context, fileID string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ok := m.nodes[fileID]
	if !ok {
		return nil, fmt.Errorf("missing file %s", fileID)
	}
	return append([]byte(nil), n.content...), nil
}

func (m *mockDrive) DownloadFile(ctx context.Context, fileID string, w io.Writer) error {
	raw, err := m.ReadFile(ctx, fileID)
	if err != nil {
		return err
	}
	_, err = w.Write(raw)
	return err
}

func (m *mockDrive) UploadFile(ctx context.Context, parentID, name, mimeType string, r io.Reader, sizeBytes int64, onProgress func(uploaded, total int64)) (drive.Item, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return drive.Item{}, err
	}
	if onProgress != nil {
		onProgress(int64(len(data)), int64(len(data)))
	}
	return m.putFile(parentID, name, data), nil
}

func (m *mockDrive) UpsertTextFile(ctx context.Context, parentID, name, mimeType string, data []byte) (drive.Item, error) {
	m.mu.Lock()
	for _, n := range m.nodes {
		if n.item.MimeType != drive.FolderMimeType && n.item.Name == name && hasParent(n.item.Parents, parentID) {
			n.content = append([]byte(nil), data...)
			n.item.SizeBytes = int64(len(data))
			n.item.ModifiedTime = "2026-12-12T12:00:00Z"
			it := n.item
			m.mu.Unlock()
			return it, nil
		}
	}
	m.mu.Unlock()
	return m.putFile(parentID, name, data), nil
}

func (m *mockDrive) MoveFile(ctx context.Context, fileID, fromParentID, toParentID, newName string) (drive.Item, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ok := m.nodes[fileID]
	if !ok {
		return drive.Item{}, fmt.Errorf("missing item %s", fileID)
	}
	if newName != "" {
		n.item.Name = newName
	}
	n.item.Parents = []string{toParentID}
	return n.item, nil
}

func (m *mockDrive) CopyFile(ctx context.Context, fileID, toParentID, newName string) (drive.Item, error) {
	m.mu.Lock()
	src, ok := m.nodes[fileID]
	m.mu.Unlock()
	if !ok {
		return drive.Item{}, fmt.Errorf("missing source %s", fileID)
	}
	return m.putFile(toParentID, newName, src.content), nil
}

func (m *mockDrive) ReplaceFile(ctx context.Context, fileID, mimeType string, r io.Reader, sizeBytes int64, onProgress func(uploaded, total int64)) (drive.Item, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return drive.Item{}, err
	}
	if onProgress != nil {
		onProgress(int64(len(data)), int64(len(data)))
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ok := m.nodes[fileID]
	if !ok {
		return drive.Item{}, fmt.Errorf("missing item %s", fileID)
	}
	n.content = append([]byte(nil), data...)
	n.item.SizeBytes = int64(len(data))
	if mimeType != "" {
		n.item.MimeType = mimeType
	}
	return n.item, nil
}

func (m *mockDrive) TrashFile(ctx context.Context, fileID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.nodes[fileID]; !ok {
		return fmt.Errorf("missing item %s", fileID)
	}
	delete(m.nodes, fileID)
	return nil
}

func hasParent(parents []string, id string) bool {
	for _, p := range parents {
		if p == id {
			return true
		}
	}
	return false
}

func TestEndToEndShow2AndShow3Flow(t *testing.T) {
	baseDir := t.TempDir()
	cacheMgr := cache.NewManager(t.TempDir())
	mediaSrv, err := media.Start()
	if err != nil {
		t.Fatalf("media.Start failed: %v", err)
	}
	defer mediaSrv.Close()

	tracker := tasks.NewTracker(nil)
	svc, err := NewService(baseDir, cacheMgr, mediaSrv, tracker)
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	svc.now = func() time.Time { return time.Date(2026, 12, 12, 18, 0, 0, 0, time.UTC) }

	md := newMockDrive()
	ctx := context.Background()

	// 1. Bootstrap Drive root layout.
	layout, err := svc.BootstrapRoot(ctx, md, "", "ShortFlow", "editor-1")
	if err != nil {
		t.Fatalf("BootstrapRoot failed: %v", err)
	}
	if layout.DumpID == "" || layout.ToBeUploadedID == "" || layout.UploadedID == "" || layout.EditorIDs["editor-1"] == "" {
		t.Fatalf("incomplete root layout: %+v", layout)
	}

	// 2. Simulate editor dropping a loose video file into drafts/editor-1/.
	videoBytesV1 := []byte("FAKE_MP4_V1_STREAM_CONTENT_0123456789")
	loose := md.putFile(layout.EditorIDs["editor-1"], "Morning Routine Hook.mp4", videoBytesV1)

	snap, err := svc.SyncAll(ctx, md, layout.RootID, "ShortFlow", "editor-1")
	if err != nil {
		t.Fatalf("SyncAll failed: %v", err)
	}
	if len(snap.LooseDrafts) != 1 || len(snap.Drafts) != 0 {
		t.Fatalf("expected 1 loose draft, got loose=%d drafts=%d", len(snap.LooseDrafts), len(snap.Drafts))
	}

	// 3. Wrap loose file into a Short bundle (<slug>/v1.mp4).
	snap, err = svc.WrapLooseAsNewShort(ctx, md, loose.ID, "editor-1", "")
	if err != nil {
		t.Fatalf("WrapLooseAsNewShort failed: %v", err)
	}
	if len(snap.LooseDrafts) != 0 || len(snap.Drafts) != 1 || snap.Drafts[0].ShortID != "morning-routine-hook" {
		t.Fatalf("unexpected wrapped draft: %+v", snap)
	}

	// 4. On-demand video caching + loopback HTTP 206 playback.
	play, err := svc.EnsureVideoPlayable(ctx, md, "drafts", "morning-routine-hook", 1)
	if err != nil || play.CacheHit {
		t.Fatalf("expected first playback download, hit=%v err=%v", play.CacheHit, err)
	}
	resp, err := http.Get(play.URL)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK from loopback media server, got %v / %v", resp, err)
	}
	resp.Body.Close()

	play2, err := svc.EnsureVideoPlayable(ctx, md, "drafts", "morning-routine-hook", 1)
	if err != nil || !play2.CacheHit {
		t.Fatalf("expected cache hit on second click, hit=%v err=%v", play2.CacheHit, err)
	}

	// 5. Reviewer requests changes with timestamp notes -> feedback.md + CopyMessage.
	fbRes, err := svc.RequestChanges(ctx, md, "morning-routine-hook", 1, "Hook starts too slow", []FeedbackNote{
		{TimestampSec: 2, Text: "Trim 0.5s silence"},
		{TimestampSec: 14, TimestampLabel: "0:14", Text: "Brighten captions"},
	})
	if err != nil {
		t.Fatalf("RequestChanges failed: %v", err)
	}
	if fbRes.State.Stage != StageDraftChangesRequested || !strings.Contains(fbRes.CopyMessage, "0:02 — Trim 0.5s silence") {
		t.Fatalf("unexpected feedback result: %+v", fbRes)
	}

	// Verify feedback.md exists in Drive draft folder.
	draftChildren, _ := md.ListChildren(ctx, fbRes.State.DriveFolderID)
	foundFB := false
	for _, c := range draftChildren {
		if c.Name == "feedback.md" {
			foundFB = true
			rawFB, _ := md.ReadFile(ctx, c.ID)
			if !strings.Contains(string(rawFB), "Hook starts too slow") {
				t.Fatalf("unexpected feedback.md content: %s", string(rawFB))
			}
		}
	}
	if !foundFB {
		t.Fatal("expected feedback.md in Drive draft folder")
	}

	// 6. Editor uploads v2.mp4 -> SyncAll must automatically flip stage back to draft_needs_review.
	videoBytesV2 := []byte("FAKE_MP4_V2_TIGHTENED_HOOK_0123456789")
	md.putFile(fbRes.State.DriveFolderID, "v2.mp4", videoBytesV2)
	snap, err = svc.SyncAll(ctx, md, layout.RootID, "ShortFlow", "editor-1")
	if err != nil {
		t.Fatalf("SyncAll after v2 failed: %v", err)
	}
	if snap.Drafts[0].LatestVersion != 2 || snap.Drafts[0].Stage != StageDraftNeedsReview {
		t.Fatalf("expected v2 to move back to draft_needs_review, got %+v", snap.Drafts[0])
	}

	// Cache v2 and then Approve v2 -> promotes to ToBeUploaded/morning-routine-hook/2026-12-12_morning-routine-hook.mp4 + archives draft.
	if _, err := svc.EnsureVideoPlayable(ctx, md, "drafts", "morning-routine-hook", 2); err != nil {
		t.Fatalf("cache v2 failed: %v", err)
	}
	snap, err = svc.ApproveDraft(ctx, md, "morning-routine-hook", 2)
	if err != nil {
		t.Fatalf("ApproveDraft failed: %v", err)
	}
	if len(snap.Drafts) != 0 || len(snap.ToBeUploaded) != 1 {
		t.Fatalf("expected 0 active drafts and 1 ToBeUploaded, got drafts=%d tbu=%d", len(snap.Drafts), len(snap.ToBeUploaded))
	}
	tbu := snap.ToBeUploaded[0]
	if tbu.Versions[0].FileName != "2026-12-12_morning-routine-hook.mp4" || !tbu.Versions[0].Cached || tbu.AIStatus != AIPending {
		t.Fatalf("unexpected promoted ToBeUploaded item: %+v", tbu)
	}

	// Ensure old draft folder was archived under _archive/drafts/editor-1/.
	archEds, _ := md.ListChildren(ctx, layout.ArchiveDraftsID)
	if len(archEds) != 1 {
		t.Fatalf("expected archived editor folder, got %+v", archEds)
	}
	archShorts, _ := md.ListChildren(ctx, archEds[0].ID)
	if len(archShorts) != 1 || archShorts[0].Name != "morning-routine-hook" {
		t.Fatalf("expected archived morning-routine-hook folder, got %+v", archShorts)
	}
}

func TestUploadToAnyFolderAndDraftVersions(t *testing.T) {
	baseDir := t.TempDir()
	cacheMgr := cache.NewManager(t.TempDir())
	mediaSrv, err := media.Start()
	if err != nil {
		t.Fatalf("media.Start failed: %v", err)
	}
	defer mediaSrv.Close()

	tracker := tasks.NewTracker(nil)
	svc, err := NewService(baseDir, cacheMgr, mediaSrv, tracker)
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	md := newMockDrive()
	ctx := context.Background()

	// 1. Upload to an arbitrary Drive subfolder outside ShortFlow root.
	customFolder := md.putFolder("root", "Raw Client Footage")
	subFolder := md.putFolder(customFolder.ID, "Gym Clips")
	localRaw := filepath.Join(t.TempDir(), "raw-clip.mp4")
	if err := os.WriteFile(localRaw, []byte("RAW_FOOTAGE_BYTES"), 0o644); err != nil {
		t.Fatal(err)
	}

	uploaded, err := svc.UploadFileToFolder(ctx, md, subFolder.ID, "Gym Clips", localRaw, "")
	if err != nil || uploaded.Name != "raw-clip.mp4" {
		t.Fatalf("UploadFileToFolder failed: %v (%+v)", err, uploaded)
	}

	// 2. Upload a brand-new Short draft directly and verify local cache is seeded automatically.
	localV1 := filepath.Join(t.TempDir(), "Gym Hook.mp4")
	if err := os.WriteFile(localV1, []byte("V1_LOCAL_VIDEO"), 0o644); err != nil {
		t.Fatal(err)
	}
	snap, err := svc.UploadNewShortDraft(ctx, md, "", "ShortFlow", "editor-1", "gym-hook", localV1)
	if err != nil || len(snap.Drafts) != 1 || !snap.Drafts[0].Versions[0].Cached {
		t.Fatalf("UploadNewShortDraft failed or didn't seed cache: %v (%+v)", err, snap)
	}

	// 3. Upload v2 directly into the same Short and verify version increments cleanly.
	localV2 := filepath.Join(t.TempDir(), "Gym Hook Fixed.mp4")
	if err := os.WriteFile(localV2, []byte("V2_LOCAL_VIDEO"), 0o644); err != nil {
		t.Fatal(err)
	}
	snap, err = svc.UploadNextDraftVersion(ctx, md, "gym-hook", localV2)
	if err != nil || snap.Drafts[0].LatestVersion != 2 || !snap.Drafts[0].Versions[1].Cached {
		t.Fatalf("UploadNextDraftVersion failed: %v (%+v)", err, snap)
	}
}

func TestRenameShortVideoFileAndBatchSplitting(t *testing.T) {
	baseDir := t.TempDir()
	cacheMgr := cache.NewManager(t.TempDir())
	mediaSrv, err := media.Start()
	if err != nil {
		t.Fatalf("media.Start failed: %v", err)
	}
	defer mediaSrv.Close()

	tracker := tasks.NewTracker(nil)
	svc, err := NewService(baseDir, cacheMgr, mediaSrv, tracker)
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	svc.now = func() time.Time { return time.Date(2026, 12, 12, 20, 0, 0, 0, time.UTC) }

	md := newMockDrive()
	ctx := context.Background()
	layout, err := svc.BootstrapRoot(ctx, md, "", "ShortFlow", "editor-1")
	if err != nil {
		t.Fatalf("BootstrapRoot failed: %v", err)
	}

	// 1. Editor drops multiple Shorts with versions into one batch folder "Week1".
	batch := md.putFolder(layout.EditorIDs["editor-1"], "Week1")
	md.putFile(batch.ID, "gym_v1.mp4", []byte("GYM_V1"))
	md.putFile(batch.ID, "gym_v2.mp4", []byte("GYM_V2"))
	md.putFile(batch.ID, "sleep_v1.mp4", []byte("SLEEP_V1"))

	snap, err := svc.SyncAll(ctx, md, layout.RootID, "ShortFlow", "editor-1")
	if err != nil {
		t.Fatalf("SyncAll batch failed: %v", err)
	}
	if len(snap.Drafts) != 1 || !snap.Drafts[0].HasDistinctGroups {
		t.Fatalf("expected HasDistinctGroups=true on Week1 batch, got %+v", snap.Drafts)
	}

	// Cache gym_v1.mp4 before splitting to verify local cache relocates without re-download.
	if _, err := svc.EnsureVideoPlayable(ctx, md, "drafts", "Week1", 1); err != nil {
		t.Fatalf("cache gym_v1 before split failed: %v", err)
	}

	// 2. Group & Split batch folder by stem -> creates gym/ (v1, v2) and sleep/ (v1).
	snap, err = svc.SplitBatchFolderByName(ctx, md, "Week1")
	if err != nil {
		t.Fatalf("SplitBatchFolderByName failed: %v", err)
	}
	if len(snap.Drafts) != 2 {
		t.Fatalf("expected 2 Shorts after split, got %d (%+v)", len(snap.Drafts), snap.Drafts)
	}

	var gym, sleep *ShortState
	for i := range snap.Drafts {
		switch snap.Drafts[i].ShortID {
		case "gym":
			gym = &snap.Drafts[i]
		case "sleep":
			sleep = &snap.Drafts[i]
		}
	}
	if gym == nil || len(gym.Versions) != 2 || !gym.Versions[0].Cached || gym.HasDistinctGroups {
		t.Fatalf("unexpected gym split state: %+v", gym)
	}
	if sleep == nil || len(sleep.Versions) != 1 || sleep.Versions[0].Version != 1 {
		t.Fatalf("unexpected sleep split state: %+v", sleep)
	}

	// 3. Rename individual video file while preserving version 1 and cache hit.
	snap, err = svc.RenameVideoFile(ctx, md, "drafts", "gym", 1, "protein-hook-cut-1")
	if err != nil {
		t.Fatalf("RenameVideoFile failed: %v", err)
	}
	gymAfterRename := snap.Drafts[0]
	if gymAfterRename.ShortID != "gym" {
		gymAfterRename = snap.Drafts[1]
	}
	if gymAfterRename.Versions[0].FileName != "protein-hook-cut-1.mp4" || gymAfterRename.Versions[0].Version != 1 || !gymAfterRename.Versions[0].Cached {
		t.Fatalf("unexpected renamed video file state: %+v", gymAfterRename.Versions[0])
	}

	// 4. Rename Short (DisplayName + Slug) and verify cache & Drive survive.
	snap, err = svc.RenameShort(ctx, md, "drafts", "gym", "Gym Protein Myth — Hook A", "gym-protein-myth")
	if err != nil {
		t.Fatalf("RenameShort failed: %v", err)
	}
	play, err := svc.EnsureVideoPlayable(ctx, md, "drafts", "gym-protein-myth", 1)
	if err != nil || !play.CacheHit {
		t.Fatalf("expected cache hit after RenameShort, hit=%v err=%v", play.CacheHit, err)
	}

	// 5. Approve and verify DisplayName carries to ToBeUploaded, and RenameShort in ToBeUploaded renames promoted file.
	snap, err = svc.ApproveDraft(ctx, md, "gym-protein-myth", 2)
	if err != nil || len(snap.ToBeUploaded) != 1 || snap.ToBeUploaded[0].DisplayName != "Gym Protein Myth — Hook A" {
		t.Fatalf("ApproveDraft failed to preserve DisplayName: %+v (%v)", snap.ToBeUploaded, err)
	}
	snap, err = svc.RenameShort(ctx, md, "to_be_uploaded", "gym-protein-myth", "Final Gym Hook", "final-gym-hook")
	if err != nil {
		t.Fatalf("RenameShort in ToBeUploaded failed: %v", err)
	}
	if snap.ToBeUploaded[0].ShortID != "final-gym-hook" || snap.ToBeUploaded[0].Versions[0].FileName != "2026-12-12_final-gym-hook.mp4" {
		t.Fatalf("unexpected ToBeUploaded state after RenameShort: %+v", snap.ToBeUploaded[0])
	}

	// 6. Test SplitVideoToNewShort and ConfirmSingleShort on a 2-cut folder.
	mix := md.putFolder(layout.EditorIDs["editor-1"], "mixed")
	md.putFile(mix.ID, "alpha.mp4", []byte("ALPHA"))
	md.putFile(mix.ID, "beta.mp4", []byte("BETA"))
	snap, err = svc.SyncAll(ctx, md, layout.RootID, "ShortFlow", "editor-1")
	if err != nil {
		t.Fatalf("SyncAll mixed failed: %v", err)
	}
	snap, err = svc.ConfirmSingleShort(ctx, md, "mixed")
	if err != nil {
		t.Fatalf("ConfirmSingleShort failed: %v", err)
	}
	for _, d := range snap.Drafts {
		if d.ShortID == "mixed" && d.HasDistinctGroups {
			t.Fatalf("expected ConfirmSingleShort to clear HasDistinctGroups: %+v", d)
		}
	}
	snap, err = svc.SplitVideoToNewShort(ctx, md, "mixed", 2, "beta-short")
	if err != nil {
		t.Fatalf("SplitVideoToNewShort failed: %v", err)
	}
	foundBeta := false
	for _, d := range snap.Drafts {
		if d.ShortID == "beta-short" && len(d.Versions) == 1 && d.Versions[0].FileName == "beta.mp4" {
			foundBeta = true
		}
	}
	if !foundBeta {
		t.Fatalf("expected beta-short after SplitVideoToNewShort: %+v", snap.Drafts)
	}
}
