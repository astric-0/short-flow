package main

import (
	"errors"
	"path/filepath"
	"short-flow/internal/store"
	"short-flow/internal/tasks"
	"testing"
)

func TestAppBootstrapOAuthAndSkillFlow(t *testing.T) {
	baseDir := t.TempDir()
	agentSkillDir := filepath.Join(t.TempDir(), "short-flow")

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
		emitEvents: func(event string, payload any) {
			emitted = append(emitted, event)
		},
	})
	if err != nil {
		t.Fatalf("newAppWithDeps failed: %v", err)
	}

	boot := app.GetBootstrapState()
	if boot.Settings.ActiveAgentID != "agy" || len(boot.Agents) != 3 || !boot.Agents[0].Available {
		t.Fatalf("unexpected bootstrap state: %+v", boot)
	}
	if boot.OAuth.HasClientSecret {
		t.Fatal("expected HasClientSecret false initially")
	}

	// Import valid Desktop OAuth JSON.
	oauthSt, err := app.ImportClientSecretJSON(`{"installed":{"client_id":"1234567890abcdef.apps.googleusercontent.com","client_secret":"sec123"}}`)
	if err != nil {
		t.Fatalf("ImportClientSecretJSON failed: %v", err)
	}
	if !oauthSt.HasClientSecret {
		t.Fatal("expected HasClientSecret true after import")
	}

	// Save Channel Profile and install Core Skill without overwriting profile.
	if err := app.SaveChannelProfile("# My Voice\nNo emojis.\n"); err != nil {
		t.Fatalf("SaveChannelProfile failed: %v", err)
	}
	skillSt, err := app.InstallCoreSkill()
	if err != nil || !skillSt.AgentSkillInstalled {
		t.Fatalf("InstallCoreSkill failed: %v (%+v)", err, skillSt)
	}
	prof, err := app.ReadChannelProfile()
	if err != nil || prof != "# My Voice\nNo emojis.\n" {
		t.Fatalf("expected preserved channel profile, got %q (%v)", prof, err)
	}

	// Verify native picker updates cacheDir while SaveSettings preserves it.
	updated, err := app.PickCacheDir()
	if err != nil || updated.CacheDir != filepath.Join(baseDir, "custom-cache") {
		t.Fatalf("PickCacheDir failed: %v (%+v)", err, updated)
	}
	saved, err := app.SaveSettings(store.Settings{
		Theme:            "black",
		InitialEditor:    "alex",
		ActiveAgentID:    "agy",
		MaxCacheGB:       20,
		AutoCheckUpdates: true,
	})
	if err != nil || saved.Theme != "black" || saved.CacheDir != filepath.Join(baseDir, "custom-cache") {
		t.Fatalf("SaveSettings failed: %v (%+v)", err, saved)
	}

	// Verify task events emit cleanly for the seamless title bar.
	id, _ := app.tasks.Start(nil, tasks.KindCache, "Caching clip.mp4", "0%", "clip", "drafts", 0, true)
	if len(app.ListTasks()) != 1 || !app.CancelTask(id) {
		t.Fatalf("expected active task cancelable; emitted=%v", emitted)
	}
	if len(emitted) < 2 {
		t.Fatalf("expected shortflow:tasks emissions, got %v", emitted)
	}
}
