package editor

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"short-flow/internal/clips"
	"strings"
	"testing"
)

func TestSyncHyperFramesHybridMediaAndGSAP(t *testing.T) {
	projDir := t.TempDir()
	assetsDir := t.TempDir()

	clipSrc := filepath.Join(assetsDir, "gameplay.mp4")
	gifSrc := filepath.Join(assetsDir, "laugh.gif")
	cutSrc := filepath.Join(assetsDir, "cutaway.mp4")
	sfxSrc := filepath.Join(assetsDir, "boom.mp3")
	_ = os.WriteFile(clipSrc, []byte("mp4"), 0o644)
	_ = os.WriteFile(gifSrc, []byte("gif"), 0o644)
	_ = os.WriteFile(cutSrc, []byte("cut"), 0o644)
	_ = os.WriteFile(sfxSrc, []byte("mp3"), 0o644)

	// Pre-create a stale cue_* file that should be pruned on sync
	mediaDir := filepath.Join(HyperFramesDir(projDir), "media")
	_ = os.MkdirAll(mediaDir, 0o755)
	staleFile := filepath.Join(mediaDir, "cue_stale_old.gif")
	_ = os.WriteFile(staleFile, []byte("old"), 0o644)

	proj := Project{
		ID:     "p1",
		Format: FormatShort,
		Scenes: []Scene{{
			ID: "s1",
			Clips: []ClipItem{{
				ID:           "c1",
				Label:        "gameplay",
				SourcePath:   clipSrc,
				DurationSec:  20,
				TrimStartSec: 2.5,
				TrimEndSec:   14.5,
			}},
		}},
	}

	falseVal := false
	notes := []Note{
		{ID: "n-gif", TimestampS: 1.0, DurationSec: 2.0, Kind: "gif", Text: "Laugh", AssetPath: gifSrc, Placement: "top-right"},
		{ID: "n-cut", TimestampS: 4.0, DurationSec: 2.5, Kind: "cutaway", Text: "Cutaway", AssetPath: cutSrc, Placement: "full", Muted: &falseVal, Volume: 0.9},
		{ID: "n-sfx", TimestampS: 4.0, DurationSec: 1.2, Kind: "sfx", Text: "Boom", AssetPath: sfxSrc, Volume: 0.85},
		{ID: "n-zoom", TimestampS: 7.0, DurationSec: 1.2, Kind: "zoom", ZoomScale: 1.25, Text: "Punch"},
		{ID: "n-txt", TimestampS: 9.0, DurationSec: 2.0, Kind: "overlay", Text: "Wait for it"},
	}

	count, err := SyncHyperFramesHybrid(projDir, proj, HFSyncOptions{Notes: notes})
	if err != nil {
		t.Fatalf("SyncHyperFramesHybrid: %v", err)
	}
	if count < 5 {
		t.Fatalf("expected at least 5 synced elements, got %d", count)
	}

	if _, err := os.Stat(staleFile); !os.IsNotExist(err) {
		t.Fatalf("expected stale cue_* file to be pruned")
	}

	rawHTML, err := os.ReadFile(filepath.Join(HyperFramesDir(projDir), "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	htmlStr := string(rawHTML)

	checks := []string{
		`<div id="sf-camera" class="sf-camera">`,
		`data-media-start="2.50"`,
		`data-automation='`,
		`data-sf-kind="gif"`,
		`src="media/cue_n-gif_laugh.gif"`,
		`data-sf-kind="cutaway"`,
		`data-has-audio="true"`,
		`data-sf-kind="sfx"`,
		`<audio `,
		`tl.fromTo("#sf-camera"`,
		`window.__timelines["main"] = tl;`,
		`data-sf-kind="note"`,
	}
	for _, want := range checks {
		if !strings.Contains(htmlStr, want) {
			t.Fatalf("expected %q in generated index.html:\n%s", want, htmlStr)
		}
	}
	if strings.Contains(htmlStr, "transition:") {
		t.Fatalf("must not emit CSS transitions in index.html")
	}
	// Ensure GSAP tweens appear before timeline registration
	if strings.Index(htmlStr, `tl.fromTo("#sf-camera"`) > strings.Index(htmlStr, `window.__timelines["main"] = tl;`) {
		t.Fatalf("expected GSAP tweens before window.__timelines[\"main\"] = tl")
	}

	// Verify PullHyperFramesNotes edits only text note and leaves gif/cutaway/sfx untouched
	editedHTML := strings.ReplaceAll(htmlStr, "Wait for it", "Edited hook")
	_ = os.WriteFile(filepath.Join(HyperFramesDir(projDir), "index.html"), []byte(editedHTML), 0o644)
	pulled, updated, err := PullHyperFramesNotes(projDir, notes)
	if err != nil || updated != 1 {
		t.Fatalf("expected 1 updated note from PullHyperFramesNotes, got updated=%d err=%v", updated, err)
	}
	if pulled[4].Text != "Edited hook" || pulled[0].AssetPath != gifSrc {
		t.Fatalf("unexpected pulled notes: %+v", pulled)
	}
}

func TestSyncHyperFramesHybridBGM(t *testing.T) {
	projDir := t.TempDir()
	srcDir := t.TempDir()
	clipSrc := filepath.Join(srcDir, "clip1.mp4")
	_ = os.WriteFile(clipSrc, []byte("MP4"), 0o644)
	bgmSrc := filepath.Join(srcDir, "Sneaky Snitch.mp3")
	_ = os.WriteFile(bgmSrc, []byte("ID3MP3"), 0o644)

	p := Project{
		ID:     "p-bgm",
		Title:  "BGM Test",
		Format: FormatShort,
		Scenes: []Scene{{
			ID:    "s1",
			Title: "Main",
			Clips: []ClipItem{{ID: "c1", Label: "clip", SourcePath: clipSrc, DurationSec: 15.0}},
		}},
	}
	intel := &ClipIntel{
		ClipID:      "c1",
		DurationSec: 15.0,
		Segments:    []IntelSegment{{StartSec: 2.0, EndSec: 6.0, Text: "speaking"}},
	}

	autoDuck := true
	_, err := SyncHyperFramesHybrid(projDir, p, HFSyncOptions{
		BGM: &BGMConfig{
			Path:           bgmSrc,
			Name:           "Sneaky Snitch",
			VolumeDB:       -18,
			Enabled:        true,
			AutoDuck:       &autoDuck,
			StartOffsetSec: 2.5,
		},
		ClipIntels: []*ClipIntel{intel},
	})
	if err != nil {
		t.Fatalf("SyncHyperFramesHybrid: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(HyperFramesDir(projDir), "index.html"))
	if err != nil {
		t.Fatalf("ReadFile index.html: %v", err)
	}
	htmlStr := string(raw)
	for _, want := range []string{
		`data-sf-kind="bgm"`,
		`data-track-index="4"`,
		`data-media-start="2.50"`,
		`data-volume=`,
		`data-automation=`,
	} {
		if !strings.Contains(htmlStr, want) {
			t.Fatalf("expected %q in index.html:\n%s", want, htmlStr)
		}
	}

	// Disable BGM -> must omit <audio data-sf-kind="bgm"> and prune staged bgm_* files
	_, err = SyncHyperFramesHybrid(projDir, p, HFSyncOptions{
		BGM: &BGMConfig{Path: bgmSrc, Enabled: false},
	})
	if err != nil {
		t.Fatalf("SyncHyperFramesHybrid disabled: %v", err)
	}
	raw2, _ := os.ReadFile(filepath.Join(HyperFramesDir(projDir), "index.html"))
	if strings.Contains(string(raw2), `data-sf-kind="bgm"`) {
		t.Fatalf("expected BGM audio tag to be omitted when Enabled=false")
	}
	entries, _ := os.ReadDir(filepath.Join(HyperFramesDir(projDir), "media"))
	for _, ent := range entries {
		if strings.HasPrefix(ent.Name(), "bgm_") {
			t.Fatalf("expected stale bgm_* file %q to be pruned", ent.Name())
		}
	}
}

func TestSyncHyperFramesLegacyBurnInAndAppliedCuts(t *testing.T) {
	projDir := t.TempDir()
	versionsDir := filepath.Join(projDir, "versions")
	outDir := filepath.Join(versionsDir, "out")
	_ = os.MkdirAll(outDir, 0o755)
	draftPath := filepath.Join(outDir, "v1_draft.mp4")
	_ = os.WriteFile(draftPath, []byte("MP4"), 0o644)

	p := Project{
		ID:            "p-cuts",
		Title:         "Cuts",
		Format:        FormatShort,
		ActiveVersion: 1,
		Scenes: []Scene{{
			ID:    "s1",
			Title: "Main",
			Clips: []ClipItem{{ID: "c1", Label: "clip", DurationSec: 20.0}},
		}},
	}
	caps := map[string][]HFSyncCaption{
		"c1": {{StartSec: 5.0, EndSec: 7.0, Text: "After 1s cut"}},
	}

	// 1. Legacy burn_in workflow -> must skip Track 1 captions
	burnSpec := filepath.Join(versionsDir, "v1.workflow.json")
	_ = os.WriteFile(burnSpec, []byte(`{"schema_version":1,"steps":[{"id":"burn","op":"burn_in"}]}`), 0o644)
	if _, err := SyncHyperFramesHybrid(projDir, p, HFSyncOptions{
		DraftPath:      draftPath,
		WorkflowPath:   burnSpec,
		CaptionsByClip: caps,
	}); err != nil {
		t.Fatalf("SyncHyperFramesHybrid burn_in: %v", err)
	}
	rawBurn, _ := os.ReadFile(filepath.Join(HyperFramesDir(projDir), "index.html"))
	if strings.Contains(string(rawBurn), `data-sf-kind="caption"`) {
		t.Fatalf("expected legacy burn_in workflow to skip Track 1 captions")
	}

	// 2. Clean cut workflow -> maps caption 5.0..7.0 minus 1.0s cut -> 4.00..6.00
	cutSpec := filepath.Join(versionsDir, "v1.workflow.json")
	_ = os.WriteFile(cutSpec, []byte(`{"schema_version":1,"steps":[{"id":"trim","op":"cut","params":{"ranges":[{"start":0,"end":1.0}]}}]}`), 0o644)
	if _, err := SyncHyperFramesHybrid(projDir, p, HFSyncOptions{
		DraftPath:      draftPath,
		WorkflowPath:   cutSpec,
		CaptionsByClip: caps,
	}); err != nil {
		t.Fatalf("SyncHyperFramesHybrid cut: %v", err)
	}
	rawCut, _ := os.ReadFile(filepath.Join(HyperFramesDir(projDir), "index.html"))
	if !strings.Contains(string(rawCut), `data-start="4.00"`) {
		t.Fatalf("expected caption mapped to data-start=\"4.00\", got:\n%s", string(rawCut))
	}
}

func TestSyncHyperFramesCommentHookAndAnimatedGIF(t *testing.T) {
	projDir := t.TempDir()
	srcDir := t.TempDir()
	clipSrc := filepath.Join(srcDir, "clip.mp4")
	gifSrc := filepath.Join(srcDir, "shocked.gif")
	_ = os.WriteFile(clipSrc, []byte("MP4"), 0o644)
	_ = os.WriteFile(gifSrc, []byte("GIF89a"), 0o644)

	p := Project{
		ID:     "p-comment",
		Title:  "Comment & GIF",
		Format: FormatShort,
		Scenes: []Scene{{
			ID:    "s1",
			Title: "Main",
			Clips: []ClipItem{{ID: "c1", Label: "clip", SourcePath: clipSrc, DurationSec: 15.0}},
		}},
	}
	notes := []Note{
		{ID: "h1", Kind: "hook", TimestampS: 0.0, DurationSec: 1.5, Text: "Cold-open trim (internal)"},
		{ID: "cm1", Kind: "comment", TimestampS: 4.0, DurationSec: 2.2, Text: "(famous last words...)"},
		{ID: "g1", Kind: "gif", TimestampS: 8.0, DurationSec: 2.0, AssetPath: gifSrc, Placement: "top-right"},
	}
	vault := []VaultAsset{
		{LocalPath: gifSrc, PeakOffsetSec: 0.6},
	}

	if _, err := SyncHyperFramesHybrid(projDir, p, HFSyncOptions{
		Notes:       notes,
		VaultAssets: vault,
	}); err != nil {
		t.Fatalf("SyncHyperFramesHybrid: %v", err)
	}
	raw, _ := os.ReadFile(filepath.Join(HyperFramesDir(projDir), "index.html"))
	htmlStr := string(raw)
	if strings.Contains(htmlStr, "Cold-open trim") {
		t.Fatalf("expected kind='hook' internal note to be omitted from on-screen HTML")
	}
	for _, want := range []string{
		`data-sf-kind="comment"`,
		`(famous last words...)`,
		`data-sf-kind="gif"`,
		`data-start="8.00"`,
		`immediateRender: false`,
		`rotation:`,
		`tl.fromTo("#cue-3"`,
		`tl.fromTo("#comment-2"`,
	} {
		if !strings.Contains(htmlStr, want) {
			t.Fatalf("expected %q in index.html:\n%s", want, htmlStr)
		}
	}
	if strings.Index(htmlStr, `tl.fromTo("#cue-3"`) > strings.Index(htmlStr, `window.__timelines["main"] = tl;`) {
		t.Fatalf("expected GSAP pop tween before window.__timelines[\"main\"] = tl")
	}
}

func TestResolveRawDraftPathAndNotesCutMapping(t *testing.T) {
	projDir := t.TempDir()
	cacheDir := filepath.Join(projDir, "cache")
	_ = os.MkdirAll(cacheDir, 0o755)
	rawPath := filepath.Join(cacheDir, "v1_raw.mp4")
	hfPath := filepath.Join(cacheDir, "v1_hf_draft.mp4")
	_ = os.WriteFile(rawPath, []byte("RAW"), 0o644)
	_ = os.WriteFile(hfPath, []byte("HF"), 0o644)

	if got := ResolveRawDraftPath(projDir, 1); got != rawPath {
		t.Fatalf("expected ResolveRawDraftPath=%q, got %q", rawPath, got)
	}
	if got := ResolveDraftPath(projDir, 1); got != hfPath {
		t.Fatalf("expected ResolveDraftPath=%q, got %q", hfPath, got)
	}

	versionsDir := filepath.Join(projDir, "versions")
	_ = os.MkdirAll(versionsDir, 0o755)
	specPath := filepath.Join(versionsDir, "v1.workflow.json")
	_ = os.WriteFile(specPath, []byte(`{"schema_version":1,"steps":[{"id":"c","op":"cut","params":{"ranges":[{"start":0,"end":2.0}]}}]}`), 0o644)

	gifSrc := filepath.Join(t.TempDir(), "ok.gif")
	_ = os.WriteFile(gifSrc, []byte("GIF89a"), 0o644)
	p := Project{ID: "p-map", Format: FormatShort, ActiveVersion: 1}
	_, err := SyncHyperFramesHybrid(projDir, p, HFSyncOptions{
		DraftPath:    rawPath,
		WorkflowPath: specPath,
		Notes: []Note{
			{ID: "in-cut", Kind: "comment", TimestampS: 0.5, DurationSec: 1.0, Text: "dropped"},
			{ID: "after-cut", Kind: "gif", TimestampS: 6.0, DurationSec: 1.5, AssetPath: gifSrc},
		},
	})
	if err != nil {
		t.Fatalf("SyncHyperFramesHybrid: %v", err)
	}
	raw, _ := os.ReadFile(filepath.Join(HyperFramesDir(projDir), "index.html"))
	htmlStr := string(raw)
	if strings.Contains(htmlStr, "dropped") {
		t.Fatalf("expected note inside removed cut range to be skipped")
	}
	if !strings.Contains(htmlStr, `data-start="4.00"`) {
		t.Fatalf("expected note at 6.0s minus 2.0s cut to map to 4.00s:\n%s", htmlStr)
	}
}

func TestTrimOpCutsWordsKineticAndCommentGap(t *testing.T) {
	projDir := t.TempDir()
	srcDir := t.TempDir()
	rawDraft := filepath.Join(projDir, "cache", "v1_raw.mp4")
	_ = os.MkdirAll(filepath.Dir(rawDraft), 0o755)
	_ = os.WriteFile(rawDraft, []byte("RAW"), 0o644)

	versionsDir := filepath.Join(projDir, "versions")
	_ = os.MkdirAll(versionsDir, 0o755)
	specPath := filepath.Join(versionsDir, "v1.workflow.json")
	_ = os.WriteFile(specPath, []byte(`{"schema_version":1,"steps":[{"id":"prep","op":"trim","params":{"start":0.6,"end":30.0}}]}`), 0o644)

	// Transparent GIF (2x2 with alpha) so RemoveBG adds sf-cutout without spawning ffmpeg
	gifSrc := filepath.Join(srcDir, "sticker.gif")
	pal := color.Palette{color.RGBA{R: 0, G: 0, B: 0, A: 0}, color.RGBA{R: 255, G: 0, B: 0, A: 255}}
	gImg := image.NewPaletted(image.Rect(0, 0, 2, 2), pal)
	var gBuf bytes.Buffer
	_ = gif.Encode(&gBuf, gImg, nil)
	_ = os.WriteFile(gifSrc, gBuf.Bytes(), 0o644)

	p := Project{
		ID:            "p-kin",
		Format:        FormatShort,
		ActiveVersion: 1,
		Scenes: []Scene{{
			ID:    "s1",
			Title: "Main",
			Clips: []ClipItem{{ID: "c1", Label: "clip", DurationSec: 25.0}},
		}},
	}
	caps := map[string][]HFSyncCaption{
		"c1": {
			{
				StartSec:  1.6,
				EndSec:    3.6,
				Text:      "3 2 1",
				Effect:    "countdown",
				Placement: "lower-left",
			},
			{
				StartSec: 4.0,
				EndSec:   6.0,
				Text:     "AAAH!",
				Effect:   "scream_escalate",
			},
			{
				StartSec: 8.0,
				EndSec:   9.2,
				Text:     "This is a dense spoken line",
			},
		},
	}
	notes := []Note{
		{ID: "cm1", Kind: "comment", TimestampS: 8.1, Text: "bro hit one shot and retired"},
		{ID: "g1", Kind: "gif", TimestampS: 12.6, DurationSec: 1.5, AssetPath: gifSrc, RemoveBG: true},
	}

	if _, err := SyncHyperFramesHybrid(projDir, p, HFSyncOptions{
		DraftPath:      rawDraft,
		WorkflowPath:   specPath,
		Notes:          notes,
		CaptionsByClip: caps,
	}); err != nil {
		t.Fatalf("SyncHyperFramesHybrid: %v", err)
	}

	raw, _ := os.ReadFile(filepath.Join(HyperFramesDir(projDir), "index.html"))
	htmlStr := string(raw)
	for _, want := range []string{
		`data-start="1.00"`,        // 1.6 - 0.6 trim
		`sf-cap-lower-left`,        // dynamic lower placement
		`class="sf-word`,           // countdown word span (with yellow highlight)
		`class="sf-char"`,          // scream_escalate char span
		`immediateRender: false`,   // safe GSAP tween
		`data-duration="3.44"`,     // 1.4 + 0.34*6 = 3.44s comment reading duration
		`data-start="12.00"`,       // 12.6 - 0.6 trim
		`sf-cutout`,                // transparent GIF cutout class
	} {
		if !strings.Contains(htmlStr, want) {
			t.Fatalf("expected %q in index.html:\n%s", want, htmlStr)
		}
	}
}

func TestDetectAutoCaptionEffectAndRepeatScatter(t *testing.T) {
	if got := DetectAutoCaptionEffect("Theek hai, three, two, one, go."); got != "countdown" {
		t.Fatalf("expected countdown, got %q", got)
	}
	if got := DetectAutoCaptionEffect("Phantom! Phantom! Phantom! Phantom!"); got != "repeat_scatter" {
		t.Fatalf("expected repeat_scatter, got %q", got)
	}
	if got := DetectAutoCaptionEffect("AAAH! KAISE?!"); got != "scream_escalate" {
		t.Fatalf("expected scream_escalate, got %q", got)
	}
}

func TestSyncHyperFrames_CommentNoOverlapAndPalette(t *testing.T) {
	projDir := t.TempDir()
	rawDraft := filepath.Join(projDir, "raw.mp4")
	_ = os.WriteFile(rawDraft, []byte("fake"), 0o644)

	p := Project{
		ID:     "p2",
		Format: "9:16",
		Scenes: []Scene{{
			ID: "s1",
			Clips: []ClipItem{
				{ID: "c1", Label: "c1", DurationSec: 12},
			},
		}},
	}
	caps := map[string][]HFSyncCaption{
		"c1": {
			{
				StartSec: 0.5,
				EndSec:   3.0,
				Text:     "Phantom! Phantom! Phantom!",
				Effect:   "repeat_scatter",
			},
			{
				StartSec: 4.0,
				EndSec:   6.0,
				Text:     "Phantom! Phantom! Phantom!",
				Effect:   "standard",
			},
		},
	}
	notes := []Note{
		{ID: "cm1", Kind: "comment", TimestampS: 1.0, Text: "one two three four five"},
		{ID: "cm2", Kind: "comment", TimestampS: 1.5, Text: "second comment"},
	}

	if _, err := SyncHyperFramesHybrid(projDir, p, HFSyncOptions{
		DraftPath:      rawDraft,
		Notes:          notes,
		CaptionsByClip: caps,
	}); err != nil {
		t.Fatalf("SyncHyperFramesHybrid: %v", err)
	}

	raw, _ := os.ReadFile(filepath.Join(HyperFramesDir(projDir), "index.html"))
	htmlStr := string(raw)
	lower := strings.ToLower(htmlStr)

	if !strings.Contains(htmlStr, `sf-scatter-word`) || !strings.Contains(htmlStr, `immediateRender: false`) {
		t.Fatalf("expected repeat_scatter markup + safe GSAP in index.html")
	}
	if strings.Contains(htmlStr, `data-start="1.50"`) {
		t.Fatalf("expected overlapping comment at 1.50s to be shifted or dropped")
	}
	for _, hex := range []string{"#000000", "#ffffff", "#ffe14d"} {
		if !strings.Contains(lower, hex) {
			t.Fatalf("expected strict palette color %s in index.html", hex)
		}
	}
}

func TestSyncHyperFrames_ClampsToTrack0DurationAndWhiteBlackYellowPalette(t *testing.T) {
	projDir := t.TempDir()
	rawDraft := filepath.Join(projDir, "cache", "v1_raw.mp4")
	_ = os.MkdirAll(filepath.Dir(rawDraft), 0o755)
	_ = os.WriteFile(rawDraft, []byte("RAW38"), 0o644)

	// Inflated project durationSec=54.0 vs real Track 0 duration=38.5s
	p := Project{
		ID:            "p-clamp",
		Format:        FormatShort,
		ActiveVersion: 1,
		Scenes: []Scene{{
			ID: "s1",
			Clips: []ClipItem{
				{ID: "c1", Label: "c1", DurationSec: 54.0},
			},
		}},
	}
	caps := map[string][]HFSyncCaption{
		"c1": {
			{StartSec: 1.0, EndSec: 3.0, Text: "Hello world test", Effect: "standard"},
			{StartSec: 5.0, EndSec: 6.2, Text: "BOOM!", Effect: "slam"},
			{StartSec: 37.0, EndSec: 42.0, Text: "Trimmed tail line"},
			{StartSec: 48.0, EndSec: 50.0, Text: "Post-cut ghost line"},
		},
	}
	notes := []Note{
		{ID: "cm-past", Kind: "comment", TimestampS: 45.0, Text: "after cut end"},
	}

	if _, err := SyncHyperFramesHybrid(projDir, p, HFSyncOptions{
		DraftPath:         rawDraft,
		DraftVersion:      1,
		Track0DurationSec: 38.5,
		Notes:             notes,
		CaptionsByClip:    caps,
	}); err != nil {
		t.Fatalf("SyncHyperFramesHybrid: %v", err)
	}

	raw, _ := os.ReadFile(filepath.Join(HyperFramesDir(projDir), "index.html"))
	htmlStr := string(raw)

	if !strings.Contains(htmlStr, `id="root" data-composition-id="main" data-start="0" data-duration="38.50"`) {
		t.Fatalf("expected root data-duration=\"38.50\", got:\n%s", htmlStr)
	}
	if strings.Contains(htmlStr, `data-duration="54.00"`) {
		t.Fatalf("inflated 54.00s duration leaked into index.html")
	}
	if strings.Contains(htmlStr, "Post-cut ghost line") || strings.Contains(htmlStr, "after cut end") {
		t.Fatalf("expected post-38.5s caption and comment to be dropped")
	}
	// Standard captions emit word spans with active yellow karaoke + immediateRender: false
	if !strings.Contains(htmlStr, `id="cap-d-1-w-0" class="sf-word">Hello</span>`) || !strings.Contains(htmlStr, `color: "#ffe14d"`) {
		t.Fatalf("expected word spans + #ffe14d active highlight on standard caption")
	}
	// Solid yellow slam box removed
	if strings.Contains(htmlStr, `background: #ffe14d`) {
		t.Fatalf("expected solid yellow .sf-slam-pill background box to be removed")
	}
}

func TestSyncHyperFrames_RepeatScatterGSAPRotationAndCutMappedBGM(t *testing.T) {
	projDir := t.TempDir()
	rawDraft := filepath.Join(projDir, "cache", "v1_raw.mp4")
	_ = os.MkdirAll(filepath.Dir(rawDraft), 0o755)
	_ = os.WriteFile(rawDraft, []byte("RAW"), 0o644)

	bgmFile := filepath.Join(projDir, "bgm.mp3")
	_ = os.WriteFile(bgmFile, []byte("MP3"), 0o644)
	_ = os.WriteFile(filepath.Join(projDir, "bgm.json"), []byte(`{"enabled":true,"path":"`+strings.ReplaceAll(bgmFile, `\`, `\\`)+`","volumeDb":-18}`), 0o644)

	// Workflow trims first 5s out (trim start=5.0, end=20.0 -> output duration 15.0s).
	specPath := filepath.Join(projDir, "versions", "v1.workflow.json")
	_ = os.MkdirAll(filepath.Dir(specPath), 0o755)
	_ = os.WriteFile(specPath, []byte(`{"schema_version":1,"steps":[{"id":"t","op":"trim","params":{"start":5.0,"end":20.0}}]}`), 0o644)

	p := Project{
		ID:            "p-cut-bgm",
		Format:        FormatShort,
		ActiveVersion: 1,
		Scenes: []Scene{{
			ID:    "s1",
			Clips: []ClipItem{{ID: "c1", Label: "c1", DurationSec: 20.0}},
		}},
	}
	caps := map[string][]HFSyncCaption{
		"c1": {
			{StartSec: 6.0, EndSec: 8.5, Text: "Knife! Knife! Knife!", Effect: "repeat_scatter"},
		},
	}
	intels := []*ClipIntel{{
		ClipID: "c1",
		Segments: []IntelSegment{
			{StartSec: 8.0, EndSec: 12.0, Text: "Speech in original timeline at 8-12s shifts to 3-7s"},
		},
	}}

	if _, err := SyncHyperFramesHybrid(projDir, p, HFSyncOptions{
		DraftPath:         rawDraft,
		DraftVersion:      1,
		Track0DurationSec: 15.0,
		WorkflowPath:      specPath,
		CaptionsByClip:    caps,
		ClipIntels:        intels,
	}); err != nil {
		t.Fatalf("SyncHyperFramesHybrid: %v", err)
	}

	raw, _ := os.ReadFile(filepath.Join(HyperFramesDir(projDir), "index.html"))
	htmlStr := string(raw)

	// repeat_scatter uses GSAP rotation var instead of inline CSS transform: rotate(...) on scatter spans
	for _, line := range strings.Split(htmlStr, "\n") {
		if strings.Contains(line, `sf-scatter-word`) && strings.Contains(line, `transform: rotate(`) {
			t.Fatalf("repeat_scatter must not emit inline CSS transform: rotate( on scatter span: %s", line)
		}
	}
	if !strings.Contains(htmlStr, `rotation: -5`) {
		t.Fatalf("expected GSAP rotation var for repeat_scatter")
	}
	// Cut-mapped speech segment 8-12s -> 3-7s in Track 4 BGM ducking automation
	if !strings.Contains(htmlStr, `&#34;t&#34;:3`) && !strings.Contains(htmlStr, `"t":3`) {
		t.Fatalf("expected cut-mapped ducking timestamp t=3 in BGM automation:\n%s", htmlStr)
	}
}

func TestSyncHyperFrames_ScalePctLayoutAndPrivateLabelReason(t *testing.T) {
	projDir := t.TempDir()
	rawDraft := filepath.Join(projDir, "cache", "v1_raw.mp4")
	_ = os.MkdirAll(filepath.Dir(rawDraft), 0o755)
	_ = os.WriteFile(rawDraft, []byte("RAW"), 0o644)

	gifSrc := filepath.Join(projDir, "cat.gif")
	pal := color.Palette{color.RGBA{R: 0, G: 0, B: 0, A: 0}, color.RGBA{R: 255, G: 0, B: 0, A: 255}}
	gImg := image.NewPaletted(image.Rect(0, 0, 2, 2), pal)
	var gBuf bytes.Buffer
	_ = gif.Encode(&gBuf, gImg, nil)
	_ = os.WriteFile(gifSrc, gBuf.Bytes(), 0o644)

	p := Project{
		ID:            "p-scale",
		Format:        FormatShort,
		ActiveVersion: 1,
		Scenes: []Scene{{
			ID:    "s1",
			Clips: []ClipItem{{ID: "c1", Label: "c1", DurationSec: 15.0}},
		}},
	}
	notes := []Note{
		{
			ID:          "g1",
			Kind:        "gif",
			TimestampS:  2.0,
			DurationSec: 1.5,
			AssetPath:   gifSrc,
			Placement:   "top-left",
			ScalePct:    65,
			Label:       "PRIVATE_GIF_LABEL",
			Reason:      "PRIVATE_GIF_REASON",
		},
		{
			ID:          "cm1",
			Kind:        "comment",
			TimestampS:  2.0,
			DurationSec: 2.0,
			Label:       "PRIVATE_COMMENT_LABEL",
			Text:        "(actual *onscreen* text)",
			Reason:      "PRIVATE_COMMENT_REASON",
			ScalePct:    120,
			Effect:      "slam",
		},
	}

	if _, err := SyncHyperFramesHybrid(projDir, p, HFSyncOptions{
		DraftPath:         rawDraft,
		DraftVersion:      1,
		Track0DurationSec: 15.0,
		Notes:             notes,
	}); err != nil {
		t.Fatalf("SyncHyperFramesHybrid: %v", err)
	}

	raw, _ := os.ReadFile(filepath.Join(HyperFramesDir(projDir), "index.html"))
	htmlStr := string(raw)

	if !strings.Contains(htmlStr, `style="max-width: 22.1%; max-height: 18.2%;"`) {
		t.Fatalf("expected scaled 65%% GIF max-width/max-height inline style, got:\n%s", htmlStr)
	}
	if !strings.Contains(htmlStr, `style="font-size: 48.0px;`) {
		t.Fatalf("expected scaled 120%% comment font-size inline style, got:\n%s", htmlStr)
	}
	if !strings.Contains(htmlStr, `scale: 1.38`) {
		t.Fatalf("expected slam comment GSAP punch scale 1.38")
	}
	if strings.Contains(htmlStr, `sf-comment-upper-mid-left { top: 21%`) {
		t.Fatalf("expected upper-mid comment slots moved to top: 41%%")
	}
	if !strings.Contains(htmlStr, `sf-comment-upper-mid-left { top: 41%`) {
		t.Fatalf("expected top: 41%% on upper-mid comment slots")
	}
	for _, priv := range []string{"PRIVATE_GIF_LABEL", "PRIVATE_GIF_REASON", "PRIVATE_COMMENT_LABEL", "PRIVATE_COMMENT_REASON"} {
		if strings.Contains(htmlStr, priv) {
			t.Fatalf("private Blueprint %s must never render into HyperFrames HTML", priv)
		}
	}
}

func TestSyncHyperFrames_PreDraftTrimSubtract(t *testing.T) {
	projDir := t.TempDir()
	srcVid := filepath.Join(projDir, "clip.mp4")
	if err := os.WriteFile(srcVid, []byte("MP4"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := Project{
		ID:     "trim-predraft",
		Format: FormatShort,
		Scenes: []Scene{{
			ID: "scene-1",
			Clips: []ClipItem{{
				ID:           "c1",
				Label:        "Trimmed",
				SourcePath:   srcVid,
				TrimStartSec: 10.0,
				TrimEndSec:   16.0,
				DurationSec:  20.0,
			}},
		}},
	}
	caps := map[string][]HFSyncCaption{
		"c1": {
			{StartSec: 1.0, EndSec: 2.5, Text: "BEFORE_TRIM"},
			{StartSec: 11.2, EndSec: 13.4, Text: "INSIDE_TRIM", Words: []clips.WordTiming{{Word: "INSIDE_TRIM", StartSec: 11.2, EndSec: 13.4}}},
			{StartSec: 17.0, EndSec: 19.0, Text: "AFTER_TRIM"},
		},
	}
	if _, err := SyncHyperFramesClips(projDir, p, caps); err != nil {
		t.Fatalf("SyncHyperFramesClips: %v", err)
	}
	raw, _ := os.ReadFile(filepath.Join(HyperFramesDir(projDir), "index.html"))
	htmlStr := string(raw)
	if strings.Contains(htmlStr, "BEFORE_TRIM") || strings.Contains(htmlStr, "AFTER_TRIM") {
		t.Fatalf("expected out-of-trim captions excluded from pre-draft HTML:\n%s", htmlStr)
	}
	if !strings.Contains(htmlStr, "INSIDE_TRIM") || !strings.Contains(htmlStr, `data-start="1.20" data-duration="2.20"`) {
		t.Fatalf("expected c.TrimStartSec=10.0 subtracted -> data-start=\"1.20\" data-duration=\"2.20\":\n%s", htmlStr)
	}
}

func TestSyncHyperFramesHybrid_EditScopeLayerGatingAndUncutBypass(t *testing.T) {
	projDir := t.TempDir()
	srcVid := filepath.Join(projDir, "raw_long.mp4")
	rawCut := filepath.Join(projDir, "cache", "v1_raw.mp4")
	gifSrc := filepath.Join(projDir, "laugh.gif")
	sfxSrc := filepath.Join(projDir, "boom.mp3")
	bgmSrc := filepath.Join(projDir, "bg.mp3")
	for _, p := range []string{srcVid, rawCut, gifSrc, sfxSrc, bgmSrc} {
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte("MEDIA_BYTES"), 0o644)
	}

	// Simulate existing BGM & notes files on disk that must remain untouched when disabled in Scope.
	_ = os.WriteFile(filepath.Join(projDir, "bgm.json"), []byte(`{"path":"`+filepath.ToSlash(bgmSrc)+`","enabled":true,"volumeDb":-18}`), 0o644)

	sc := EditScope{Cuts: false, Captions: true, Comments: true, Memes: false, Zooms: false, SFX: false, BGM: false}
	p := Project{
		ID:            "p-scope-hf",
		Format:        FormatLongForm,
		ActiveVersion: 1,
		Scope:         &sc,
		Scenes: []Scene{{
			ID:    "scene-1",
			Clips: []ClipItem{{ID: "c1", Label: "Uncut Source", SourcePath: srcVid, DurationSec: 25.0}},
		}},
	}
	notes := []Note{
		{ID: "cm1", Kind: "comment", TimestampS: 3.0, DurationSec: 2.0, Text: "(kept *comment*)"},
		{ID: "g1", Kind: "gif", TimestampS: 5.0, DurationSec: 2.0, AssetPath: gifSrc, Placement: "top-right"},
		{ID: "z1", Kind: "zoom", TimestampS: 7.0, DurationSec: 1.5, ZoomScale: 1.25},
		{ID: "s1", Kind: "sfx", TimestampS: 9.0, DurationSec: 1.0, AssetPath: sfxSrc},
	}
	caps := map[string][]HFSyncCaption{
		"c1": {{StartSec: 1.0, EndSec: 3.0, Text: "Scoped Caption Line"}},
	}

	if _, err := SyncHyperFramesHybrid(projDir, p, HFSyncOptions{
		DraftPath:         rawCut, // Must be bypassed because Scope.Cuts=false!
		DraftVersion:      1,
		Track0DurationSec: 25.0,
		Notes:             notes,
		CaptionsByClip:    caps,
		BGM:               &BGMConfig{Path: bgmSrc, Enabled: true, VolumeDB: -18},
	}); err != nil {
		t.Fatalf("SyncHyperFramesHybrid: %v", err)
	}

	rawHTML, err := os.ReadFile(filepath.Join(HyperFramesDir(projDir), "index.html"))
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	htmlStr := string(rawHTML)

	if !strings.Contains(htmlStr, `data-sf-kind="clip"`) || strings.Contains(htmlStr, `draft_v1.mp4`) {
		t.Fatalf("expected Scope.Cuts=false to bypass stale raw draft and mount uncut clip:\n%s", htmlStr)
	}
	if !strings.Contains(htmlStr, "Scoped") || !strings.Contains(htmlStr, "Line") || !strings.Contains(htmlStr, `data-sf-kind="comment"`) {
		t.Fatalf("expected enabled Caption + Comment preserved:\n%s", htmlStr)
	}
	for _, forbidden := range []string{`data-sf-kind="gif"`, `data-sf-kind="sfx"`, `data-sf-kind="bgm"`, `tl.fromTo("#sf-camera"`} {
		if strings.Contains(htmlStr, forbidden) {
			t.Fatalf("expected disabled layer %q omitted from index.html:\n%s", forbidden, htmlStr)
		}
	}
	if bgmBytes, bErr := os.ReadFile(filepath.Join(projDir, "bgm.json")); bErr != nil || !strings.Contains(string(bgmBytes), `"enabled":true`) {
		t.Fatalf("expected bgm.json preserved untouched on disk, err=%v body=%s", bErr, string(bgmBytes))
	}
}

func TestHyperFrames_StaleWordsFallbackOverlappingCommentsAndPullComment(t *testing.T) {
	projDir := t.TempDir()
	srcVid := filepath.Join(projDir, "src.mp4")
	_ = os.WriteFile(srcVid, []byte("MP4"), 0o644)

	p := Project{
		ID:     "p-sync-fix",
		Format: FormatLongForm,
		Scenes: []Scene{{
			ID:    "s1",
			Clips: []ClipItem{{ID: "c1", Label: "Clip", SourcePath: srcVid, DurationSec: 30.0}},
		}},
	}
	notes := []Note{
		{ID: "cm1", Kind: "comment", Author: "user", TimestampS: 4.0, DurationSec: 2.5, Text: "First user comment"},
		{ID: "cm2", Kind: "comment", Author: "user", TimestampS: 4.2, DurationSec: 2.2, Text: "Second user *roast* comment"},
	}
	caps := map[string][]HFSyncCaption{
		"c1": {{
			StartSec: 1.0,
			EndSec:   3.0,
			Text:     "Abey maaro na Aniii!",
			Effect:   "standard",
			Words: []clips.WordTiming{
				{Word: "Abey", StartSec: 1.0, EndSec: 1.4},
				{Word: "maaro", StartSec: 1.4, EndSec: 1.9},
				{Word: "na", StartSec: 1.9, EndSec: 2.3},
				{Word: "Honey!", StartSec: 2.3, EndSec: 3.0},
			},
		}},
	}

	if _, err := SyncHyperFramesHybrid(projDir, p, HFSyncOptions{
		Track0DurationSec: 30.0,
		Notes:             notes,
		CaptionsByClip:    caps,
	}); err != nil {
		t.Fatalf("SyncHyperFramesHybrid: %v", err)
	}

	indexPath := filepath.Join(HyperFramesDir(projDir), "index.html")
	rawHTML, _ := os.ReadFile(indexPath)
	htmlStr := string(rawHTML)
	if !strings.Contains(htmlStr, "Aniii!") || strings.Contains(htmlStr, "Honey!") {
		t.Fatalf("expected stale Words[] resynced to 'Aniii!' in index.html:\n%s", htmlStr)
	}
	if !strings.Contains(htmlStr, "First user comment") || !strings.Contains(htmlStr, `Second user <span class="sf-comment-hl">roast</span> comment`) {
		t.Fatalf("expected both overlapping distinct user comments preserved in index.html:\n%s", htmlStr)
	}

	// Simulate editing comment cm2 inside HyperFrames Studio HTML and pulling back into notes.json.
	editedHTML := strings.Replace(htmlStr,
		`Second user <span class="sf-comment-hl">roast</span> comment`,
		`Edited <span class="sf-comment-hl">clutch</span> comment`, 1)
	_ = os.WriteFile(indexPath, []byte(editedHTML), 0o644)

	pulled, changed, err := PullHyperFramesNotes(projDir, notes)
	if err != nil {
		t.Fatalf("PullHyperFramesNotes: %v", err)
	}
	if changed < 1 || pulled[1].Text != "Edited *clutch* comment" {
		t.Fatalf("expected pulled comment 'Edited *clutch* comment' with changed>=1, got changed=%d text=%q", changed, pulled[1].Text)
	}
}
