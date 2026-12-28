package clips

import (
	"testing"
)

func TestSanitizeCaptionLinesMetaTagsAndWords(t *testing.T) {
	in := []CaptionLine{
		{ID: "l1", StartSec: 1.0, EndSec: 2.0, Text: "[overlapping / unclear]"},
		{ID: "l2", StartSec: 2.5, EndSec: 4.5, Text: "Headshot [overlapping / unclear] bhai! 🔥"},
		{ID: "l3", StartSec: 5.0, EndSec: 6.0, Text: "[inaudible]"},
		{ID: "l4", StartSec: 6.2, EndSec: 7.0, Text: "[BLANK_AUDIO]"},
	}
	got := SanitizeCaptionLines(in)
	if len(got) != 1 {
		t.Fatalf("expected only 1 non-empty caption line after stripping meta-tags, got %d (%+v)", len(got), got)
	}
	if got[0].Text != "Headshot bhai!" {
		t.Fatalf("expected %q, got %q", "Headshot bhai!", got[0].Text)
	}
	if len(got[0].Words) != 2 || got[0].Words[0].Word != "Headshot" || got[0].Words[1].Word != "bhai!" {
		t.Fatalf("expected rebuilt Words[] for %q, got %+v", got[0].Text, got[0].Words)
	}
}

func TestSanitizeCaptionLines_ResyncsEditedTextAndBounds(t *testing.T) {
	in := []CaptionLine{
		{
			ID:       "line-037",
			StartSec: 10.0,
			EndSec:   12.0,
			Text:     "Abey maaro na Aniii!",
			Words: []WordTiming{
				{Word: "Abey", StartSec: 10.0, EndSec: 10.4, Confidence: 0.9},
				{Word: "maaro", StartSec: 10.4, EndSec: 10.9, Confidence: 0.9},
				{Word: "na", StartSec: 10.9, EndSec: 11.2, Confidence: 0.9},
				{Word: "Honey!", StartSec: 11.2, EndSec: 12.0, Confidence: 0.9},
			},
		},
	}
	got := SanitizeCaptionLines(in)
	if len(got) != 1 || len(got[0].Words) != 4 {
		t.Fatalf("expected 4 remapped words, got %+v", got)
	}
	if got[0].Words[3].Word != "Aniii!" {
		t.Fatalf("expected edited token 'Aniii!' in Words[], got %+v", got[0].Words)
	}
	if got[0].Words[0].StartSec != 10.0 || got[0].Words[1].StartSec != 10.4 || got[0].Words[2].StartSec != 10.9 {
		t.Fatalf("expected unchanged word timings preserved, got %+v", got[0].Words)
	}

	// Changing StartSec/EndSec without updating Words must rescale Words inside new bounds.
	shifted := []CaptionLine{{
		ID:       "line-038",
		StartSec: 20.0,
		EndSec:   22.0,
		Text:     "Ek sec ruko",
		Words: []WordTiming{
			{Word: "Ek", StartSec: 10.0, EndSec: 10.6},
			{Word: "sec", StartSec: 10.6, EndSec: 11.2},
			{Word: "ruko", StartSec: 11.2, EndSec: 12.0},
		},
	}}
	gotShifted := SanitizeCaptionLines(shifted)
	if len(gotShifted[0].Words) != 3 || gotShifted[0].Words[0].StartSec < 20.0 || gotShifted[0].Words[2].EndSec > 22.0 {
		t.Fatalf("expected words rescaled within [20.0, 22.0], got %+v", gotShifted[0].Words)
	}
}
