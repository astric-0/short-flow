package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/drive"
	"short-flow/internal/pipeline"
	"short-flow/internal/store"
	"short-flow/internal/tasks"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeDriveNode struct {
	item drive.Item
	data []byte
}

type fakeAppDrive struct {
	mu    sync.Mutex
	seq   int
	nodes map[string]*fakeDriveNode
}

func newFakeAppDrive() *fakeAppDrive {
	return &fakeAppDrive{
		nodes: map[string]*fakeDriveNode{
			"root": {item: drive.Item{ID: "root", Name: "My Drive", MimeType: drive.FolderMimeType}},
		},
	}
}

func (f *fakeAppDrive) nextID() string {
	f.seq++
	return fmt.Sprintf("f-%d", f.seq)
}

func (f *fakeAppDrive) addFile(parentID, name string, data []byte) drive.Item {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := f.nextID()
	it := drive.Item{
		ID:           id,
		Name:         name,
		MimeType:     "video/mp4",
		SizeBytes:    int64(len(data)),
		Parents:      []string{parentID},
		ModifiedTime: "2026-12-12T10:00:00Z",
		CreatedTime:  "2026-12-12T10:00:00Z",
	}
	f.nodes[id] = &fakeDriveNode{item: it, data: append([]byte(nil), data...)}
	return it
}

func (f *fakeAppDrive) ListTopFolders(ctx context.Context) ([]drive.Item, error) {
	return f.ListSubfolders(ctx, "root")
}

