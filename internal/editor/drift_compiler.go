package editor

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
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
	clip     ClipItem
	clipUUID string
	srcStart float64
	srcEnd   float64
	tlStart  float64
	tlEnd    float64
}

type clipSeqSpan struct {
	clip      ClipItem
	trimStart float64
	trimEnd   float64
	seqStart  float64
	seqEnd    float64
}

func resolveClipSpans(p Project) ([]clipSeqSpan, float64) {
	var spans []clipSeqSpan
	cursor := 0.0
	for _, sc := range p.Scenes {
		for _, c := range sc.Clips {
			if strings.TrimSpace(c.SourcePath) == "" {
				continue
			}
			s := math.Max(0, c.TrimStartSec)
			e := c.TrimEndSec
			if e <= s {
				e = c.DurationSec
			}
			if e <= s {
				e = s + 1.0
			}
			d := e - s
			spans = append(spans, clipSeqSpan{
				clip:      c,
				trimStart: s,
				trimEnd:   e,
				seqStart:  cursor,
				seqEnd:    cursor + d,
			})
			cursor += d
		}
	}
	return spans, math.Round(cursor*1000) / 1000
}

// ResolveClipTimelineSpan returns a clip's sequential start offset and trimmed source [trimStart, trimEnd].
func ResolveClipTimelineSpan(p Project, clipID string) (seqStart, trimStart, trimEnd float64, ok bool) {
	spans, _ := resolveClipSpans(p)
	for _, sp := range spans {
		if sp.clip.ID == clipID {
			return sp.seqStart, sp.trimStart, sp.trimEnd, true
		}
	}
	return 0, 0, 0, false
}

func normalizeKeepRanges(keep []TimeRange, totalDur float64) []TimeRange {
	if len(keep) == 0 || totalDur <= 0 {
		return nil
	}
	var clamped []TimeRange
	for _, kr := range keep {
		s := math.Max(0, kr.StartSec)
		e := math.Min(totalDur, kr.EndSec)
		if e-s > 0.05 {
			clamped = append(clamped, TimeRange{StartSec: s, EndSec: e, DurationSec: e - s})
		}
	}
	return coalesceTimeRanges(clamped, 0.01)
}

func buildCutPlan(p Project, opts DriftCompileOptions) ([]placedSegment, []TimeRange, float64) {
	spans, totalSeqDur := resolveClipSpans(p)
	if len(spans) == 0 {
		return nil, nil, 0
	}

	var appliedCuts []TimeRange
	var segments []placedSegment
	cursor := 0.0

	if opts.Scope.Cuts && len(p.KeepRanges) > 0 {
		keepList := normalizeKeepRanges(p.KeepRanges, totalSeqDur)
		for _, sp := range spans {
			for _, kr := range keepList {
				is := math.Max(sp.seqStart, kr.StartSec)
				ie := math.Min(sp.seqEnd, kr.EndSec)
				if ie-is <= 0.05 {
					continue
				}
				d := ie - is
				srcS := sp.trimStart + (is - sp.seqStart)
				srcE := sp.trimStart + (ie - sp.seqStart)
				segments = append(segments, placedSegment{
					clip:     sp.clip,
					srcStart: srcS,
					srcEnd:   srcE,
					tlStart:  cursor,
					tlEnd:    cursor + d,
				})
				cursor += d
			}
		}
		if len(segments) > 0 {
			appliedCuts = CutsFromKeepRanges(keepList, totalSeqDur)
		}
	}

	// Default: uncut sequential clips honoring clip-level TrimStartSec / TrimEndSec
	if len(segments) == 0 {
		appliedCuts = nil
		cursor = 0
		for _, sp := range spans {
			d := sp.trimEnd - sp.trimStart
			segments = append(segments, placedSegment{
				clip:     sp.clip,
				srcStart: sp.trimStart,
				srcEnd:   sp.trimEnd,
				tlStart:  cursor,
				tlEnd:    cursor + d,
			})
			cursor += d
		}
	}

	return segments, appliedCuts, math.Round(cursor*1000) / 1000
}

type importedAsset struct {
	ID   string
	Kind string
	Dur  float64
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
		clipSpans, _ := resolveClipSpans(opts.Project)
		for _, sp := range clipSpans {
			lines := opts.CaptionsByClip[sp.clip.ID]
			if len(lines) == 0 {
				continue
			}
			seqLines := ShiftCaptionsToTimeline(lines, sp.seqStart, sp.trimStart, sp.trimEnd)
			if len(seqLines) == 0 {
				continue
			}
			mappedLines := seqLines
			if len(appliedCuts) > 0 {
				mappedLines = MapCaptionsToAppliedCuts(seqLines, appliedCuts)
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
						mainItems = append(mainItems, mainCapItem{chunk: ch, clipID: sp.clip.ID})
					} else {
						tmItems = append(tmItems, tmCapItem{chunk: ch, speaker: ch.Speaker})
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

	// 2. BGM Audio Track (supports single track + multi-act Segments + StartOffsetSec)
	if opts.Scope.BGM && opts.BGM != nil && opts.BGM.Enabled {
		overTrack := currentTrackOffset(baseTrackBelow) + 1
		bgmOps := buildBGMTrackOps(opts.BGM, totalDur, appliedCuts, opts.Notes, opts.Style, overTrack, func(p string) importedAsset {
			return lookupAsset(p)
		})
		if len(bgmOps) > 0 {
			if _, err := client.Apply(ctx, bgmOps, true, false); err != nil {
				return fmt.Errorf("place BGM track: %w", err)
			}
			totalTracksAdded++
		}
	}

	// 3. SFX Audio Track
	if sfxOps := buildSFXTrackOps(opts, totalDur, appliedCuts, lookupAssetID); len(sfxOps) > 0 {
		if _, err := client.Apply(ctx, sfxOps, true, false); err != nil {
			return fmt.Errorf("place SFX track: %w", err)
		}
		totalTracksAdded++
	}

	// 4. GIF / Cutaway / Meme Overlays + GPU key.chroma Cutouts (partition by trackType + non-overlapping lanes)
	ovTracks, ovErr := placeOverlayTrackLanes(ctx, client, opts, totalDur, appliedCuts, w, h, lookupAsset)
	if ovErr != nil {
		return ovErr
	}
	totalTracksAdded += ovTracks

	// 5. Editor Comments / Hooks Track (Top safe area)
	if cmtOps := buildCommentsTrackOps(opts, totalDur, appliedCuts, w, h); len(cmtOps) > 0 {
		if _, err := client.Apply(ctx, cmtOps, true, false); err == nil {
			totalTracksAdded++
		}
	}

	// 6. Teammate Side Captions (Quiet Inter, non-overlapping with Main)
	if tmOps := buildTeammateCaptionOps(tmItems, opts.Project.CaptionBaseline, opts.Style, w, h); len(tmOps) > 0 {
		if _, err := client.Apply(ctx, tmOps, true, false); err == nil {
			totalTracksAdded++
		}
	}

	// 7. Main Character Captions (Topmost track 0)
	if mainOps := buildMainCaptionOps(mainItems, opts.Project.CaptionBaseline, opts.Style, w, h); len(mainOps) > 0 {
		if _, err := client.Apply(ctx, mainOps, true, false); err != nil {
			return fmt.Errorf("place main captions: %w", err)
		}
	}

	if err := client.SaveProject(ctx, opts.OutputDriftPath); err != nil {
		return fmt.Errorf("save .drift project: %w", err)
	}
	return nil
}
