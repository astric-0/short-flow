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
