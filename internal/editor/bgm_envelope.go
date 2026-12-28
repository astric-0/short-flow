package editor

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	defaultBGMDuckDB      = -8.0
	maxHFAutomationPoints = 400 // Safely below @hyperframes/core MAX_AUTOMATION_POINTS = 512
	bgmCrossfadeSec       = 1.5
	bgmOutroFadeSec       = 1.2
)

// AutomationPoint is one clip-local breakpoint in HyperFrames' data-automation volume lane.
type AutomationPoint struct {
	T float64 `json:"t"`
	V float64 `json:"v"`
}

type hfAutomationLane struct {
	Target string            `json:"target"`
	Points []AutomationPoint `json:"points"`
}

type hfAutomationDoc struct {
	Version int                `json:"version"`
	Lanes   []hfAutomationLane `json:"lanes"`
}

// BGMTile describes one sequential <audio> element for an act (supporting crossfaded looping).
type BGMTile struct {
	StartSec      float64
	DurationSec   float64
	MediaStartSec float64
	FadeInSec     float64
	FadeOutSec    float64
}

var (
	reSilenceStart = regexp.MustCompile(`silence_start:\s*([0-9.]+)`)
	reSilenceEnd   = regexp.MustCompile(`silence_end:\s*([0-9.]+)`)
)

// DetectBGMIntroOffset probes audio duration via ffprobe and detects a leading quiet intro via
// ffmpeg silencedetect (capped at 15s, and 0 if track < 20s). Best-effort; returns 0 on error.
func DetectBGMIntroOffset(ctx context.Context, ffmpegPath, ffprobePath, audioPath string) (startOffsetSec, durationSec float64) {
	cleanPath := strings.TrimSpace(audioPath)
	if cleanPath == "" {
		return 0, 0
	}
	if strings.TrimSpace(ffprobePath) != "" {
		cmd := exec.CommandContext(ctx, ffprobePath,
			"-v", "error",
			"-show_entries", "format=duration",
			"-of", "default=noprint_wrappers=1:nokey=1",
			cleanPath,
		)
		applyHideWindow(cmd)
		var out bytes.Buffer
		cmd.Stdout = &out
		if cmd.Run() == nil {
			if d, err := strconv.ParseFloat(strings.TrimSpace(out.String()), 64); err == nil && d > 0 {
				durationSec = math.Round(d*100) / 100
			}
		}
	}
	if durationSec > 0 && durationSec < 20.0 {
		return 0, durationSec
	}
	if strings.TrimSpace(ffmpegPath) == "" {
		return 0, durationSec
	}
	cmd := exec.CommandContext(ctx, ffmpegPath,
		"-hide_banner", "-i", cleanPath,
		"-af", "silencedetect=noise=-32dB:d=0.4",
		"-f", "null", "-",
	)
	applyHideWindow(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	_ = cmd.Run()
	log := stderr.String()
	mStart := reSilenceStart.FindStringSubmatch(log)
	mEnd := reSilenceEnd.FindStringSubmatch(log)
	if len(mStart) == 2 && len(mEnd) == 2 {
		s0, err1 := strconv.ParseFloat(mStart[1], 64)
		s1, err2 := strconv.ParseFloat(mEnd[1], 64)
		if err1 == nil && err2 == nil && s0 <= 0.25 && s1 > 0.4 {
			off := math.Max(0, s1-0.15)
			if off > 15.0 {
				off = 15.0
			}
			startOffsetSec = math.Round(off*100) / 100
		}
	}
	return startOffsetSec, durationSec
}

type bgmWindow struct {
	start float64
	end   float64
	level float64
}

func coalesceTimeRanges(in []TimeRange, minGap float64) []TimeRange {
	if len(in) == 0 {
		return nil
	}
	sorted := make([]TimeRange, len(in))
	copy(sorted, in)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].StartSec == sorted[j].StartSec {
			return sorted[i].EndSec < sorted[j].EndSec
		}
		return sorted[i].StartSec < sorted[j].StartSec
	})
	out := []TimeRange{sorted[0]}
	for _, cur := range sorted[1:] {
		last := &out[len(out)-1]
		if cur.StartSec-last.EndSec < minGap {
			if cur.EndSec > last.EndSec {
				last.EndSec = cur.EndSec
			}
		} else {
			out = append(out, cur)
		}
	}
	return out
}

func invertSilencesToSpeech(silences []TimeRange, startSec, endSec float64) []TimeRange {
	if endSec <= startSec {
		return nil
	}
	merged := coalesceTimeRanges(silences, 0.05)
	var out []TimeRange
	cur := startSec
	for _, s := range merged {
		if s.EndSec <= cur {
			continue
		}
		if s.StartSec >= endSec {
			break
		}
		if s.StartSec > cur+0.15 {
			out = append(out, TimeRange{StartSec: cur, EndSec: math.Min(s.StartSec, endSec)})
		}
		if s.EndSec > cur {
			cur = s.EndSec
		}
	}
	if cur < endSec-0.15 {
		out = append(out, TimeRange{StartSec: cur, EndSec: endSec})
	}
	return out
}

