package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSettingsStoreDefaultsClampingAndPersistence(t *testing.T) {
	base := t.TempDir()
	st, err := NewSettingsStore(base)
	if err != nil {
		t.Fatalf("NewSettingsStore failed: %v", err)
	}
	got := st.Get()
	if got.Theme != "dark" || got.MaxCacheGB != 10 || got.ActiveAgentID != "agy" {
		t.Fatalf("unexpected defaults: %+v", got)
	}

	extra1 := filepath.Join(base, "extra-guides")
	got.Theme = "invalid-theme"
	got.MaxCacheGB = 999
	got.InitialEditor = "editor-maya"
	got.AgentEffort = "LOW"
	got.ExtraContextDirs = []string{extra1, extra1}
	got.CacheDir = filepath.Join(base, "hijack")
	saved, err := st.Save(got)
	if err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	if saved.Theme != "dark" || saved.MaxCacheGB != 200 || saved.InitialEditor != "editor-maya" || saved.AgentEffort != "low" || len(saved.ExtraContextDirs) != 1 {
		t.Fatalf("unexpected clamped save: %+v", saved)
	}
	// Save must preserve existing CacheDir unless SetCacheDir is called.
	if saved.CacheDir != filepath.Join(base, "cache") {
		t.Fatalf("Save should preserve CacheDir, got %q", saved.CacheDir)
	}

	newCache := filepath.Join(base, "custom-cache")
	updated, err := st.SetCacheDir(newCache)
	if err != nil || updated.CacheDir != newCache {
		t.Fatalf("SetCacheDir failed: %v (%+v)", err, updated)
	}

	// Reload from disk.
	reloaded, err := NewSettingsStore(base)
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	if reloaded.Get().InitialEditor != "editor-maya" || reloaded.Get().CacheDir != newCache {
		t.Fatalf("unexpected reloaded settings: %+v", reloaded.Get())
	}

	// Legacy settings.json without obsOrganizeLocal should default it to true cleanly.
	if err := os.WriteFile(filepath.Join(base, "settings.json"), []byte(`{"theme":"dark","maxCacheGb":10}`), 0o644); err != nil {
		t.Fatal(err)
	}
	upgraded, err := NewSettingsStore(base)
	if err != nil || !upgraded.Get().OBSOrganizeLocal {
		t.Fatalf("expected obsOrganizeLocal default true on upgrade, got %+v (%v)", upgraded.Get(), err)
	}
}

func TestSettingsStoreFailsLoudlyOnCorruptJSON(t *testing.T) {
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, "settings.json"), []byte("{corrupt"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewSettingsStore(base); err == nil {
		t.Fatal("expected parse error on corrupt settings.json")
	}
}

func TestAgentStoreSeedingAndAvailability(t *testing.T) {
	base := t.TempDir()
	as, err := NewAgentStore(base)
	if err != nil {
		t.Fatalf("NewAgentStore failed: %v", err)
	}
	statuses := as.ListStatuses(func(cmd string) (string, error) {
		if cmd == "agy" {
			return `C:\bin\agy.exe`, nil
		}
		return "", errors.New("not found")
	})
	if len(statuses) != 3 {
		t.Fatalf("expected 3 default agents, got %d", len(statuses))
	}
	if !statuses[0].Available || statuses[0].ResolvedCommand != `C:\bin\agy.exe` {
		t.Fatalf("expected agy available, got %+v", statuses[0])
	}
	if statuses[1].Available {
		t.Fatalf("expected claude unavailable, got %+v", statuses[1])
	}
}

func TestOAuthStoreImportValidation(t *testing.T) {
	base := t.TempDir()
	osStore := NewOAuthStore(base)

	// Reject web-app OAuth JSON clearly.
	webJSON := []byte(`{"web":{"client_id":"123","client_secret":"sec"}}`)
	if _, err := osStore.ImportClientSecret(webJSON); err == nil || !strings.Contains(err.Error(), "Desktop app") {
		t.Fatalf("expected Desktop app guidance error, got %v", err)
	}

	// Accept installed Desktop JSON and mask preview.
	desktopJSON := []byte(`{"installed":{"client_id":"1234567890abcdef.apps.googleusercontent.com","client_secret":"topsecret"}}`)
	st, err := osStore.ImportClientSecret(desktopJSON)
	if err != nil {
		t.Fatalf("ImportClientSecret failed: %v", err)
	}
	if !st.HasClientSecret || st.HasToken || strings.Contains(st.ClientIDPreview, "topsecret") {
		t.Fatalf("unexpected OAuth status: %+v", st)
	}
}

