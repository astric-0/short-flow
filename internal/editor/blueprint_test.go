package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizeAndMergeAICues(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, filepath.Join(dir, "skill"))
	proj, err := svc.CreateProject("Blueprint Test", FormatShort, "")
	if err != nil {
		t.Fatal(err)
	}
	projDir := svc.ProjectDir(proj.ID)

	existing := []Note{
		{
			ID:          "locked-1",
			TimestampS:  2.0,
			DurationSec: 2.0,
			Author:      "user",
			Kind:        "gif",
			Text:        "Keep me",
			AssetPath:   `C:\assets\keep.gif`,
			Locked:      true,
		},
	}
	state := BlueprintState{
		ExcludedCues:   []string{"dead-cue"},
		ExcludedAssets: []string{NormalizeAssetKey(`C:\assets\banned.gif`)},
	}

	incoming := []Note{
		// Attempt to overwrite locked cue -> rejected
		{ID: "locked-1", TimestampS: 5.0, Kind: "gif", Text: "Overwritten"},
		// Tombstoned ID -> rejected
		{ID: "dead-cue", TimestampS: 3.0, Kind: "sfx", Text: "Zombie"},
		// Tombstoned asset -> rejected
		{ID: "new-1", TimestampS: 4.0, Kind: "gif", Text: "Banned GIF", AssetPath: `C:\assets\banned.gif`},
		// Out-of-bounds timestamp & zoom -> clamped
		{ID: "zoom-1", TimestampS: 99.0, DurationSec: 20.0, Kind: "zoom", ZoomScale: 3.0, Text: "Big zoom"},
		// Valid SFX
		{ID: "sfx-1", TimestampS: 6.0, DurationSec: 1.0, Kind: "sfx", Text: "Boom", AssetPath: `C:\assets\boom.mp3`},
	}

	merged, dropped := SanitizeAndMergeAICues(existing, incoming, state, 15.0)
	if len(dropped) != 3 {
		t.Fatalf("expected 3 dropped entries (locked + 2 tombstones), got %+v", dropped)
	}
	if len(merged) != 3 {
		t.Fatalf("expected 3 merged notes (locked-1, sfx-1, zoom-1), got %d", len(merged))
	}

	var foundLocked, foundZoom bool
	for _, n := range merged {
		if n.ID == "locked-1" {
			foundLocked = true
			if n.Text != "Keep me" || n.TimestampS != 2.0 {
				t.Fatalf("locked cue was mutated: %+v", n)
			}
		}
		if n.ID == "zoom-1" {
			foundZoom = true
			if n.TimestampS > 15.0 || n.ZoomScale != 1.45 || n.DurationSec > 10.0 {
				t.Fatalf("zoom cue was not clamped: %+v", n)
			}
		}
	}
	if !foundLocked || !foundZoom {
		t.Fatalf("missing expected cues in merged: %+v", merged)
	}

	// Re-attaching a tombstoned asset via UpdateNote clears its tombstone
	_ = SaveBlueprintState(projDir, state)
	if _, err := svc.UpdateNote(proj.ID, Note{
		ID:         "user-reattach",
		TimestampS: 1.0,
		Kind:       "gif",
		Text:       "Re-attached",
		AssetPath:  `C:\assets\banned.gif`,
	}, 15.0); err != nil {
		t.Fatal(err)
	}
	after := LoadBlueprintState(projDir)
	if IsCueTombstoned(after, "user-reattach", `C:\assets\banned.gif`) {
		t.Fatalf("expected UpdateNote with AssetPath to clear asset tombstone")
	}

	// Legacy notes.json backwards compatibility
	legacyNotes := `[{"id":"n1","timestampSec":1.5,"author":"user","kind":"meme","text":"old note","resolved":false,"createdAt":"2026-01-01T00:00:00Z"}]`
	if err := os.WriteFile(filepath.Join(projDir, "notes.json"), []byte(legacyNotes), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := svc.LoadNotes(proj.ID)
	if err != nil || len(loaded) != 1 || loaded[0].Text != "old note" {
		t.Fatalf("legacy notes.json load failed: %+v (err=%v)", loaded, err)
	}
}

