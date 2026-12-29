package editor

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"short-flow/internal/clips"
	"strings"
	"testing"
	"time"
)

func TestChunkCaptionWordsSplitsLongSentencesAndLeadsStart(t *testing.T) {
	ln := SyncCaption{
		ID:       "line-024",
		StartSec: 76.00,
		EndSec:   82.00,
		Speaker:  "You",
		Text:     "We really should rotate mid right now before they flank us!",
		Words: []clips.WordTiming{
			{Word: "We", StartSec: 76.00, EndSec: 76.30},
			{Word: "really", StartSec: 76.30, EndSec: 76.70},
			{Word: "should", StartSec: 76.70, EndSec: 77.10},
			{Word: "rotate", StartSec: 77.10, EndSec: 77.50},
			{Word: "mid", StartSec: 77.50, EndSec: 77.90},
			{Word: "right", StartSec: 77.90, EndSec: 78.30},
			{Word: "now", StartSec: 78.30, EndSec: 78.70},
			{Word: "before", StartSec: 78.70, EndSec: 79.10},
			{Word: "they", StartSec: 79.10, EndSec: 79.50},
			{Word: "flank", StartSec: 79.50, EndSec: 79.90},
			{Word: "us!", StartSec: 79.90, EndSec: 80.50},
		},
	}

	chunks := ChunkCaptionWords(ln, 2, 4, 0.04)
	if len(chunks) != 3 {
		t.Fatalf("expected 3 chunks (4+4+3 words), got %d: %+v", len(chunks), chunks)
	}
	if chunks[0].StartSec != 75.96 {
		t.Fatalf("expected first chunk shifted earlier by -40ms -> 75.96, got %.3f", chunks[0].StartSec)
	}
	if chunks[0].Text != "We really should rotate" {
		t.Fatalf("unexpected chunk 0 text: %q", chunks[0].Text)
	}
	if chunks[2].Text != "they flank us!" || chunks[2].Tier != 2 {
		t.Fatalf("unexpected chunk 2: %+v", chunks[2])
	}
}

func TestCutsFromKeepRangesAndCutPlanMapping(t *testing.T) {
	keep := []TimeRange{
		{StartSec: 1.5, EndSec: 31.0},
		{StartSec: 37.5, EndSec: 120.0},
	}
	cuts := CutsFromKeepRanges(keep, 120.0)
	if len(cuts) != 2 {
		t.Fatalf("expected 2 removed intervals [0..1.5] and [31..37.5], got %+v", cuts)
	}
	if cuts[0].StartSec != 0 || cuts[0].EndSec != 1.5 || cuts[1].StartSec != 31.0 || cuts[1].EndSec != 37.5 {
		t.Fatalf("unexpected cuts: %+v", cuts)
	}

	if pt, ok := MapPointThroughCuts(34.0, cuts); ok {
		t.Fatalf("expected t=34.0 inside dead gap to map ok=false, got %.2f", pt)
	}
	if pt, ok := MapPointThroughCuts(40.0, cuts); !ok || pt != 32.0 {
		t.Fatalf("expected t=40.0 -> 32.0 after 8s total cuts, got %.3f (ok=%v)", pt, ok)
	}

	p := Project{
		KeepRanges: keep,
		Scenes: []Scene{{
			ID: "s1",
			Clips: []ClipItem{{
				ID:          "c1",
				SourcePath:  "video.mp4",
				DurationSec: 120.0,
			}},
		}},
	}
	segs, _, total := buildCutPlan(p, DriftCompileOptions{Scope: DefaultEditScope()})
	if len(segs) != 2 || total != 112.0 {
		t.Fatalf("expected 2 placed segments totaling 112.0s, got %d segs %.3fs", len(segs), total)
	}
}

func TestResolveDriftBinaryFromOverrideAndColorHelpers(t *testing.T) {
	dir := t.TempDir()
	fakeExe := filepath.Join(dir, "drift.exe")
	_ = os.WriteFile(fakeExe, []byte("MZ"), 0o644)

	got, src := ResolveDriftBinary(fakeExe)
	if filepath.Clean(got) != filepath.Clean(fakeExe) || src != "settings" {
		t.Fatalf("expected override binary (%q, settings), got (%q, %q)", fakeExe, got, src)
	}
	if c := toDriftColor("#FFE600", "#ffffffff"); c != "#ffffe600" {
		t.Fatalf("unexpected toDriftColor: %q", c)
	}
	if !isNearWhiteHex("f8fafc") || isNearWhiteHex("102030") {
		t.Fatalf("unexpected isNearWhiteHex behavior")
	}
}

