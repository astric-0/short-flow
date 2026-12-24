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

func TestAspectRatioAndIndexAndSidecars(t *testing.T) {
	if !IsValidAspectRatio("9:16") || !IsValidAspectRatio("4x5") || IsValidAspectRatio("bad") || IsValidAspectRatio("0:9") {
		t.Fatalf("IsValidAspectRatio failed basic cases")
	}
	if got := NormalizeAspectRatio(" 4 x 5 "); got != "4:5" {
		t.Fatalf("expected 4:5, got %q", got)
	}

	base := t.TempDir()
	idx := map[string]string{"p1": filepath.Join(base, "custom")}
	if err := SaveProjectsIndex(base, idx); err != nil {
		t.Fatalf("SaveProjectsIndex: %v", err)
	}
	loaded := LoadProjectsIndex(base)
	if loaded["p1"] != idx["p1"] {
		t.Fatalf("expected %q, got %q", idx["p1"], loaded["p1"])
	}

	svc := NewService(filepath.Join(base, "projects"), filepath.Join(base, "skill"))
	p, err := svc.CreateProject("Sidecar Test", FormatShort, "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	payload := map[string]any{"volumeDb": -14.0, "enabled": true}
	if err := svc.WriteSidecarJSON(p.ID, "bgm.json", payload); err != nil {
		t.Fatalf("WriteSidecarJSON: %v", err)
	}
	var out map[string]any
	if err := svc.ReadSidecarJSON(p.ID, "bgm.json", &out); err != nil {
		t.Fatalf("ReadSidecarJSON: %v", err)
	}
	if out["enabled"] != true {
		t.Fatalf("expected enabled=true, got %+v", out)
	}
}

func TestHyperFramesDirAndURLParsing(t *testing.T) {
	dir := filepath.Join("C:", "proj")
	want := filepath.Join(dir, "cache", "hf")
	if got := HyperFramesDir(dir); got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
	sample := "Studio ready at http://127.0.0.1:4311/?hf_key=abc123#project/demo."
	if got := extractHyperFramesURL(sample); got != "http://127.0.0.1:4311/?hf_key=abc123#project/demo" {
		t.Fatalf("unexpected extracted URL: %q", got)
	}
	multi := "Server http://127.0.0.1:4311/ and studio http://127.0.0.1:4311/?hf_key=xyz789"
	if got := extractHyperFramesURL(multi); got != "http://127.0.0.1:4311/?hf_key=xyz789" {
		t.Fatalf("expected hf_key URL preferred, got %q", got)
	}
	jsonOut := `{"url":"http://127.0.0.1:4311/","previewUrl":"http://127.0.0.1:4311/preview","studioUrl":"http://127.0.0.1:4311/?hf_key=secret"}`
	if got := parseHyperFramesStudioURL(jsonOut); got != "http://127.0.0.1:4311/?hf_key=secret" {
		t.Fatalf("expected studioUrl preferred, got %q", got)
	}
	nestedJSON := `{"schemaVersion":1,"ok":true,"result":{"serverUrl":"http://127.0.0.1:3002","studioUrl":"http://127.0.0.1:3002/?hf_key=abc#project/hf"}}`
	if got := parseHyperFramesStudioURL(nestedJSON); got != "http://127.0.0.1:3002/?hf_key=abc#project/hf" {
		t.Fatalf("expected nested result.studioUrl, got %q", got)
	}
}
