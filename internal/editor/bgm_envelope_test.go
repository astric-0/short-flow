package editor

import (
	"fmt"
	"math"
	"testing"
)

func TestBuildBGMEnvelopeCoalesceCutoutAndCap(t *testing.T) {
	intel := &ClipIntel{
		DurationSec: 30.0,
		Segments: []IntelSegment{
			{StartSec: 1.0, EndSec: 3.0, Text: "hi"},
			{StartSec: 3.4, EndSec: 6.0, Text: "there"}, // 0.4s gap (< 0.8s) -> coalesced
			{StartSec: 10.0, EndSec: 12.0, Text: "later"},
		},
	}
	notes := []Note{
		{ID: "c1", Kind: "cutaway", Placement: "full", TimestampS: 14.0, DurationSec: 2.0},
		{ID: "p1", Kind: "cut_bgm", TimestampS: 20.0, DurationSec: 1.5, Text: "punchline drop"},
	}

	pts := BuildBGMEnvelope(0, 30.0, intel, notes, -8.0, true, true)
	if len(pts) == 0 {
		t.Fatalf("expected non-empty automation points")
	}
	hasDuck := false
	hasZero := false
	for _, pt := range pts {
		if math.Abs(pt.V-0.398) < 0.02 {
			hasDuck = true
		}
		if pt.V == 0.0 {
			hasZero = true
		}
	}
	if !hasDuck {
		t.Fatalf("expected ~0.398 speech duck point, got %+v", pts)
	}
	if !hasZero {
		t.Fatalf("expected 0.0 cutout point for cutaway/punchline, got %+v", pts)
	}

	// Synthetic 30-minute video with 1,000 speech segments must stay <= 400 points
	var denseSegs []IntelSegment
	for i := 0; i < 1000; i++ {
		s := float64(i) * 1.8
		denseSegs = append(denseSegs, IntelSegment{
			StartSec: s,
			EndSec:   s + 0.9,
			Text:     fmt.Sprintf("seg-%d", i),
		})
	}
	densePts := BuildBGMEnvelope(0, 1800.0, &ClipIntel{DurationSec: 1800.0, Segments: denseSegs}, nil, -8.0, true, true)
	if len(densePts) == 0 || len(densePts) > 400 {
		t.Fatalf("expected 1..400 automation points for 30m video, got %d", len(densePts))
	}
}

func TestPlanBGMTiles(t *testing.T) {
	tiles := PlanBGMTiles(0, 180.0, 65.0, 5.0) // usable = 60s
	if len(tiles) < 3 {
		t.Fatalf("expected >= 3 tiles for 180s act with 60s usable track, got %d (%+v)", len(tiles), tiles)
	}
	if tiles[0].MediaStartSec != 5.0 {
		t.Fatalf("expected tile 0 MediaStartSec=5.0, got %v", tiles[0].MediaStartSec)
	}
	if tiles[1].FadeInSec != 1.5 {
		t.Fatalf("expected tile 1 FadeInSec=1.5 crossfade, got %v", tiles[1].FadeInSec)
	}
	last := tiles[len(tiles)-1]
	if last.FadeOutSec != 1.2 {
		t.Fatalf("expected final tile FadeOutSec=1.2 outro fade, got %v", last.FadeOutSec)
	}
}