func TestLiveCompileToDriftRealProject(t *testing.T) {
	if os.Getenv("SF_LIVE_DRIFT_TEST") != "1" {
		t.Skip("set SF_LIVE_DRIFT_TEST=1 to run live Drift compiler verification")
	}
	projDir := filepath.Join(os.Getenv("LOCALAPPDATA"), "short-flow", "editor_projects", "2026-12-27-2v2-6")
	rawProj, err := os.ReadFile(filepath.Join(projDir, "project.json"))
	if err != nil {
		t.Skipf("project 2v2-6 unavailable: %v", err)
	}
	bin, _ := ResolveDriftBinary("")
	if bin == "" {
		t.Skip("drift.exe not installed")
	}

	var proj Project
	if err := json.Unmarshal(rawProj, &proj); err != nil {
		t.Fatal(err)
	}
	var notes []Note
	if rawNotes, rErr := os.ReadFile(filepath.Join(projDir, "notes.json")); rErr == nil {
		_ = json.Unmarshal(rawNotes, &notes)
	}
	var bgm BGMConfig
	if rawBGM, rErr := os.ReadFile(filepath.Join(projDir, "bgm.json")); rErr == nil {
		_ = json.Unmarshal(rawBGM, &bgm)
	}
	capsByClip := map[string][]SyncCaption{}
	for _, sc := range proj.Scenes {
		for _, c := range sc.Clips {
			if rawCap, rErr := os.ReadFile(filepath.Join(projDir, "captions", c.ID+".json")); rErr == nil {
				var lines []clips.CaptionLine
				if json.Unmarshal(rawCap, &lines) == nil {
					for _, ln := range lines {
						capsByClip[c.ID] = append(capsByClip[c.ID], SyncCaption{
							ID: ln.ID, StartSec: ln.StartSec, EndSec: ln.EndSec,
							Text: ln.Text, Speaker: ln.Speaker, Words: ln.Words,
							Effect: ln.Effect, Placement: ln.Placement,
						})
					}
				}
			}
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	client, err := StartDriftMCP(ctx, bin, projDir)
	if err != nil {
		t.Fatalf("StartDriftMCP: %v", err)
	}
	defer client.Close()
	if _, err := client.Initialize(ctx); err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	outDrift := filepath.Join(t.TempDir(), "v1_verified.drift")
	err = CompileToDrift(ctx, client, DriftCompileOptions{
		Project:         proj,
		ProjectDir:      projDir,
		Version:         1,
		Scope:           proj.EffectiveScope(),
		Style:           DefaultChannelDNA(),
		Notes:           notes,
		CaptionsByClip:  capsByClip,
		BGM:             &bgm,
		OutputDriftPath: outDrift,
	})
	if err != nil {
		t.Fatalf("CompileToDrift failed: %v", err)
	}

	rawInspect, err := client.Inspect(ctx, true, true)
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	var doc struct {
		Dur    float64 `json:"dur"`
		Clips  int     `json:"clips"`
		Tracks []struct {
			Type  string `json:"type"`
			Clips int    `json:"clips"`
		} `json:"tracks"`
	}
	if err := json.Unmarshal(rawInspect, &doc); err != nil {
		t.Fatalf("unmarshal inspect: %v", err)
	}
	t.Logf("Verified Drift project: dur=%.2fs totalClips=%d tracks=%+v", doc.Dur, doc.Clips, doc.Tracks)
	hasVideoClip := false
	for _, tr := range doc.Tracks {
		if strings.EqualFold(tr.Type, "video") && tr.Clips > 0 {
			hasVideoClip = true
		}
	}
	if !hasVideoClip || doc.Dur < 10.0 {
		t.Fatalf("expected placed main video clip (>=10s), got dur=%.2f tracks=%+v", doc.Dur, doc.Tracks)
	}
}
