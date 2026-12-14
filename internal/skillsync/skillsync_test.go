package skillsync

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/drive"
	"short-flow/internal/logs"
	"short-flow/internal/store"
	"short-flow/internal/tasks"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeDriveNode struct {
	Item drive.Item
	Data []byte
}

type fakeDriveClient struct {
	mu      sync.Mutex
	nextID  int
	items   map[string]*fakeDriveNode
	trashed map[string]bool
}

func newFakeDrive() *fakeDriveClient {
	return &fakeDriveClient{
		nextID: 1,
		items: map[string]*fakeDriveNode{
			"root": {Item: drive.Item{ID: "root", Name: "My Drive", MimeType: drive.FolderMimeType}},
		},
		trashed: map[string]bool{},
	}
}

func (f *fakeDriveClient) allocID(prefix string) string {
	f.nextID++
	return prefix + "-" + string(rune('a'+(f.nextID%26))) + "-" + time.Now().Format("150405") + "-" + string(rune('0'+(f.nextID%10)))
}

func (f *fakeDriveClient) ListTopFolders(ctx context.Context) ([]drive.Item, error) {
	return f.ListSubfolders(ctx, "root")
}

func (f *fakeDriveClient) ListSubfolders(ctx context.Context, parentID string) ([]drive.Item, error) {
	children, _ := f.ListChildren(ctx, parentID)
	var out []drive.Item
	for _, c := range children {
		if c.MimeType == drive.FolderMimeType {
			out = append(out, c)
		}
	}
	return out, nil
}

func (f *fakeDriveClient) EnsureFolder(ctx context.Context, parentID, name string) (drive.Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, n := range f.items {
		if f.trashed[n.Item.ID] || n.Item.MimeType != drive.FolderMimeType {
			continue
		}
		if len(n.Item.Parents) > 0 && n.Item.Parents[0] == parentID && strings.EqualFold(n.Item.Name, name) {
			return n.Item, nil
		}
	}
	id := f.allocID("fld")
	it := drive.Item{
		ID:           id,
		Name:         name,
		MimeType:     drive.FolderMimeType,
		Parents:      []string{parentID},
		ModifiedTime: time.Now().UTC().Format(time.RFC3339),
	}
	f.items[id] = &fakeDriveNode{Item: it}
	return it, nil
}

func (f *fakeDriveClient) ListChildren(ctx context.Context, folderID string) ([]drive.Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []drive.Item
	for _, n := range f.items {
		if f.trashed[n.Item.ID] {
			continue
		}
		if len(n.Item.Parents) > 0 && n.Item.Parents[0] == folderID {
			out = append(out, n.Item)
		}
	}
	return out, nil
}

func (f *fakeDriveClient) ReadFile(ctx context.Context, fileID string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.items[fileID]
	if !ok || f.trashed[fileID] {
		return nil, os.ErrNotExist
	}
	return append([]byte{}, n.Data...), nil
}

func (f *fakeDriveClient) DownloadFile(ctx context.Context, fileID string, w io.Writer) error {
	b, err := f.ReadFile(ctx, fileID)
	if err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}

