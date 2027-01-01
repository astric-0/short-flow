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

// DriftInspectAsset models an asset entry from Drift inspect().
type DriftInspectAsset struct {
	ID    string  `json:"id"`
	Index int     `json:"index"`
	Kind  string  `json:"kind"`
	Name  string  `json:"name"`
	Dur   float64 `json:"dur"`
}

// DriftInspectItem models a clip entry inside Drift inspect().tracks[].items[].
type DriftInspectItem struct {
	ID             string  `json:"id"`
	Kind           string  `json:"kind"`
	Label          string  `json:"label"`
	Name           string  `json:"name"`
	Path           string  `json:"path"`
	AssetID        string  `json:"assetId"`
	AssetIndex     int     `json:"assetIndex"`
	Start          float64 `json:"start"`
	Duration       float64 `json:"duration"`
	DurLegacy      float64 `json:"dur"`
	InPoint        float64 `json:"inPoint"`
	OutPoint       float64 `json:"outPoint"`
	SourceDuration float64 `json:"sourceDuration"`
	SourceWidth    int     `json:"sourceWidth"`
	SourceHeight   int     `json:"sourceHeight"`
	TextContent    string  `json:"textContent"`
	TextLegacy     string  `json:"text"`
}

// DriftInspectTrack models a track in Drift 0.9.4 inspect({clips:true, detail:true}).
// Note: `clips` is an integer clip count while `items` holds the clip objects.
type DriftInspectTrack struct {
	I     int                `json:"i"`
	Type  string             `json:"type"`
	Clips int                `json:"clips"`
	Items []DriftInspectItem `json:"items"`
}

// DriftInspectDoc models the top-level JSON returned by Drift inspect({clips:true, detail:true}).
type DriftInspectDoc struct {
	W      int                 `json:"w"`
	H      int                 `json:"h"`
	FPS    float64             `json:"fps"`
	Dur    float64             `json:"dur"`
	Name   string              `json:"name"`
	Clips  int                 `json:"clips"`
	Assets []DriftInspectAsset `json:"assets"`
	Tracks []DriftInspectTrack `json:"tracks"`
}

// ParseDriftInspect decodes Drift's inspect({clips:true, detail:true}) reply.
func ParseDriftInspect(raw []byte) (DriftInspectDoc, error) {
	var doc DriftInspectDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return doc, fmt.Errorf("parse inspect reply: %w", err)
	}
	return doc, nil
}

// InspectDriftProject opens driftPath in headless Drift MCP and returns the inspected timeline doc.
func InspectDriftProject(ctx context.Context, binPath, driftPath string) (DriftInspectDoc, error) {
	if _, err := os.Stat(driftPath); err != nil {
		return DriftInspectDoc{}, fmt.Errorf("no .drift file at %s", driftPath)
	}
	client, err := StartDriftMCP(ctx, binPath, filepath.Dir(driftPath))
	if err != nil {
		return DriftInspectDoc{}, err
	}
	defer client.Close()

	if _, err := client.Initialize(ctx); err != nil {
		return DriftInspectDoc{}, err
	}
	if err := client.OpenProject(ctx, driftPath); err != nil {
		return DriftInspectDoc{}, err
	}
	raw, err := client.Inspect(ctx, true, true)
	if err != nil {
		return DriftInspectDoc{}, err
	}
	return ParseDriftInspect(raw)
}

func (it DriftInspectItem) effectiveDuration() float64 {
	if it.Duration > 0 {
		return it.Duration
	}
	return it.DurLegacy
}

func (it DriftInspectItem) effectiveText() string {
	if s := strings.TrimSpace(it.TextContent); s != "" {
		return s
	}
	return strings.TrimSpace(it.TextLegacy)
}

