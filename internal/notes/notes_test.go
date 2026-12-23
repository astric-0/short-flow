package notes

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"short-flow/internal/drive"
	"short-flow/internal/logs"
	"short-flow/internal/media"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeNotesDrive struct {
	mu    sync.Mutex
	seq   int
	nodes map[string]struct {
		item drive.Item
		data []byte
	}
}

func newFakeNotesDrive() *fakeNotesDrive {
	return &fakeNotesDrive{
		nodes: map[string]struct {
			item drive.Item
			data []byte
		}{
			"notes-root": {item: drive.Item{ID: "notes-root", Name: "notes", MimeType: drive.FolderMimeType}},
		},
	}
}

func (f *fakeNotesDrive) nextID() string {
	f.seq++
	return fmt.Sprintf("nd-%d", f.seq)
}

func (f *fakeNotesDrive) ListTopFolders(ctx context.Context) ([]drive.Item, error) {
	return f.ListSubfolders(ctx, "notes-root")
}

func (f *fakeNotesDrive) ListSubfolders(ctx context.Context, parentID string) ([]drive.Item, error) {
	all, _ := f.ListChildren(ctx, parentID)
	var out []drive.Item
	for _, it := range all {
		if it.MimeType == drive.FolderMimeType {
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (f *fakeNotesDrive) EnsureFolder(ctx context.Context, parentID, name string) (drive.Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, n := range f.nodes {
		if n.item.MimeType == drive.FolderMimeType && strings.EqualFold(n.item.Name, name) && len(n.item.Parents) > 0 && n.item.Parents[0] == parentID {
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

func (f *fakeNotesDrive) ListChildren(ctx context.Context, folderID string) ([]drive.Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []drive.Item
	for _, n := range f.nodes {
		if len(n.item.Parents) > 0 && n.item.Parents[0] == folderID {
			out = append(out, n.item)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (f *fakeNotesDrive) ReadFile(ctx context.Context, fileID string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.nodes[fileID]
	if !ok {
		return nil, os.ErrNotExist
	}
	return append([]byte(nil), n.data...), nil
}

func (f *fakeNotesDrive) DownloadFile(ctx context.Context, fileID string, w io.Writer) error {
	raw, err := f.ReadFile(ctx, fileID)
	if err != nil {
		return err
	}
	_, err = w.Write(raw)
	return err
}

func (f *fakeNotesDrive) UploadFile(ctx context.Context, parentID, name, mimeType string, r io.Reader, sizeBytes int64, onProgress func(uploaded, total int64)) (drive.Item, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return drive.Item{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	id := f.nextID()
	it := drive.Item{
		ID:           id,
		Name:         name,
		MimeType:     mimeType,
		SizeBytes:    int64(len(raw)),
		ModifiedTime: "2026-12-20T18:00:00Z",
		Parents:      []string{parentID},
	}
	f.nodes[id] = struct {
		item drive.Item
		data []byte
	}{item: it, data: raw}
	return it, nil
}

func (f *fakeNotesDrive) UpsertTextFile(ctx context.Context, parentID, name, mimeType string, data []byte) (drive.Item, error) {
	return f.UploadFile(ctx, parentID, name, mimeType, bytes.NewReader(data), int64(len(data)), nil)
}

func (f *fakeNotesDrive) MoveFile(ctx context.Context, fileID, fromParentID, toParentID, newName string) (drive.Item, error) {
	return drive.Item{}, nil
}

func (f *fakeNotesDrive) CopyFile(ctx context.Context, fileID, toParentID, newName string) (drive.Item, error) {
	return drive.Item{}, nil
}

func (f *fakeNotesDrive) ReplaceFile(ctx context.Context, fileID, mimeType string, r io.Reader, sizeBytes int64, onProgress func(uploaded, total int64)) (drive.Item, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return drive.Item{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.nodes[fileID]
	if !ok {
		return drive.Item{}, os.ErrNotExist
	}
	n.data = raw
	n.item.SizeBytes = int64(len(raw))
	n.item.ModifiedTime = "2026-12-20T18:05:00Z"
	f.nodes[fileID] = n
	return n.item, nil
}

func (f *fakeNotesDrive) TrashFile(ctx context.Context, fileID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.nodes, fileID)
	return nil
}

func TestMarkdownFormatFolderAndCopyBlocks(t *testing.T) {
	when := time.Date(2026, 12, 20, 23, 45, 0, 0, time.Local)
	folder := FormatFolderName(when, "🔴DAY 9: WHY DID THIS HAPPEN?!", "BGMI")
	if strings.ContainsAny(folder, `<>:"/\|?*`) {
		t.Fatalf("expected Windows-safe folder name, got %q", folder)
	}
	if !strings.HasPrefix(folder, "2026-12-20_23-45 - ") || !strings.HasSuffix(folder, " - bgmi") {
		t.Fatalf("unexpected folder pattern: %q", folder)
	}

	raw := FormatNoteMarkdown(NoteMeta{
		Title:      "🔴DAY 9: CHAOS",
		Status:     StatusReady,
		Context:    "BGMI",
		DateTime:   "2026-12-20 23:45",
		CoverImage: "thumb.png",
	}, "## Final Title\n\n🔴DAY 9: CHAOS\n\n## Description\n\nJoin live!\n")

	meta, body := ParseNoteMarkdown(raw, folder)
	if meta.Title != "🔴DAY 9: CHAOS" || meta.Status != StatusReady || meta.Context != "BGMI" || meta.CoverImage != "thumb.png" {
		t.Fatalf("round-trip metadata mismatch: %+v", meta)
	}
	blocks := ExtractCopyBlocks(body)
	if len(blocks) != 2 || blocks[0].Label != "Final Title" || blocks[1].Value != "Join live!" {
		t.Fatalf("expected 2 copy blocks, got %+v", blocks)
	}

	fencedBody := "## Final Title\n\n```text\n🔴DAY 9: CHAOS\n```\n\n## Instagram Story Promo\n\nPost 15 mins before live:\n```text\nGoing live right now!\n```\n"
	fencedBlocks := ExtractCopyBlocks(fencedBody)
	if len(fencedBlocks) != 2 || fencedBlocks[0].Value != "🔴DAY 9: CHAOS" || fencedBlocks[1].Value != "Going live right now!" {
		t.Fatalf("expected clean code-block extraction for copy blocks, got %+v", fencedBlocks)
	}
}

func TestNotesLifecycleSyncAndFolderDelete(t *testing.T) {
	baseDir := t.TempDir()
	notesRoot := filepath.Join(t.TempDir(), "notes")
	mediaSrv, err := media.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer mediaSrv.Close()

	mgr, err := NewManager(baseDir, mediaSrv, logs.New(filepath.Join(baseDir, "logs")))
	if err != nil {
		t.Fatal(err)
	}
	mgr.trashLocal = os.RemoveAll
	fixedNow := time.Date(2026, 12, 20, 23, 50, 0, 0, time.Local)
	mgr.now = func() time.Time { return fixedNow }

	srcThumb := filepath.Join(t.TempDir(), "thumb.png")
	if err := os.WriteFile(srcThumb, []byte("pngdata"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := Config{
		LocalDir:        notesRoot,
		DriveFolderID:   "notes-root",
		DriveFolderName: "notes",
	}

	card, err := mgr.CreateNote(cfg, CreateNoteRequest{
		Section:          "streams",
		Title:            "🔴Chaos Night",
		Context:          "BGMI",
		Status:           StatusDraft,
		BodyMarkdown:     "## Final Title\n\n🔴Chaos Night\n",
		AttachImagePaths: []string{srcThumb},
	})
	if err != nil {
		t.Fatal(err)
	}
	if card.CoverImage != "thumb.png" || card.CoverURL == "" {
		t.Fatalf("expected attached cover image + loopback URL, got %+v", card)
	}

	// Paste a second image cleanly via base64.
	b64 := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("pastedpng"))
	card, err = mgr.SavePastedImage(cfg, card.ID, "shot.png", b64)
	if err != nil {
		t.Fatal(err)
	}
	if len(card.Images) != 2 {
		t.Fatalf("expected 2 images after paste, got %d", len(card.Images))
	}

	// Editing title keeps folder name immutable while updating display title + status.
	origFolder := card.FolderName
	saved, err := mgr.SaveNote(cfg, SaveNoteRequest{
		ID:           card.ID,
		Title:        "🔴Chaos Night — Edited Title?",
		Context:      "Valorant",
		Status:       StatusReady,
		BodyMarkdown: "## Final Title\n\n🔴Chaos Night — Edited Title?\n",
	})
	if err != nil || saved.FolderName != origFolder || saved.Title != "🔴Chaos Night — Edited Title?" {
		t.Fatalf("SaveNote mutated folder or failed: %+v err=%v", saved, err)
	}
	usedCard, err := mgr.SetNoteStatus(context.Background(), nil, cfg, saved.ID, StatusUsed)
	if err != nil || usedCard.Status != StatusUsed {
		t.Fatalf("SetNoteStatus failed: %+v err=%v", usedCard, err)
	}

	// Push to fake Drive -> verify Synced, delete local -> verify DriveOnly preview, Pull back -> verify restored.
	fakeDrv := newFakeNotesDrive()
	pushRes := mgr.PushNotes(context.Background(), fakeDrv, cfg, nil)
	if pushRes.Succeeded != 1 || pushRes.State.OutOfSyncCount != 0 {
		t.Fatalf("expected 1 pushed & 0 out-of-sync, got %+v", pushRes)
	}

	// Delete local side -> Drive-only preview should still read note.md title/status.
	delLocal := mgr.DeleteNote(context.Background(), fakeDrv, cfg, saved.ID, TrashLocal)
	if delLocal.Succeeded != 1 || len(delLocal.State.Notes) != 1 || delLocal.State.Notes[0].SyncStatus != SyncDriveOnly {
		t.Fatalf("expected DriveOnly card after local delete, got %+v", delLocal)
	}
	if delLocal.State.Notes[0].Title != "🔴Chaos Night — Edited Title?" {
		t.Fatalf("expected DriveOnly card to keep parsed remote title, got %q", delLocal.State.Notes[0].Title)
	}

	// Pull back from Drive -> both note.md and images restored cleanly.
	pullRes := mgr.PullNotes(context.Background(), fakeDrv, cfg, nil, true)
	if pullRes.Succeeded != 1 || len(pullRes.State.Notes[0].Images) != 2 {
		t.Fatalf("expected restored 2 images after pull, got %+v", pullRes)
	}

	// Test per-note 3-way pin: Drive Only with cleanup -> clears local folder after sync, suppresses alerts.
	pinDriveRes, err := mgr.SetNotePin(context.Background(), fakeDrv, cfg, saved.ID, PinDriveOnly, true)
	if err != nil {
		t.Fatalf("SetNotePin drive_only failed: %v", err)
	}
	if len(pinDriveRes.State.Notes) != 1 || pinDriveRes.State.Notes[0].HasLocal || !pinDriveRes.State.Notes[0].HasDrive || pinDriveRes.State.OutOfSyncCount != 0 || pinDriveRes.State.Notes[0].EffectivePin != PinDriveOnly {
		t.Fatalf("expected clean DriveOnly state with 0 alerts, got %+v", pinDriveRes.State)
	}

	// Verify SaveNote refuses to overwrite missing local note.md while Drive-only.
	if _, err := mgr.SaveNote(cfg, SaveNoteRequest{ID: saved.ID, Title: "Overwrite", BodyMarkdown: "bad"}); err == nil {
		t.Fatal("expected SaveNote error on Drive-only note without local note.md")
	}

	// Exact regression test: DriveOnly note toggled Used -> Ready preserves content & stays DriveOnly.
	driveUsed, err := mgr.SetNoteStatus(context.Background(), fakeDrv, cfg, saved.ID, StatusUsed)
	if err != nil || driveUsed.Status != StatusUsed || !strings.Contains(driveUsed.BodyMarkdown, "Chaos Night — Edited Title?") {
		t.Fatalf("DriveOnly SetNoteStatus(Used) lost content or failed: %+v err=%v", driveUsed, err)
	}
	driveReady, err := mgr.SetNoteStatus(context.Background(), fakeDrv, cfg, saved.ID, StatusReady)
	if err != nil || driveReady.Status != StatusReady || !strings.Contains(driveReady.BodyMarkdown, "Chaos Night — Edited Title?") {
		t.Fatalf("DriveOnly SetNoteStatus(Ready) lost content or failed: %+v err=%v", driveReady, err)
	}
	cachedScan := mgr.ScanWithCachedDrive(cfg)
	if len(cachedScan.Notes) != 1 || cachedScan.Notes[0].HasLocal || cachedScan.Notes[0].Status != StatusReady || cachedScan.Notes[0].Title != "🔴Chaos Night — Edited Title?" {
		t.Fatalf("expected ScanWithCachedDrive to preserve DriveOnly title & Ready status without fabricating local files, got %+v", cachedScan.Notes)
	}

	// Test per-note 3-way pin: Local Only with cleanup -> downloads local folder first, trashes Drive folder.
	pinLocalRes, err := mgr.SetNotePin(context.Background(), fakeDrv, cfg, saved.ID, PinLocalOnly, true)
	if err != nil {
		t.Fatalf("SetNotePin local_only failed: %v", err)
	}
	if len(pinLocalRes.State.Notes) != 1 || !pinLocalRes.State.Notes[0].HasLocal || pinLocalRes.State.Notes[0].HasDrive || pinLocalRes.State.OutOfSyncCount != 0 || pinLocalRes.State.Notes[0].EffectivePin != PinLocalOnly {
		t.Fatalf("expected clean LocalOnly state with 0 alerts, got %+v", pinLocalRes.State)
	}

	// Delete local -> note completely gone.
	delBoth := mgr.DeleteNote(context.Background(), fakeDrv, cfg, saved.ID, TrashBoth)
	if delBoth.Failed != 0 || len(delBoth.State.Notes) != 0 {
		t.Fatalf("expected zero notes after TrashBoth, got %+v", delBoth)
	}
}