func TestSkillStoreUpdatesCoreButPreservesClientFiles(t *testing.T) {
	base := t.TempDir()
	agentSkillDir := filepath.Join(t.TempDir(), "short-flow")
	ss := NewSkillStore(base, agentSkillDir)

	if _, err := ss.EnsureFiles(); err != nil {
		t.Fatalf("initial EnsureFiles failed: %v", err)
	}
	customProfile := "# Custom Client Profile\nKeep hooks under 45 chars.\n"
	if err := ss.SaveChannelProfile(customProfile); err != nil {
		t.Fatalf("SaveChannelProfile failed: %v", err)
	}
	learningsPath := filepath.Join(base, "skill", "learnings.jsonl")
	if err := os.WriteFile(learningsPath, []byte("{\"title\":\"My Win\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Re-running EnsureFiles & InstallCoreToAgentDir must refresh SKILL.md without clobbering profile/learnings.
	st, err := ss.InstallCoreToAgentDir()
	if err != nil {
		t.Fatalf("InstallCoreToAgentDir failed: %v", err)
	}
	if !st.AgentSkillInstalled || st.LearningsCount != 1 {
		t.Fatalf("unexpected skill status: %+v", st)
	}
	gotProfile, err := ss.ReadChannelProfile()
	if err != nil || gotProfile != customProfile {
		t.Fatalf("channel-profile.md was overwritten or unreadable: %q (%v)", gotProfile, err)
	}

	if err := ss.AppendLearning(LearningEntry{
		Timestamp:  "2026-12-13T00:00:00Z",
		ShortID:    "hook-1",
		PresetID:   "tutorial",
		FinalTitle: "Stop Skipping This",
		ReasonTags: []string{"Spot on"},
		Action:     "ready",
	}); err != nil {
		t.Fatalf("AppendLearning failed: %v", err)
	}
	recent, err := ss.ReadRecentLearnings(5)
	if err != nil || len(recent) != 2 || recent[1].FinalTitle != "Stop Skipping This" || len(recent[1].ReasonTags) != 1 {
		t.Fatalf("ReadRecentLearnings failed: %v (%+v)", err, recent)
	}

	// BrandProfile & StylePresets persist cleanly and compile channel-profile.md.
	bp, compiledMD, err := ss.SaveBrandProfile(BrandProfile{
		NicheAndAudience: "Go developers learning desktop architecture; direct senior engineer voice",
		TitleTargetChars: 60,
		IncludeShortsTag: false,
		WinningExamples:  []string{"Why Go handles 10k sockets easily"},
		AvoidAndCTA:      "Avoid INSANE / clickbait caps. End with GitHub link note.",
		AnalyticsNotes:   "Titles under 55 chars convert 20% higher.",
	}, "")
	if err != nil || bp.TitleTargetChars != 60 || !strings.Contains(compiledMD, "Winning Title Examples") {
		t.Fatalf("SaveBrandProfile failed: %v (%s)", err, compiledMD)
	}
	loadedBP, err := ss.ReadBrandProfile()
	if err != nil || loadedBP.NicheAndAudience != bp.NicheAndAudience || !strings.Contains(loadedBP.AvoidAndCTA, "INSANE") {
		t.Fatalf("ReadBrandProfile mismatch: %v (%+v)", err, loadedBP)
	}

	presets, err := ss.SaveStylePresets([]StylePreset{
		{ID: "clip", Name: "Podcast Clip", Description: "Tension quotes", Instructions: "Name speaker."},
	})
	if err != nil || len(presets) != 1 || presets[0].ID != "clip" {
		t.Fatalf("SaveStylePresets failed: %v (%+v)", err, presets)
	}
	if _, err := ss.InstallCoreToAgentDir(); err != nil {
		t.Fatalf("re-install skill failed: %v", err)
	}
	auditSkillInstalled := filepath.Join(filepath.Dir(agentSkillDir), "short-flow-channel-audit", "SKILL.md")
	if _, err := os.Stat(auditSkillInstalled); err != nil {
		t.Fatalf("expected channel-audit SKILL.md installed alongside short-flow: %v", err)
	}
	presetsAfter, err := ss.ReadStylePresets()
	if err != nil || len(presetsAfter) != 1 || presetsAfter[0].ID != "clip" {
		t.Fatalf("expected custom presets preserved across skill refresh: %v (%+v)", err, presetsAfter)
	}

	// Ensure AI Editor user data (styles/*.json, editing-learnings.jsonl, editing-playbook.md)
	// is never overwritten when refreshing bundled SKILL.md files.
	stylesDir := filepath.Join(base, "skill", "styles")
	if err := os.MkdirAll(stylesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	customStyle := `{"id":"channel-dna","label":"Custom DNA"}`
	if err := os.WriteFile(filepath.Join(stylesDir, "channel-dna.json"), []byte(customStyle), 0o644); err != nil {
		t.Fatal(err)
	}
	editLearningsPath := filepath.Join(base, "skill", "editing-learnings.jsonl")
	if err := os.WriteFile(editLearningsPath, []byte("{\"action\":\"approved\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	playbookPath := filepath.Join(base, "skill", "editing-playbook.md")
	if err := os.WriteFile(playbookPath, []byte("# Keep This Playbook\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ss.InstallCoreToAgentDir(); err != nil {
		t.Fatalf("re-install skill failed: %v", err)
	}
	aiEditorInstalled := filepath.Join(filepath.Dir(agentSkillDir), "shortflow-ai-editor", "SKILL.md")
	if _, err := os.Stat(aiEditorInstalled); err != nil {
		t.Fatalf("expected shortflow-ai-editor SKILL.md installed: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(stylesDir, "channel-dna.json")); err != nil || string(got) != customStyle {
		t.Fatalf("expected styles/channel-dna.json preserved: %q (%v)", string(got), err)
	}
	if got, err := os.ReadFile(editLearningsPath); err != nil || !strings.Contains(string(got), "approved") {
		t.Fatalf("expected editing-learnings.jsonl preserved: %q (%v)", string(got), err)
	}
	if got, err := os.ReadFile(playbookPath); err != nil || !strings.Contains(string(got), "Keep This Playbook") {
		t.Fatalf("expected editing-playbook.md preserved: %q (%v)", string(got), err)
	}
}
