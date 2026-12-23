package clips

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"short-flow/internal/drive"
	"strings"
	"testing"
)

type fakeDriveNode struct {
	item drive.Item
	data []byte
}

type fakeDriveClient struct {
	nextID int
	nodes  map[string]*fakeDriveNode
}

func newFakeDriveClient() *fakeDriveClient {
	return &fakeDriveClient{
		nodes: map[string]*fakeDriveNode{
			"root": {item: drive.Item{ID: "root", Name: "My Drive", MimeType: drive.FolderMimeType}},
		},
	}
}

func (f *fakeDriveClient) newID() string {
	f.nextID++
	return fmt.Sprintf("id-%d", f.nextID)
}

func (f *fakeDriveClient) ListTopFolders(ctx context.Context) ([]drive.Item, error) {
	return f.ListSubfolders(ctx, "root")
}

func (f *fakeDriveClient) ListSubfolders(_ context.Context, parentID string) ([]drive.Item, error) {
	var out []drive.Item
	for _, n := range f.nodes {
		if n.item.MimeType != drive.FolderMimeType {
			continue
		}
		for _, p := range n.item.Parents {
			if p == parentID {
				out = append(out, n.item)
				break
			}
		}
	}
	return out, nil
}

func (f *fakeDriveClient) EnsureFolder(ctx context.Context, parentID, name string) (drive.Item, error) {
	subs, _ := f.ListSubfolders(ctx, parentID)
	for _, s := range subs {
		if strings.EqualFold(s.Name, name) {
			return s, nil
		}
	}
	id := f.newID()
	it := drive.Item{ID: id, Name: name, MimeType: drive.FolderMimeType, Parents: []string{parentID}}
	f.nodes[id] = &fakeDriveNode{item: it}
	return it, nil
}

func (f *fakeDriveClient) ListChildren(_ context.Context, folderID string) ([]drive.Item, error) {
	var out []drive.Item
	for _, n := range f.nodes {
		for _, p := range n.item.Parents {
			if p == folderID {
				out = append(out, n.item)
				break
			}
		}
	}
	return out, nil
}

func (f *fakeDriveClient) ReadFile(_ context.Context, fileID string) ([]byte, error) {
	n, ok := f.nodes[fileID]
	if !ok {
		return nil, os.ErrNotExist
	}
	return append([]byte{}, n.data...), nil
}

func (f *fakeDriveClient) DownloadFile(ctx context.Context, fileID string, w io.Writer) error {
	raw, err := f.ReadFile(ctx, fileID)
	if err != nil {
		return err
	}
	_, err = w.Write(raw)
	return err
}

func (f *fakeDriveClient) UploadFile(_ context.Context, parentID, name, mimeType string, r io.Reader, _ int64, _ func(int64, int64)) (drive.Item, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return drive.Item{}, err
	}
	id := f.newID()
	it := drive.Item{ID: id, Name: name, MimeType: mimeType, SizeBytes: int64(len(raw)), Parents: []string{parentID}}
	f.nodes[id] = &fakeDriveNode{item: it, data: raw}
	return it, nil
}

func (f *fakeDriveClient) UpsertTextFile(ctx context.Context, parentID, name, mimeType string, data []byte) (drive.Item, error) {
	return f.UploadFile(ctx, parentID, name, mimeType, bytes.NewReader(data), int64(len(data)), nil)
}

func (f *fakeDriveClient) MoveFile(_ context.Context, fileID, _, toParentID, newName string) (drive.Item, error) {
	n := f.nodes[fileID]
	n.item.Parents = []string{toParentID}
	if newName != "" {
		n.item.Name = newName
	}
	return n.item, nil
}

func (f *fakeDriveClient) CopyFile(_ context.Context, fileID, toParentID, newName string) (drive.Item, error) {
	src := f.nodes[fileID]
	id := f.newID()
	it := src.item
	it.ID = id
	it.Parents = []string{toParentID}
	if newName != "" {
		it.Name = newName
	}
	f.nodes[id] = &fakeDriveNode{item: it, data: append([]byte{}, src.data...)}
	return it, nil
}

func (f *fakeDriveClient) ReplaceFile(_ context.Context, fileID, mimeType string, r io.Reader, _ int64, _ func(int64, int64)) (drive.Item, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return drive.Item{}, err
	}
	n := f.nodes[fileID]
	n.item.MimeType = mimeType
	n.item.SizeBytes = int64(len(raw))
	n.data = raw
	return n.item, nil
}

