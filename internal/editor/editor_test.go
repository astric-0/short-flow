package editor

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectLifecycleAndStyleMix(t *testing.T) {
	tmp := t.TempDir()
	svc := NewService(filepath.Join(tmp, "projects"), filepath.Join(tmp, "skill"))

	p, err := svc.CreateProject("Valorant Clutch Fail", FormatShort, "Make the whiff dramatic")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	p.Vibe = "gaming_fail"
	p.Scenes[0].Clips = []ClipItem{
		{ID: "c1", Label: "Intro", DurationSec: 6.5, Transcript: "Watch this clutch"},
		{ID: "c2", Label: "Whiff", DurationSec: 9.0, Transcript: "No way I missed"},
	}
	if err := svc.SaveProject(p); err != nil {
		t.Fatalf("SaveProject: %v", err)
	}

	reordered, err := svc.ReorderClips(p.ID, "scene-1", []string{"c2", "c1"})
	if err != nil {
		t.Fatalf("ReorderClips: %v", err)
	}
	if reordered.Scenes[0].Clips[0].ID != "c2" {
		t.Fatalf("expected c2 first, got %s", reordered.Scenes[0].Clips[0].ID)
	}

	ref := DefaultChannelDNA()
	ref.ID = "ref-creatorx"
	ref.Source = "reference"
	ref.Label = "@CreatorX"
	ref.Pacing.AvgCutIntervalSec = 1.6
	if err := svc.SaveStyleProfile(ref); err != nil {
		t.Fatalf("SaveStyleProfile: %v", err)
	}

	reordered.StyleMix.Imports = []StyleImport{
		{ProfileID: "ref-creatorx", Label: "@CreatorX", Borrow: []string{"pacing"}, Weight: 0.7},
	}
	if err := svc.SaveProject(reordered); err != nil {
		t.Fatalf("SaveProject with StyleMix: %v", err)
	}

	if err := svc.AppendLearning(LearningEntry{
		ProjectID: p.ID,
		Origin:    "self",
		Vibe:      "gaming_fail",
		Beat:      "missed clutch + silence",
		Kind:      "meme",
		Asset:     "assets/memes/curb_zoom.gif",
		Action:    "approved",
	}); err != nil {
		t.Fatalf("AppendLearning: %v", err)
	}

	notes, err := svc.AddNote(p.ID, Note{TimestampS: 4.2, Author: "user", Kind: "feedback", Text: "Cut 1s earlier"})
	if err != nil {
		t.Fatalf("AddNote: %v", err)
	}

	ctxText, err := svc.BuildDirectorContext(reordered, notes)
	if err != nil {
		t.Fatalf("BuildDirectorContext: %v", err)
	}

	for _, want := range []string{
		"WHAT THE USER WANTS",
		"WHAT THE USER LIKES",
		"WHAT THE USER MIGHT LIKE",
		"@CreatorX",
		"assets/memes/curb_zoom.gif",
		"Cut 1s earlier",
	} {
		if !strings.Contains(ctxText, want) {
			t.Errorf("expected context to contain %q", want)
		}
	}
}
