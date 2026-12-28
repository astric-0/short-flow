package clips

import (
	"testing"
)

func TestAlignCaptionLinesToWhisperWords_HinglishAndRepeated(t *testing.T) {
	audioWords := []WordTiming{
		{Word: "Thik", StartSec: 25.05, EndSec: 25.22, Confidence: 0.85},
		{Word: "hai", StartSec: 25.22, EndSec: 25.38, Confidence: 0.88},
		{Word: "3", StartSec: 25.42, EndSec: 25.55, Confidence: 0.92},
		{Word: "2", StartSec: 25.60, EndSec: 25.72, Confidence: 0.93},
		{Word: "1", StartSec: 25.76, EndSec: 25.88, Confidence: 0.94},
		{Word: "go", StartSec: 25.92, EndSec: 26.08, Confidence: 0.96},
	}
	editedLines := []CaptionLine{
		{
			ID:       "line-015",
			StartSec: 24.8,
			EndSec:   26.3,
			Text:     "Theek hai, three, two, one, go.",
			Effect:   "countdown",
		},
	}
	aligned := AlignCaptionLinesToWhisperWords(editedLines, audioWords)
	if len(aligned) != 1 {
		t.Fatalf("expected 1 line, got %d", len(aligned))
	}
	ln := aligned[0]
	if ln.Text != "Theek hai, three, two, one, go." {
		t.Fatalf("expected display text preserved, got %q", ln.Text)
	}
	if len(ln.Words) != 6 {
		t.Fatalf("expected 6 aligned words, got %d", len(ln.Words))
	}
	// Synonym/phonetic matches snap "three", "two", "one", "go" to audio DTW anchors
	if ln.Words[2].StartSec != 25.42 || ln.Words[3].StartSec != 25.60 || ln.Words[4].StartSec != 25.76 || ln.Words[5].StartSec != 25.92 {
		t.Fatalf("expected audio-aligned word starts [25.42, 25.60, 25.76, 25.92], got %+v", ln.Words)
	}
	if ln.StartSec != 25.05 || ln.EndSec != 26.08 {
		t.Fatalf("expected line bounds tightened to [25.05, 26.08], got [%.2f, %.2f]", ln.StartSec, ln.EndSec)
	}
}

func TestSanitizeCaptionLinesPreservesAnchoredWordsOnMetaStrip(t *testing.T) {
	in := []CaptionLine{
		{
			ID:       "l1",
			StartSec: 1.0,
			EndSec:   2.5,
			Text:     "Headshot [inaudible] bhai!",
			Words: []WordTiming{
				{Word: "Headshot", StartSec: 1.05, EndSec: 1.40, Confidence: 0.9},
				{Word: "[inaudible]", StartSec: 1.40, EndSec: 1.90, Confidence: 0.3},
				{Word: "bhai!", StartSec: 2.05, EndSec: 2.48, Confidence: 0.95},
			},
		},
	}
	got := SanitizeCaptionLines(in)
	if len(got) != 1 || got[0].Text != "Headshot bhai!" {
		t.Fatalf("unexpected sanitized output: %+v", got)
	}
	if len(got[0].Words) != 2 || got[0].Words[0].StartSec != 1.05 || got[0].Words[1].StartSec != 2.05 {
		t.Fatalf("expected existing audio anchors [1.05, 2.05] preserved after meta-tag strip, got %+v", got[0].Words)
	}
}

func TestAlignCaptionLinesToWhisperWords_WideDriftAndDevanagari(t *testing.T) {
	audioWords := []WordTiming{
		{Word: "ठीक", StartSec: 11.10, EndSec: 11.45, Confidence: 0.9},
		{Word: "है", StartSec: 11.46, EndSec: 11.72, Confidence: 0.9},
		{Word: "कैसे", StartSec: 11.80, EndSec: 12.25, Confidence: 0.92},
	}
	edited := []CaptionLine{
		{
			ID:       "l1",
			StartSec: 10.0, // drifted by > 1.0s from real speech (11.10)
			EndSec:   11.2,
			Text:     "Theek hai, kaise!",
		},
	}
	got := AlignCaptionLinesToWhisperWords(edited, audioWords)
	if len(got) != 1 || len(got[0].Words) != 3 {
		t.Fatalf("expected 3 aligned words, got %+v", got)
	}
	if got[0].Words[0].StartSec != 11.10 || got[0].Words[2].StartSec != 11.80 {
		t.Fatalf("expected +-1.5s drifted Devanagari match [11.10, ..., 11.80], got %+v", got[0].Words)
	}
}

func TestComputeSpeechWindowsAndSilenceDriftSnap(t *testing.T) {
	silences := []AudioPeak{
		{StartSec: 0, EndSec: 1.37},
		{StartSec: 2.85, EndSec: 3.75},
		{StartSec: 4.13, EndSec: 5.19},
		{StartSec: 25.44, EndSec: 25.96},
		{StartSec: 27.01, EndSec: 27.56},
	}
	sw := ComputeSpeechWindows(silences, 30.0)
	if len(sw) < 4 || sw[0].StartSec != 1.37 || sw[0].EndSec != 2.85 {
		t.Fatalf("unexpected speech windows complement: %+v", sw)
	}

	drifted := []CaptionLine{
		{ID: "line-001", StartSec: 0.40, EndSec: 2.00, Text: "Headshot toh nahi laga."},
		{ID: "line-002", StartSec: 5.05, EndSec: 6.10, Text: "Yeh hota hai headshot!"},
		{ID: "line-015", StartSec: 25.00, EndSec: 25.90, Text: "Theek hai, three, two, one, go."},
	}
	snapped, ok := DetectAndSnapCaptionSilenceDrift(drifted, sw)
	if !ok {
		t.Fatalf("expected silence drift detection to trigger")
	}
	if snapped[0].StartSec < 1.35 || snapped[0].StartSec > 1.40 {
		t.Fatalf("expected line-001 snapped cleanly onto 1.37s voice onset, got %.2f", snapped[0].StartSec)
	}
	if snapped[2].StartSec < 25.90 || snapped[2].EndSec > 27.05 {
		t.Fatalf("expected line-015 snapped onto [25.96, 27.01] island, got [%.2f, %.2f]", snapped[2].StartSec, snapped[2].EndSec)
	}
}

func TestAlignCaptionLinesToWhisperWords_WideWindowFallback(t *testing.T) {
	// Audio speech occurs at 20.10..21.10s, outside +-1.5s from edited line (16.40..17.30s)
	// so primary pass matches <35% and +-5.0s monotonic fallback snaps the Hinglish words cleanly.
	audioWords := []WordTiming{
		{Word: "अरे", StartSec: 20.10, EndSec: 20.38, Confidence: 0.91},
		{Word: "जल्दी", StartSec: 20.40, EndSec: 20.72, Confidence: 0.90},
		{Word: "रोटेट", StartSec: 20.74, EndSec: 21.10, Confidence: 0.92},
	}
	edited := []CaptionLine{
		{ID: "l1", StartSec: 16.40, EndSec: 17.30, Text: "Are jaldi rotate!"},
	}
	got := AlignCaptionLinesToWhisperWords(edited, audioWords)
	if len(got) != 1 || len(got[0].Words) != 3 {
		t.Fatalf("expected 3 aligned words via +-5.0s wide fallback, got %+v", got)
	}
	if got[0].Words[0].StartSec != 20.10 || got[0].Words[2].EndSec != 21.10 {
		t.Fatalf("expected [20.10..21.10] anchored via wide window, got %+v", got[0].Words)
	}
}