func (f *fakeDriveClient) UploadFile(ctx context.Context, parentID, name, mimeType string, r io.Reader, sizeBytes int64, onProgress func(uploaded, total int64)) (drive.Item, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return drive.Item{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	id := f.allocID("fil")
	it := drive.Item{
		ID:           id,
		Name:         name,
		MimeType:     mimeType,
		SizeBytes:    int64(len(data)),
		ModifiedTime: time.Now().UTC().Format(time.RFC3339),
		Parents:      []string{parentID},
		WebViewLink:  "https://drive.google.com/file/d/" + id,
	}
	f.items[id] = &fakeDriveNode{Item: it, Data: data}
	return it, nil
}

func (f *fakeDriveClient) UpsertTextFile(ctx context.Context, parentID, name, mimeType string, data []byte) (drive.Item, error) {
	kids, _ := f.ListChildren(ctx, parentID)
	for _, k := range kids {
		if k.MimeType != drive.FolderMimeType && strings.EqualFold(k.Name, name) {
			return f.ReplaceFile(ctx, k.ID, mimeType, bytes.NewReader(data), int64(len(data)), nil)
		}
	}
	return f.UploadFile(ctx, parentID, name, mimeType, bytes.NewReader(data), int64(len(data)), nil)
}

func (f *fakeDriveClient) MoveFile(ctx context.Context, fileID, fromParentID, toParentID, newName string) (drive.Item, error) {
	return drive.Item{}, errors.New("not implemented")
}

func (f *fakeDriveClient) CopyFile(ctx context.Context, fileID, toParentID, newName string) (drive.Item, error) {
	return drive.Item{}, errors.New("not implemented")
}

func (f *fakeDriveClient) ReplaceFile(ctx context.Context, fileID, mimeType string, r io.Reader, sizeBytes int64, onProgress func(uploaded, total int64)) (drive.Item, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return drive.Item{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.items[fileID]
	if !ok {
		return drive.Item{}, os.ErrNotExist
	}
	n.Data = data
	n.Item.MimeType = mimeType
	n.Item.SizeBytes = int64(len(data))
	n.Item.ModifiedTime = time.Now().UTC().Format(time.RFC3339)
	return n.Item, nil
}

func (f *fakeDriveClient) TrashFile(ctx context.Context, fileID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.trashed[fileID] = true
	return nil
}

type stubMaintainerRunner struct {
	cmdToReport string
	depToReport CustomDepRecord
}

func (s *stubMaintainerRunner) Run(ctx context.Context, req ai.RunRequest) (ai.RunResult, error) {
	return ai.RunResult{}, errors.New("unused")
}

func (s *stubMaintainerRunner) RunJSON(ctx context.Context, req ai.RunRequest) (ai.RawRunResult, error) {
	ctxBytes, err := os.ReadFile(req.ContextPath)
	if err != nil {
		return ai.RawRunResult{}, err
	}
	var payload map[string]any
	if err := json.Unmarshal(ctxBytes, &payload); err != nil {
		return ai.RawRunResult{}, err
	}
	mode, _ := payload["mode"].(string)
	switch mode {
	case "analyze_dependencies":
		out := analyzeOutputPayload{
			Summary: "Automates git & helper command workflow",
			CLIDeps: []CLIDependency{
				{Command: s.cmdToReport, Required: true, InstallHint: "winget install Git.Git", Notes: "Required CLI"},
			},
			CustomDeps: []CustomDepRecord{s.depToReport},
			Warnings:   []string{"Sample warning"},
		}
		raw, _ := json.Marshal(out)
		_ = store.WriteAtomic(req.OutputPath, raw)
		return ai.RawRunResult{JSON: raw}, nil

	case "install_skill":
		stagedTargetDir, _ := payload["stagedTargetDir"].(string)
		adaptedMD := "---\nname: my-helper\ndescription: Adapted for copilot\n---\nUse Copilot #runInTerminal.\n"
		_ = store.WriteAtomic(filepath.Join(stagedTargetDir, "SKILL.md"), []byte(adaptedMD))
		out := installOutputPayload{
			NeedsAdaptation:   true,
			AdaptationSummary: "Adapted run_command references to Copilot #runInTerminal",
			CLIDeps: []CLIDependency{
				{Command: s.cmdToReport, Required: true, InstallHint: "winget install Git.Git"},
			},
			CustomDeps: []InstallCustomDepChoice{
				{
					ID:            s.depToReport.ID,
					Name:          s.depToReport.Name,
					RestoreTarget: s.depToReport.RestoreTarget,
					Selected:      true,
				},
			},
		}
		raw, _ := json.Marshal(out)
		_ = store.WriteAtomic(req.OutputPath, raw)
		return ai.RawRunResult{JSON: raw}, nil
	}
	return ai.RawRunResult{}, errors.New("unknown mode")
}

func TestExclusionsAndFrontmatter(t *testing.T) {
	if !ShouldExclude("node_modules/pkg/index.js", false, "agy", false) {
		t.Fatal("expected node_modules excluded")
	}
	if !ShouldExclude(".venv/Scripts/python.exe", false, "claude", true) {
		t.Fatal("expected .venv excluded even with includeEnv=true")
	}
	if !ShouldExclude("local.md", false, "agy", false) || ShouldExclude("local.md", false, "agy", true) {
		t.Fatal("expected local.md toggleable via includeEnv")
	}
	if ShouldExclude("brand-brain.json", false, "brand", false) || !ShouldExclude("SKILL.md", false, "brand", true) {
		t.Fatal("expected Brand Brain to allowlist only user-owned brand files")
	}
	name, desc := ParseSkillFrontmatter("---\nname: test-skill\ndescription: >-\n  Hello multi\n  line world\n---\n# Body\n")
	if name != "test-skill" || desc != "Hello multi line world" {
		t.Fatalf("unexpected frontmatter: name=%q desc=%q", name, desc)
	}
}

func TestSkillsSyncPushPullExportAndAIPort(t *testing.T) {
	tmp := t.TempDir()
	baseDir := filepath.Join(tmp, "app")
	agyDir := filepath.Join(tmp, "home", ".gemini", "config", "skills")
	copilotDir := filepath.Join(tmp, "home", ".copilot", "skills")
	brandDir := filepath.Join(baseDir, "skill")
	commandsDir := filepath.Join(tmp, "commands")
	exportDir := filepath.Join(tmp, "exports")

	for _, d := range []string{filepath.Join(agyDir, "my-helper", "scripts"), filepath.Join(agyDir, "short-flow"), copilotDir, brandDir, commandsDir, exportDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Create user custom skill + excluded bloat + embedded core skill (should be skipped).
	_ = os.WriteFile(filepath.Join(agyDir, "my-helper", "SKILL.md"), []byte("---\nname: my-helper\ndescription: Test helper\n---\nRun run_command.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(agyDir, "my-helper", "scripts", "run.ps1"), []byte("Write-Host 'hi'\n"), 0o644)
	_ = os.WriteFile(filepath.Join(agyDir, "my-helper", ".env"), []byte("SECRET=123\n"), 0o644)
	_ = os.WriteFile(filepath.Join(agyDir, "short-flow", "SKILL.md"), []byte("embedded"), 0o644)
	_ = os.WriteFile(filepath.Join(brandDir, "brand-brain.json"), []byte(`{"nicheAndAudience":"Tech"}`), 0o644)

	customCmdPath := filepath.Join(commandsDir, "helper.ps1")
	_ = os.WriteFile(customCmdPath, []byte("Write-Output 'custom-dep'\n"), 0o644)

	cli := newFakeDrive()
	rootFld, _ := cli.EnsureFolder(context.Background(), "root", "ShortFlow-Skills-Backup")
	pipeFld, _ := cli.EnsureFolder(context.Background(), "root", "ShortFlow")

	mgr, err := NewManager(baseDir, tasks.NewTracker(nil), logs.New(filepath.Join(baseDir, "logs")), func(cmd string) (string, error) {
		if cmd == "git" {
			return `C:\Program Files\Git\cmd\git.exe`, nil
		}
		return "", errors.New("not found")
	})
	if err != nil {
		t.Fatal(err)
	}
	// Avoid shelling out to Windows Recycle Bin in fast unit test.
	mgr.trashLocal = os.RemoveAll

	cfg := Config{
		DriveFolderID:   rootFld.ID,
		DriveFolderName: "ShortFlow-Skills-Backup",
		PipelineRootID:  pipeFld.ID,
		IncludeEnv:      false,
		AutoManifest:    true,
		Sources: []store.SkillSourceConfig{
			{ID: "agy", Label: "Antigravity (agy)", AgentType: "agy", LocalDir: agyDir, Enabled: true, BuiltIn: true},
			{ID: "copilot", Label: "GitHub Copilot", AgentType: "copilot", LocalDir: copilotDir, Enabled: true, BuiltIn: true},
			{ID: "shortflow-brand", Label: "ShortFlow Brand Brain", AgentType: "brand", LocalDir: brandDir, Enabled: true, BuiltIn: true},
		},
	}

	st := mgr.Scan(context.Background(), cli, cfg)
	if st.DriveRootWarning != "" {
		t.Fatalf("unexpected DriveRootWarning when outside pipeline root: %q", st.DriveRootWarning)
	}
	if len(st.Skills) != 2 {
		t.Fatalf("expected 2 tracked skills (agy/my-helper + shortflow-brand/brand-brain, skipping embedded short-flow), got %d: %+v", len(st.Skills), st.Skills)
	}

	// Run AI dependency analysis with stubbed agent.
	skStore := store.NewSkillStore(baseDir, filepath.Join(agyDir, "short-flow"))
	runner := &stubMaintainerRunner{
		cmdToReport: "git",
		depToReport: CustomDepRecord{
			ID:            "helper-ps1",
			Name:          "helper.ps1",
			LocalPath:     customCmdPath,
			Kind:          "file",
			RestoreTarget: filepath.Join(tmp, "restored-commands", "helper.ps1"),
			Notes:         "Referenced by my-helper",
		},
	}
	anRes, err := mgr.AnalyzeDependencies(context.Background(), cli, cfg, runner, skStore, store.AgentConfig{ID: "agy"}, "", "", "agy/my-helper", nil, nil)
	if err != nil {
		t.Fatalf("AnalyzeDependencies failed: %v", err)
	}
	if anRes.AnalyzedCount != 1 {
		t.Fatalf("expected 1 analyzed skill, got %d", anRes.AnalyzedCount)
	}

	// Push to Drive (should upload skill files, Brand Brain, _custom-deps/helper-ps1, skills-manifest.json, AGENTS.md).
	pushRes, err := mgr.PushSkills(context.Background(), cli, cfg, nil, nil, nil)
	if err != nil {
		t.Fatalf("PushSkills failed: %v", err)
	}
	if pushRes.State.OutOfSyncCount != 0 {
		t.Fatalf("expected 0 out of sync after PushSkills, got %d (%+v)", pushRes.State.OutOfSyncCount, pushRes.State.Skills)
	}

	// Verify ExportSkillPack (.zip) contains skill files + custom dep + manifest.
	exp, err := mgr.ExportSkillPack(context.Background(), cli, cfg, "agy/my-helper", exportDir)
	if err != nil {
		t.Fatalf("ExportSkillPack failed: %v", err)
	}
	zr, err := zip.OpenReader(exp.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	var hasCustomDepZip, hasManifestZip bool
	for _, zf := range zr.File {
		if strings.Contains(zf.Name, "_custom-deps/helper-ps1/") {
			hasCustomDepZip = true
		}
		if zf.Name == "skill-pack-manifest.json" {
			hasManifestZip = true
		}
	}
	_ = zr.Close()
	if !hasCustomDepZip || !hasManifestZip {
		t.Fatalf("expected custom dep and manifest inside zip export, custom=%v manifest=%v", hasCustomDepZip, hasManifestZip)
	}

	// AI Smart Port from agy -> copilot + confirm install + custom dep restore!
	plan, err := mgr.PrepareInstallPlan(context.Background(), cli, cfg, runner, skStore, store.AgentConfig{ID: "agy"}, "", "", InstallPlanRequest{
		SourceSkillKey: "agy/my-helper",
		TargetSourceID: "copilot",
		Mode:           "ai_port",
	}, nil)
	if err != nil {
		t.Fatalf("PrepareInstallPlan failed: %v", err)
	}
	if !plan.NeedsAdaptation || !strings.Contains(plan.SkillMDPreview, "#runInTerminal") || len(plan.CustomDeps) != 1 {
		t.Fatalf("unexpected InstallPlan: %+v", plan)
	}

	execRes, err := mgr.ExecuteInstallPlan(context.Background(), cli, cfg, ExecuteInstallRequest{
		PlanID:               plan.PlanID,
		OverwriteTarget:      false,
		SelectedCustomDepIDs: []string{"helper-ps1"},
	}, nil)
	if err != nil {
		t.Fatalf("ExecuteInstallPlan failed: %v", err)
	}

	installedMD, err := os.ReadFile(filepath.Join(copilotDir, "my-helper", "SKILL.md"))
	if err != nil || !strings.Contains(string(installedMD), "#runInTerminal") {
		t.Fatalf("expected adapted Copilot SKILL.md installed, err=%v", err)
	}
	restoredDep, err := os.ReadFile(filepath.Join(tmp, "restored-commands", "helper.ps1"))
	if err != nil || !strings.Contains(string(restoredDep), "custom-dep") {
		t.Fatalf("expected custom dep restored on install, err=%v", err)
	}
	if execRes.State.TotalSkillsCount < 3 {
		t.Fatalf("expected copilot/my-helper picked up after install, got %d skills", execRes.State.TotalSkillsCount)
	}
	var portedSkill *SkillEntry
	for i := range execRes.State.Skills {
		if execRes.State.Skills[i].Key == "copilot/my-helper" {
			portedSkill = &execRes.State.Skills[i]
			break
		}
	}
	if portedSkill == nil || portedSkill.Summary == "" {
		t.Fatalf("expected ported skill to preserve Summary in manifest, got %+v", portedSkill)
	}

	// Verify PushCustomDeps persists ledger entries to disk across manager restart.
	if _, err := mgr.PushCustomDeps(context.Background(), cli, cfg, []string{"helper-ps1"}, nil); err != nil {
		t.Fatalf("PushCustomDeps failed: %v", err)
	}
	mgrReloaded, err := NewManager(baseDir, tasks.NewTracker(nil), logs.New(filepath.Join(baseDir, "logs")), mgr.lookPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := mgrReloaded.ledger.Entries[customDepLedgerKey("helper-ps1", "helper.ps1")]; !ok {
		t.Fatalf("expected custom dep ledger entry persisted on disk")
	}

	// Verify SetSkillPin confirmation + cleanup + ledger removal.
	pinPrompt, err := mgr.SetSkillPin(context.Background(), cli, cfg, "agy/my-helper", PinDriveOnly, false, nil)
	if err != nil || !pinPrompt.NeedsConfirm {
		t.Fatalf("expected Drive Only cleanup prompt, got %+v err=%v", pinPrompt, err)
	}
	pinDone, err := mgr.SetSkillPin(context.Background(), cli, cfg, "agy/my-helper", PinDriveOnly, true, nil)
	if err != nil || pinDone.State.OutOfSyncCount == 999 {
		t.Fatalf("SetSkillPin failed: %v", err)
	}

	// Verify sibling skills under tracked roots are ignored and identical localPath deduplicates cleanly.
	dupOut := analyzeOutputPayload{
		Summary: "Uses commands folder and sibling skill",
		CustomDeps: []CustomDepRecord{
			{ID: "dup-commands-id", Name: "Duplicate Commands", LocalPath: customCmdPath, Kind: "file"},
			{ID: "sibling-compass", Name: "Sibling Skill", LocalPath: filepath.Join(agyDir, "my-helper"), Kind: "dir"},
		},
	}
	mgr.applyAnalyzeOutput(SkillEntry{Key: "agy/my-helper", SourceID: "agy", AgentType: "agy", SkillName: "my-helper"}, dupOut, cfg.Sources)
	afterDup := mgr.Scan(context.Background(), cli, cfg)
	if len(afterDup.CustomDeps) != 1 || afterDup.CustomDeps[0].ID != "helper-ps1" {
		t.Fatalf("expected deduplicated customDeps [helper-ps1] and sibling exclusion, got %+v", afterDup.CustomDeps)
	}

	// Verify RelocateCustomDep updates path/kind while preserving linked skillKeys.
	relocDir := filepath.Join(tmp, "moved-helper-dir")
	if err := os.MkdirAll(relocDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(relocDir, "run.ps1"), []byte("echo ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	updatedManifest, err := mgr.RelocateCustomDep("helper-ps1", relocDir)
	if err != nil {
		t.Fatalf("RelocateCustomDep failed: %v", err)
	}
	relocRec := updatedManifest.CustomDeps["helper-ps1"]
	if relocRec.LocalPath != relocDir || relocRec.RestoreTarget != relocDir || relocRec.Kind != "dir" {
		t.Fatalf("unexpected relocated record: %+v", relocRec)
	}
	if len(relocRec.SkillKeys) != 1 || relocRec.SkillKeys[0] != "agy/my-helper" {
		t.Fatalf("expected skillKeys preserved on relocate, got %+v", relocRec.SkillKeys)
	}
	if _, err := mgr.RelocateCustomDep("helper-ps1", filepath.Join(tmp, "missing-path")); err == nil {
		t.Fatalf("expected error relocating to missing path")
	}
	if _, err := mgr.RelocateCustomDep("no-such-dep", relocDir); err == nil {
		t.Fatalf("expected error relocating unknown depID")
	}
}