// BuildBGMEnvelope computes a deterministic clip-local volume automation lane (0..1 multipliers)
// over [actStart, actEnd] from ClipIntel speech windows and Note cutaway/punchline cutouts.
func BuildBGMEnvelope(
	actStart, actEnd float64,
	intel *ClipIntel,
	notes []Note,
	duckDepthDB float64,
	autoDuck, cutOnPunchline bool,
) []AutomationPoint {
	actDur := actEnd - actStart
	if actDur <= 0.1 {
		return nil
	}
	if duckDepthDB == 0 {
		duckDepthDB = defaultBGMDuckDB
	}
	duckGain := math.Pow(10, duckDepthDB/20.0)
	if duckGain < 0.15 {
		duckGain = 0.15
	} else if duckGain > 0.85 {
		duckGain = 0.85
	}
	duckGain = math.Round(duckGain*1000) / 1000

	var windows []bgmWindow

	// 1. Speech-driven ducking intervals
	if autoDuck && intel != nil {
		var rawSpeech []TimeRange
		if len(intel.Segments) > 0 {
			for _, seg := range intel.Segments {
				if seg.EndSec > actStart && seg.StartSec < actEnd {
					rawSpeech = append(rawSpeech, TimeRange{
						StartSec: math.Max(actStart, seg.StartSec) - actStart,
						EndSec:   math.Min(actEnd, seg.EndSec) - actStart,
					})
				}
			}
		} else if len(intel.Silences) > 0 {
			rawSpeech = invertSilencesToSpeech(intel.Silences, 0, actDur)
		}
		coalesced := coalesceTimeRanges(rawSpeech, 0.8)
		// If still very dense, merge shortest gaps until <= 90 speech windows (~360 points max)
		for len(coalesced) > 90 {
			bestIdx := 0
			bestGap := math.MaxFloat64
			for i := 0; i < len(coalesced)-1; i++ {
				g := coalesced[i+1].StartSec - coalesced[i].EndSec
				if g < bestGap {
					bestGap = g
					bestIdx = i
				}
			}
			coalesced[bestIdx].EndSec = coalesced[bestIdx+1].EndSec
			coalesced = append(coalesced[:bestIdx+1], coalesced[bestIdx+2:]...)
		}
		for _, sp := range coalesced {
			if sp.EndSec > sp.StartSec {
				windows = append(windows, bgmWindow{start: sp.StartSec, end: sp.EndSec, level: duckGain})
			}
		}
	}

	// 2. Hard silence cutouts for audible full cutaways and punchlines
	for _, n := range notes {
		if n.Resolved {
			continue
		}
		isMuted := n.Muted != nil && *n.Muted
		isAudibleCutaway := n.Kind == "cutaway" && strings.EqualFold(n.Placement, "full") && !isMuted
		isPunchline := cutOnPunchline && (n.Kind == "cut_bgm" || strings.Contains(strings.ToLower(n.Text), "punchline"))
		if !isAudibleCutaway && !isPunchline {
			continue
		}
		dur := n.DurationSec
		if dur <= 0 {
			if isPunchline {
				dur = 1.2
			} else {
				dur = 2.0
			}
		}
		s := n.TimestampS - actStart
		e := s + dur
		if e <= 0 || s >= actDur {
			continue
		}
		windows = append(windows, bgmWindow{
			start: math.Max(0, s),
			end:   math.Min(actDur, e),
			level: 0.0,
		})
	}

	if len(windows) == 0 {
		return nil
	}

	// Sample critical timestamps and evaluate minimum level (0.0 cutouts override duckGain).
	timeSet := map[float64]bool{0: true, round3(actDur): true}
	for _, w := range windows {
		lead := 0.15
		rel := 0.25
		if w.level == 0.0 {
			lead = 0.08
			rel = 0.08
		}
		t0 := math.Max(0, w.start-lead)
		t1 := math.Max(0, w.start)
		t2 := math.Min(actDur, w.end)
		t3 := math.Min(actDur, w.end+rel)
		timeSet[round3(t0)] = true
		timeSet[round3(t1)] = true
		timeSet[round3(t2)] = true
		timeSet[round3(t3)] = true
	}

	times := make([]float64, 0, len(timeSet))
	for t := range timeSet {
		times = append(times, t)
	}
	sort.Float64s(times)

	evalLevel := func(t float64) float64 {
		lvl := 1.0
		for _, w := range windows {
			if t >= w.start-1e-6 && t <= w.end+1e-6 {
				if w.level < lvl {
					lvl = w.level
				}
			}
		}
		return round3(lvl)
	}

	pts := make([]AutomationPoint, 0, len(times))
	for _, t := range times {
		v := evalLevel(t)
		// Drop redundant middle points with identical V
		if len(pts) >= 2 && pts[len(pts)-1].V == v && pts[len(pts)-2].V == v {
			pts[len(pts)-1].T = t
			continue
		}
		pts = append(pts, AutomationPoint{T: t, V: v})
	}

	// Hard cap <= maxHFAutomationPoints (400)
	for len(pts) > maxHFAutomationPoints {
		// Thin out every other interior point while preserving 0.0 cutouts
		filtered := make([]AutomationPoint, 0, len(pts)/2+2)
		filtered = append(filtered, pts[0])
		for i := 1; i < len(pts)-1; i++ {
			if pts[i].V == 0.0 || i%2 == 0 {
				filtered = append(filtered, pts[i])
			}
		}
		filtered = append(filtered, pts[len(pts)-1])
		if len(filtered) >= len(pts) {
			pts = filtered[:maxHFAutomationPoints]
			break
		}
		pts = filtered
	}
	return pts
}

