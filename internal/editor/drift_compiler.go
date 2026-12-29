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

// DriftCompileOptions bundles all ShortFlow project state compiled deterministically into a .drift file.
type DriftCompileOptions struct {
	Project         Project
	ProjectDir      string
	Version         int
	Scope           EditScope
	Style           StyleProfile
	Notes           []Note
	CaptionsByClip  map[string][]SyncCaption
	BGM             *BGMConfig
	ClipIntels      []*ClipIntel
	CutoutCacheDir  string
	Width           int
	Height          int
	FPS             int
	OutputDriftPath string
}

// ResolveDriftCanvasDims derives even canvas width, height, and fps from aspect ratio + export preset.
func ResolveDriftCanvasDims(format string, preset ExportPreset, clips []ClipItem) (int, int, int) {
	w, h, fps := ResolveExportDims(format, preset)
	if w <= 0 || h <= 0 {
		w, h, fps = 1920, 1080, 30
	}
	if preset == PresetSource && len(clips) > 0 {
		if clips[0].Width > 0 && clips[0].Height > 0 {
			w = clips[0].Width
			h = clips[0].Height
		}
		if clips[0].FPS >= 23 && clips[0].FPS <= 120 {
			fps = int(math.Round(clips[0].FPS))
		}
	}
	if w%2 != 0 {
		w++
	}
	if h%2 != 0 {
		h++
	}
	if fps <= 0 {
		fps = 30
	}
	return w, h, fps
}

// toDriftColor converts "#RRGGBB" or "#AARRGGBB" to Drift's "#AARRGGBB" hex convention.
func toDriftColor(hexStr, fallback string) string {
	s := strings.TrimSpace(hexStr)
	if s == "" {
		s = fallback
	}
	s = strings.TrimPrefix(s, "#")
	switch len(s) {
	case 6:
		return "#ff" + strings.ToLower(s)
	case 8:
		return "#" + strings.ToLower(s)
	default:
		if fallback != "" {
			return toDriftColor(fallback, "")
		}
		return "#ffffffff"
	}
}

func dbToDriftGain(db float64) float64 {
	if db == 0 {
		return 0.16
	}
	g := math.Pow(10.0, db/20.0)
	if g < 0.02 {
		return 0.02
	}
	if g > 1.0 {
		return 1.0
	}
	return math.Round(g*1000) / 1000
}

type placedSegment struct {
	clip      ClipItem
	clipUUID  string
	srcStart  float64
	srcEnd    float64
	tlStart   float64
	tlEnd     float64
}

func buildCutPlan(p Project, opts DriftCompileOptions) ([]placedSegment, []TimeRange, float64) {
	var allClips []ClipItem
	for _, sc := range p.Scenes {
		for _, c := range sc.Clips {
			if strings.TrimSpace(c.SourcePath) != "" {
				allClips = append(allClips, c)
			}
		}
	}
	if len(allClips) == 0 {
		return nil, nil, 0
	}

	var appliedCuts []TimeRange
	var segments []placedSegment
	cursor := 0.0

	if opts.Scope.Cuts && len(p.KeepRanges) > 0 && len(allClips) == 1 {
		c := allClips[0]
		dur := c.DurationSec
		if c.TrimEndSec > c.TrimStartSec {
			dur = c.TrimEndSec
		}
		for _, kr := range p.KeepRanges {
			s := math.Max(c.TrimStartSec, kr.StartSec)
			e := kr.EndSec
			if dur > 0 && e > dur {
				e = dur
			}
			if e <= s+0.05 {
				continue
			}
			d := e - s
			segments = append(segments, placedSegment{
				clip:     c,
				srcStart: s,
				srcEnd:   e,
				tlStart:  cursor,
				tlEnd:    cursor + d,
			})
			cursor += d
		}
		appliedCuts = CutsFromKeepRanges(p.KeepRanges, math.Max(dur, cursor))
	}

	// Default: uncut sequential clips honoring clip-level TrimStartSec / TrimEndSec
	if len(segments) == 0 {
		for _, c := range allClips {
			s := math.Max(0, c.TrimStartSec)
			e := c.TrimEndSec
			if e <= s {
				e = c.DurationSec
			}
			if e <= s {
				e = s + 1.0
			}
			d := e - s
			segments = append(segments, placedSegment{
				clip:     c,
				srcStart: s,
				srcEnd:   e,
				tlStart:  cursor,
				tlEnd:    cursor + d,
			})
			cursor += d
		}
	}

	return segments, appliedCuts, math.Round(cursor*1000) / 1000
}

