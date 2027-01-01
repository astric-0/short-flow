package editor

import (
	"context"
	"math"
	"os/exec"
	"path/filepath"
	"short-flow/internal/clips"
	"strings"
	"testing"
	"time"
)

func TestPullDriftEditsFromInspect_UsesItemsDurationAndTextContent(t *testing.T) {
	raw := []byte(`{
		"w": 1080,
		"h": 1920,
		"fps": 60,
		"clips": 2,
		"tracks": [
			{
				"i": 0,
				"type": "text",
				"clips": 1,
				"items": [
					{
						"id": "t1",
						"kind": "text",
						"label": "sf_comment:n1",
						"start": 4.25,
						"duration": 3.1,
						"textContent": "Edited roast comment"
					}
				]
			},
			{
				"i": 1,
				"type": "video",
				"clips": 1,
				"items": [
					{
						"id": "v1",
						"kind": "video",
						"label": "sf_clip:c1:0",
						"path": "C:/Videos/clip1.mp4",
						"start": 0,
						"duration": 10
					}
				]
			}
		]
	}`)

	doc, err := ParseDriftInspect(raw)
	if err != nil {
		t.Fatalf("ParseDriftInspect: %v", err)
	}
	existing := []Note{
		{ID: "n1", Kind: "comment", Text: "Old *comment*", TimestampS: 2.0, DurationSec: 2.0},
		{ID: "n2", Kind: "comment", Text: "Unchanged", TimestampS: 8.0, DurationSec: 2.0},
	}
	merged, updated := PullDriftEditsFromInspect(doc, existing)
	if updated != 1 {
		t.Fatalf("expected 1 updated note, got %d", updated)
	}
	if merged[0].Text != "Edited roast comment" || merged[0].TimestampS != 4.25 || merged[0].DurationSec != 3.1 {
		t.Fatalf("unexpected merged note: %+v", merged[0])
	}
	if merged[1].Text != "Unchanged" {
		t.Fatalf("unrelated note modified: %+v", merged[1])
	}
}

func TestHydrateFromDriftInspect_FormatAndClips(t *testing.T) {
	raw := []byte(`{
		"w": 1080,
		"h": 1920,
		"fps": 60,
		"tracks": [
			{
				"i": 0,
				"type": "video",
				"clips": 1,
				"items": [
					{
						"id": "ov1",
						"kind": "video",
						"label": "sf_note:m1",
						"path": "C:/Memes/boom.gif",
						"start": 2.0,
						"duration": 1.5
					}
				]
			},
			{
				"i": 1,
				"type": "video",
				"clips": 2,
				"items": [
					{
						"id": "c2",
						"kind": "video",
						"name": "part2.mp4",
						"path": "C:/Clips/part2.mp4",
						"start": 10.0,
						"duration": 8.0,
						"inPoint": 1.0,
						"outPoint": 9.0,
						"sourceDuration": 15.0,
						"sourceWidth": 1920,
						"sourceHeight": 1080
					},
					{
						"id": "c1",
						"kind": "video",
						"label": "sf_clip:clip-a:0",
						"name": "part1.mp4",
						"path": "C:/Clips/part1.mp4",
						"start": 0.0,
						"duration": 10.0,
						"inPoint": 0.0,
						"outPoint": 10.0,
						"sourceDuration": 10.0,
						"sourceWidth": 1920,
						"sourceHeight": 1080
					}
				]
			}
		]
	}`)

	doc, err := ParseDriftInspect(raw)
	if err != nil {
		t.Fatal(err)
	}
	fmtMode, clipsOut := HydrateFromDriftInspect(doc)
	if fmtMode != FormatShort {
		t.Fatalf("expected FormatShort (9:16), got %q", fmtMode)
	}
	if len(clipsOut) != 2 {
		t.Fatalf("expected 2 source clips (excluding sf_note gif overlay), got %d: %+v", len(clipsOut), clipsOut)
	}
	if clipsOut[0].ID != "clip-a" || clipsOut[0].TrimEndSec != 0 {
		t.Fatalf("expected full-length first clip with ID clip-a and TrimEndSec=0, got %+v", clipsOut[0])
	}
	if clipsOut[1].Label != "part2.mp4" || clipsOut[1].TrimStartSec != 1.0 || clipsOut[1].TrimEndSec != 9.0 || clipsOut[1].DurationSec != 15.0 {
		t.Fatalf("unexpected second hydrated clip: %+v", clipsOut[1])
	}
}