func (f *fakeDriveClient) TrashFile(_ context.Context, fileID string) error {
	delete(f.nodes, fileID)
	return nil
}

func TestExtractYouTubeVideoID(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=42s", "dQw4w9WgXcQ", true},
		{"https://youtu.be/abcDEF12345?si=xyz", "abcDEF12345", true},
		{"https://www.youtube.com/live/Zx987654321", "Zx987654321", true},
		{"https://youtube.com/shorts/Ab12Cd34Ef5", "Ab12Cd34Ef5", true},
		{"dQw4w9WgXcQ", "dQw4w9WgXcQ", true},
		{"https://vimeo.com/123456", "", false},
	}
	for _, tc := range cases {
		id, _, err := ExtractYouTubeVideoID(tc.in)
		if tc.ok && err != nil {
			t.Fatalf("expected %q valid, got error: %v", tc.in, err)
		}
		if !tc.ok && err == nil {
			t.Fatalf("expected %q invalid, got %q", tc.in, id)
		}
		if tc.ok && id != tc.want {
			t.Fatalf("for %q got %q, want %q", tc.in, id, tc.want)
		}
	}
}

func TestCaptionEmojiIsolationAndRoundTrip(t *testing.T) {
	rawLines := []CaptionLine{
		{StartSec: 0, EndSec: 2.5, Speaker: "You", Text: "No way he peeks that! 🔥😱", Emojis: []string{"👀", "🤔"}},
		{StartSec: 2.5, EndSec: 5.0, Speaker: "TM1", Text: "", Unclear: true, Emojis: []string{"⚠️"}},
		{StartSec: 5.0, EndSec: 8.2, Speaker: "You", Text: "OH MY GOD one HP! 💀", Emojis: []string{"🔥", "💀"}},
	}
	clean := SanitizeCaptionLines(rawLines)
	if strings.Contains(clean[0].Text, "🔥") || strings.Contains(clean[0].Text, "😱") {
		t.Fatalf("expected emojis stripped from dialogue, got %q", clean[0].Text)
	}
	if clean[1].Text != "[inaudible]" {
		t.Fatalf("expected unclear empty text to become [inaudible], got %q", clean[1].Text)
	}

	pure := FormatPureDialogue(clean, false, false)
	if strings.Contains(pure, "🔥") || strings.Contains(pure, "👀") {
		t.Fatalf("pure dialogue must not contain emojis: %q", pure)
	}
	srt := FormatSRT(clean, true)
	if !strings.Contains(srt, "00:00:00,000 --> 00:00:02,500") || strings.Contains(srt, "💀") {
		t.Fatalf("invalid SRT or emoji leaked: %q", srt)
	}

	proj := &Project{ID: "proj-1", Videos: []VideoSource{{ID: "dQw4w9WgXcQ", URL: "https://www.youtube.com/watch?v=dQw4w9WgXcQ"}}}
	clip := &ClipItem{
		ID:            "clip-1",
		VideoID:       "dQw4w9WgXcQ",
		Title:         "Clutch 1v3",
		StartSec:      862,
		EndSec:        898,
		CaptionStatus: CaptionReady,
		Verification:  VerdictVerified,
		Reason:        "High energy payoff",
		Lines:         clean,
	}
	md := FormatClipMarkdown(proj, clip)
	parsed := ParseClipMarkdownTable(md)
	if len(parsed) != 3 {
		t.Fatalf("expected 3 parsed lines, got %d\nMD:\n%s", len(parsed), md)
	}
	if parsed[0].Speaker != "You" || len(parsed[0].Emojis) != 2 || parsed[0].Emojis[0] != "👀" {
		t.Fatalf("unexpected parsed line 0: %+v", parsed[0])
	}
	if !parsed[1].Unclear || parsed[1].Text != "[inaudible]" {
		t.Fatalf("expected unclear [inaudible] preserved on line 1, got %+v", parsed[1])
	}
}