// CompileToDrift deterministically builds all video, audio, cutout overlay, comment, and caption tracks in Drift.
func CompileToDrift(ctx context.Context, client *MCPClient, opts DriftCompileOptions) error {
	var allClips []ClipItem
	for _, sc := range opts.Project.Scenes {
		for _, c := range sc.Clips {
			if strings.TrimSpace(c.SourcePath) != "" {
				allClips = append(allClips, c)
			}
		}
	}
	if len(allClips) == 0 {
		return fmt.Errorf("project has no video clips")
	}

	w, h, fps := opts.Width, opts.Height, opts.FPS
	if w <= 0 || h <= 0 || fps <= 0 {
		w, h, fps = ResolveDriftCanvasDims(string(opts.Project.Format), Preset1080p30, allClips)
	}

	segments, appliedCuts, totalDur := buildCutPlan(opts.Project, opts)
	if len(segments) == 0 || totalDur <= 0.05 {
		return fmt.Errorf("no valid playable clip segments")
	}

	// Collect all unique local asset paths to import cleanly in one call
	pathSet := map[string]bool{}
	var importPaths []string
	addImport := func(p string) {
		clean := strings.TrimSpace(p)
		if clean == "" {
			return
		}
		clean = filepath.Clean(clean)
		if pathSet[strings.ToLower(clean)] {
			return
		}
		if st, err := os.Stat(clean); err == nil && !st.IsDir() {
			pathSet[strings.ToLower(clean)] = true
			importPaths = append(importPaths, clean)
		}
	}
	for _, c := range allClips {
		addImport(c.SourcePath)
	}
	for _, n := range opts.Notes {
		if opts.Scope.AllowsNote(n) && strings.TrimSpace(n.AssetPath) != "" {
			addImport(n.AssetPath)
		}
	}
	if opts.Scope.BGM && opts.BGM != nil && opts.BGM.Enabled {
		addImport(opts.BGM.Path)
		for _, seg := range opts.BGM.Segments {
			addImport(seg.Path)
		}
	}

	if _, err := client.Apply(ctx, []DriftOp{
		{Tool: "new_project", Args: map[string]any{"width": w, "height": h, "fps": fps}},
		{Tool: "set_project_setup", Args: map[string]any{"width": w, "height": h, "fps": fps}},
	}, false, false); err != nil {
		return err
	}

	if len(importPaths) == 0 {
		return fmt.Errorf("no existing media files to import")
	}
	importOps := make([]DriftOp, len(importPaths))
	for i, p := range importPaths {
		importOps[i] = DriftOp{
			Tool: "import_media",
			Args: map[string]any{"paths": []string{p}, "previews": false},
		}
	}
	impRes, err := client.Apply(ctx, importOps, false, false)
	if err != nil {
		return fmt.Errorf("import media into Drift: %w", err)
	}

	type importedAsset struct {
		ID   string
		Kind string
		Dur  float64
	}
	assetByPath := map[string]importedAsset{}
	for i, d := range impRes.Done {
		if i >= len(importPaths) {
			break
		}
		var ir struct {
			Assets []struct {
				ID   string  `json:"id"`
				Kind string  `json:"kind"`
				Dur  float64 `json:"dur"`
			} `json:"assets"`
			Missing []string `json:"missing"`
		}
		if json.Unmarshal(d.Result, &ir) == nil && len(ir.Assets) > 0 && ir.Assets[0].ID != "" {
			key := strings.ToLower(filepath.Clean(importPaths[i]))
			assetByPath[key] = importedAsset{
				ID:   ir.Assets[0].ID,
				Kind: strings.ToLower(strings.TrimSpace(ir.Assets[0].Kind)),
				Dur:  ir.Assets[0].Dur,
			}
		}
	}
	lookupAsset := func(p string) importedAsset {
		if p == "" {
			return importedAsset{}
		}
		return assetByPath[strings.ToLower(filepath.Clean(p))]
	}
	lookupAssetID := func(p string) string {
		return lookupAsset(p).ID
	}

	// Track count grows from bottom-up because add_track prepends track 0!
	totalTracksAdded := 0
	currentTrackOffset := func(tracksBelow int) int {
		return totalTracksAdded - tracksBelow
	}

	// 1. Main Video Track (bottommost track; tracksBelow = 1 once added)
	videoOps := make([]DriftOp, 0, len(segments)*3)
	for idx, seg := range segments {
		ast := lookupAsset(seg.clip.SourcePath)
		if ast.ID == "" {
			return fmt.Errorf("video clip %q failed to import into Drift (missing file or unsupported format)", seg.clip.SourcePath)
		}
		srcEnd := seg.srcEnd
		if ast.Dur > 0 && srcEnd > ast.Dur {
			srcEnd = ast.Dur
		}
		videoOps = append(videoOps,
			DriftOp{Tool: "place_clip", Args: map[string]any{"asset": ast.ID, "at": round3(seg.tlStart), "track": 0}},
			DriftOp{Tool: "set_trim", Args: map[string]any{"track": 0, "index": idx, "in": round3(seg.srcStart), "out": round3(srcEnd)}},
			DriftOp{Tool: "set_clip_label", Args: map[string]any{"track": 0, "index": idx, "label": fmt.Sprintf("sf_clip:%s:%d", seg.clip.ID, idx)}},
		)
	}
	if len(videoOps) == 0 {
		return fmt.Errorf("no video clips resolved for Drift timeline")
	}
	vidRes, err := client.Apply(ctx, videoOps, true, false)
	if err != nil {
		return fmt.Errorf("place main video track: %w", err)
	}
	totalTracksAdded = 1
	baseTrackBelow := 1

	// Collect placed video clip UUIDs
	vidIdx := 0
	for _, d := range vidRes.Done {
		if d.Tool == "place_clip" && vidIdx < len(segments) {
			var pr struct {
				ID string `json:"id"`
			}
			if json.Unmarshal(d.Result, &pr) == nil && pr.ID != "" {
				segments[vidIdx].clipUUID = pr.ID
			}
			vidIdx++
		}
	}

	// Apply Zooms onto covering video segments
	if opts.Scope.Zooms {
		var zoomOps []DriftOp
		for _, n := range opts.Notes {
			if strings.ToLower(strings.TrimSpace(n.Kind)) != "zoom" {
				continue
			}
			zs := n.ZoomScale
			if zs <= 1.01 {
				zs = 1.18
			}
			dur := n.DurationSec
			if dur <= 0.2 {
				dur = 1.8
			}
			ts, ok := MapPointThroughCuts(n.TimestampS, appliedCuts)
			if !ok || ts >= totalDur-0.1 {
				continue
			}
			te := math.Min(totalDur, ts+dur)
			for _, seg := range segments {
				if seg.clipUUID == "" || te <= seg.tlStart || ts >= seg.tlEnd {
					continue
				}
				cs := math.Max(seg.tlStart, ts)
				ce := math.Min(seg.tlEnd, te)
				if ce-cs < 0.2 {
					continue
				}
				mid := round3(cs + (ce-cs)*0.22)
				endZoom := round3(ce)
				zoomOps = append(zoomOps, DriftOp{
					Tool: "set_keyframes",
					Args: map[string]any{
						"clip":          seg.clipUUID,
						"interpolation": "smooth",
						"keys": map[string]any{
							"scaleX": [][]float64{{round3(cs), 1.0}, {mid, zs}, {endZoom, 1.0}},
							"scaleY": [][]float64{{round3(cs), 1.0}, {mid, zs}, {endZoom, 1.0}},
						},
					},
				})
				break
			}
		}
		if len(zoomOps) > 0 {
			_, _ = client.Apply(ctx, zoomOps, false, false)
		}
	}

	// Prepare Captions & Scream Peaks early so BGM punchline cuts and camera_shake know exact timestamps
	type mainCapItem struct {
		chunk CaptionChunk
		clipID string
	}
	type tmCapItem struct {
		chunk   CaptionChunk
		speaker string
	}

	leadSec := math.Abs(float64(opts.Style.Constants.Captions.TimingOffsetMs)) / 1000.0
	if leadSec == 0 && opts.Style.Constants.Captions.TimingOffsetMs == 0 {
		leadSec = 0.04
	}
	minW := opts.Style.Constants.Captions.WordsPerChunk[0]
	maxW := opts.Style.Constants.Captions.WordsPerChunk[1]
	if minW <= 0 {
		minW = 2
	}
	if maxW < minW {
		maxW = 4
	}

	var mainItems []mainCapItem
	var tmItems []tmCapItem
	var punchlineCuts []TimeRange

	if opts.Scope.Captions {
		for _, sc := range opts.Project.Scenes {
			for _, c := range sc.Clips {
				lines := opts.CaptionsByClip[c.ID]
				if len(lines) == 0 {
					continue
				}
				mappedLines := lines
				if len(appliedCuts) > 0 {
					mappedLines = MapCaptionsToAppliedCuts(lines, appliedCuts)
				}
				for _, ln := range mappedLines {
					if ln.EndSec <= 0 || ln.StartSec >= totalDur {
						continue
					}
					chunks := ChunkCaptionWords(ln, minW, maxW, leadSec)
					for _, ch := range chunks {
						if ch.StartSec >= totalDur-0.05 {
							continue
						}
						if ch.EndSec > totalDur {
							ch.EndSec = totalDur
						}
						if ch.Speaker == "You" {
							if ch.Effect == "scream_escalate" || ch.Effect == "slam" {
								punchlineCuts = append(punchlineCuts, TimeRange{StartSec: ch.StartSec, EndSec: ch.EndSec})
							}
							if ch.Effect == "repeat_scatter" && len(strings.Fields(ch.Text)) >= 2 {
								// Scatter into crisp 2-word pops across upper-mid canvas
								subChunks := ChunkCaptionWords(SyncCaption{
									ID: ln.ID, StartSec: ch.StartSec, EndSec: ch.EndSec, Text: ch.Text, Speaker: "You", Effect: "repeat_scatter",
								}, 1, 2, 0)
								scatterCoords := [][3]float64{
									{0.27 * float64(w), 0.70 * float64(h), -6},
									{0.50 * float64(w), 0.61 * float64(h), 4},
									{0.74 * float64(w), 0.68 * float64(h), -4},
									{0.31 * float64(w), 0.78 * float64(h), 5},
									{0.70 * float64(w), 0.79 * float64(h), -5},
									{0.50 * float64(w), 0.74 * float64(h), 3},
								}
								for si, sch := range subChunks {
									coord := scatterCoords[si%len(scatterCoords)]
									cx, cy, rot := coord[0], coord[1], coord[2]
									sch.CenterX = &cx
									sch.CenterY = &cy
									sch.Rotation = &rot
									mainItems = append(mainItems, mainCapItem{chunk: sch, clipID: c.ID})
								}
								continue
							}
							mainItems = append(mainItems, mainCapItem{chunk: ch, clipID: c.ID})
						} else {
							tmItems = append(tmItems, tmCapItem{chunk: ch, speaker: ch.Speaker})
						}
					}
				}
			}
		}

		// Sort & clamp Main captions strictly sequential without overlap
		sort.Slice(mainItems, func(i, j int) bool { return mainItems[i].chunk.StartSec < mainItems[j].chunk.StartSec })
		prevEnd := 0.0
		cleanMain := mainItems[:0]
		for i := range mainItems {
			it := mainItems[i]
			s := round3(math.Max(prevEnd+0.02, it.chunk.StartSec))
			if s >= totalDur-0.12 {
				continue
			}
			e := math.Min(totalDur, it.chunk.EndSec)
			if i+1 < len(mainItems) && e > mainItems[i+1].chunk.StartSec-0.02 {
				e = mainItems[i+1].chunk.StartSec - 0.02
			}
			if e < s+0.18 {
				e = math.Min(totalDur, s+0.18)
			}
			if e-s < 0.14 {
				continue
			}
			it.chunk.StartSec = s
			it.chunk.EndSec = round3(e)
			prevEnd = it.chunk.EndSec
			cleanMain = append(cleanMain, it)
		}
		mainItems = cleanMain

		// Filter Teammate captions strictly outside ALL Main speech intervals (zero overlap)
		sort.Slice(tmItems, func(i, j int) bool { return tmItems[i].chunk.StartSec < tmItems[j].chunk.StartSec })
		prevTmEnd := 0.0
		cleanTm := tmItems[:0]
		for _, it := range tmItems {
			s := it.chunk.StartSec
			e := math.Min(totalDur, it.chunk.EndSec)
			for _, m := range mainItems {
				if s < m.chunk.StartSec && e > m.chunk.StartSec-0.05 {
					e = m.chunk.StartSec - 0.05
				}
				if s >= m.chunk.StartSec-0.04 && s < m.chunk.EndSec+0.05 {
					s = m.chunk.EndSec + 0.05
				}
			}
			if s < prevTmEnd+0.02 {
				s = prevTmEnd + 0.02
			}
			if e-s < 0.25 {
				continue
			}
			it.chunk.StartSec = round3(s)
			it.chunk.EndSec = round3(e)
			prevTmEnd = it.chunk.EndSec
			cleanTm = append(cleanTm, it)
		}
		tmItems = cleanTm
	}

	// Add subtle camera_shake on screams if Zooms enabled
	if opts.Scope.Zooms && len(punchlineCuts) > 0 && len(segments) > 0 && segments[0].clipUUID != "" {
		var keys [][]float64
		for _, pc := range coalesceTimeRanges(punchlineCuts, 0.4) {
			if pc.EndSec-pc.StartSec >= 0.4 {
				keys = append(keys, []float64{round3(pc.StartSec), 0.32}, []float64{round3(pc.EndSec), 0.0})
			}
		}
		if len(keys) > 0 {
			for _, seg := range segments {
				if seg.clipUUID == "" {
					continue
				}
				segKeys := [][]float64{{round3(seg.tlStart), 0.0}}
				for _, kv := range keys {
					if kv[0] >= seg.tlStart && kv[0] <= seg.tlEnd {
						segKeys = append(segKeys, kv)
					}
				}
				if len(segKeys) > 1 {
					_, _ = client.Apply(ctx, []DriftOp{
						{Tool: "add_effect", Args: map[string]any{"clip": seg.clipUUID, "effect": "camera_shake"}},
						{Tool: "set_keyframes", Args: map[string]any{
							"clip":          seg.clipUUID,
							"interpolation": "hold",
							"keys":          map[string]any{"fx.0.intensity": segKeys},
						}},
					}, true, false)
				}
			}
		}
	}

	// 2. BGM Audio Track
	if opts.Scope.BGM && opts.BGM != nil && opts.BGM.Enabled {
		aid := lookupAssetID(opts.BGM.Path)
		if aid != "" {
			totalTracksAdded++
			overTrack := currentTrackOffset(baseTrackBelow)
			baseVol := dbToDriftGain(opts.BGM.VolumeDB)
			duckDB := opts.BGM.DuckDepthDB
			if duckDB == 0 {
				duckDB = opts.Style.Constants.Audio.BGMDuckDB
			}
			if duckDB == 0 {
				duckDB = -16
			}
			bgmOps := []DriftOp{
				{Tool: "add_track", Args: map[string]any{"type": "audio"}},
				{Tool: "place_clip", Args: map[string]any{"asset": aid, "at": 0.0, "track": 0}},
				{Tool: "set_clip_loop", Args: map[string]any{"track": 0, "index": 0, "loop": true}},
				{Tool: "set_duration", Args: map[string]any{"track": 0, "index": 0, "duration": round3(totalDur)}},
				{Tool: "set_volume", Args: map[string]any{"track": 0, "index": 0, "value": baseVol}},
			}
			if opts.BGM.AutoDuckEnabled() {
				bgmOps = append(bgmOps, DriftOp{
					Tool: "duck_under",
					Args: map[string]any{
						"track":       0,
						"index":       0,
						"over_track":  overTrack,
						"reduce_db":   duckDB,
						"sensitivity": 0.55,
					},
				})
			}
			if opts.BGM.CutOnPunchlineEnabled() {
				var drops []TimeRange
				for _, n := range opts.Notes {
					if strings.ToLower(strings.TrimSpace(n.Kind)) == "cut_bgm" {
						if ts, ok := MapPointThroughCuts(n.TimestampS, appliedCuts); ok {
							d := math.Max(1.0, n.DurationSec)
							drops = append(drops, TimeRange{StartSec: ts, EndSec: math.Min(totalDur, ts+d)})
						}
					}
				}
				for _, dr := range coalesceTimeRanges(drops, 0.5) {
					bgmOps = append(bgmOps,
						DriftOp{Tool: "set_volume", Args: map[string]any{"track": 0, "index": 0, "at": round3(math.Max(0, dr.StartSec-0.12)), "value": baseVol}},
						DriftOp{Tool: "set_volume", Args: map[string]any{"track": 0, "index": 0, "at": round3(dr.StartSec), "value": 0.0}},
						DriftOp{Tool: "set_volume", Args: map[string]any{"track": 0, "index": 0, "at": round3(dr.EndSec), "value": 0.0}},
						DriftOp{Tool: "set_volume", Args: map[string]any{"track": 0, "index": 0, "at": round3(math.Min(totalDur, dr.EndSec+0.25)), "value": baseVol}},
					)
				}
			}
			if _, err := client.Apply(ctx, bgmOps, true, false); err != nil {
				return fmt.Errorf("place BGM track: %w", err)
			}
		}
	}

	// 3. SFX Audio Track
	if opts.Scope.SFX {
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
		if len(sfxOps) > 0 {
			if _, err := client.Apply(ctx, sfxOps, true, false); err != nil {
				return fmt.Errorf("place SFX track: %w", err)
			}
			totalTracksAdded++
		}
	}

	// 4. GIF / Cutaway / Meme Overlays + GPU key.chroma Cutouts (partition by trackType + non-overlapping lanes)
	if opts.Scope.Memes {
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
				return fmt.Errorf("place overlay track: %w", oErr)
			}
			totalTracksAdded++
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
	}

	// 5. Editor Comments / Hooks Track (Top safe area)
	if opts.Scope.Comments {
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
		if len(cmtOps) > 0 {
			if _, err := client.Apply(ctx, cmtOps, true, false); err == nil {
				totalTracksAdded++
			}
		}
	}

	// 6. Teammate Side Captions (Quiet Inter, non-overlapping with Main)
	if len(tmItems) > 0 {
		tmOps := []DriftOp{{Tool: "add_track", Args: map[string]any{"type": "text"}}}
		px := 32
		posY := round3(0.58 * float64(h))
		posXLeft := round3(0.536 * float64(w))
		posXRight := round3(0.464 * float64(w))
		if h > w {
			px = 30
			posY = round3(0.62 * float64(h))
			posXLeft = round3(0.58 * float64(w))
			posXRight = round3(0.42 * float64(w))
		}
		for ti, tm := range tmItems {
			posX, align, col := posXLeft, "left", "#ffe2e8f0"
			if strings.EqualFold(tm.speaker, "TM2") {
				posX, align, col = posXRight, "right", "#ffcbd5e1"
			}
			tpx := px
			if tm.chunk.Effect == "whisper" {
				tpx -= 2
			}
			dur := round3(tm.chunk.EndSec - tm.chunk.StartSec)
			tmOps = append(tmOps,
				DriftOp{Tool: "add_text", Args: map[string]any{"at": tm.chunk.StartSec, "preset": "subtitle", "text": tm.chunk.Text}},
				DriftOp{Tool: "set_duration", Args: map[string]any{"track": 0, "index": ti, "duration": dur}},
				DriftOp{Tool: "set_transform", Args: map[string]any{"track": 0, "index": ti, "positionX": posX, "positionY": posY, "rotation": 0.0, "opacity": 0.90}},
				DriftOp{Tool: "set_text", Args: map[string]any{
					"track": 0, "index": ti,
					"style": map[string]any{
						"fontFamily": "Inter", "fontWeight": 600, "italic": tm.chunk.Effect == "whisper", "pixelSize": tpx, "align": align,
						"color": col, "outlineColor": "#cc000000", "outlineEnabled": true, "outlineWidth": 2.5,
						"shadowEnabled": true, "shadowBlur": 4, "shadowOpacity": 0.65, "shadowOffsetX": 0, "shadowOffsetY": 2,
						"boxEnabled": false,
						"accent":     map[string]any{"colorEnabled": false, "rule": "none"},
					},
				}},
				DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": ti, "which": "in", "preset": "fade", "duration": 0.12}},
				DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": ti, "which": "loop", "preset": "none"}},
				DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": ti, "which": "out", "preset": "fade", "duration": 0.10}},
				DriftOp{Tool: "set_clip_label", Args: map[string]any{"track": 0, "index": ti, "label": fmt.Sprintf("sf_tm:%s:%d", tm.speaker, ti)}},
			)
		}
		if _, err := client.Apply(ctx, tmOps, true, false); err == nil {
			totalTracksAdded++
		}
	}

	// 7. Main Character Captions (Topmost track 0)
	if len(mainItems) > 0 {
		primaryCol := toDriftColor(opts.Style.Constants.Captions.PrimaryColor, "#ffffffff")
		accentCol := toDriftColor(opts.Style.Constants.Captions.AccentColor, "#ffffe600")
		baseY := 0.838 * float64(h)
		if opts.Style.Constants.Captions.YPositionPct > 0 {
			baseY = (float64(opts.Style.Constants.Captions.YPositionPct) / 100.0) * float64(h)
		} else if h > w {
			baseY = 0.78 * float64(h)
		}
		centerX := 0.5 * float64(w)

		// Apply in batches of <= 45 items to avoid giant single RPC lines while staying single-pass
		mainOps := []DriftOp{{Tool: "add_track", Args: map[string]any{"type": "text"}}}
		for mi, m := range mainItems {
			dur := round3(m.chunk.EndSec - m.chunk.StartSec)
			if dur < 0.14 {
				dur = 0.14
			}
			label := fmt.Sprintf("sf_cap:%s:%s:%d", m.clipID, m.chunk.LineID, mi)
			switch m.chunk.Effect {
			case "scream_escalate":
				basePx := int(math.Min(92, float64(58+m.chunk.Tier*13)))
				rot := 2.0
				if m.chunk.Tier%2 == 1 {
					rot = -2.5
				}
				peakAt := round3(m.chunk.StartSec + dur*0.85)
				mainOps = append(mainOps,
					DriftOp{Tool: "add_text", Args: map[string]any{"at": m.chunk.StartSec, "preset": "karaoke-pop", "text": m.chunk.Text}},
					DriftOp{Tool: "set_duration", Args: map[string]any{"track": 0, "index": mi, "duration": dur}},
					DriftOp{Tool: "set_transform", Args: map[string]any{"track": 0, "index": mi, "positionX": centerX, "positionY": round3(baseY - 15), "rotation": rot}},
					DriftOp{Tool: "set_keyframes", Args: map[string]any{
						"track": 0, "index": mi, "interpolation": "smooth",
						"keys": map[string]any{
							"scaleX": [][]float64{{m.chunk.StartSec, 0.88}, {peakAt, 1.24}},
							"scaleY": [][]float64{{m.chunk.StartSec, 0.88}, {peakAt, 1.24}},
						},
					}},
					DriftOp{Tool: "set_text", Args: map[string]any{
						"track": 0, "index": mi,
						"style": map[string]any{
							"fontFamily": "Anton", "pixelSize": basePx, "color": accentCol,
							"outlineColor": "#ff000000", "outlineEnabled": true, "outlineWidth": 7,
							"accent": map[string]any{"color": primaryCol, "colorEnabled": true, "rule": "karaoke", "sizeScale": 1.22},
						},
					}},
					DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "in", "preset": "pop", "unit": "word", "order": "forward", "stagger": 0.015, "duration": 0.10, "ease": "back", "params": map[string]any{"from": 55}}},
					DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "out", "preset": "none"}},
					DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "loop", "preset": "jitter", "params": map[string]any{"amount": 3.5, "angle": 4.0, "speed": 22}}},
					DriftOp{Tool: "set_clip_label", Args: map[string]any{"track": 0, "index": mi, "label": label}},
				)
			case "repeat_scatter":
				px, py, rot := centerX, baseY-80, 0.0
				if m.chunk.CenterX != nil {
					px = *m.chunk.CenterX
				}
				if m.chunk.CenterY != nil {
					py = *m.chunk.CenterY
				}
				if m.chunk.Rotation != nil {
					rot = *m.chunk.Rotation
				}
				mainOps = append(mainOps,
					DriftOp{Tool: "add_text", Args: map[string]any{"at": m.chunk.StartSec, "preset": "impact", "text": m.chunk.Text}},
					DriftOp{Tool: "set_duration", Args: map[string]any{"track": 0, "index": mi, "duration": dur}},
					DriftOp{Tool: "set_transform", Args: map[string]any{"track": 0, "index": mi, "positionX": px, "positionY": py, "rotation": rot}},
					DriftOp{Tool: "set_text", Args: map[string]any{
						"track": 0, "index": mi,
						"style": map[string]any{
							"fontFamily": "Montserrat", "fontWeight": 900, "pixelSize": 64, "color": accentCol,
							"outlineColor": "#ff000000", "outlineEnabled": true, "outlineWidth": 6,
							"accent": map[string]any{"color": primaryCol, "colorEnabled": true, "rule": "firstWord", "sizeScale": 1.15},
						},
					}},
					DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "in", "preset": "pop", "duration": 0.14, "ease": "back", "params": map[string]any{"from": 55}}},
					DriftOp{Tool: "set_clip_label", Args: map[string]any{"track": 0, "index": mi, "label": label}},
				)
			case "slam":
				mainOps = append(mainOps,
					DriftOp{Tool: "add_text", Args: map[string]any{"at": m.chunk.StartSec, "preset": "impact", "text": m.chunk.Text}},
					DriftOp{Tool: "set_duration", Args: map[string]any{"track": 0, "index": mi, "duration": dur}},
					DriftOp{Tool: "set_transform", Args: map[string]any{"track": 0, "index": mi, "positionX": centerX, "positionY": round3(baseY - 20)}},
					DriftOp{Tool: "set_text", Args: map[string]any{
						"track": 0, "index": mi,
						"style": map[string]any{
							"fontFamily": "Anton", "pixelSize": 90, "color": accentCol,
							"outlineColor": "#ff000000", "outlineEnabled": true, "outlineWidth": 7,
						},
					}},
					DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "in", "preset": "stamp", "duration": 0.15, "ease": "back"}},
					DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "loop", "preset": "jitter", "params": map[string]any{"amount": 3.0, "angle": 3.0, "speed": 20}}},
					DriftOp{Tool: "set_clip_label", Args: map[string]any{"track": 0, "index": mi, "label": label}},
				)
			default:
				mainOps = append(mainOps,
					DriftOp{Tool: "add_text", Args: map[string]any{"at": m.chunk.StartSec, "preset": "karaoke-pop", "text": m.chunk.Text}},
					DriftOp{Tool: "set_duration", Args: map[string]any{"track": 0, "index": mi, "duration": dur}},
					DriftOp{Tool: "set_transform", Args: map[string]any{"track": 0, "index": mi, "positionX": centerX, "positionY": round3(baseY)}},
					DriftOp{Tool: "set_text", Args: map[string]any{
						"track": 0, "index": mi,
						"style": map[string]any{
							"fontFamily": "Montserrat", "fontWeight": 900, "pixelSize": 62, "color": primaryCol,
							"outlineColor": "#ff000000", "outlineEnabled": true, "outlineWidth": 5,
							"accent": map[string]any{"color": accentCol, "colorEnabled": true, "rule": "karaoke", "sizeScale": 1.22},
						},
					}},
					DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "in", "preset": "pop", "unit": "word", "order": "forward", "stagger": 0.02, "duration": 0.10, "ease": "back", "params": map[string]any{"from": 72}}},
					DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "out", "preset": "none"}},
					DriftOp{Tool: "set_clip_label", Args: map[string]any{"track": 0, "index": mi, "label": label}},
				)
			}
		}
		if _, err := client.Apply(ctx, mainOps, true, false); err != nil {
			return fmt.Errorf("place main captions: %w", err)
		}
	}

	if err := client.SaveProject(ctx, opts.OutputDriftPath); err != nil {
		return fmt.Errorf("save .drift project: %w", err)
	}
	return nil
}