func (f *fakeAppDrive) ListSubfolders(ctx context.Context, parentID string) ([]drive.Item, error) {
	if parentID == "" {
		parentID = "root"
	}
	items, err := f.ListChildren(ctx, parentID)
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

func (f *fakeAppDrive) EnsureFolder(ctx context.Context, parentID, name string) (drive.Item, error) {
	f.mu.Lock()
	for _, n := range f.nodes {
		if n.item.MimeType == drive.FolderMimeType && n.item.Name == name && len(n.item.Parents) > 0 && n.item.Parents[0] == parentID {
			f.mu.Unlock()
			return n.item, nil
		}
	}
	id := f.nextID()
	it := drive.Item{ID: id, Name: name, MimeType: drive.FolderMimeType, Parents: []string{parentID}}
	f.nodes[id] = &fakeDriveNode{item: it}
	f.mu.Unlock()
	return it, nil
}

func (f *fakeAppDrive) ListChildren(ctx context.Context, folderID string) ([]drive.Item, error) {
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

func (f *fakeAppDrive) ReadFile(ctx context.Context, fileID string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.nodes[fileID]
	if !ok {
		return nil, fmt.Errorf("missing %s", fileID)
	}
	return append([]byte(nil), n.data...), nil
}

func (f *fakeAppDrive) DownloadFile(ctx context.Context, fileID string, w io.Writer) error {
	raw, err := f.ReadFile(ctx, fileID)
	if err != nil {
		return err
	}
	_, err = w.Write(raw)
	return err
}

func (f *fakeAppDrive) UploadFile(ctx context.Context, parentID, name, mimeType string, r io.Reader, sizeBytes int64, onProgress func(uploaded, total int64)) (drive.Item, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return drive.Item{}, err
	}
	if onProgress != nil {
		onProgress(int64(len(data)), int64(len(data)))
	}
	return f.addFile(parentID, name, data), nil
}

func (f *fakeAppDrive) UpsertTextFile(ctx context.Context, parentID, name, mimeType string, data []byte) (drive.Item, error) {
	f.mu.Lock()
	for _, n := range f.nodes {
		if n.item.MimeType != drive.FolderMimeType && n.item.Name == name && len(n.item.Parents) > 0 && n.item.Parents[0] == parentID {
			n.data = append([]byte(nil), data...)
			n.item.SizeBytes = int64(len(data))
			it := n.item
			f.mu.Unlock()
			return it, nil
		}
	}
	f.mu.Unlock()
	return f.addFile(parentID, name, data), nil
}

func (f *fakeAppDrive) MoveFile(ctx context.Context, fileID, fromParentID, toParentID, newName string) (drive.Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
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
	return n.item, nil
}

func (f *fakeAppDrive) CopyFile(ctx context.Context, fileID, toParentID, newName string) (drive.Item, error) {
	f.mu.Lock()
	src, ok := f.nodes[fileID]
	f.mu.Unlock()
	if !ok {
		return drive.Item{}, fmt.Errorf("missing %s", fileID)
	}
	return f.addFile(toParentID, newName, src.data), nil
}

func (f *fakeAppDrive) ReplaceFile(ctx context.Context, fileID, mimeType string, r io.Reader, sizeBytes int64, onProgress func(uploaded, total int64)) (drive.Item, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return drive.Item{}, err
	}
	if onProgress != nil {
		onProgress(int64(len(data)), int64(len(data)))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.nodes[fileID]
	if !ok {
		return drive.Item{}, fmt.Errorf("missing %s", fileID)
	}
	n.data = append([]byte(nil), data...)
	n.item.SizeBytes = int64(len(data))
	if mimeType != "" {
		n.item.MimeType = mimeType
	}
	return n.item, nil
}

func (f *fakeAppDrive) TrashFile(ctx context.Context, fileID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.nodes[fileID]; !ok {
		return fmt.Errorf("missing %s", fileID)
	}
	delete(f.nodes, fileID)
	return nil
}

type fakeAgentRunner struct{}

func (f *fakeAgentRunner) Run(ctx context.Context, req ai.RunRequest) (ai.RunResult, error) {
	if req.OnProgress != nil {
		req.OnProgress(ai.ProgressEvent{StepType: "init", ConversationID: "app-conv-1", Detail: "Agent session started"})
	}
	return ai.RunResult{
		ConversationID: "app-conv-1",
		Meta: ai.MetaData{
			SchemaVersion:      1,
			ShortID:            req.ShortID,
			SelectedTitleIndex: 0,
			Titles:             []string{"App Hook 1", "App Hook 2", "App Hook 3"},
			Title:              "App Hook 1",
			Description:        "App desc #Shorts",
			Tags:               []string{"shorts", "demo"},
			PinnedComment:      "Thoughts?",
			AnalyticsRationale: "Matched analytics.",
			AgentID:            req.Agent.ID,
		},
	}, nil
}

func (f *fakeAgentRunner) RunJSON(ctx context.Context, req ai.RunRequest) (ai.RawRunResult, error) {
	return ai.RawRunResult{
		JSON: []byte(`{"nicheAndAudience":"Dev Shorts","winningExamples":["Why Go is fast"],"avoidAndCta":"No clickbait. Short keyword line + #Shorts.","analyticsNotes":"60-char titles perform best.","titleTargetChars":60,"includeShortsTag":true}`),
	}, nil
}

func TestAppBootstrapDriveSyncPlaybackAndSidebarToggle(t *testing.T) {
	baseDir := t.TempDir()
	agentSkillDir := filepath.Join(t.TempDir(), "short-flow")
	fd := newFakeAppDrive()

	var emitted []string
	app, err := newAppWithDeps(appDeps{
		baseDir:       baseDir,
		agentSkillDir: agentSkillDir,
		lookPath: func(cmd string) (string, error) {
			if cmd == "agy" {
				return `C:\bin\agy.exe`, nil
			}
			return "", errors.New("missing")
		},
		pickDir: func(title, defaultDir string) (string, error) {
			return filepath.Join(baseDir, "custom-cache"), nil
		},
		driveClient: func(ctx context.Context) (drive.Client, error) {
			return fd, nil
		},
		agentRunner: &fakeAgentRunner{},
		emitEvents: func(event string, payload any) {
			emitted = append(emitted, event)
		},
	})
	if err != nil {
		t.Fatalf("newAppWithDeps failed: %v", err)
	}
	defer app.shutdown(context.Background())

	boot := app.GetBootstrapState()
	if boot.Settings.ActiveAgentID != "agy" || len(boot.Agents) != 3 || !boot.Agents[0].Available {
		t.Fatalf("unexpected bootstrap state: %+v", boot)
	}
	rawBoot, err := json.Marshal(boot)
	if err != nil {
		t.Fatalf("json.Marshal(GetBootstrapState) failed: %v", err)
	}
	bootJSON := string(rawBoot)
	for _, needle := range []string{`"drafts":[]`, `"toBeUploaded":[]`, `"uploaded":[]`, `"looseDrafts":[]`, `"tasks":[]`, `"sessions":[]`} {
		if !strings.Contains(bootJSON, needle) {
			t.Fatalf("expected non-null empty array %s in BootstrapState JSON: %s", needle, bootJSON)
		}
	}

	// Sidebar collapse persistence.
	collapsedSettings, err := app.SetSidebarCollapsed(true)
	if err != nil || !collapsedSettings.SidebarCollapsed {
		t.Fatalf("SetSidebarCollapsed failed: %v (%+v)", err, collapsedSettings)
	}

	// SyncDrive creates Root layout -> add a draft -> sync -> play -> feedback -> approve.
	snap, err := app.SyncDrive()
	if err != nil || snap.Layout.RootID == "" {
		t.Fatalf("SyncDrive failed: %v (%+v)", err, snap)
	}
	shortDir, _ := fd.EnsureFolder(context.Background(), snap.Layout.EditorIDs["editor-1"], "hook-demo")
	fd.addFile(shortDir.ID, "v1.mp4", []byte("VIDEO_BYTES_0123456789"))

	snap, err = app.SyncDrive()
	if err != nil || len(snap.Drafts) != 1 {
		t.Fatalf("expected 1 synced draft, got %d (%v)", len(snap.Drafts), err)
	}

	play, err := app.EnsureVideoPlayable("drafts", "hook-demo", 1)
	if err != nil {
		t.Fatalf("EnsureVideoPlayable failed: %v", err)
	}
	resp, err := http.Get(play.URL)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("HTTP Range server fetch failed: %v (%v)", resp, err)
	}
	resp.Body.Close()

	fb, err := app.RequestChanges("hook-demo", 1, "Tighten intro", []pipeline.FeedbackNote{{TimestampSec: 4, Text: "Cut pause"}})
	if err != nil || fb.State.Stage != pipeline.StageDraftChangesRequested {
		t.Fatalf("RequestChanges failed: %v (%+v)", err, fb)
	}

	snap, err = app.ApproveDraft("hook-demo", 1)
	if err != nil || len(snap.ToBeUploaded) != 1 {
		t.Fatalf("ApproveDraft failed: %v (%+v)", err, snap)
	}

	// Phase 1 BrandBrain, Brief, Resume, ReasonTags, ExtraDirs, and MarkUploaded.
	bbState, err := app.SaveBrandProfile(store.BrandProfile{
		NicheAndAudience: "Creators optimizing Short retention",
		TitleTargetChars: 60,
		IncludeShortsTag: true,
	}, "")
	if err != nil || bbState.Profile.NicheAndAudience == "" || len(bbState.Presets) == 0 {
		t.Fatalf("SaveBrandProfile failed: %v (%+v)", err, bbState)
	}
	pickedSettings, err := app.PickExtraContextDir()
	if err != nil || len(pickedSettings.ExtraContextDirs) != 1 {
		t.Fatalf("PickExtraContextDir failed: %v (%+v)", err, pickedSettings)
	}

	snap, err = app.RunAgentPackaging("hook-demo", "", &pipeline.AIBrief{
		PresetID:   "tutorial",
		AngleNotes: "Focus on the pause cut",
		StyleChips: []string{"Outcome-First"},
	}, "low", false)
	if err != nil || snap.ToBeUploaded[0].AIStatus != pipeline.AIDone || snap.ToBeUploaded[0].Meta == nil || snap.ToBeUploaded[0].LastConversationID != "app-conv-1" {
		t.Fatalf("RunAgentPackaging failed: %v (%+v)", err, snap.ToBeUploaded)
	}
	edited := *snap.ToBeUploaded[0].Meta
	edited.SelectedTitleIndex = 1
	edited.Title = edited.Titles[1]
	snap, err = app.SaveShortMetadata("hook-demo", edited, true, []string{"Spot on"})
	if err != nil || snap.ToBeUploaded[0].AIStatus != pipeline.AIReady {
		t.Fatalf("SaveShortMetadata failed: %v (%+v)", err, snap.ToBeUploaded)
	}
	snap, err = app.MarkAsUploaded("hook-demo", "https://youtube.com/shorts/xyz")
	if err != nil || len(snap.Uploaded) != 1 || snap.Uploaded[0].YouTubeURL != "https://youtube.com/shorts/xyz" {
		t.Fatalf("MarkAsUploaded failed: %v (%+v)", err, snap.Uploaded)
	}

	// Verify RunChannelAudit & ReturnToDrafts cleanly.
	auditedBB, err := app.RunChannelAudit("@DevShorts", "low")
	if err != nil || auditedBB.Profile.NicheAndAudience != "Dev Shorts" || len(auditedBB.Profile.WinningExamples) != 1 {
		t.Fatalf("RunChannelAudit failed: %v (%+v)", err, auditedBB)
	}
	shortDir2, _ := fd.EnsureFolder(context.Background(), snap.Layout.EditorIDs["editor-1"], "return-demo")
	fd.addFile(shortDir2.ID, "v1.mp4", []byte("RETURN_BYTES"))
	if _, err := app.SyncDrive(); err != nil {
		t.Fatal(err)
	}
	if _, err := app.ApproveDraft("return-demo", 1); err != nil {
		t.Fatal(err)
	}
	snap, err = app.ReturnToDrafts("return-demo", "Fix audio sync")
	if err != nil || len(snap.ToBeUploaded) != 0 || len(snap.Drafts) != 1 || snap.Drafts[0].Stage != pipeline.StageDraftChangesRequested {
		t.Fatalf("ReturnToDrafts failed: %v (%+v)", err, snap)
	}

	// Verify arbitrary Drive folder browsing, folder creation, and upload APIs.
	customFolder, err := app.CreateDriveFolder("root", "External Footage")
	if err != nil {
		t.Fatalf("CreateDriveFolder failed: %v", err)
	}
	folders, err := app.BrowseDriveFolders("root")
	if err != nil || len(folders) < 2 {
		t.Fatalf("BrowseDriveFolders failed: %v (%+v)", err, folders)
	}
	localRaw := filepath.Join(t.TempDir(), "b-roll.mp4")
	if err := os.WriteFile(localRaw, []byte("BROLL_DATA"), 0o644); err != nil {
		t.Fatal(err)
	}
	uploaded, err := app.UploadFilesToDrive(customFolder.ID, customFolder.Name, []string{localRaw}, false)
	if err != nil || len(uploaded) != 1 || uploaded[0].Name != "b-roll.mp4" {
		t.Fatalf("UploadFilesToDrive failed: %v (%+v)", err, uploaded)
	}

	// Verify OBS Replay Buffer local-to-Drive mapping, live diff scan, rename, Drive trash, download, and note preview.
	obsLocal := t.TempDir()
	obsClip := filepath.Join(obsLocal, "replay-clip.mkv")
	obsNotes := filepath.Join(obsLocal, "session-markers.txt")
	pastMod := time.Now().Add(-2 * time.Minute)
	if err := os.WriteFile(obsClip, []byte("OBS_REPLAY_BYTES"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(obsNotes, []byte("[00:10] Intro hook\n[01:20] Payoff"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(obsClip, pastMod, pastMod)
	_ = os.Chtimes(obsNotes, pastMod, pastMod)
	obsFolder, _ := fd.EnsureFolder(context.Background(), "root", "OBS Sync Dest")
	obsScan, err := app.SaveOBSConfig(obsLocal, obsFolder.ID, obsFolder.Name, true, false)
	if err != nil || obsScan.LocalOnlyCount != 2 || obsScan.OpenRootCount != 2 {
		t.Fatalf("SaveOBSConfig/Scan failed: %v (%+v)", err, obsScan)
	}
	syncRes, err := app.SyncOBSClips(nil)
	if err != nil || syncRes.State.SyncedCount != 2 || syncRes.State.LocalOnlyCount != 0 {
		t.Fatalf("SyncOBSClips failed: %v (%+v)", err, syncRes)
	}
	obsPreview, err := app.PrepareOBSPreview(syncRes.State.CurrentSessionDate + "/session-markers.txt")
	if err != nil || !strings.Contains(obsPreview.Text, "Payoff") {
		t.Fatalf("PrepareOBSPreview failed: %v (%+v)", err, obsPreview)
	}
	renKey := syncRes.State.CurrentSessionDate + "/replay-clip.mkv"
	renOut, err := app.RenameOBSItem(renKey, "Winning Clip")
	if err != nil || len(renOut.State.Sessions) == 0 {
		t.Fatalf("RenameOBSItem failed: %v (%+v)", err, renOut)
	}
	// Put a Drive-only file in session date folder & verify live DownloadOBSItem + Remote Note Preview.
	todayFolder, _ := fd.EnsureFolder(context.Background(), obsFolder.ID, syncRes.State.CurrentSessionDate)
	fd.addFile(todayFolder.ID, "remote-log.txt", []byte("[02:00] Drive Only Marker"))
	app.ScanOBSWithDrive()
	remotePreview, err := app.PrepareOBSPreview(syncRes.State.CurrentSessionDate + "/remote-log.txt")
	if err != nil || !strings.Contains(remotePreview.Text, "Drive Only Marker") {
		t.Fatalf("PrepareOBSPreview (remote) failed: %v (%+v)", err, remotePreview)
	}
	dlRes, err := app.DownloadOBSItem(syncRes.State.CurrentSessionDate+"/remote-log.txt", false)
	if err != nil || dlRes.NeedsConfirm {
		t.Fatalf("DownloadOBSItem failed: %v (%+v)", err, dlRes)
	}
	if _, err := app.TrashOBSItem(syncRes.State.CurrentSessionDate+"/Winning Clip.mkv", "drive"); err != nil {
		t.Fatalf("TrashOBSItem (drive) failed: %v", err)
	}
	afterTrash := app.ScanOBSWithDrive()
	if afterTrash.LocalOnlyCount != 1 {
		t.Fatalf("expected 1 local_only after Drive trash, got %+v", afterTrash)
	}
	if _, err := app.SetOBSFolderPin(syncRes.State.CurrentSessionDate, "local_only", true); err != nil {
		t.Fatalf("SetOBSFolderPin failed: %v", err)
	}
	if mig := app.GetOBSMigrationInfo(obsFolder.ID); !mig.HasData {
		t.Fatalf("expected migration info to report pins/entries: %+v", mig)
	}
	tdRes, err := app.TrashOBSSyncedDrive(syncRes.State.CurrentSessionDate, true)
	if err != nil || tdRes.FreedCount != 2 {
		t.Fatalf("TrashOBSSyncedDrive failed: %+v err=%v", tdRes, err)
	}

	// Verify Assets sync, drafts gateway, preview, categorize, rename, and Drive trash cleanup.
	assetsLocal := t.TempDir()
	assetsRoot, _ := fd.EnsureFolder(context.Background(), "root", "Assets Root")
	draftsFolder, _ := fd.EnsureFolder(context.Background(), assetsRoot.ID, "drafts")
	fd.addFile(draftsFolder.ID, "avatar-v1.png", []byte("AVATAR_PNG_DATA"))
	_ = os.WriteFile(filepath.Join(assetsLocal, "whoosh.wav"), []byte("WAV_DATA"), 0o644)

	asScan, err := app.SaveAssetsConfig(assetsLocal, assetsRoot.ID, assetsRoot.Name, false)
	if err != nil || asScan.DraftsNewDriveCount != 1 || asScan.PushLocalCount != 1 {
		t.Fatalf("SaveAssetsConfig failed: %+v err=%v", asScan, err)
	}
	prevData, err := app.PrepareAssetPreview("drafts/avatar-v1.png")
	if err != nil || prevData.PreviewKind != "image" || prevData.URL == "" {
		t.Fatalf("PrepareAssetPreview failed: %+v err=%v", prevData, err)
	}
	if cs, csErr := app.GetCacheStats(); csErr != nil || cs.PreviewBytes == 0 || cs.TotalBytes == 0 {
		t.Fatalf("expected GetCacheStats to count cached asset preview, got %+v err=%v", cs, csErr)
	}
	if _, err := app.MoveAssetsToCategory([]string{"drafts/avatar-v1.png"}, "Avatars", "", true); err != nil {
		t.Fatalf("MoveAssetsToCategory failed: %v", err)
	}
	if _, err := app.PushAssetsLocal(nil, nil); err != nil {
		t.Fatalf("PushAssetsLocal failed: %v", err)
	}
	if _, err := app.RenameAssetItem("whoosh.wav", "Whoosh Big"); err != nil {
		t.Fatalf("RenameAssetItem failed: %v", err)
	}
	if trAs, err := app.TrashAssetsSyncedDrive("Avatars", true); err != nil || trAs.FreedCount != 1 {
		t.Fatalf("TrashAssetsSyncedDrive failed: %+v err=%v", trAs, err)
	}
	if _, err := app.AnalyzeAssetDrafts(""); err != nil {
		t.Fatalf("expected app.AnalyzeAssetDrafts to have wired AI runner cleanly, got err=%v", err)
	}

	// Verify task emissions still work cleanly.
	id, _ := app.tasks.Start(nil, tasks.KindCache, "Caching test", "0%", "clip", "drafts", 0, true)
	if !app.CancelTask(id) {
		t.Fatal("expected active task cancelable")
	}
	_ = store.Settings{}
	if len(emitted) == 0 {
		t.Fatal("expected emitted events")
	}
}