func TestResolveBGMSegmentsAndBuildOps_MultiActAndStartOffset(t *testing.T) {
	bgm := &BGMConfig{
		Enabled: true,
		VolumeDB: -16,
		Segments: []BGMSegment{
			{StartSec: 30, EndSec: 60, Path: "C:/bgm/act2.mp3", VolumeDB: -14, StartOffsetSec: 5.5},
			{StartSec: 0, EndSec: 32, Path: "C:/bgm/act1.mp3", VolumeDB: -18, StartOffsetSec: 2.0},
		},
	}
	segs := ResolveBGMSegments(bgm, 50.0)
	if len(segs) != 2 {
		t.Fatalf("expected 2 resolved BGM segments, got %d", len(segs))
	}
	if segs[0].StartSec != 0 || segs[0].EndSec != 32 {
		t.Fatalf("unexpected seg 0 bounds: %+v", segs[0])
	}
	// Segment 1 clamped to start after seg 0 and end at totalDur=50
	if segs[1].StartSec != 32 || segs[1].EndSec != 50 {
		t.Fatalf("unexpected seg 1 bounds: %+v", segs[1])
	}

	ops := buildBGMTrackOps(bgm, 50.0, nil, nil, DefaultChannelDNA(), 1, func(p string) importedAsset {
		return importedAsset{ID: "asset-" + p, Kind: "audio", Dur: 120.0}
	})
	trimCount := 0
	placeCount := 0
	for _, op := range ops {
		if op.Tool == "place_clip" {
			placeCount++
		}
		if op.Tool == "set_trim" {
			trimCount++
		}
	}
	if placeCount != 2 || trimCount != 2 {
		t.Fatalf("expected 2 placed BGM clips and 2 set_trim ops, got place=%d trim=%d", placeCount, trimCount)
	}
}

func TestBuildCutPlanMultiClipKeepRangesAndCaptionShift(t *testing.T) {
	p := Project{
		KeepRanges: []TimeRange{
			{StartSec: 1.0, EndSec: 8.0},
			{StartSec: 12.0, EndSec: 20.0},
		},
		Scenes: []Scene{{
			ID: "s1",
			Clips: []ClipItem{
				{ID: "c1", SourcePath: "c1.mp4", DurationSec: 10.0},
				{ID: "c2", SourcePath: "c2.mp4", DurationSec: 12.0},
			},
		}},
	}
	segs, cuts, total := buildCutPlan(p, DriftCompileOptions{Scope: DefaultEditScope()})
	if len(segs) != 2 || total != 15.0 {
		t.Fatalf("expected 2 segments totaling 15.0s, got %d segs %.3fs", len(segs), total)
	}
	if segs[0].clip.ID != "c1" || segs[0].srcStart != 1.0 || segs[0].srcEnd != 8.0 || segs[0].tlStart != 0 || segs[0].tlEnd != 7.0 {
		t.Fatalf("unexpected seg 0: %+v", segs[0])
	}
	if segs[1].clip.ID != "c2" || segs[1].srcStart != 2.0 || segs[1].srcEnd != 10.0 || segs[1].tlStart != 7.0 || segs[1].tlEnd != 15.0 {
		t.Fatalf("unexpected seg 1: %+v", segs[1])
	}

	// Clip 2 caption at clip-local [4.0, 6.0] -> seq [14.0, 16.0] -> after cuts [9.0, 11.0]
	shifted := ShiftCaptionsToTimeline([]SyncCaption{{ID: "l1", StartSec: 4.0, EndSec: 6.0, Text: "Nice shot"}}, 10.0, 0.0, 12.0)
	mapped := MapCaptionsToAppliedCuts(shifted, cuts)
	if len(mapped) != 1 || mapped[0].StartSec != 9.0 || mapped[0].EndSec != 11.0 {
		t.Fatalf("unexpected mapped multi-clip caption: %+v", mapped)
	}
}

func TestBuildMainCaptionOps_StaticBaselineAndWhisperCountdown(t *testing.T) {
	items := []mainCapItem{
		{clipID: "c1", chunk: CaptionChunk{LineID: "l1", StartSec: 0.5, EndSec: 2.0, Text: "Normal speech line", Speaker: "You"}},
		{clipID: "c1", chunk: CaptionChunk{LineID: "l2", StartSec: 2.5, EndSec: 4.0, Text: "keep it quiet", Speaker: "You", Effect: "whisper"}},
		{clipID: "c1", chunk: CaptionChunk{LineID: "l3", StartSec: 4.5, EndSec: 5.5, Text: "3 2 1", Speaker: "You", Effect: "countdown"}},
	}
	ops := buildMainCaptionOps(items, nil, DefaultChannelDNA(), 1080, 1920)
	for _, op := range ops {
		if op.Tool == "set_text_animation" {
			preset, _ := op.Args["preset"].(string)
			if preset == "pop" || preset == "jitter" || preset == "stamp" {
				t.Fatalf("unexpected popup/jitter animation %q in clean caption ops: %+v", preset, op)
			}
		}
		if op.Tool == "add_text" {
			preset, _ := op.Args["preset"].(string)
			if preset == "karaoke-pop" {
				t.Fatalf("unexpected karaoke-pop preset on caption: %+v", op)
			}
		}
	}
}

