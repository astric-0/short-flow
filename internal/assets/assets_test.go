package assets

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/cache"
	"short-flow/internal/drive"
	"short-flow/internal/logs"
	"short-flow/internal/media"
	"short-flow/internal/store"
	"short-flow/internal/tasks"
	"sort"
	"strings"
	"sync"
	"testing"
)

type fakeAssetsDrive struct {
	mu      sync.Mutex
	seq     int
	moveErr error
	nodes   map[string]struct {
		item drive.Item
		data []byte
	}
}

func newFakeAssetsDrive() *fakeAssetsDrive {
	return &fakeAssetsDrive{
		nodes: map[string]struct {
			item drive.Item
			data []byte
		}{
			"root": {item: drive.Item{ID: "root", Name: "My Drive", MimeType: drive.FolderMimeType}},
		},
	}
}

func (f *fakeAssetsDrive) nextID() string {
	f.seq++
	return fmt.Sprintf("ad-%d", f.seq)
}

func (f *fakeAssetsDrive) ListTopFolders(ctx context.Context) ([]drive.Item, error) {
	return f.ListSubfolders(ctx, "root")
}

func (f *fakeAssetsDrive) ListSubfolders(ctx context.Context, parentID string) ([]drive.Item, error) {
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

func (f *fakeAssetsDrive) EnsureFolder(ctx context.Context, parentID, name string) (drive.Item, error) {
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

func (f *fakeAssetsDrive) ListChildren(ctx context.Context, folderID string) ([]drive.Item, error) {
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

func (f *fakeAssetsDrive) ReadFile(ctx context.Context, fileID string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.nodes[fileID]
	if !ok {
		return nil, fmt.Errorf("missing %s", fileID)
	}
	return append([]byte(nil), n.data...), nil
}

func (f *fakeAssetsDrive) DownloadFile(ctx context.Context, fileID string, w io.Writer) error {
	raw, err := f.ReadFile(ctx, fileID)
	if err != nil {
		return err
	}
	_, err = w.Write(raw)
	return err
}

func (f *fakeAssetsDrive) UploadFile(ctx context.Context, parentID, name, mimeType string, r io.Reader, sizeBytes int64, onProgress func(uploaded, total int64)) (drive.Item, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return drive.Item{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	id := f.nextID()
	it := drive.Item{ID: id, Name: name, MimeType: mimeType, SizeBytes: int64(len(raw)), Parents: []string{parentID}}
	f.nodes[id] = struct {
		item drive.Item
		data []byte
	}{item: it, data: raw}
	return it, nil
}

func (f *fakeAssetsDrive) UpsertTextFile(ctx context.Context, parentID, name, mimeType string, data []byte) (drive.Item, error) {
	return f.UploadFile(ctx, parentID, name, mimeType, strings.NewReader(string(data)), int64(len(data)), nil)
}

func (f *fakeAssetsDrive) MoveFile(ctx context.Context, fileID, fromParentID, toParentID, newName string) (drive.Item, error) {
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

func (f *fakeAssetsDrive) CopyFile(ctx context.Context, fileID, toParentID, newName string) (drive.Item, error) {
	raw, err := f.ReadFile(ctx, fileID)
	if err != nil {
		return drive.Item{}, err
	}
	return f.UploadFile(ctx, toParentID, newName, "application/octet-stream", strings.NewReader(string(raw)), int64(len(raw)), nil)
}

func (f *fakeAssetsDrive) ReplaceFile(ctx context.Context, fileID, mimeType string, r io.Reader, sizeBytes int64, onProgress func(uploaded, total int64)) (drive.Item, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return drive.Item{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.nodes[fileID]
	if !ok {
		return drive.Item{}, fmt.Errorf("missing %s", fileID)
	}
	n.data = raw
	n.item.SizeBytes = int64(len(raw))
	f.nodes[fileID] = n
	return n.item, nil
}

func (f *fakeAssetsDrive) TrashFile(ctx context.Context, fileID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.nodes[fileID]; !ok {
		return fmt.Errorf("missing %s", fileID)
	}
	delete(f.nodes, fileID)
	return nil
}

func TestAssetsNestedTreeDraftsGatewayCategorizePinsAndPreview(t *testing.T) {
	baseDir := t.TempDir()
	localAssets := t.TempDir()
	trashDir := t.TempDir()
	recycled := []string{}

	mediaSrv, err := media.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer mediaSrv.Close()

	cacheMgr := cache.NewManager(filepath.Join(baseDir, "cache"))
	mgr, err := NewManager(baseDir, cacheMgr, mediaSrv, tasks.NewTracker(nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	mgr.trashLocal = func(path string) error {
		recycled = append(recycled, path)
		return os.Rename(path, filepath.Join(trashDir, fmt.Sprintf("%d_%s", len(recycled), filepath.Base(path))))
	}

	fd := newFakeAssetsDrive()
	driveAssetsRoot, _ := fd.EnsureFolder(context.Background(), "root", "Assets")
	cfg := Config{LocalDir: localAssets, DriveFolderID: driveAssetsRoot.ID, DriveFolderName: "Assets"}

	// Seed local nested SFX/Transitions/Whooshes/fast.wav + empty Fonts/ + loose logo.png + desktop.ini junk + zip pack!
	_ = os.MkdirAll(filepath.Join(localAssets, "SFX", "Transitions", "Whooshes"), 0o755)
	_ = os.MkdirAll(filepath.Join(localAssets, "Fonts"), 0o755)
	_ = os.WriteFile(filepath.Join(localAssets, "SFX", "Transitions", "Whooshes", "fast.wav"), []byte("WAV_BYTES_123"), 0o644)
	_ = os.WriteFile(filepath.Join(localAssets, "logo.png"), []byte("LOGO_PNG"), 0o644)
	_ = os.WriteFile(filepath.Join(localAssets, "desktop.ini"), []byte("JUNK"), 0o644)

	zipPath := filepath.Join(localAssets, "Fonts", "pack.zip")
	zf, _ := os.Create(zipPath)
	zw := zip.NewWriter(zf)
	fw, _ := zw.Create("Inter-Bold.ttf")
	_, _ = fw.Write([]byte("TTF"))
	_ = zw.Close()
	_ = zf.Close()

	// Seed editor drop inside Drive drafts/ + a Google Doc + a Drive shortcut!
	driveDrafts, _ := fd.EnsureFolder(context.Background(), driveAssetsRoot.ID, "drafts")
	_, _ = fd.UploadFile(context.Background(), driveDrafts.ID, "hero-avatar.png", "image/png", strings.NewReader("PNG_AVATAR_BYTES"), 16, nil)
	_, _ = fd.UploadFile(context.Background(), driveDrafts.ID, "notes.txt", "text/plain", strings.NewReader("use for intro"), 13, nil)
	fd.mu.Lock()
	fd.nodes["gdoc-1"] = struct {
		item drive.Item
		data []byte
	}{item: drive.Item{ID: "gdoc-1", Name: "Brand Guide", MimeType: "application/vnd.google-apps.document", Parents: []string{driveAssetsRoot.ID}, WebViewLink: "https://docs.google.com/doc/1"}}
	fd.nodes["short-1"] = struct {
		item drive.Item
		data []byte
	}{item: drive.Item{ID: "short-1", Name: "External", MimeType: "application/vnd.google-apps.shortcut", Parents: []string{driveAssetsRoot.ID}}}
	fd.mu.Unlock()

	scan := mgr.ScanWithDrive(context.Background(), fd, cfg)
	if scan.DraftsNewDriveCount != 2 || scan.PushLocalCount != 3 || scan.PullDriveCount != 2 {
		t.Fatalf("unexpected initial scan counts: %+v", scan)
	}

	// Verify Preview works for Drive-only image (streamed via loopback cache+media), Drive-only text, and local zip!
	imgPrev, err := mgr.PreparePreview(context.Background(), fd, cfg, "drafts/hero-avatar.png")
	if err != nil || imgPrev.PreviewKind != "image" || imgPrev.URL == "" {
		t.Fatalf("Drive image preview failed: %+v err=%v", imgPrev, err)
	}
	resp, err := http.Get(imgPrev.URL)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("loopback image HTTP fetch failed: %v %v", resp, err)
	}
	resp.Body.Close()

	txtPrev, err := mgr.PreparePreview(context.Background(), fd, cfg, "drafts/notes.txt")
	if err != nil || txtPrev.Text != "use for intro" {
		t.Fatalf("Drive text preview failed: %+v err=%v", txtPrev, err)
	}
	zipPrev, err := mgr.PreparePreview(context.Background(), fd, cfg, "fonts/pack.zip")
	if err != nil || len(zipPrev.ZipEntries) != 1 || !strings.Contains(zipPrev.ZipEntries[0], "Inter-Bold.ttf") {
		t.Fatalf("Zip preview failed: %+v err=%v", zipPrev, err)
	}

	// Empty category creation + visible empty folder!
	createdState, err := mgr.CreateCategoryFolder(context.Background(), fd, cfg, `Characters\Hero`)
	if err != nil {
		t.Fatal(err)
	}
	hasEmptyHero := false
	for _, grp := range createdState.Folders {
		if grp.RelPath == "Characters/Hero" && len(grp.Items) == 0 {
			hasEmptyHero = true
		}
	}
	if !hasEmptyHero {
		t.Fatalf("expected empty Characters/Hero category visible, got %+v", createdState.Folders)
	}

	// Pull editor drops from Drive drafts/ -> becomes Synced -> OutOfSyncCount ignores synced drafts!
	pullRes, err := mgr.PullDrive(context.Background(), fd, cfg, false, []string{"drafts/hero-avatar.png", "drafts/notes.txt"}, nil)
	if err != nil || pullRes.State.DraftsNewDriveCount != 0 {
		t.Fatalf("PullDrive drafts failed: %+v err=%v", pullRes, err)
	}

	// Batch categorize both hero-avatar.png (synced in drafts) and loose logo.png (local at root) -> Characters/Hero!
	moveRes, err := mgr.MoveItemsToCategory(
		context.Background(),
		fd,
		cfg,
		[]string{"drafts/hero-avatar.png", "logo.png"},
		"Characters/Hero",
		ConflictAsk,
		true,
		nil,
	)
	if err != nil {
		t.Fatalf("MoveItemsToCategory failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(localAssets, "Characters", "Hero", "hero-avatar.png")); err != nil {
		t.Fatalf("expected hero-avatar.png moved locally: %v", err)
	}
	if _, err := os.Stat(filepath.Join(localAssets, "Characters", "Hero", "logo.png")); err != nil {
		t.Fatalf("expected logo.png moved locally: %v", err)
	}
	_ = moveRes

	// Push remaining SFX/Transitions/Whooshes/fast.wav & Fonts/pack.zip!
	pushRes, err := mgr.PushLocal(context.Background(), fd, cfg, nil, nil, nil)
	if err != nil || pushRes.State.OutOfSyncCount != 0 {
		t.Fatalf("expected PushLocal to sync nested tree cleanly (OutOfSync=0), got %+v err=%v", pushRes.State, err)
	}

	// Pinning parent "SFX" as DriveOnly cascades down to "SFX/Transitions/Whooshes"!
	pinRes, err := mgr.SetFolderPin(context.Background(), fd, cfg, "SFX", PinDriveOnly, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	cascaded := false
	for _, g := range pinRes.State.Folders {
		if g.RelPath == "SFX/Transitions/Whooshes" && g.EffectivePin == PinDriveOnly && g.InheritedFrom == "SFX" {
			cascaded = true
		}
	}
	if !cascaded {
		t.Fatalf("expected parent SFX DriveOnly pin to cascade to SFX/Transitions/Whooshes, got %+v", pinRes.State.Folders)
	}

	// Explicit 2-Way override on child "SFX/Transitions" stops inheritance for it and "SFX/Transitions/Whooshes".
	ovRes, err := mgr.SetFolderPin(context.Background(), fd, cfg, "SFX/Transitions", PinNone, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	overrodeTrans, overrodeGrandchild := false, false
	for _, g := range ovRes.State.Folders {
		if g.RelPath == "SFX/Transitions" && g.Pin == PinTwoWay && g.EffectivePin == PinNone {
			overrodeTrans = true
		}
		if g.RelPath == "SFX/Transitions/Whooshes" && g.EffectivePin == PinNone && g.InheritedFrom == "" {
			overrodeGrandchild = true
		}
	}
	if !overrodeTrans || !overrodeGrandchild {
		t.Fatalf("expected child 2-Way override to isolate SFX/Transitions subtree, got %+v", ovRes.State.Folders)
	}
	// Restore SFX back to 2-Way cleanly -> SFX/Transitions redundant 2way key is pruned too.
	if _, err := mgr.SetFolderPin(context.Background(), fd, cfg, "SFX", PinNone, true, nil); err != nil {
		t.Fatal(err)
	}

	// Global FreeUpSyncedLocal recycles synced local category files while leaving drafts untouched and auto-pinning!
	freeRes, err := mgr.FreeUpSyncedLocal(context.Background(), fd, cfg, "", true, nil)
	if err != nil || freeRes.FreedCount != 4 || len(recycled) != 4 {
		t.Fatalf("expected 4 synced category files freed locally (fast.wav, hero-avatar.png, logo.png, pack.zip), got freed=%d warnings=%v recycled=%v", freeRes.FreedCount, freeRes.Warnings, recycled)
	}
	// drafts/notes.txt MUST still exist locally!
	if _, err := os.Stat(filepath.Join(localAssets, "drafts", "notes.txt")); err != nil {
		t.Fatalf("drafts/notes.txt must NOT be removed by global FreeUpSyncedLocal: %v", err)
	}
	// Categories auto-pinned DriveOnly must suppress PullDriveCount and CanDownload until marked 2-Way.
	if freeRes.State.PullDriveCount != 0 {
		t.Fatalf("expected PullDriveCount=0 for DriveOnly auto-pinned folders, got %d", freeRes.State.PullDriveCount)
	}
	for _, g := range freeRes.State.Folders {
		if g.EffectivePin == PinDriveOnly {
			for _, it := range g.Items {
				if it.CanDownload {
					t.Fatalf("expected CanDownload=false inside DriveOnly folder %q, got %+v", g.RelPath, it)
				}
			}
		}
	}
}

type stubOrgRunner struct {
	capturedPrompt string
	capturedInput  map[string]any
	handler        func(ctx context.Context, req ai.RunRequest) (ai.RawRunResult, error)
}

func (s *stubOrgRunner) Run(ctx context.Context, req ai.RunRequest) (ai.RunResult, error) {
	return ai.RunResult{}, nil
}

func (s *stubOrgRunner) RunJSON(ctx context.Context, req ai.RunRequest) (ai.RawRunResult, error) {
	s.capturedPrompt = req.Prompt
	if raw, err := os.ReadFile(req.ContextPath); err == nil {
		_ = json.Unmarshal(raw, &s.capturedInput)
	}
	return s.handler(ctx, req)
}

func TestAssetOrganizerAnalyzeDuplicatesAndNewFolders(t *testing.T) {
	baseDir := t.TempDir()
	localAssets := filepath.Join(t.TempDir(), "assets")
	if err := os.MkdirAll(filepath.Join(localAssets, "Mascot"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(localAssets, "drafts"), 0o755); err != nil {
		t.Fatal(err)
	}

	heroBytes := []byte("mascot-hero-png-bytes")
	newMascotBytes := []byte("distinct-smile-mascot-bytes")
	overlayBytes := []byte("distinct-neon-overlay-bytes")

	if err := os.WriteFile(filepath.Join(localAssets, "Mascot", "hero.png"), heroBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localAssets, "drafts", "dup_copy.png"), heroBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localAssets, "drafts", "IMG_999.png"), newMascotBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localAssets, "drafts", "border.png"), overlayBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	fd := newFakeAssetsDrive()
	assetsRootDrive, err := fd.EnsureFolder(context.Background(), "root", "Assets")
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{LocalDir: localAssets, DriveFolderID: assetsRootDrive.ID, DriveFolderName: "Assets"}

	cacheMgr := cache.NewManager(filepath.Join(baseDir, "cache"))
	mediaSrv, err := media.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer mediaSrv.Close()

	skillStore := store.NewSkillStore(baseDir, filepath.Join(t.TempDir(), "agent-skills", "short-flow"))
	if _, err := skillStore.EnsureFiles(); err != nil {
		t.Fatal(err)
	}

	mgr, err := NewManager(baseDir, cacheMgr, mediaSrv, tasks.NewTracker(nil), logs.New(filepath.Join(baseDir, "logs")))
	if err != nil {
		t.Fatal(err)
	}
	mgr.trashLocal = os.RemoveAll

	runner := &stubOrgRunner{
		handler: func(_ context.Context, req ai.RunRequest) (ai.RawRunResult, error) {
			out := organizerLLMResponse{
				Summary: "Reviewed 3 drafts: 1 exact duplicate, 1 existing Mascot match, 1 new Overlays_OBS/Neon category.",
			}
			out.Proposals = append(out.Proposals,
				struct {
					ItemKey        string `json:"itemKey"`
					Action         string `json:"action"`
					Description    string `json:"description"`
					TargetCategory string `json:"targetCategory"`
					CreateFolder   bool   `json:"createFolder"`
					NewFileName    string `json:"newFileName"`
					Reason         string `json:"reason"`
				}{
					ItemKey:        "drafts/dup_copy.png",
					Action:         "skip",
					Description:    "Duplicate hero mascot",
					TargetCategory: "Mascot",
					CreateFolder:   false,
					NewFileName:    "dup_copy.png",
					Reason:         "Exact duplicate",
				},
				struct {
					ItemKey        string `json:"itemKey"`
					Action         string `json:"action"`
					Description    string `json:"description"`
					TargetCategory string `json:"targetCategory"`
					CreateFolder   bool   `json:"createFolder"`
					NewFileName    string `json:"newFileName"`
					Reason         string `json:"reason"`
				}{
					ItemKey:        "drafts/img_999.png",
					Action:         "move",
					Description:    "Smiling anime mascot bust",
					TargetCategory: "mascot", // lowercase to verify canonical normalization -> "Mascot"
					CreateFolder:   false,
					NewFileName:    "mascot_smile.png",
					Reason:         "Fits Mascot category",
				},
				struct {
					ItemKey        string `json:"itemKey"`
					Action         string `json:"action"`
					Description    string `json:"description"`
					TargetCategory string `json:"targetCategory"`
					CreateFolder   bool   `json:"createFolder"`
					NewFileName    string `json:"newFileName"`
					Reason         string `json:"reason"`
				}{
					ItemKey:        "drafts/border.png",
					Action:         "move",
					Description:    "Neon webcam overlay frame",
					TargetCategory: "Overlays_OBS/Neon",
					CreateFolder:   true,
					NewFileName:    "overlay_neon_glow.png",
					Reason:         "Distinct overlay asset needing new Overlays_OBS/Neon category",
				},
			)
			raw, _ := json.Marshal(out)
			return ai.RawRunResult{JSON: raw}, nil
		},
	}
	mgr.ConfigureAI(skillStore, runner)

	// Push initial state so Drive has Mascot/hero.png + drafts/* mirrored too.
	if _, err := mgr.PushLocal(context.Background(), fd, cfg, []string{
		"mascot/hero.png",
		"drafts/dup_copy.png",
		"drafts/img_999.png",
		"drafts/border.png",
	}, nil, nil); err != nil {
		t.Fatalf("initial PushLocal failed: %v", err)
	}

	var progressEvents []OrganizeProgress
	plan, err := mgr.AnalyzeDraftsWithAI(
		context.Background(),
		fd,
		cfg,
		"",
		store.AgentConfig{ID: "agy", Name: "Antigravity"},
		"",
		"",
		func(p OrganizeProgress) {
			progressEvents = append(progressEvents, p)
		},
	)
	if err != nil {
		t.Fatalf("AnalyzeDraftsWithAI failed: %v", err)
	}
	if len(progressEvents) == 0 || progressEvents[len(progressEvents)-1].Stage != "complete" {
		t.Fatalf("expected streamed progress events ending with complete, got %+v", progressEvents)
	}
	if len(plan.Proposals) != 3 {
		t.Fatalf("expected 3 draft proposals, got %+v", plan.Proposals)
	}
	byKey := map[string]OrganizeDraftProposal{}
	for _, p := range plan.Proposals {
		byKey[p.ItemKey] = p
	}
	if !byKey["drafts/dup_copy.png"].IsDuplicate || byKey["drafts/dup_copy.png"].DuplicateOf != "Mascot/hero.png" {
		t.Fatalf("expected SHA-256 duplicate flag against Mascot/hero.png, got %+v", byKey["drafts/dup_copy.png"])
	}
	if byKey["drafts/img_999.png"].TargetCategory != "Mascot" || byKey["drafts/img_999.png"].CreateFolder {
		t.Fatalf("expected canonical Mascot category with CreateFolder=false, got %+v", byKey["drafts/img_999.png"])
	}
	if byKey["drafts/border.png"].TargetCategory != "Overlays_OBS/Neon" || !byKey["drafts/border.png"].CreateFolder {
		t.Fatalf("expected new folder Overlays_OBS/Neon with CreateFolder=true, got %+v", byKey["drafts/border.png"])
	}

	// Apply approved plan: move IMG_999 -> Mascot/mascot_smile.png, create Overlays_OBS/Neon & move border -> overlay_neon_glow.png, trash duplicate.
	applyRes, err := mgr.ApplyOrganizePlan(context.Background(), fd, cfg, []OrganizeApplyItem{
		{ItemKey: "drafts/dup_copy.png", Action: "trash_duplicate"},
		{ItemKey: "drafts/img_999.png", Action: "move", TargetCategory: "Mascot", NewFileName: "mascot_smile.png"},
		{ItemKey: "drafts/border.png", Action: "move", TargetCategory: "Overlays_OBS/Neon", NewFileName: "overlay_neon_glow.png"},
	}, true, nil)
	if err != nil {
		t.Fatalf("ApplyOrganizePlan failed: %v", err)
	}
	if applyRes.MovedCount != 2 || applyRes.TrashedCount != 1 || len(applyRes.CreatedFolders) != 1 || applyRes.CreatedFolders[0] != "Overlays_OBS/Neon" {
		t.Fatalf("unexpected ApplyOrganizePlan result: %+v", applyRes)
	}
	if _, err := os.Stat(filepath.Join(localAssets, "Mascot", "mascot_smile.png")); err != nil {
		t.Fatalf("expected renamed mascot_smile.png in Mascot/: %v", err)
	}
	if _, err := os.Stat(filepath.Join(localAssets, "Overlays_OBS", "Neon", "overlay_neon_glow.png")); err != nil {
		t.Fatalf("expected overlay_neon_glow.png in newly created Overlays_OBS/Neon/: %v", err)
	}
	if _, err := os.Stat(filepath.Join(localAssets, "drafts", "dup_copy.png")); !os.IsNotExist(err) {
		t.Fatalf("expected trashed duplicate removed locally, got %v", err)
	}
	if applyRes.State.DraftsCount != 0 {
		t.Fatalf("expected DraftsCount=0 after organizing all items, got %d", applyRes.State.DraftsCount)
	}
}

func TestAssetOrganizerBatchingAndCancel(t *testing.T) {
	baseDir := t.TempDir()
	localAssets := filepath.Join(t.TempDir(), "assets")
	if err := os.MkdirAll(filepath.Join(localAssets, "drafts"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 5; i++ {
		name := fmt.Sprintf("item_%d.png", i)
		if err := os.WriteFile(filepath.Join(localAssets, "drafts", name), []byte(fmt.Sprintf("unique-%d", i)), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	cacheMgr := cache.NewManager(filepath.Join(baseDir, "cache"))
	mediaSrv, err := media.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer mediaSrv.Close()

	skillStore := store.NewSkillStore(baseDir, filepath.Join(t.TempDir(), "agent-skills", "short-flow"))
	if _, err := skillStore.EnsureFiles(); err != nil {
		t.Fatal(err)
	}

	mgr, err := NewManager(baseDir, cacheMgr, mediaSrv, tasks.NewTracker(nil), logs.New(filepath.Join(baseDir, "logs")))
	if err != nil {
		t.Fatal(err)
	}

	var calls int
	runner := &stubOrgRunner{
		handler: func(ctx context.Context, req ai.RunRequest) (ai.RawRunResult, error) {
			calls++
			if calls == 1 && req.OnProgress != nil {
				req.OnProgress(ai.ProgressEvent{StepType: "tool", ToolName: "read_file", Detail: "Reading item_1.png"})
			}
			if calls == 2 {
				if !mgr.CancelDraftAnalysis() {
					return ai.RawRunResult{}, errors.New("expected active cancel hook")
				}
				<-ctx.Done()
				return ai.RawRunResult{}, ctx.Err()
			}
			out := organizerLLMResponse{
				Summary: "Batch 1 checked",
			}
			for i := 1; i <= 4; i++ {
				out.Proposals = append(out.Proposals, struct {
					ItemKey        string `json:"itemKey"`
					Action         string `json:"action"`
					Description    string `json:"description"`
					TargetCategory string `json:"targetCategory"`
					CreateFolder   bool   `json:"createFolder"`
					NewFileName    string `json:"newFileName"`
					Reason         string `json:"reason"`
				}{
					ItemKey:        fmt.Sprintf("drafts/item_%d.png", i),
					Action:         "move",
					Description:    "Batch 1 item",
					TargetCategory: "Mascot",
					NewFileName:    fmt.Sprintf("mascot_%d.png", i),
					Reason:         "Batch 1 classification",
				})
			}
			raw, _ := json.Marshal(out)
			return ai.RawRunResult{JSON: raw}, nil
		},
	}
	mgr.ConfigureAI(skillStore, runner)

	var evs []OrganizeProgress
	_, err = mgr.AnalyzeDraftsWithAI(
		context.Background(),
		nil,
		Config{LocalDir: localAssets},
		"",
		store.AgentConfig{ID: "agy", Name: "Antigravity"},
		"",
		"",
		func(p OrganizeProgress) {
			evs = append(evs, p)
		},
	)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled after CancelDraftAnalysis, got %v", err)
	}
	if calls != 2 {
		t.Fatalf("expected 5 items to split across 2 batches (4 + 1), got %d calls", calls)
	}
	sawItemProgress := false
	sawCancelled := false
	for _, ev := range evs {
		if ev.CurrentItem == "item_1.png" && ev.CurrentTool == "read_file" {
			sawItemProgress = true
		}
		if ev.Stage == "cancelled" {
			sawCancelled = true
		}
	}
	if !sawItemProgress || !sawCancelled {
		t.Fatalf("expected streamed read_file progress and cancelled stage, got %+v", evs)
	}
}
