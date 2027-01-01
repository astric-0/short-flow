package editor

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/gif"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func buildSFXTrackOps(opts DriftCompileOptions, totalDur float64, appliedCuts []TimeRange, lookupAssetID func(string) string) []DriftOp {
	if !opts.Scope.SFX {
		return nil
	}
	var sfxNotes []Note
	for _, n := range opts.Notes {
		if strings.ToLower(strings.TrimSpace(n.Kind)) == "sfx" && lookupAssetID(n.AssetPath) != "" {
			sfxNotes = append(sfxNotes, n)
		}
	}
	sort.Slice(sfxNotes, func(i, j int) bool { return sfxNotes[i].TimestampS < sfxNotes[j].TimestampS })

	var sfxOps []DriftOp
	sfxCount := 0
	prevSFXEnd := 0.0
	for _, n := range sfxNotes {
		aid := lookupAssetID(n.AssetPath)
		ts, ok := MapPointThroughCuts(n.TimestampS, appliedCuts)
		if !ok || ts >= totalDur {
			continue
		}
		if ts < prevSFXEnd+0.02 {
			ts = prevSFXEnd + 0.02
		}
		if ts >= totalDur-0.05 {
			continue
		}
		vol := n.Volume
		if vol <= 0 {
			vol = 0.85
		}
		if sfxCount == 0 {
			sfxOps = append(sfxOps, DriftOp{Tool: "add_track", Args: map[string]any{"type": "audio"}})
		}
		sfxOps = append(sfxOps,
			DriftOp{Tool: "place_clip", Args: map[string]any{"asset": aid, "at": round3(ts), "track": 0}},
			DriftOp{Tool: "set_volume", Args: map[string]any{"track": 0, "index": sfxCount, "value": round3(vol)}},
			DriftOp{Tool: "set_clip_label", Args: map[string]any{"track": 0, "index": sfxCount, "label": "sf_sfx:" + n.ID}},
		)
		prevSFXEnd = ts + math.Max(0.4, n.DurationSec)
		sfxCount++
	}
	return sfxOps
}