func TestLiveDriftRoundTrip_CompileInspectHydrateAndPull(t *testing.T) {
	bin, _ := ResolveDriftBinary("")
	if bin == "" {
		t.Skip("drift.exe not installed")
	}
	ffmpegBin, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not on PATH")
	}

	tmp := t.TempDir()
	c1Path := filepath.Join(tmp, "clip1.mp4")
	c2Path := filepath.Join(tmp, "clip2.mp4")
	bgm1Path := filepath.Join(tmp, "bgm1.wav")
	bgm2Path := filepath.Join(tmp, "bgm2.wav")

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	for _, args := range [][]string{
		{"-y", "-f", "lavfi", "-i", "color=c=navy:s=640x360:d=4", "-f", "lavfi", "-i", "sine=frequency=440:duration=4", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", c1Path},
		{"-y", "-f", "lavfi", "-i", "color=c=maroon:s=640x360:d=4", "-f", "lavfi", "-i", "sine=frequency=550:duration=4", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", c2Path},
		{"-y", "-f", "lavfi", "-i", "sine=frequency=220:duration=6", bgm1Path},
		{"-y", "-f", "lavfi", "-i", "sine=frequency=330:duration=6", bgm2Path},
	} {
		if out, rErr := exec.CommandContext(ctx, ffmpegBin, args...).CombinedOutput(); rErr != nil {
			t.Fatalf("ffmpeg fixture failed: %v (%s)", rErr, string(out))
		}
	}

	client, err := StartDriftMCP(ctx, bin, tmp)
	if err != nil {
		t.Fatalf("StartDriftMCP: %v", err)
	}
	defer client.Close()
	if _, err := client.Initialize(ctx); err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	driftOut := filepath.Join(tmp, "versions", "v1.drift")
	proj := Project{
		ID:     "test-roundtrip",
		Title:  "RoundTrip",
		Format: FormatShort,
		KeepRanges: []TimeRange{
			{StartSec: 0.5, EndSec: 3.5}, // 3.0s from clip1
			{StartSec: 4.5, EndSec: 7.5}, // 3.0s from clip2 -> total 6.0s
		},
		Scenes: []Scene{{
			ID: "scene-1",
			Clips: []ClipItem{
				{ID: "c1", SourcePath: c1Path, Label: "clip1", DurationSec: 4.0},
				{ID: "c2", SourcePath: c2Path, Label: "clip2", DurationSec: 4.0},
			},
		}},
	}
	notes := []Note{
		{ID: "n1", Kind: "comment", TimestampS: 1.5, DurationSec: 1.8, Text: "Great *play*"},
	}
	bgm := &BGMConfig{
		Enabled: true,
		Segments: []BGMSegment{
			{StartSec: 0, EndSec: 3.0, Path: bgm1Path, VolumeDB: -16, StartOffsetSec: 1.0},
			{StartSec: 3.0, EndSec: 6.0, Path: bgm2Path, VolumeDB: -14, StartOffsetSec: 0.5},
		},
	}
	caps := map[string][]SyncCaption{
		"c1": {
			{ID: "l1", StartSec: 0.8, EndSec: 2.0, Text: "Normal line", Speaker: "You"},
			{ID: "l2", StartSec: 2.2, EndSec: 3.2, Text: "quiet call", Speaker: "You", Effect: "whisper"},
		},
		"c2": {
			{ID: "l3", StartSec: 1.0, EndSec: 2.5, Text: "3 2 1", Speaker: "You", Effect: "countdown", Words: []clips.WordTiming{{Word: "3", StartSec: 1.0, EndSec: 1.4}, {Word: "2", StartSec: 1.4, EndSec: 1.8}, {Word: "1", StartSec: 1.8, EndSec: 2.4}}},
			{ID: "l4", StartSec: 2.6, EndSec: 3.6, Text: "WAIT.\nWHAT?!", Speaker: "You", Multiline: true, Emotion: "shock", Expression: &clips.CaptionExpression{FontFamily: "Anton", TextCase: "upper", PixelSize: 80, Color: "#FFE14D", ShadowStyle: "comic_hard", HighlightPill: true, HighlightColor: "#E11D48", Rotation: -4.0, ScalePeak: 1.12, Multiline: true}},
		},
	}

	err = CompileToDrift(ctx, client, DriftCompileOptions{
		Project:         proj,
		ProjectDir:      tmp,
		Version:         1,
		Scope:           DefaultEditScope(),
		Style:           DefaultChannelDNA(),
		Notes:           notes,
		CaptionsByClip:  caps,
		BGM:             bgm,
		Width:           1080,
		Height:          1920,
		FPS:             30,
		OutputDriftPath: driftOut,
	})
	if err != nil {
		t.Fatalf("CompileToDrift live failed: %v", err)
	}
	client.Close()

	// Inspect & Hydrate from saved .drift
	doc, err := InspectDriftProject(ctx, bin, driftOut)
	if err != nil {
		t.Fatalf("InspectDriftProject: %v", err)
	}
	fmtMode, hydrated := HydrateFromDriftInspect(doc)
	if fmtMode != FormatShort {
		t.Fatalf("expected hydrated FormatShort, got %q", fmtMode)
	}
	if len(hydrated) != 2 {
		t.Fatalf("expected 2 hydrated video clips, got %d (%+v)", len(hydrated), hydrated)
	}

	// Verify multi-act BGM segments + StartOffsetSec trims and clean whisper/countdown text items in Drift inspect output.
	var bgmItems []DriftInspectItem
	var capItems []DriftInspectItem
	for _, tr := range doc.Tracks {
		for _, it := range tr.Items {
			if strings.EqualFold(tr.Type, "audio") {
				bgmItems = append(bgmItems, it)
			}
			if strings.HasPrefix(it.Label, "sf_cap:") {
				capItems = append(capItems, it)
			}
		}
	}
	if len(bgmItems) != 2 {
		t.Fatalf("expected 2 multi-act BGM audio items, got %d (%+v)", len(bgmItems), bgmItems)
	}
	if math.Abs(bgmItems[0].InPoint-1.0) > 0.05 || math.Abs(bgmItems[0].Duration-3.0) > 0.05 ||
		math.Abs(bgmItems[1].InPoint-0.5) > 0.05 || math.Abs(bgmItems[1].Duration-3.0) > 0.05 {
		t.Fatalf("unexpected BGM StartOffsetSec/duration values: %+v", bgmItems)
	}
	foundWhisper, foundCountdown, foundExpressive := false, false, false
	for _, ci := range capItems {
		if ci.TextContent == "quiet call" {
			foundWhisper = true
		}
		if ci.TextContent == "3 2 1" {
			foundCountdown = true
		}
		if strings.Contains(ci.TextContent, "WAIT.") {
			foundExpressive = true
		}
	}
	if !foundWhisper || !foundCountdown || !foundExpressive {
		t.Fatalf("expected whisper, countdown, and expressive multiline captions in Drift tracks, got %+v", capItems)
	}

	// Pull comment edits back (simulate changed text in existingNotes -> should detect diff & pull)
	staleNotes := []Note{{ID: "n1", Kind: "comment", TimestampS: 0.5, DurationSec: 1.0, Text: "Before drift edit"}}
	merged, updated, err := PullDriftEdits(ctx, bin, driftOut, staleNotes)
	if err != nil {
		t.Fatalf("PullDriftEdits: %v", err)
	}
	if updated != 1 || merged[0].Text != "Great play" {
		t.Fatalf("expected 1 pulled note 'Great play', got updated=%d merged=%+v", updated, merged)
	}
}

func TestBuildTeammateCaptionOps_StaysWithinCanvasMargins(t *testing.T) {
	items := []tmCapItem{
		{speaker: "TM1", chunk: CaptionChunk{LineID: "t1", StartSec: 0.5, EndSec: 2.0, Text: "Watch flank"}},
		{speaker: "TM2", chunk: CaptionChunk{LineID: "t2", StartSec: 2.2, EndSec: 3.5, Text: "I got mid"}},
	}
	for _, dims := range [][2]int{{1920, 1080}, {1080, 1920}} {
		w, h := dims[0], dims[1]
		ops := buildTeammateCaptionOps(items, nil, DefaultChannelDNA(), w, h)
		var found int
		for _, op := range ops {
			if op.Tool != "set_transform" {
				continue
			}
			px, _ := op.Args["positionX"].(float64)
			boxX := px - float64(w)/2.0
			boxRight := px + float64(w)/2.0
			if found == 0 && (boxX < 0 || boxX > float64(w)*0.25) {
				t.Fatalf("TM1 left box out of safe left margin for %dx%d: posX=%.1f boxX=%.1f", w, h, px, boxX)
			}
			if found == 1 && (boxRight > float64(w) || boxRight < float64(w)*0.75) {
				t.Fatalf("TM2 right box out of safe right margin for %dx%d: posX=%.1f boxRight=%.1f", w, h, px, boxRight)
			}
			found++
		}
		if found != 2 {
			t.Fatalf("expected 2 teammate transforms, got %d", found)
		}
	}
}