func round3(v float64) float64 {
	return math.Round(v*1000) / 1000
}

// EncodeHFAutomationJSON serializes AutomationPoint slice into HyperFrames data-automation JSON.
func EncodeHFAutomationJSON(pts []AutomationPoint) string {
	if len(pts) == 0 {
		return ""
	}
	doc := hfAutomationDoc{
		Version: 1,
		Lanes: []hfAutomationLane{
			{Target: "volume", Points: pts},
		},
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return ""
	}
	return string(raw)
}

// PlanBGMTiles splits an act [actStart, actEnd] into sequential <audio> tiles with 1.5s crossfades
// when the track's usable duration is shorter than the act duration.
func PlanBGMTiles(actStart, actEnd, trackDur, startOffset float64) []BGMTile {
	actDur := actEnd - actStart
	if actDur <= 0 {
		return nil
	}
	if startOffset < 0 {
		startOffset = 0
	}
	usable := trackDur - startOffset
	if trackDur <= 0 || usable <= 2.0 || usable >= actDur {
		return []BGMTile{{
			StartSec:      actStart,
			DurationSec:   actDur,
			MediaStartSec: startOffset,
			FadeInSec:     0.25,
			FadeOutSec:    bgmOutroFadeSec,
		}}
	}

	var tiles []BGMTile
	cur := actStart
	for cur < actEnd-0.05 {
		rem := actEnd - cur
		dur := usable
		if dur > rem {
			dur = rem
		}
		isFirst := len(tiles) == 0
		isLast := cur+dur >= actEnd-0.05
		fadeIn := bgmCrossfadeSec
		if isFirst {
			fadeIn = 0.25
		}
		fadeOut := bgmCrossfadeSec
		if isLast {
			fadeOut = bgmOutroFadeSec
		}
		tiles = append(tiles, BGMTile{
			StartSec:      math.Round(cur*100) / 100,
			DurationSec:   math.Round(dur*100) / 100,
			MediaStartSec: startOffset,
			FadeInSec:     fadeIn,
			FadeOutSec:    fadeOut,
		})
		if isLast {
			break
		}
		step := dur - bgmCrossfadeSec
		if step <= 0.5 {
			step = dur
		}
		cur += step
	}
	return tiles
}

// SliceAutomationEnvelope slices an act-level envelope [0, actDur] into a tile's [tileOffset, tileOffset+tileDur].
func SliceAutomationEnvelope(pts []AutomationPoint, tileOffset, tileDur float64) []AutomationPoint {
	if len(pts) == 0 || tileDur <= 0 {
		return nil
	}
	tileEnd := tileOffset + tileDur
	var out []AutomationPoint
	for _, pt := range pts {
		if pt.T >= tileOffset-1e-4 && pt.T <= tileEnd+1e-4 {
			t := math.Max(0, math.Min(tileDur, pt.T-tileOffset))
			out = append(out, AutomationPoint{T: round3(t), V: pt.V})
		}
	}
	if len(out) == 0 {
		// Interpolate/sample nearest point at tileOffset
		v := 1.0
		for _, pt := range pts {
			if pt.T <= tileOffset {
				v = pt.V
			}
		}
		return []AutomationPoint{{T: 0, V: v}, {T: round3(tileDur), V: v}}
	}
	if out[0].T > 0.01 {
		out = append([]AutomationPoint{{T: 0, V: out[0].V}}, out...)
	}
	if out[len(out)-1].T < tileDur-0.01 {
		out = append(out, AutomationPoint{T: round3(tileDur), V: out[len(out)-1].V})
	}
	if len(out) > maxHFAutomationPoints {
		out = out[:maxHFAutomationPoints]
	}
	return out
}
