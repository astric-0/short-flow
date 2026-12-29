package editor

import (
	"math"
	"regexp"
	"short-flow/internal/clips"
	"sort"
	"strings"
)

// SyncCaption is a normalized caption cue backed by captions/<clipId>.json.
type SyncCaption struct {
	ID        string             `json:"id,omitempty"`
	StartSec  float64            `json:"startSec"`
	EndSec    float64            `json:"endSec"`
	Text      string             `json:"text"`
	Speaker   string             `json:"speaker,omitempty"`
	Words     []clips.WordTiming `json:"words,omitempty"`
	Effect    string             `json:"effect,omitempty"`
	Placement string             `json:"placement,omitempty"`
}

// CaptionChunk represents one compact 2-4 word display chunk derived from a SyncCaption.
type CaptionChunk struct {
	LineID    string
	Speaker   string
	Effect    string
	Placement string
	StartSec  float64
	EndSec    float64
	Text      string
	Tier      int
	TotalTier int
	CenterX   *float64
	CenterY   *float64
	Rotation  *float64
}

var (
	countdownSeqRe = regexp.MustCompile(`(?i)\b(3\W+2\W+1|three\W+two\W+one)\b`)
)

// CutsFromKeepRanges converts sorted keep ranges within [0, totalDur] into removed cut ranges.
func CutsFromKeepRanges(keep []TimeRange, totalDur float64) []TimeRange {
	if len(keep) == 0 || totalDur <= 0 {
		return nil
	}
	sorted := make([]TimeRange, 0, len(keep))
	for _, r := range keep {
		s := math.Max(0, r.StartSec)
		e := math.Min(totalDur, r.EndSec)
		if e > s+0.02 {
			sorted = append(sorted, TimeRange{StartSec: s, EndSec: e, DurationSec: e - s})
		}
	}
	if len(sorted) == 0 {
		return nil
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].StartSec < sorted[j].StartSec })

	var cuts []TimeRange
	cur := 0.0
	for _, k := range sorted {
		if k.StartSec > cur+0.02 {
			cuts = append(cuts, TimeRange{
				StartSec:    cur,
				EndSec:      k.StartSec,
				DurationSec: k.StartSec - cur,
			})
		}
		if k.EndSec > cur {
			cur = k.EndSec
		}
	}
	if totalDur > cur+0.02 {
		cuts = append(cuts, TimeRange{
			StartSec:    cur,
			EndSec:      totalDur,
			DurationSec: totalDur - cur,
		})
	}
	return coalesceTimeRanges(cuts, 0.01)
}

// MapPointThroughCuts shifts a single timestamp through applied removed cut ranges.
// Returns (mappedTime, false) if t falls strictly inside a removed cut range.
func MapPointThroughCuts(t float64, cuts []TimeRange) (float64, bool) {
	if len(cuts) == 0 {
		return math.Round(math.Max(0, t)*1000) / 1000, true
	}
	merged := coalesceTimeRanges(cuts, 0.01)
	removed := 0.0
	for _, c := range merged {
		if t <= c.StartSec {
			break
		}
		if t >= c.EndSec {
			removed += c.EndSec - c.StartSec
		} else {
			return 0, false
		}
	}
	return math.Round(math.Max(0, t-removed)*1000) / 1000, true
}

// MapTimeRangeThroughCuts maps an arbitrary [startSec, endSec] range through applied cut ranges.
func MapTimeRangeThroughCuts(startSec, endSec float64, cuts []TimeRange) (float64, float64, bool) {
	if len(cuts) == 0 {
		return startSec, endSec, true
	}
	mergedCuts := coalesceTimeRanges(cuts, 0.01)
	shiftPoint := func(t float64) (float64, bool) {
		removed := 0.0
		for _, c := range mergedCuts {
			if t <= c.StartSec {
				break
			}
			if t >= c.EndSec {
				removed += c.EndSec - c.StartSec
			} else {
				return math.Max(0, c.StartSec-removed), true
			}
		}
		return math.Max(0, t-removed), false
	}
	s, sInCut := shiftPoint(startSec)
	e, eInCut := shiftPoint(endSec)
	if (sInCut && eInCut && e <= s+0.05) || e <= s+0.08 {
		return 0, 0, false
	}
	return math.Round(s*1000) / 1000, math.Round(e*1000) / 1000, true
}

// MapCaptionsToAppliedCuts maps raw clip-timeline captions (and Words[]) through applied cut ranges.
func MapCaptionsToAppliedCuts(lines []SyncCaption, cuts []TimeRange) []SyncCaption {
	if len(lines) == 0 || len(cuts) == 0 {
		return lines
	}
	out := make([]SyncCaption, 0, len(lines))
	for _, ln := range lines {
		ns, ne, ok := MapTimeRangeThroughCuts(ln.StartSec, ln.EndSec, cuts)
		if !ok {
			continue
		}
		mapped := ln
		mapped.StartSec = ns
		mapped.EndSec = ne
		if len(ln.Words) > 0 {
			mw := make([]clips.WordTiming, 0, len(ln.Words))
			for _, w := range ln.Words {
				ws, we, wOK := MapTimeRangeThroughCuts(w.StartSec, w.EndSec, cuts)
				if !wOK {
					continue
				}
				cw := w
				cw.StartSec = ws
				cw.EndSec = we
				mw = append(mw, cw)
			}
			mapped.Words = mw
		}
		out = append(out, mapped)
	}
	return out
}