func TestProjectCRUDAndSpeakerRename(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "projects")
	cfg := Config{LocalDir: root}
	mgr, err := NewManager(base, nil, nil)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	proj, err := mgr.CreateProject(cfg, "Valorant Ranked Night", "Find 3 Shorts")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	for _, sub := range []string{"videos", "captions", "cache"} {
		if st, sErr := os.Stat(filepath.Join(proj.LocalDir, sub)); sErr != nil || !st.IsDir() {
			t.Fatalf("expected dir %s created", sub)
		}
	}

	proj, _, err = mgr.AddVideo(cfg, proj.ID, "https://youtu.be/dQw4w9WgXcQ", "Stream VOD 1")
	if err != nil {
		t.Fatalf("AddVideo: %v", err)
	}
	if len(proj.PendingEvents) != 1 || !strings.Contains(proj.PendingEvents[0], "dQw4w9WgXcQ") {
		t.Fatalf("expected new_video_added pending event, got %+v", proj.PendingEvents)
	}

	proj, clip, err := mgr.UpsertClip(cfg, proj.ID, ClipItem{
		VideoID:  "dQw4w9WgXcQ",
		Title:    "Clutch Round",
		StartSec: 120,
		EndSec:   150,
	})
	if err != nil {
		t.Fatalf("UpsertClip: %v", err)
	}
	proj, clip, err = mgr.SaveClipCaptions(cfg, proj.ID, clip.ID, []CaptionLine{
		{StartSec: 0, EndSec: 2, Speaker: "TM1", Text: "Watch mid!"},
		{StartSec: 2, EndSec: 4, Speaker: "You", Text: "Got him!"},
	}, CaptionReady, true)
	if err != nil {
		t.Fatalf("SaveClipCaptions: %v", err)
	}
	if clip.CaptionFileName == "" || clip.SRTFileName == "" {
		t.Fatalf("expected caption and srt filenames assigned, got %+v", clip)
	}

	proj, err = mgr.RenameSpeakerGlobal(cfg, proj.ID, "", "TM1", "Kai")
	if err != nil {
		t.Fatalf("RenameSpeakerGlobal: %v", err)
	}
	if proj.Clips[0].Lines[0].Speaker != "Kai" {
		t.Fatalf("expected speaker renamed to Kai, got %q", proj.Clips[0].Lines[0].Speaker)
	}
	mdRaw, err := os.ReadFile(filepath.Join(proj.LocalDir, "captions", clip.CaptionFileName))
	if err != nil || !strings.Contains(string(mdRaw), "| Kai |") {
		t.Fatalf("expected rewritten captions markdown to contain Kai, err=%v", err)
	}

	digest := BuildProjectContextDigest(proj)
	if !strings.Contains(digest, "Valorant Ranked Night") || !strings.Contains(digest, "TM1=Kai") {
		t.Fatalf("expected digest to include title and alias, got:\n%s", digest)
	}
}

func TestPushAndPullExcludeCacheFolder(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	root := filepath.Join(base, "projects")
	fd := newFakeDriveClient()
	driveRoot, _ := fd.EnsureFolder(ctx, "root", "clips-projects")
	cfg := Config{LocalDir: root, DriveFolderID: driveRoot.ID, DriveFolderName: "clips-projects"}

	mgr, err := NewManager(base, nil, nil)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	proj, err := mgr.CreateProject(cfg, "Stream Sync Test", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if err := os.WriteFile(filepath.Join(proj.LocalDir, "videos", "clip1.mp4"), []byte("mp4data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj.LocalDir, "captions", "01_test.md"), []byte("# Test"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj.LocalDir, "cache", "comments_huge.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	pushRes := mgr.PushProject(ctx, fd, cfg, proj.ID)
	if pushRes.Failed != 0 || pushRes.Succeeded != 3 {
		t.Fatalf("expected exactly 3 files pushed (session.json, video, caption), got %+v", pushRes)
	}
	for _, n := range fd.nodes {
		if strings.EqualFold(n.item.Name, "cache") || strings.EqualFold(n.item.Name, "comments_huge.json") {
			t.Fatalf("cache/ file must never be pushed to Drive: %+v", n.item)
		}
	}

	// Pull into a fresh local root and confirm cache/ stays absent while session/videos/captions arrive.
	otherRoot := filepath.Join(base, "other-pc")
	otherCfg := Config{LocalDir: otherRoot, DriveFolderID: driveRoot.ID, DriveFolderName: "clips-projects"}
	pullRes := mgr.PullProject(ctx, fd, otherCfg, proj.FolderName)
	if pullRes.Failed != 0 || pullRes.Succeeded != 3 {
		t.Fatalf("expected 3 files pulled, got %+v", pullRes)
	}
	if _, err := os.Stat(filepath.Join(otherRoot, proj.FolderName, "cache", "comments_huge.json")); err == nil {
		t.Fatalf("cache file should not exist on pulled machine")
	}
	loaded, err := mgr.LoadProject(otherCfg, proj.FolderName)
	if err != nil || loaded.Title != "Stream Sync Test" {
		t.Fatalf("expected pulled project loadable, err=%v loaded=%+v", err, loaded)
	}
}