// PullDriftEdits inspects a saved .drift project and syncs back any manually edited sf_comment:* notes.
func PullDriftEdits(ctx context.Context, binPath, driftPath string, existingNotes []Note) ([]Note, int, error) {
	if _, err := os.Stat(driftPath); err != nil {
		return existingNotes, 0, fmt.Errorf("no .drift file at %s", driftPath)
	}
	client, err := StartDriftMCP(ctx, binPath, filepath.Dir(driftPath))
	if err != nil {
		return existingNotes, 0, err
	}
	defer client.Close()

	if _, err := client.Initialize(ctx); err != nil {
		return existingNotes, 0, err
	}
	if err := client.OpenProject(ctx, driftPath); err != nil {
		return existingNotes, 0, err
	}
	raw, err := client.Inspect(ctx, true, true)
	if err != nil {
		return existingNotes, 0, err
	}

	var doc struct {
		Tracks []struct {
			Clips []struct {
				Label string  `json:"label"`
				Start float64 `json:"start"`
				Dur   float64 `json:"dur"`
				Text  string  `json:"text"`
			} `json:"clips"`
		} `json:"tracks"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return existingNotes, 0, fmt.Errorf("parse inspect reply: %w", err)
	}

	byID := map[string]struct {
		text  string
		start float64
		dur   float64
	}{}
	for _, tr := range doc.Tracks {
		for _, cl := range tr.Clips {
			if strings.HasPrefix(cl.Label, "sf_comment:") {
				id := strings.TrimPrefix(cl.Label, "sf_comment:")
				byID[id] = struct {
					text  string
					start float64
					dur   float64
				}{text: strings.TrimSpace(cl.Text), start: cl.Start, dur: cl.Dur}
			}
		}
	}

	updated := 0
	out := make([]Note, len(existingNotes))
	copy(out, existingNotes)
	for i := range out {
		ed, ok := byID[out[i].ID]
		if !ok {
			continue
		}
		changed := false
		if ed.text != "" && strings.ReplaceAll(out[i].Text, "*", "") != ed.text {
			out[i].Text = ed.text
			changed = true
		}
		if math.Abs(out[i].TimestampS-ed.start) > 0.05 {
			out[i].TimestampS = round3(ed.start)
			changed = true
		}
		if ed.dur > 0.2 && math.Abs(out[i].DurationSec-ed.dur) > 0.05 {
			out[i].DurationSec = round3(ed.dur)
			changed = true
		}
		if changed {
			updated++
		}
	}
	return out, updated, nil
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
