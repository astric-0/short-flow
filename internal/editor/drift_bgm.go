package editor

import (
	"math"
	"path/filepath"
	"sort"
	"strings"
)

// ResolveBGMSegments normalizes single-track or multi-act BGM configuration onto [0, totalDur].
func ResolveBGMSegments(bgm *BGMConfig, totalDur float64) []BGMSegment {
	if bgm == nil || !bgm.Enabled || totalDur <= 0.1 {
		return nil
	}
	if len(bgm.Segments) == 0 {
		if strings.TrimSpace(bgm.Path) == "" {
			return nil
		}
		return []BGMSegment{{
			StartSec:       0,
			EndSec:         round3(totalDur),
			Path:           bgm.Path,
			Name:           bgm.Name,
			VolumeDB:       bgm.VolumeDB,
			StartOffsetSec: bgm.StartOffsetSec,
		}}
	}

	sorted := make([]BGMSegment, len(bgm.Segments))
	copy(sorted, bgm.Segments)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].StartSec < sorted[j].StartSec })

	out := make([]BGMSegment, 0, len(sorted))
	prevEnd := 0.0
	for _, seg := range sorted {
		if strings.TrimSpace(seg.Path) == "" {
			continue
		}
		s := math.Max(prevEnd, math.Max(0, seg.StartSec))
		e := seg.EndSec
		if e <= 0 || e > totalDur {
			e = totalDur
		}
		if e-s < 0.25 {
			continue
		}
		if seg.VolumeDB == 0 && bgm.VolumeDB != 0 {
			seg.VolumeDB = bgm.VolumeDB
		}
		if seg.StartOffsetSec <= 0 && bgm.StartOffsetSec > 0 && bgm.Path != "" &&
			strings.EqualFold(filepath.Clean(seg.Path), filepath.Clean(bgm.Path)) {
			seg.StartOffsetSec = bgm.StartOffsetSec
		}
		seg.StartSec = round3(s)
		seg.EndSec = round3(e)
		prevEnd = seg.EndSec
		out = append(out, seg)
	}
	return out
}

func buildBGMTrackOps(
	bgm *BGMConfig,
	totalDur float64,
	appliedCuts []TimeRange,
	notes []Note,
	style StyleProfile,
	overTrack int,
	lookupAsset func(string) importedAsset,
) []DriftOp {
	segments := ResolveBGMSegments(bgm, totalDur)
	if len(segments) == 0 {
		return nil
	}

	duckDB := bgm.DuckDepthDB
	if duckDB == 0 {
		duckDB = style.Constants.Audio.BGMDuckDB
	}
	if duckDB == 0 {
		duckDB = -16
	}

	var drops []TimeRange
	if bgm.CutOnPunchlineEnabled() {
		for _, n := range notes {
			if strings.ToLower(strings.TrimSpace(n.Kind)) == "cut_bgm" {
				if ts, ok := MapPointThroughCuts(n.TimestampS, appliedCuts); ok {
					d := math.Max(1.0, n.DurationSec)
					drops = append(drops, TimeRange{StartSec: ts, EndSec: math.Min(totalDur, ts+d)})
				}
			}
		}
		drops = coalesceTimeRanges(drops, 0.5)
	}

	ops := []DriftOp{{Tool: "add_track", Args: map[string]any{"type": "audio"}}}
	clipIdx := 0
	for _, seg := range segments {
		ast := lookupAsset(seg.Path)
		if ast.ID == "" {
			continue
		}
		segDur := round3(seg.EndSec - seg.StartSec)
		if segDur < 0.25 {
			continue
		}
		baseVol := dbToDriftGain(seg.VolumeDB)
		ops = append(ops, DriftOp{
			Tool: "place_clip",
			Args: map[string]any{"asset": ast.ID, "at": seg.StartSec, "track": 0},
		})

		inOffset := math.Max(0, seg.StartOffsetSec)
		if inOffset > 0.05 && (ast.Dur <= 0 || inOffset < ast.Dur-0.25) {
			trimOut := ast.Dur
			if trimOut <= inOffset {
				trimOut = inOffset + segDur
			}
			ops = append(ops, DriftOp{
				Tool: "set_trim",
				Args: map[string]any{"track": 0, "index": clipIdx, "in": round3(inOffset), "out": round3(trimOut)},
			})
		}

		ops = append(ops,
			DriftOp{Tool: "set_clip_loop", Args: map[string]any{"track": 0, "index": clipIdx, "loop": true}},
			DriftOp{Tool: "set_duration", Args: map[string]any{"track": 0, "index": clipIdx, "duration": segDur}},
			DriftOp{Tool: "set_volume", Args: map[string]any{"track": 0, "index": clipIdx, "value": baseVol}},
		)

		if bgm.AutoDuckEnabled() {
			ops = append(ops, DriftOp{
				Tool: "duck_under",
				Args: map[string]any{
					"track":       0,
					"index":       clipIdx,
					"over_track":  overTrack,
					"reduce_db":   duckDB,
					"sensitivity": 0.55,
				},
			})
		}

		for _, dr := range drops {
			if dr.EndSec <= seg.StartSec || dr.StartSec >= seg.EndSec {
				continue
			}
			ds := math.Max(seg.StartSec, dr.StartSec)
			de := math.Min(seg.EndSec, dr.EndSec)
			if de-ds < 0.25 {
				continue
			}
			ops = append(ops,
				DriftOp{Tool: "set_volume", Args: map[string]any{"track": 0, "index": clipIdx, "at": round3(math.Max(seg.StartSec, ds-0.12)), "value": baseVol}},
				DriftOp{Tool: "set_volume", Args: map[string]any{"track": 0, "index": clipIdx, "at": round3(ds), "value": 0.0}},
				DriftOp{Tool: "set_volume", Args: map[string]any{"track": 0, "index": clipIdx, "at": round3(de), "value": 0.0}},
				DriftOp{Tool: "set_volume", Args: map[string]any{"track": 0, "index": clipIdx, "at": round3(math.Min(seg.EndSec, de+0.25)), "value": baseVol}},
			)
		}

		clipIdx++
	}
	if clipIdx == 0 {
		return nil
	}
	return ops
}
