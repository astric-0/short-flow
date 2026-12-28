package clips

import (
	"context"
	"math"
	"strings"
	"unicode"
)

var numberSynonyms = map[string]string{
	"zero": "0", "one": "1", "two": "2", "three": "3", "four": "4",
	"five": "5", "six": "6", "seven": "7", "eight": "8", "nine": "9",
	"ten": "10", "hundred": "100",
}

// devanagariToLatin folds basic Devanagari Unicode runes into coarse Romanized phonetic Latin
// so Hinglish transcripts match Whisper outputs even if Devanagari characters appear.
func devanagariToLatin(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 0x0900 || r > 0x097F {
			b.WriteRune(r)
			continue
		}
		switch r {
		case 'अ':
			b.WriteString("a")
		case 'आ', 'ा':
			b.WriteString("a")
		case 'इ', 'ि', 'ई', 'ी':
			b.WriteString("i")
		case 'उ', 'ु', 'ऊ', 'ू':
			b.WriteString("u")
		case 'ए', 'े':
			b.WriteString("e")
		case 'ऐ', 'ै':
			b.WriteString("ai")
		case 'ओ', 'ो':
			b.WriteString("o")
		case 'औ', 'ौ':
			b.WriteString("au")
		case 'ं', 'ँ':
			b.WriteString("n")
		case 'क', '\u0958': // क़
			b.WriteString("k")
		case 'ख', '\u0959': // ख़
			b.WriteString("kh")
		case 'ग', '\u095A': // ग़
			b.WriteString("g")
		case 'घ':
			b.WriteString("gh")
		case 'च':
			b.WriteString("ch")
		case 'छ':
			b.WriteString("chh")
		case 'ज', '\u095B': // ज़
			b.WriteString("j")
		case 'झ':
			b.WriteString("jh")
		case 'ट', 'त':
			b.WriteString("t")
		case 'ठ', 'थ':
			b.WriteString("th")
		case 'ड', 'द', '\u095C': // ड़
			b.WriteString("d")
		case 'ढ', 'ध', '\u095D': // ढ़
			b.WriteString("dh")
		case 'ण', 'न':
			b.WriteString("n")
		case 'प':
			b.WriteString("p")
		case 'फ', '\u095E': // फ़
			b.WriteString("f")
		case 'ब':
			b.WriteString("b")
		case 'भ':
			b.WriteString("bh")
		case 'म':
			b.WriteString("m")
		case 'य', '\u095F': // य़
			b.WriteString("y")
		case 'र':
			b.WriteString("r")
		case 'ल':
			b.WriteString("l")
		case 'व':
			b.WriteString("v")
		case 'श', 'ष', 'स':
			b.WriteString("s")
		case 'ह':
			b.WriteString("h")
		case '०':
			b.WriteByte('0')
		case '१':
			b.WriteByte('1')
		case '२':
			b.WriteByte('2')
		case '३':
			b.WriteByte('3')
		case '४':
			b.WriteByte('4')
		case '५':
			b.WriteByte('5')
		case '६':
			b.WriteByte('6')
		case '७':
			b.WriteByte('7')
		case '८':
			b.WriteByte('8')
		case '९':
			b.WriteByte('9')
		}
	}
	return b.String()
}