func hasRepeatedLetterRun(s string, minRun int) bool {
	var prev rune
	run := 0
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' {
			if r == prev {
				run++
				if run >= minRun {
					return true
				}
			} else {
				prev = r
				run = 1
			}
		} else {
			prev = 0
			run = 0
		}
	}
	return false
}

// DetectAutoCaptionEffect deterministically detects dramatic kinetic effects when Effect is empty.
func DetectAutoCaptionEffect(text string) string {
	clean := strings.TrimSpace(text)
	if clean == "" {
		return ""
	}
	if countdownSeqRe.MatchString(clean) {
		return "countdown"
	}
	counts := map[string]int{}
	for _, raw := range strings.Fields(strings.ToLower(clean)) {
		tok := strings.Trim(raw, ".,!?;:\"'()-")
		if len(tok) >= 3 {
			counts[tok]++
			if counts[tok] >= 3 {
				return "repeat_scatter"
			}
		}
	}
	if len([]rune(clean)) <= 22 && (hasRepeatedLetterRun(clean, 3) || strings.Contains(clean, "?!") || (clean == strings.ToUpper(clean) && strings.Contains(clean, "!"))) {
		return "scream_escalate"
	}
	return ""
}

// ChunkCaptionWords splits a caption line into snappy minWords..maxWords chunks using word-level timings,
// shifting each chunk start earlier by leadSec (e.g. 0.04s for Channel DNA timingOffsetMs=-40).
func ChunkCaptionWords(ln SyncCaption, minWords, maxWords int, leadSec float64) []CaptionChunk {
	if minWords <= 0 {
		minWords = 2
	}
	if maxWords < minWords {
		maxWords = 4
	}
	cleanText := strings.TrimSpace(ln.Text)
	if cleanText == "" {
		return nil
	}

	words := ln.Words
	if len(words) == 0 {
		toks := strings.Fields(cleanText)
		if len(toks) == 0 {
			return nil
		}
		dur := math.Max(0.30, ln.EndSec-ln.StartSec)
		step := dur / float64(len(toks))
		words = make([]clips.WordTiming, len(toks))
		for i, tk := range toks {
			words[i] = clips.WordTiming{
				Word:     tk,
				StartSec: ln.StartSec + float64(i)*step,
				EndSec:   ln.StartSec + float64(i+1)*step,
			}
		}
	}

	speaker := strings.TrimSpace(ln.Speaker)
	if speaker == "" {
		speaker = "You"
	}
	effect := strings.TrimSpace(ln.Effect)
	if effect == "" {
		effect = DetectAutoCaptionEffect(cleanText)
	}

	if len(words) <= maxWords {
		s := math.Max(0, words[0].StartSec-leadSec)
		e := math.Max(s+0.20, words[len(words)-1].EndSec)
		return []CaptionChunk{{
			LineID:    ln.ID,
			Speaker:   speaker,
			Effect:    effect,
			Placement: ln.Placement,
			StartSec:  math.Round(s*1000) / 1000,
			EndSec:    math.Round(e*1000) / 1000,
			Text:      strings.Join(joinWords(words), " "),
			Tier:      0,
			TotalTier: 1,
		}}
	}

	var rawChunks [][]clips.WordTiming
	var cur []clips.WordTiming
	for i := 0; i < len(words); i++ {
		cur = append(cur, words[i])
		rem := len(words) - 1 - i
		wTxt := strings.TrimSpace(words[i].Word)
		isPunct := len(wTxt) > 0 && strings.ContainsRune(",.?!", rune(wTxt[len(wTxt)-1])) && len(cur) >= minWords
		hitMax := len(cur) >= maxWords
		preferEven := len(cur) == maxWords-1 && rem == 1 && maxWords >= 4 // 2+2 beats 3+1 orphan when splitting >=4
		if i == len(words)-1 || hitMax || (isPunct && rem >= minWords) || (preferEven && len(rawChunks) == 0 && len(cur) == 2) {
			cp := make([]clips.WordTiming, len(cur))
			copy(cp, cur)
			rawChunks = append(rawChunks, cp)
			cur = cur[:0]
		}
	}
	if len(cur) > 0 {
		// Merge single dangling orphan into previous chunk if possible
		if len(cur) == 1 && len(rawChunks) > 0 && len(rawChunks[len(rawChunks)-1]) <= maxWords {
			rawChunks[len(rawChunks)-1] = append(rawChunks[len(rawChunks)-1], cur[0])
		} else {
			rawChunks = append(rawChunks, cur)
		}
	}

	out := make([]CaptionChunk, 0, len(rawChunks))
	for idx, ch := range rawChunks {
		s := math.Max(0, ch[0].StartSec-leadSec)
		e := math.Max(s+0.20, ch[len(ch)-1].EndSec)
		out = append(out, CaptionChunk{
			LineID:    ln.ID,
			Speaker:   speaker,
			Effect:    effect,
			Placement: ln.Placement,
			StartSec:  math.Round(s*1000) / 1000,
			EndSec:    math.Round(e*1000) / 1000,
			Text:      strings.Join(joinWords(ch), " "),
			Tier:      idx,
			TotalTier: len(rawChunks),
		})
	}
	return out
}

func joinWords(words []clips.WordTiming) []string {
	out := make([]string, 0, len(words))
	for _, w := range words {
		if t := strings.TrimSpace(w.Word); t != "" {
			out = append(out, t)
		}
	}
	return out
}
