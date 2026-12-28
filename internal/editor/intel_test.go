package editor

import (
	"os"
	"path/filepath"
	"short-flow/internal/clips"
	"strings"
	"testing"
	"time"
)

func TestIntelCacheInvalidation(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "sample.mp4")
	if err := os.WriteFile(src, []byte("video-bytes-v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	sheet := filepath.Join(dir, "sheet.jpg")
	if err := os.WriteFile(sheet, []byte("jpg-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	key1, err := BuildCacheKey(src)
	if err != nil {
		t.Fatal(err)
	}
	cached := &ClipIntel{
		ClipID:   "clip-1",
		CacheKey: key1,
		ContactSheets: []ContactSheet{
			{Kind: "overview", Path: sheet, Cols: 4, Rows: 4},
		},
	}

	if !IsIntelCacheValid(cached, key1) {
		t.Fatalf("expected cache hit when key and sheet match")
	}

	// Missing sheet file invalidates cache
	missingKey := key1
	cachedMissingSheet := &ClipIntel{
		ClipID:        "clip-1",
		CacheKey:      key1,
		ContactSheets: []ContactSheet{{Kind: "overview", Path: filepath.Join(dir, "gone.jpg")}},
	}
	if IsIntelCacheValid(cachedMissingSheet, missingKey) {
		t.Fatalf("expected cache miss when contact sheet file is missing")
	}

	// Changed file size invalidates cache
	if err := os.WriteFile(src, []byte("video-bytes-v2-longer"), 0o644); err != nil {
		t.Fatal(err)
	}
	key2, err := BuildCacheKey(src)
	if err != nil {
		t.Fatal(err)
	}
	if IsIntelCacheValid(cached, key2) {
		t.Fatalf("expected cache miss when file size changes")
	}

	// Changed modTime invalidates cache
	key3 := key1
	key3.ModTimeUnix = key1.ModTimeUnix + 10
	if IsIntelCacheValid(cached, key3) {
		t.Fatalf("expected cache miss when modTime changes")
	}
}

func TestWhisperWordTimingsValidationAndFallback(t *testing.T) {
	raw := []byte(`{
		"transcription": [
			{
				"offsets": {"from": 1000, "to": 3000},
				"text": " Hello world",
				"tokens": [
					{"text": " Hello", "p": 0.9, "offsets": {"from": 1050, "to": 1800}},
					{"text": " world", "p": 0.95, "offsets": {"from": 1850, "to": 2900}}
				]
			},
			{
				"offsets": {"from": 4000, "to": 6000},
				"text": " Drifted words",
				"tokens": [
					{"text": " Drifted", "p": 0.8, "offsets": {"from": 500, "to": 900}},
					{"text": " words", "p": 0.8, "offsets": {"from": 9000, "to": 9500}}
				]
			},
			{
				"offsets": {"from": 7000, "to": 9000},
				"text": " Missing offsets",
				"tokens": [
					{"text": " Missing", "p": 0.85},
					{"text": " offsets", "p": 0.85}
				]
			}
		]
	}`)

	segs, err := clips.ParseWhisperDetailedJSON(raw)
	if err != nil {
		t.Fatalf("ParseWhisperDetailedJSON: %v", err)
	}
	if len(segs) != 3 {
		t.Fatalf("expected 3 segments, got %d", len(segs))
	}

	// Segment 0: valid token offsets preserved
	if len(segs[0].Words) != 2 || segs[0].Words[0].StartSec != 1.05 || segs[0].Words[1].EndSec != 2.9 {
		t.Fatalf("expected valid token offsets in seg 0, got %+v", segs[0].Words)
	}

	// Segment 1 & 2: drifted/missing offsets fall back cleanly inside [StartSec, EndSec]
	for idx := 1; idx <= 2; idx++ {
		seg := segs[idx]
		if len(seg.Words) != 2 {
			t.Fatalf("seg %d: expected 2 interpolated words, got %d", idx, len(seg.Words))
		}
		for _, w := range seg.Words {
			if w.StartSec < seg.StartSec || w.EndSec > seg.EndSec || w.EndSec <= w.StartSec {
				t.Fatalf("seg %d: word %+v out of parent bounds [%.2f, %.2f]", idx, w, seg.StartSec, seg.EndSec)
			}
		}
	}
}

func TestContactSheetMathAndCap(t *testing.T) {
	// Short 20s clip: 1 overview sheet, 16 tiles within [0, 20]
	shortPlans := PlanClipContactSheetWindows(20.0, []AudioPeak{{TimeSec: 10, RMSdB: -12}})
	if len(shortPlans) != 1 || shortPlans[0].Kind != "overview" {
		t.Fatalf("expected 1 overview sheet for 20s clip, got %+v", shortPlans)
	}
	tiles := ComputeSheetTileTimes(0, 20.0, 4, 4)
	if len(tiles) != 16 || tiles[0].TimeSec <= 0 || tiles[15].TimeSec >= 20.0 {
		t.Fatalf("unexpected tile math for 20s clip: %+v", tiles)
	}

	// Long 1800s clip with 6 peaks: capped at MaxContactSheetsPerClip (4)
	peaks := []AudioPeak{
		{TimeSec: 100, RMSdB: -8},
		{TimeSec: 300, RMSdB: -9},
		{TimeSec: 600, RMSdB: -10},
		{TimeSec: 900, RMSdB: -11},
		{TimeSec: 1200, RMSdB: -12},
		{TimeSec: 1500, RMSdB: -13},
	}
	longPlans := PlanClipContactSheetWindows(1800.0, peaks)
	if len(longPlans) != MaxContactSheetsPerClip {
		t.Fatalf("expected %d sheets max for 1800s clip, got %d", MaxContactSheetsPerClip, len(longPlans))
	}
	for _, p := range longPlans {
		if p.StartSec < 0 || p.EndSec > 1800.0 || p.EndSec <= p.StartSec {
			t.Fatalf("invalid window plan: %+v", p)
		}
	}
}

func TestLegacyProjectBackwardsCompatibility(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, filepath.Join(dir, "skill"))
	projDir := svc.ProjectDir("legacy-proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	legacyJSON := `{
  "id": "legacy-proj",
  "title": "Legacy",
  "slug": "legacy",
  "format": "9:16",
  "brief": "old project",
  "scenes": [
    {
      "id": "scene-1",
      "title": "Main",
      "clips": [
        {
          "id": "clip-1",
          "sourcePath": "C:\\videos\\old.mp4",
          "sourceOrigin": "local",
          "label": "old",
          "trimStartSec": 0,
          "trimEndSec": 0,
          "durationSec": 12.5,
          "transcript": "hello",
          "framingPreset": "center_crop"
        }
      ]
    }
  ],
  "createdAt": "2026-01-01T00:00:00Z",
  "updatedAt": "2026-01-01T00:00:00Z"
}`
	if err := os.WriteFile(filepath.Join(projDir, "project.json"), []byte(legacyJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := svc.LoadProject("legacy-proj")
	if err != nil {
		t.Fatalf("LoadProject failed on legacy schema: %v", err)
	}
	if len(loaded.Scenes) != 1 || len(loaded.Scenes[0].Clips) != 1 {
		t.Fatalf("unexpected scenes/clips: %+v", loaded.Scenes)
	}
	c := loaded.Scenes[0].Clips[0]
	if c.Width != 0 || c.IntelStatus != "" || c.DurationSec != 12.5 {
		t.Fatalf("unexpected legacy clip fields: %+v", c)
	}
	_ = time.Now()
}

func TestFormatIntelDigestMusicalPacingProfile(t *testing.T) {
	projDir := t.TempDir()
	clip := ClipItem{ID: "c-pace", DurationSec: 20.0}
	intel := &ClipIntel{
		ClipID:      "c-pace",
		Width:       1080,
		Height:      1920,
		FPS:         30,
		DurationSec: 20.0,
		HasAudio:    true,
		SceneCuts:   []float64{1, 3, 5, 7, 9, 11},
		Segments:    []IntelSegment{{StartSec: 0, EndSec: 15, Text: "mostly talking"}},
	}
	got := FormatIntelDigest(clip, intel, projDir)
	for _, want := range []string{
		"musical_pacing_profile:",
		"speechDensityPct=75%",
		"suggestedBPMRange=120-145 BPM",
		"sparse/ambient instrumentation recommended",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in FormatIntelDigest:\n%s", want, got)
		}
	}
}

func TestApplyIntelWhisperDraft_RejectsHallucinationAndNoClobber(t *testing.T) {
	dir := t.TempDir()
	capPath := filepath.Join(dir, "captions", "c1.json")

	// 1) Hallucinated Whisper segments must not create captions/<clipId>.json
	hallucinated := make([]clips.WhisperSegment, 5)
	for i := range hallucinated {
		hallucinated[i] = clips.WhisperSegment{
			CaptionLine: clips.CaptionLine{
				ID:       "line-001",
				StartSec: float64(i) * 1.5,
				EndSec:   float64(i)*1.5 + 1.2,
				Text:     "Thank you for watching.",
			},
		}
	}
	gotLines, gotSegs := ApplyIntelWhisperDraft(capPath, false, hallucinated, nil, 10.0)
	if len(gotLines) != 0 || len(gotSegs) != 0 {
		t.Fatalf("expected hallucinated Whisper draft discarded, got %d lines", len(gotLines))
	}
	if _, err := os.Stat(capPath); !os.IsNotExist(err) {
		t.Fatalf("expected hallucinated draft not written to %s", capPath)
	}

	// 2) Clean draft snaps opening silence drift and writes captions/<clipId>.json if absent
	cleanSegs := []clips.WhisperSegment{
		{CaptionLine: clips.CaptionLine{ID: "line-001", StartSec: 0.35, EndSec: 1.50, Text: "Arrey headshot"}},
		{CaptionLine: clips.CaptionLine{ID: "line-002", StartSec: 1.60, EndSec: 2.70, Text: "dekh bhai"}},
	}
	silences := []TimeRange{{StartSec: 0, EndSec: 1.30, DurationSec: 1.30}}
	gotLines, _ = ApplyIntelWhisperDraft(capPath, false, cleanSegs, silences, 5.0)
	if len(gotLines) != 2 || gotLines[0].StartSec < 1.30 {
		t.Fatalf("expected snapped opening line >= 1.30s, got %+v", gotLines)
	}

	// 3) Existing non-empty user/AI captions must NOT be overwritten when force==false
	_ = os.WriteFile(capPath, []byte(`[{"id":"line-001","startSec":1.4,"endSec":2.9,"speaker":"You","text":"MANUAL_KEEP"}]`), 0o644)
	ApplyIntelWhisperDraft(capPath, false, cleanSegs, silences, 5.0)
	raw, err := os.ReadFile(capPath)
	if err != nil || !strings.Contains(string(raw), "MANUAL_KEEP") {
		t.Fatalf("expected existing captions preserved when force==false, got %s (err=%v)", string(raw), err)
	}
}

func TestAnalyzeClipIntel_LongClipSkipsAutoWhisperAndDownscalesSceneCuts(t *testing.T) {
	if !ShouldAutoRunIntelWhisper(90.0) {
		t.Fatalf("expected <=180s clip to allow auto-Whisper")
	}
	if ShouldAutoRunIntelWhisper(625.7) {
		t.Fatalf("expected >180s long clip to skip background auto-Whisper")
	}
	if f := buildSceneCutsFilter(625.7); !strings.Contains(f, "fps=1,scale=320:-1") {
		t.Fatalf("expected downscaled 1fps filter for >120s clip, got %q", f)
	}
	if f := buildSceneCutsFilter(45.0); !strings.Contains(f, "fps=2,scale=320:-1") {
		t.Fatalf("expected downscaled 2fps filter for short clip, got %q", f)
	}
}