func normalizeAlignToken(raw string) string {
	latin := devanagariToLatin(strings.ToLower(raw))
	var b strings.Builder
	for _, r := range latin {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	s := b.String()
	if syn, ok := numberSynonyms[s]; ok {
		return syn
	}
	// Fold common Romanized Hinglish long-vowel spellings so "theek"/"thik", "seekh"/"sikh", "poora"/"pura" align cleanly.
	s = strings.NewReplacer("ee", "i", "oo", "u", "aa", "a").Replace(s)
	return s
}

func wordMatchScore(targetNorm, anchorNorm string) float64 {
	if targetNorm == "" || anchorNorm == "" {
		return 0
	}
	if targetNorm == anchorNorm {
		return 1.0
	}
	// Strong prefix match (e.g., hinglish/inflectional stems)
	minLen := len(targetNorm)
	if len(anchorNorm) < minLen {
		minLen = len(anchorNorm)
	}
	maxLen := len(targetNorm)
	if len(anchorNorm) > maxLen {
		maxLen = len(anchorNorm)
	}
	prefix := 0
	for i := 0; i < minLen && targetNorm[i] == anchorNorm[i]; i++ {
		prefix++
	}
	if prefix >= 3 && float64(prefix)/float64(maxLen) >= 0.65 {
		return 0.72 + 0.18*(float64(prefix)/float64(maxLen))
	}
	// Levenshtein similarity for short phonetic variations (e.g., "theek"/"thik", "kaise"/"kaisa")
	dist := levenshteinDist(targetNorm, anchorNorm)
	sim := 1.0 - float64(dist)/float64(maxLen)
	if sim >= 0.58 {
		return sim * 0.85
	}
	return 0
}

func levenshteinDist(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	na, nb := len(ra), len(rb)
	if na == 0 {
		return nb
	}
	if nb == 0 {
		return na
	}
	dp := make([]int, nb+1)
	for j := 0; j <= nb; j++ {
		dp[j] = j
	}
	for i := 1; i <= na; i++ {
		prev := dp[0]
		dp[0] = i
		for j := 1; j <= nb; j++ {
			cur := dp[j]
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			del := dp[j] + 1
			ins := dp[j-1] + 1
			sub := prev + cost
			best := del
			if ins < best {
				best = ins
			}
			if sub < best {
				best = sub
			}
			dp[j] = best
			prev = cur
		}
	}
	return dp[nb]
}

// alignWordsMonotonic maps display words to monotonic audio anchor timestamps,
// interpolating only unmatched tokens between neighboring matched anchors.
func alignWordsMonotonic(fields []string, anchors []WordTiming, windowStart, windowEnd, fallbackConf float64) ([]WordTiming, int) {
	n := len(fields)
	if n == 0 {
		return nil, 0
	}
	if len(anchors) == 0 {
		return InterpolateWordTimings(strings.Join(fields, " "), windowStart, windowEnd, fallbackConf), 0
	}
	m := len(anchors)
	tNorms := make([]string, n)
	for i, f := range fields {
		tNorms[i] = normalizeAlignToken(f)
	}
	aNorms := make([]string, m)
	for j, a := range anchors {
		aNorms[j] = normalizeAlignToken(a.Word)
	}

	// DP alignment: maximize total word similarity with small order-preserving preference.
	dp := make([][]float64, n+1)
	choice := make([][]int, n+1) // 0=skip target, 1=skip anchor, 2=match(i-1,j-1)
	for i := 0; i <= n; i++ {
		dp[i] = make([]float64, m+1)
		choice[i] = make([]int, m+1)
	}
	for i := 1; i <= n; i++ {
		for j := 1; j <= m; j++ {
			best := dp[i-1][j]
			ch := 0
			if dp[i][j-1] > best {
				best = dp[i][j-1]
				ch = 1
			}
			sc := wordMatchScore(tNorms[i-1], aNorms[j-1])
			if sc >= 0.55 {
				// Mild proximity bonus keeps repeated words ("Phantom, Phantom, Phantom") anchored sequentially.
				posT := float64(i-1) / math.Max(1, float64(n-1))
				posA := float64(j-1) / math.Max(1, float64(m-1))
				cand := dp[i-1][j-1] + sc + 0.05*(1.0-math.Abs(posT-posA))
				if cand > best {
					best = cand
					ch = 2
				}
			}
			dp[i][j] = best
			choice[i][j] = ch
		}
	}

	matchedAnchor := make([]int, n)
	for i := range matchedAnchor {
		matchedAnchor[i] = -1
	}
	i, j := n, m
	matchedCount := 0
	for i > 0 && j > 0 {
		switch choice[i][j] {
		case 2:
			matchedAnchor[i-1] = j - 1
			matchedCount++
			i--
			j--
		case 1:
			j--
		default:
			i--
		}
	}

	if matchedCount == 0 {
		return InterpolateWordTimings(strings.Join(fields, " "), windowStart, windowEnd, fallbackConf), 0
	}

	// Find first/last matched anchor bounds to tighten segment edges smoothly.
	effectiveStart := windowStart
	effectiveEnd := windowEnd
	if firstA := matchedAnchor[0]; firstA >= 0 {
		effectiveStart = anchors[firstA].StartSec
	}
	if lastA := matchedAnchor[n-1]; lastA >= 0 && anchors[lastA].EndSec > effectiveStart {
		effectiveEnd = anchors[lastA].EndSec
	}
	if effectiveEnd <= effectiveStart {
		effectiveStart = windowStart
		effectiveEnd = windowEnd
	}

	out := make([]WordTiming, n)
	cursor := effectiveStart
	idx := 0
	for idx < n {
		if aIdx := matchedAnchor[idx]; aIdx >= 0 {
			a := anchors[aIdx]
			ws := a.StartSec
			if ws < cursor {
				ws = cursor
			}
			we := a.EndSec
			if we <= ws {
				we = ws + 0.04
			}
			if we > effectiveEnd {
				effectiveEnd = we
			}
			conf := a.Confidence
			if conf <= 0 {
				conf = fallbackConf
			}
			out[idx] = WordTiming{
				Word:       fields[idx],
				StartSec:   ws,
				EndSec:     we,
				Confidence: conf,
			}
			cursor = we
			idx++
			continue
		}

		// Interpolate contiguous unmatched run up to next matched anchor (or effectiveEnd).
		runEnd := idx
		for runEnd < n && matchedAnchor[runEnd] < 0 {
			runEnd++
		}
		gapEnd := effectiveEnd
		if runEnd < n {
			nextA := anchors[matchedAnchor[runEnd]]
			if nextA.StartSec > cursor {
				gapEnd = nextA.StartSec
			} else {
				gapEnd = cursor + 0.05*float64(runEnd-idx)
			}
		}
		if gapEnd <= cursor {
			gapEnd = cursor + 0.05*float64(runEnd-idx)
		}
		seg := InterpolateWordTimings(strings.Join(fields[idx:runEnd], " "), cursor, gapEnd, fallbackConf)
		for k := 0; k < runEnd-idx; k++ {
			if k < len(seg) {
				out[idx+k] = seg[k]
			} else {
				out[idx+k] = WordTiming{Word: fields[idx+k], StartSec: cursor, EndSec: gapEnd, Confidence: fallbackConf}
			}
		}
		cursor = gapEnd
		idx = runEnd
	}
	return out, matchedCount
}

// RemapWordTimingsToText preserves existing audio-anchored word timings after minor text cleanup
// (e.g. meta-tag/emoji removal), only interpolating newly inserted/unmatched tokens between anchors.
func RemapWordTimingsToText(newText string, startSec, endSec, fallbackConf float64, existing []WordTiming) []WordTiming {
	fields := strings.Fields(strings.TrimSpace(newText))
	if len(fields) == 0 || endSec <= startSec {
		return nil
	}
	if len(existing) == 0 {
		return InterpolateWordTimings(newText, startSec, endSec, fallbackConf)
	}
	words, matched := alignWordsMonotonic(fields, existing, startSec, endSec, fallbackConf)
	if matched == 0 {
		return InterpolateWordTimings(newText, startSec, endSec, fallbackConf)
	}
	return words
}

// AlignCaptionLinesToWhisperWords aligns edited caption lines to real Whisper audio WordTimings
// using primary [StartSec - 1.5s, EndSec + 1.5s] and automatic +/-5.0s fallback for drifted lines,
// preserving edited display text and snapping timings monotonically to speech.
func AlignCaptionLinesToWhisperWords(lines []CaptionLine, audioWords []WordTiming) []CaptionLine {
	if len(lines) == 0 || len(audioWords) == 0 {
		return lines
	}
	sliceAnchors := func(winStart, winEnd float64) []WordTiming {
		var anchors []WordTiming
		for _, aw := range audioWords {
			if aw.EndSec >= winStart && aw.StartSec <= winEnd {
				anchors = append(anchors, aw)
			}
		}
		return anchors
	}
	out := make([]CaptionLine, len(lines))
	prevEnd := 0.0
	for i, ln := range lines {
		cl := ln
		fields := strings.Fields(strings.TrimSpace(cl.Text))
		if len(fields) == 0 {
			out[i] = cl
			continue
		}
		winStart := math.Max(0, math.Max(prevEnd-0.2, cl.StartSec-1.5))
		winEnd := math.Max(winStart+1.5, cl.EndSec+1.5)
		anchors := sliceAnchors(winStart, winEnd)

		var bestAligned []WordTiming
		var bestMatched int
		if len(anchors) > 0 {
			bestAligned, bestMatched = alignWordsMonotonic(fields, anchors, cl.StartSec, cl.EndSec, cl.Confidence)
		}

		// 2nd pass: if primary +-1.5s window yielded < 35% match (e.g. drifted gaming chunks), widen to +-5.0s.
		if bestMatched*100 < len(fields)*35 {
			wideStart := math.Max(0, math.Max(prevEnd-0.2, cl.StartSec-5.0))
			wideEnd := math.Max(wideStart+3.0, cl.EndSec+5.0)
			if wideAnchors := sliceAnchors(wideStart, wideEnd); len(wideAnchors) > len(anchors) {
				if wideAligned, wideMatched := alignWordsMonotonic(fields, wideAnchors, wideStart, wideEnd, cl.Confidence); wideMatched > bestMatched {
					bestAligned, bestMatched = wideAligned, wideMatched
				}
			}
		}

		if bestMatched > 0 && len(bestAligned) > 0 {
			// Tighten line boundaries to confident audio onset/offset without crossing previous line end.
			newStart := bestAligned[0].StartSec
			newEnd := bestAligned[len(bestAligned)-1].EndSec
			if bestMatched*2 >= len(fields) && newEnd > newStart {
				if newStart < prevEnd {
					newStart = prevEnd
				}
				if newEnd > newStart+0.05 {
					cl.StartSec = math.Round(newStart*1000) / 1000
					cl.EndSec = math.Round(newEnd*1000) / 1000
				}
			}
			cl.Words = bestAligned
		} else if len(cl.Words) == 0 {
			cl.Words = InterpolateWordTimings(cl.Text, cl.StartSec, cl.EndSec, cl.Confidence)
		}
		if cl.EndSec > prevEnd {
			prevEnd = cl.EndSec
		}
		out[i] = cl
	}
	return out
}

// DetectAdaptiveSilenceWindows prefers non-sparse cached silences, falling back from -35dB to -26dB
// on loud gameplay audio when fewer than 1 silence per 15s is detected.
func DetectAdaptiveSilenceWindows(ctx context.Context, audioPath string, totalDurSec float64, cached []AudioPeak, lookPath func(string) (string, error)) []AudioPeak {
	isAdequate := func(sils []AudioPeak) bool {
		if len(sils) == 0 {
			return false
		}
		if totalDurSec <= 25.0 {
			return true
		}
		return float64(len(sils)) >= math.Max(2, totalDurSec/15.0)
	}
	if isAdequate(cached) {
		return append([]AudioPeak(nil), cached...)
	}
	best := append([]AudioPeak(nil), cached...)
	if len(best) == 0 {
		if s35, err := DetectSilenceWindows(ctx, audioPath, "-35dB", 0.20, lookPath); err == nil {
			best = s35
		}
	}
	if isAdequate(best) || ctx.Err() != nil {
		return best
	}
	if s26, err := DetectSilenceWindows(ctx, audioPath, "-26dB", 0.18, lookPath); err == nil && len(s26) > len(best) {
		return s26
	}
	return best
}

// ComputeSpeechWindows returns active speech intervals as the complement of silencedetect intervals,
// filtering out micro-blips shorter than 0.15s.
func ComputeSpeechWindows(silences []AudioPeak, totalDur float64) []AudioPeak {
	if totalDur <= 0 {
		for _, s := range silences {
			if s.EndSec > totalDur {
				totalDur = s.EndSec
			}
		}
		if totalDur <= 0 {
			return nil
		}
	}
	if len(silences) == 0 {
		return []AudioPeak{{StartSec: 0, EndSec: math.Round(totalDur*100) / 100, Label: "speech"}}
	}
	type iv struct{ s, e float64 }
	cleaned := make([]iv, 0, len(silences))
	for _, sil := range silences {
		s := math.Max(0, sil.StartSec)
		e := math.Min(totalDur, sil.EndSec)
		if e > s+0.02 {
			cleaned = append(cleaned, iv{s: s, e: e})
		}
	}
	// Sort & merge overlapping silences
	for i := 0; i < len(cleaned); i++ {
		for j := i + 1; j < len(cleaned); j++ {
			if cleaned[j].s < cleaned[i].s {
				cleaned[i], cleaned[j] = cleaned[j], cleaned[i]
			}
		}
	}
	var merged []iv
	for _, c := range cleaned {
		if len(merged) == 0 || c.s > merged[len(merged)-1].e {
			merged = append(merged, c)
		} else if c.e > merged[len(merged)-1].e {
			merged[len(merged)-1].e = c.e
		}
	}
	var out []AudioPeak
	cursor := 0.0
	for _, m := range merged {
		if m.s-cursor >= 0.15 {
			out = append(out, AudioPeak{
				StartSec: math.Round(cursor*100) / 100,
				EndSec:   math.Round(m.s*100) / 100,
				Label:    "speech",
			})
		}
		if m.e > cursor {
			cursor = m.e
		}
	}
	if totalDur-cursor >= 0.15 {
		out = append(out, AudioPeak{
			StartSec: math.Round(cursor*100) / 100,
			EndSec:   math.Round(totalDur*100) / 100,
			Label:    "speech",
		})
	}
	return out
}

func intervalOverlap(a0, a1, b0, b1 float64) float64 {
	s := math.Max(a0, b0)
	e := math.Min(a1, b1)
	if e <= s {
		return 0
	}
	return e - s
}

// RescaleLineWords proportionally scales existing Words[] timings from [oldS, oldE] to [newS, newE],
// falling back to InterpolateWordTimings if no Words exist.
func RescaleLineWords(ln CaptionLine, oldS, oldE, newS, newE float64) []WordTiming {
	if len(ln.Words) == 0 || oldE <= oldS || newE <= newS {
		return InterpolateWordTimings(ln.Text, newS, newE, ln.Confidence)
	}
	oldDur := oldE - oldS
	newDur := newE - newS
	out := make([]WordTiming, len(ln.Words))
	for i, w := range ln.Words {
		ws := newS + ((w.StartSec-oldS)/oldDur)*newDur
		we := newS + ((w.EndSec-oldS)/oldDur)*newDur
		if ws < newS {
			ws = newS
		}
		if we > newE {
			we = newE
		}
		if we < ws {
			we = ws
		}
		out[i] = WordTiming{
			Word:       w.Word,
			StartSec:   math.Round(ws*1000) / 1000,
			EndSec:     math.Round(we*1000) / 1000,
			Confidence: w.Confidence,
		}
	}
	return out
}

// DetectAndSnapCaptionSilenceDrift detects when captions sit inside FFmpeg silencedetect gaps
// (e.g. opening silence onset drift or >40% lines starting outside speech windows) and snaps them
// monotonically onto the matching speech islands.
func DetectAndSnapCaptionSilenceDrift(lines []CaptionLine, speechWindows []AudioPeak) ([]CaptionLine, bool) {
	if len(lines) == 0 || len(speechWindows) == 0 {
		return lines, false
	}
	insideSpeech := func(s, e float64) bool {
		for _, w := range speechWindows {
			if s >= w.StartSec-0.15 && s < w.EndSec-0.05 {
				return true
			}
			if e > w.StartSec+0.15 && s < w.EndSec-0.15 {
				return true
			}
		}
		return false
	}

	firstIntrudes := lines[0].StartSec < speechWindows[0].StartSec-0.30
	outside := 0
	for _, ln := range lines {
		dur := ln.EndSec - ln.StartSec
		if dur <= 0 {
			dur = 0.5
		}
		// Count as outside if the line starts before any nearby speech window onset (or misses all windows)
		inWindow := false
		for _, w := range speechWindows {
			if ln.StartSec >= w.StartSec-0.15 && ln.StartSec <= w.EndSec-0.05 {
				inWindow = true
				break
			}
		}
		if !inWindow || !insideSpeech(ln.StartSec, ln.StartSec+dur) {
			outside++
		}
	}
	if !firstIntrudes && outside*10 <= len(lines)*4 {
		return lines, false
	}

	// Score uniform global shifts [-2.0s .. +2.0s] by total speech overlap + opening onset alignment.
	bestShift := 0.0
	bestScore := -1e9
	for step := -40; step <= 40; step++ {
		shift := float64(step) * 0.05
		if lines[0].StartSec+shift < 0 {
			continue
		}
		score := 0.0
		for _, ln := range lines {
			cs := ln.StartSec + shift
			ce := ln.EndSec + shift
			if ce <= cs {
				ce = cs + 0.5
			}
			for _, w := range speechWindows {
				score += intervalOverlap(cs, ce, w.StartSec, w.EndSec)
			}
		}
		// Penalize line[0] starting inside opening dead air before speechWindows[0].StartSec
		if s0 := lines[0].StartSec + shift; s0 < speechWindows[0].StartSec {
			score -= (speechWindows[0].StartSec - s0) * 1.5
		}
		if score > bestScore+1e-6 {
			bestScore = score
			bestShift = shift
		}
	}

	out := make([]CaptionLine, len(lines))
	prevEnd := 0.0
	maxDurEnd := speechWindows[len(speechWindows)-1].EndSec
	for i, ln := range lines {
		cl := ln
		origS, origE := ln.StartSec, ln.EndSec
		dur := origE - origS
		if dur <= 0.05 {
			dur = 0.5
		}
		ns := math.Max(0, origS+bestShift)
		if ns < prevEnd {
			ns = prevEnd
		}
		ne := ns + dur

		// Refine boundary onto nearest overlapping or immediately adjacent speech island (<= 0.8s gap).
		bestWIdx := -1
		bestOv := 0.0
		for wi, w := range speechWindows {
			ov := intervalOverlap(ns, ne, w.StartSec, w.EndSec)
			if ov > bestOv {
				bestOv = ov
				bestWIdx = wi
			}
		}
		if bestWIdx < 0 {
			bestDist := 1e9
			for wi, w := range speechWindows {
				dist := 0.0
				if ne < w.StartSec {
					dist = w.StartSec - ne
				} else if ns > w.EndSec {
					dist = ns - w.EndSec
				}
				if dist < bestDist {
					bestDist = dist
					bestWIdx = wi
				}
			}
			if bestWIdx >= 0 && bestDist > 0.85 {
				bestWIdx = -1
			}
		}
		if bestWIdx >= 0 {
			w := speechWindows[bestWIdx]
			if ns < w.StartSec && w.StartSec >= prevEnd {
				ns = w.StartSec
				ne = ns + dur
			}
			// If line fits cleanly inside isolated island up to a tight tail gap, clamp trailing overshoot into silence.
			if ne > w.EndSec && ne-w.EndSec <= 0.65 && w.EndSec > ns+0.25 {
				ne = w.EndSec
			}
		}
		if maxDurEnd > 0 && ne > maxDurEnd+0.5 {
			ne = math.Max(ns+0.2, maxDurEnd)
		}

		cl.StartSec = math.Round(ns*100) / 100
		cl.EndSec = math.Round(ne*100) / 100
		cl.Words = RescaleLineWords(ln, origS, origE, cl.StartSec, cl.EndSec)
		prevEnd = cl.EndSec
		out[i] = cl
	}
	return out, true
}