// PullDriftEditsFromInspect merges edited sf_comment:* items from an inspect doc back into existingNotes.
func PullDriftEditsFromInspect(doc DriftInspectDoc, existingNotes []Note) ([]Note, int) {
	byID := map[string]struct {
		text  string
		start float64
		dur   float64
	}{}
	for _, tr := range doc.Tracks {
		for _, cl := range tr.Items {
			if strings.HasPrefix(cl.Label, "sf_comment:") {
				id := strings.TrimPrefix(cl.Label, "sf_comment:")
				byID[id] = struct {
					text  string
					start float64
					dur   float64
				}{
					text:  cl.effectiveText(),
					start: cl.Start,
					dur:   cl.effectiveDuration(),
				}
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
	return out, updated
}

// PullDriftEdits inspects a saved .drift project and syncs back any manually edited sf_comment:* notes.
func PullDriftEdits(ctx context.Context, binPath, driftPath string, existingNotes []Note) ([]Note, int, error) {
	doc, err := InspectDriftProject(ctx, binPath, driftPath)
	if err != nil {
		return existingNotes, 0, err
	}
	merged, updated := PullDriftEditsFromInspect(doc, existingNotes)
	return merged, updated, nil
}

// HydrateFromDriftInspect extracts ShortFlow FormatMode and main source ClipItems from a Drift inspect doc.
func HydrateFromDriftInspect(doc DriftInspectDoc) (FormatMode, []ClipItem) {
	fmtMode := formatFromDims(doc.W, doc.H)

	type candidate struct {
		trackIdx int
		item     DriftInspectItem
	}
	var cands []candidate
	for _, tr := range doc.Tracks {
		for _, it := range tr.Items {
			if !strings.EqualFold(it.Kind, "video") {
				continue
			}
			// Skip ShortFlow overlay/meme GIFs on upper overlay tracks.
			if strings.HasPrefix(it.Label, "sf_note:") {
				continue
			}
			cleanPath := strings.TrimSpace(it.Path)
			if cleanPath == "" {
				continue
			}
			if strings.EqualFold(filepath.Ext(cleanPath), ".gif") {
				continue
			}
			cands = append(cands, candidate{trackIdx: tr.I, item: it})
		}
	}

	sort.Slice(cands, func(i, j int) bool {
		if math.Abs(cands[i].item.Start-cands[j].item.Start) > 0.001 {
			return cands[i].item.Start < cands[j].item.Start
		}
		// Bottommost track (larger track index) takes precedence if timestamps tie.
		return cands[i].trackIdx > cands[j].trackIdx
	})

	clipsOut := make([]ClipItem, 0, len(cands))
	usedIDs := map[string]int{}
	for idx, c := range cands {
		it := c.item
		srcPath := filepath.Clean(filepath.FromSlash(strings.TrimSpace(it.Path)))
		label := strings.TrimSpace(it.Name)
		if label == "" {
			label = filepath.Base(srcPath)
		}
		clipID := parseImportedClipID(it.Label, idx+1)
		usedIDs[clipID]++
		if usedIDs[clipID] > 1 {
			clipID = fmt.Sprintf("%s-%d", clipID, usedIDs[clipID])
		}
		dur := it.SourceDuration
		if dur <= 0 {
			dur = it.effectiveDuration()
		}
		trimStart := math.Max(0, it.InPoint)
		trimEnd := it.OutPoint
		if trimEnd <= trimStart && it.effectiveDuration() > 0 {
			trimEnd = trimStart + it.effectiveDuration()
		}
		if dur > 0 && trimEnd > dur {
			trimEnd = dur
		}
		// Leave TrimEndSec=0 when untrimmed full-length clip so future edits behave identically.
		if trimStart == 0 && dur > 0 && math.Abs(trimEnd-dur) < 0.05 {
			trimEnd = 0
		}
		clipsOut = append(clipsOut, ClipItem{
			ID:           clipID,
			SourcePath:   srcPath,
			SourceOrigin: "local",
			Label:        label,
			TrimStartSec: round3(trimStart),
			TrimEndSec:   round3(trimEnd),
			DurationSec:  round3(dur),
			Width:        it.SourceWidth,
			Height:       it.SourceHeight,
			FPS:          doc.FPS,
			HasAudio:     true,
		})
	}
	return fmtMode, clipsOut
}

func parseImportedClipID(label string, seq int) string {
	if strings.HasPrefix(label, "sf_clip:") {
		rest := strings.TrimPrefix(label, "sf_clip:")
		if colon := strings.LastIndex(rest, ":"); colon > 0 {
			if id := strings.TrimSpace(rest[:colon]); id != "" {
				return id
			}
		}
	}
	return fmt.Sprintf("drift-clip-%d", seq)
}

func formatFromDims(w, h int) FormatMode {
	if w <= 0 || h <= 0 {
		return FormatLongForm
	}
	g := gcdInt(w, h)
	rw, rh := w/g, h/g
	switch {
	case rw == 9 && rh == 16:
		return FormatShort
	case rw == 16 && rh == 9:
		return FormatLongForm
	case rw == 1 && rh == 1:
		return FormatMode("1:1")
	case rw == 4 && rh == 3:
		return FormatMode("4:3")
	case rw == 3 && rh == 4:
		return FormatMode("3:4")
	default:
		return FormatMode(fmt.Sprintf("%d:%d", rw, rh))
	}
}

func gcdInt(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	if a <= 0 {
		return 1
	}
	return a
}
