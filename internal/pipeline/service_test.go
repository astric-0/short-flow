package pipeline

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"short-flow/internal/cache"
	"short-flow/internal/drive"
	"short-flow/internal/media"
	"short-flow/internal/tasks"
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
	return m.ListChildren(ctx, "root")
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