func TestSanitizeAndMergeAICues_NoDuplicateComments(t *testing.T) {
	existing := []Note{
		{ID: "c-unlocked-near", Kind: "comment", TimestampS: 4.0, Text: "old nearby", Locked: false},
		{ID: "c-locked-near", Kind: "comment", TimestampS: 4.5, Text: "keep locked", Locked: true},
		{ID: "c-unlocked-far", Kind: "comment", TimestampS: 18.0, Text: "old far", Locked: false},
		{ID: "g-keep", Kind: "gif", TimestampS: 6.0, DurationSec: 1.5, AssetPath: `C:\assets\pog.gif`},
	}
	incoming := []Note{
		{ID: "c-new", Kind: "comment", TimestampS: 5.0, Text: "fresh roast"},
	}

	// 1. Default mode (replaceComments=false): replaces unlocked comment within +-2.5s, preserves locked & far
	merged, _ := SanitizeAndMergeAICues(existing, incoming, BlueprintState{}, 25.0)
	var texts []string
	for _, n := range merged {
		if n.Kind == "comment" {
			texts = append(texts, n.Text)
		}
	}
	joined := strings.Join(texts, "|")
	if strings.Contains(joined, "old nearby") {
		t.Fatalf("expected nearby unlocked comment to be replaced, got %v", texts)
	}
	if !strings.Contains(joined, "keep locked") || !strings.Contains(joined, "old far") || !strings.Contains(joined, "fresh roast") {
		t.Fatalf("unexpected comments after +-2.5s merge: %v", texts)
	}

	// 2. replaceComments=true: removes all existing unlocked comments (even far), preserves locked & non-comment cues
	replaced, _ := SanitizeAndMergeAICues(existing, incoming, BlueprintState{}, 25.0, true)
	var rTexts []string
	hasGif := false
	for _, n := range replaced {
		if n.Kind == "comment" {
			rTexts = append(rTexts, n.Text)
		}
		if n.ID == "g-keep" {
			hasGif = true
		}
	}
	rJoined := strings.Join(rTexts, "|")
	if strings.Contains(rJoined, "old nearby") || strings.Contains(rJoined, "old far") {
		t.Fatalf("expected all unlocked comments removed when replaceComments=true, got %v", rTexts)
	}
	if !strings.Contains(rJoined, "keep locked") || !strings.Contains(rJoined, "fresh roast") || !hasGif {
		t.Fatalf("expected locked comment, fresh roast, and gif preserved, got %v (hasGif=%v)", rTexts, hasGif)
	}
}

func TestClampNoteFields_DynamicCommentReadingDuration(t *testing.T) {
	c := Note{
		ID:         "c1",
		Kind:       "comment",
		TimestampS: 2.0,
		Text:       "(bro really thought he had that clutch)", // 7 words -> 1.4 + 0.34*7 = 3.78s
	}
	ClampNoteFields(&c, 30.0)
	if c.DurationSec < 3.7 || c.DurationSec > 3.85 {
		t.Fatalf("expected ~3.78s reading duration for 7-word comment, got %.2f", c.DurationSec)
	}
}

func TestScalePctClampAndPreserveLabelReason(t *testing.T) {
	small := Note{ID: "n1", Kind: "gif", TimestampS: 1.0, Text: "Tiny", ScalePct: 10, Label: "Reaction", Reason: "Keep small"}
	big := Note{ID: "n2", Kind: "comment", TimestampS: 5.0, Text: "(huge)", ScalePct: 240, Label: "Roast", Reason: "Clamped"}
	ClampNoteFields(&small, 20.0)
	ClampNoteFields(&big, 20.0)
	if small.ScalePct != 40 || big.ScalePct != 160 {
		t.Fatalf("expected ScalePct clamped to [40..160], got small=%d big=%d", small.ScalePct, big.ScalePct)
	}

	existing := []Note{small}
	incoming := []Note{{Kind: "comment", TimestampS: 6.0, DurationSec: 2.5, Label: "Karma", Text: "(karma *speedrun*)", ScalePct: 120, Reason: "Peak roast"}}
	merged, _ := SanitizeAndMergeAICues(existing, incoming, BlueprintState{}, 20.0)
	if len(merged) != 2 || merged[1].Label != "Karma" || merged[1].ScalePct != 120 || merged[1].Reason != "Peak roast" {
		t.Fatalf("expected Label/ScalePct/Reason preserved in merge, got %+v", merged)
	}
}
