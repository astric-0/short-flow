package editor

import (
	"encoding/json"
	"testing"
)

func TestEditScopeDefaultsRoundTripAndAllowsNote(t *testing.T) {
	legacy := Project{ID: "legacy-1", Format: FormatShort}
	eff := legacy.EffectiveScope()
	if !eff.Cuts || !eff.Captions || !eff.Comments || !eff.Memes || !eff.Zooms || !eff.SFX || !eff.BGM {
		t.Fatalf("expected legacy Project{Scope: nil}.EffectiveScope() to enable all 7 flags, got %+v", eff)
	}

	custom := EditScope{
		Cuts:     false,
		Captions: true,
		Comments: true,
		Memes:    false,
		Zooms:    false,
		SFX:      false,
		BGM:      false,
	}
	p := Project{ID: "scoped-1", Format: FormatLongForm, Scope: &custom}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("marshal scoped project: %v", err)
	}
	var decoded Project
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal scoped project: %v", err)
	}
	got := decoded.EffectiveScope()
	if got != custom {
		t.Fatalf("expected round-tripped EditScope=%+v, got %+v", custom, got)
	}

	if !custom.AllowsNoteKind("comment") || !custom.AllowsNoteKind("caption") || !custom.AllowsNoteKind("hook") || !custom.AllowsNoteKind("feedback") {
		t.Fatalf("expected comment/caption/hook/feedback allowed in CC+Comments scope")
	}
	for _, dis := range []string{"gif", "cutaway", "meme", "zoom", "sfx", "cut", "cut_bgm"} {
		if custom.AllowsNoteKind(dis) {
			t.Fatalf("expected kind %q disallowed when unchecked", dis)
		}
	}
	if !custom.AllowsNote(Note{Kind: "overlay", Text: "Text note"}) {
		t.Fatalf("expected text overlay allowed when Comments=true")
	}
	if custom.AllowsNote(Note{Kind: "overlay", AssetPath: `C:\vault\img.png`}) {
		t.Fatalf("expected media overlay disallowed when Memes=false")
	}
}