func placeOverlayTrackLanes(
	ctx context.Context,
	client *MCPClient,
	opts DriftCompileOptions,
	totalDur float64,
	appliedCuts []TimeRange,
	w, h int,
	lookupAsset func(string) importedAsset,
) (int, error) {
	if !opts.Scope.Memes {
		return 0, nil
	}
	type ovItem struct {
		note      Note
		ast       importedAsset
		trackType string
		ts        float64
		dur       float64
		isCA      bool
	}
	var items []ovItem
	for _, n := range opts.Notes {
		k := strings.ToLower(strings.TrimSpace(n.Kind))
		if k != "gif" && k != "meme" && k != "cutaway" && (k != "overlay" || strings.TrimSpace(n.AssetPath) == "") {
			continue
		}
		ast := lookupAsset(n.AssetPath)
		if ast.ID == "" {
			continue
		}
		ts, ok := MapPointThroughCuts(n.TimestampS, appliedCuts)
		if !ok || ts >= totalDur-0.1 {
			continue
		}
		dur := n.DurationSec
		if dur <= 0.3 {
			dur = 2.4
		}
		if ts+dur > totalDur {
			dur = totalDur - ts
		}
		if dur < 0.3 {
			continue
		}
		tType := "video"
		if ast.Kind == "image" || isStaticImageExt(n.AssetPath) {
			tType = "shape"
		}
		items = append(items, ovItem{note: n, ast: ast, trackType: tType, ts: round3(ts), dur: round3(dur), isCA: k == "cutaway"})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ts < items[j].ts })

	// Partition into non-overlapping same-type lanes (Drift forbids overlapping clips on one track,
	// and requires "shape" tracks for static images vs "video" tracks for GIFs/cutaways).
	type ovLane struct {
		trackType string
		endT      float64
		items     []ovItem
	}
	var lanes []ovLane
	for _, it := range items {
		placedIdx := -1
		for li, ln := range lanes {
			if ln.trackType == it.trackType && it.ts >= ln.endT+0.02 {
				placedIdx = li
				break
			}
		}
		if placedIdx == -1 {
			lanes = append(lanes, ovLane{trackType: it.trackType, endT: it.ts + it.dur, items: []ovItem{it}})
		} else {
			lanes[placedIdx].items = append(lanes[placedIdx].items, it)
			lanes[placedIdx].endT = it.ts + it.dur
		}
	}

	tracksAdded := 0
	for _, lane := range lanes {
		ovOps := []DriftOp{{Tool: "add_track", Args: map[string]any{"type": lane.trackType}}}
		var chromaTargets []int
		for ovIdx, it := range lane.items {
			n := it.note
			px, py, sc := resolveOverlayTransform(n.Placement, n.ScalePct, it.isCA, w, h)
			ovOps = append(ovOps, DriftOp{
				Tool: "place_clip",
				Args: map[string]any{"asset": it.ast.ID, "at": it.ts, "track": 0},
			})
			if lane.trackType != "shape" {
				ovOps = append(ovOps, DriftOp{
					Tool: "set_clip_loop",
					Args: map[string]any{"track": 0, "index": ovIdx, "loop": true},
				})
			}
			ovOps = append(ovOps,
				DriftOp{Tool: "set_duration", Args: map[string]any{"track": 0, "index": ovIdx, "duration": it.dur}},
				DriftOp{Tool: "set_transform", Args: map[string]any{"track": 0, "index": ovIdx, "positionX": px, "positionY": py, "scale": sc}},
				DriftOp{Tool: "set_animation", Args: map[string]any{"track": 0, "index": ovIdx, "which": "animIn", "kind": "pop", "duration": 0.18, "ease": "back"}},
				DriftOp{Tool: "set_animation", Args: map[string]any{"track": 0, "index": ovIdx, "which": "animOut", "kind": "zoomOut", "duration": 0.15, "ease": "easeInOut"}},
				DriftOp{Tool: "set_clip_label", Args: map[string]any{"track": 0, "index": ovIdx, "label": "sf_note:" + n.ID}},
			)
			needChroma := n.RemoveBG
			if !needChroma && !HasNativeAlpha(n.AssetPath) {
				if hasSolidWhiteBackground(n.AssetPath) {
					needChroma = true
				}
			}
			if needChroma {
				chromaTargets = append(chromaTargets, ovIdx)
			}
		}
		ovRes, oErr := client.Apply(ctx, ovOps, true, false)
		if oErr != nil {
			return tracksAdded, fmt.Errorf("place overlay track: %w", oErr)
		}
		tracksAdded++
		if len(chromaTargets) > 0 {
			var placedIDs []string
			for _, d := range ovRes.Done {
				if d.Tool == "place_clip" {
					var pr struct {
						ID string `json:"id"`
					}
					_ = json.Unmarshal(d.Result, &pr)
					placedIDs = append(placedIDs, pr.ID)
				}
			}
			var chromaOps []DriftOp
			for _, ci := range chromaTargets {
				if ci < len(placedIDs) && placedIDs[ci] != "" {
					cid := placedIDs[ci]
					chromaOps = append(chromaOps,
						DriftOp{Tool: "add_effect", Args: map[string]any{"clip": cid, "effect": "key.chroma"}},
						DriftOp{Tool: "set_effect_param", Args: map[string]any{"clip": cid, "index": 0, "key": "u_keyMode", "value": 1}},
						DriftOp{Tool: "set_effect_param", Args: map[string]any{"clip": cid, "index": 0, "key": "u_keyLuma", "value": 0.90}},
						DriftOp{Tool: "set_effect_param", Args: map[string]any{"clip": cid, "index": 0, "key": "u_tolerance", "value": 0.22}},
						DriftOp{Tool: "set_effect_param", Args: map[string]any{"clip": cid, "index": 0, "key": "u_softness", "value": 0.12}},
					)
				}
			}
			if len(chromaOps) > 0 {
				_, _ = client.Apply(ctx, chromaOps, false, false)
			}
		}
	}
	return tracksAdded, nil
}

func buildCommentsTrackOps(opts DriftCompileOptions, totalDur float64, appliedCuts []TimeRange, w, h int) []DriftOp {
	if !opts.Scope.Comments {
		return nil
	}
	var cmtNotes []Note
	for _, n := range opts.Notes {
		k := strings.ToLower(strings.TrimSpace(n.Kind))
		if k == "comment" || k == "hook" || (k == "overlay" && strings.TrimSpace(n.AssetPath) == "") {
			if strings.TrimSpace(n.Text) != "" {
				cmtNotes = append(cmtNotes, n)
			}
		}
	}
	sort.Slice(cmtNotes, func(i, j int) bool { return cmtNotes[i].TimestampS < cmtNotes[j].TimestampS })

	var cmtOps []DriftOp
	prevEnd := 0.0
	cmtIdx := 0
	fontScale := float64(h) / 1080.0
	if h > w {
		fontScale = float64(w) / 1080.0
	}
	cmtPx := int(math.Round(42.0 * math.Max(0.85, fontScale)))

	for _, n := range cmtNotes {
		ts, ok := MapPointThroughCuts(n.TimestampS, appliedCuts)
		if !ok {
			continue
		}
		if ts < prevEnd+0.05 {
			ts = prevEnd + 0.05
		}
		dur := n.DurationSec
		if dur <= 0.3 {
			dur = 2.6
		}
		if ts+dur > totalDur {
			dur = totalDur - ts
		}
		if dur < 0.4 {
			continue
		}
		prevEnd = ts + dur

		cleanText := strings.ReplaceAll(strings.TrimSpace(n.Text), "*", "")
		posX, posY, rot, align := resolveCommentLane(n.Placement, w, h)
		inAnim := "pop"
		if strings.EqualFold(n.Effect, "slam") {
			inAnim = "stamp"
		}
		if cmtIdx == 0 {
			cmtOps = append(cmtOps, DriftOp{Tool: "add_track", Args: map[string]any{"type": "text"}})
		}
		cmtOps = append(cmtOps,
			DriftOp{Tool: "add_text", Args: map[string]any{"at": round3(ts), "preset": "impact", "text": cleanText}},
			DriftOp{Tool: "set_duration", Args: map[string]any{"track": 0, "index": cmtIdx, "duration": round3(dur)}},
			DriftOp{Tool: "set_transform", Args: map[string]any{"track": 0, "index": cmtIdx, "positionX": posX, "positionY": posY, "rotation": rot}},
			DriftOp{Tool: "set_text", Args: map[string]any{
				"track": 0, "index": cmtIdx,
				"style": map[string]any{
					"fontFamily": "Montserrat", "fontWeight": 900, "italic": true, "pixelSize": cmtPx, "align": align,
					"color": "#ffffffff", "outlineColor": "#ff000000", "outlineEnabled": true, "outlineWidth": 5,
					"accent": map[string]any{"color": "#ffffe600", "colorEnabled": true, "rule": "longestWord", "sizeScale": 1.12},
				},
			}},
			DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": cmtIdx, "which": "in", "preset": inAnim, "duration": 0.22, "ease": "back"}},
			DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": cmtIdx, "which": "out", "preset": "fade-scale", "duration": 0.16}},
			DriftOp{Tool: "set_clip_label", Args: map[string]any{"track": 0, "index": cmtIdx, "label": "sf_comment:" + n.ID}},
		)
		cmtIdx++
	}
	return cmtOps
}

func resolveOverlayTransform(placement string, scalePct int, isCutaway bool, w, h int) (px, py, scale float64) {
	sc := 0.28
	if isCutaway {
		sc = 0.65
	}
	if scalePct >= 40 && scalePct <= 160 {
		sc = sc * (float64(scalePct) / 100.0)
	}
	switch strings.ToLower(strings.TrimSpace(placement)) {
	case "top-left":
		return round3(0.22 * float64(w)), round3(0.24 * float64(h)), round3(sc)
	case "center-top":
		return round3(0.50 * float64(w)), round3(0.24 * float64(h)), round3(sc)
	case "full":
		return round3(0.50 * float64(w)), round3(0.50 * float64(h)), 1.0
	default: // "top-right"
		return round3(0.82 * float64(w)), round3(0.28 * float64(h)), round3(sc)
	}
}

func resolveCommentLane(placement string, w, h int) (px, py, rot float64, align string) {
	py = round3(0.115 * float64(h))
	switch strings.ToLower(strings.TrimSpace(placement)) {
	case "top-right":
		return round3(0.45 * float64(w)), py + 10, 2.0, "right"
	case "top-left":
		return round3(0.59 * float64(w)), py + 10, -2.0, "left"
	default:
		return round3(0.50 * float64(w)), py, -2.0, "center"
	}
}

func hasSolidWhiteBackground(assetPath string) bool {
	f, err := os.Open(assetPath)
	if err != nil {
		return false
	}
	defer f.Close()
	var img image.Image
	if strings.EqualFold(filepath.Ext(assetPath), ".gif") {
		if g, gErr := gif.DecodeAll(f); gErr == nil && len(g.Image) > 0 {
			img = g.Image[0]
		}
	} else {
		decoded, _, dErr := image.Decode(f)
		if dErr == nil {
			img = decoded
		}
	}
	if img == nil {
		return false
	}
	hexCol, ok := SampleCornerBGColorHex(img)
	return ok && isNearWhiteHex(hexCol)
}

func isStaticImageExt(assetPath string) bool {
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(assetPath))) {
	case ".jpg", ".jpeg", ".png", ".webp", ".bmp", ".tiff":
		return true
	}
	return false
}

func isNearWhiteHex(rgbHex string) bool {
	s := strings.TrimPrefix(strings.TrimSpace(rgbHex), "#")
	if len(s) != 6 {
		return false
	}
	r, err1 := strconv.ParseInt(s[0:2], 16, 64)
	g, err2 := strconv.ParseInt(s[2:4], 16, 64)
	b, err3 := strconv.ParseInt(s[4:6], 16, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return false
	}
	return r >= 210 && g >= 210 && b >= 210
}
