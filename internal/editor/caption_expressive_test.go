package editor

import (
	"context"
	"encoding/json"
	"short-flow/internal/ai"
	"short-flow/internal/clips"
	"strings"
	"testing"
)

func TestApplyExpressiveLineUpdates_HotspotsAndSplitLines(t *testing.T) {
	lines := []clips.CaptionLine{
		{ID: "line-001", StartSec: 0.5, EndSec: 2.0, Speaker: "You", Text: "Normal calm intro"},
		{ID: "line-002", StartSec: 2.5, EndSec: 4.5, Speaker: "You", Text: "Wait what are you doing"},
	}

	updates := []expressiveLineUpdate{
		{
			LineID:  "line-002",
			Emotion: "disbelief",
			SplitLines: []expressiveSplitLine{
				{
					StartSec: 2.5, EndSec: 3.1, Text: "WAIT.",
					Emotion:    "shock",
					Expression: &clips.CaptionExpression{FontFamily: "Anton", TextCase: "upper", PixelSize: 88, ShadowStyle: "comic_hard", Rotation: -4.0, AnimIn: "pop"},
				},
				{
					StartSec: 3.15, EndSec: 4.5, Text: "WHAT ARE\nYOU DOING?!",
					Multiline:  true,
					Emotion:    "frustration",
					Expression: &clips.CaptionExpression{FontFamily: "Anton", TextCase: "upper", HighlightPill: true, HighlightColor: "#E11D48", Rotation: 3.0},
				},
			},
		},
	}

	got := ApplyExpressiveLineUpdates(lines, updates)
	if len(got) != 3 {
		t.Fatalf("expected 3 lines after splitting line-002, got %d: %+v", len(got), got)
	}
	if got[0].Expression != nil {
		t.Fatalf("expected line-001 to remain static (Expression=nil), got %+v", got[0].Expression)
	}
	if got[1].Text != "WAIT." || got[1].Expression == nil || got[1].Expression.AnimIn != "none" {
		t.Fatalf("expected sanitized AnimIn ('pop'->'none') on split line 1, got %+v", got[1])
	}
	if !got[2].Multiline || !strings.Contains(got[2].Text, "\n") {
		t.Fatalf("expected multiline preserved on split line 2, got %+v", got[2])
	}
}

func TestBuildMainCaptionOps_StaticBaselinePerLineOverrideAndExpressive(t *testing.T) {
	base := &CaptionBaseline{
		Font:          "Inter",
		PrimaryColor:  "#F8FAFC",
		AccentColor:   "#38BDF8",
		HighlightRule: "firstWord",
		HighlightPill: true,
	}
	items := []mainCapItem{
		{
			clipID: "c1",
			chunk: CaptionChunk{
				LineID:            "l1",
				StartSec:          0.5,
				EndSec:            2.0,
				Speaker:           "You",
				Text:              "Per line static override",
				StaticColor:       "#FFE14D",
				StaticAccentColor: "#F43F5E",
			},
		},
		{
			clipID: "c1",
			chunk: CaptionChunk{
				LineID:   "l2",
				StartSec: 2.5,
				EndSec:   4.0,
				Speaker:  "You",
				Text:     "WAIT.\nWHAT?!",
				Expression: &clips.CaptionExpression{
					Emotion:        "panic",
					FontFamily:     "Anton",
					TextCase:       "upper",
					Color:          "#FFE14D",
					ShadowStyle:    "comic_hard",
					HighlightPill:  true,
					HighlightColor: "#E11D48",
					Rotation:       -4.5,
					ScalePeak:      1.15,
					Multiline:      true,
				},
			},
		},
	}

	ops := buildMainCaptionOps(items, base, DefaultChannelDNA(), 1080, 1920)
	raw, _ := json.Marshal(ops)
	blob := string(raw)
	if !strings.Contains(blob, `"#ffffe14d"`) || !strings.Contains(blob, `"#fff43f5e"`) {
		t.Fatalf("expected per-line static color overrides in ops: %s", blob)
	}
	if !strings.Contains(blob, `"shadowBlur":0`) || !strings.Contains(blob, `"rotation":-4.5`) {
		t.Fatalf("expected comic_hard shadow and rotation in expressive ops: %s", blob)
	}
	if !strings.Contains(blob, `"set_keyframes"`) {
		t.Fatalf("expected ScalePeak keyframes in expressive ops: %s", blob)
	}
}

func TestRunExpressiveCaptionAndCommentPass_MockRunner(t *testing.T) {
	dir := t.TempDir()
	lines := []clips.CaptionLine{
		{ID: "line-001", StartSec: 0.4, EndSec: 1.8, Speaker: "You", Text: "Hold mid"},
		{ID: "line-002", StartSec: 2.0, EndSec: 3.5, Speaker: "TM1", Text: "Bro I flashed myself"},
	}
	gotLines, gotComments, err := RunExpressiveCaptionAndCommentPass(context.Background(), ExpressivePassOptions{
		Project: Project{
			ID: "p1", Title: "Test", Format: FormatShort,
			Scenes: []Scene{{
				ID: "s1",
				Clips: []ClipItem{
					{ID: "c0", SourcePath: "c0.mp4", DurationSec: 10.0},
					{ID: "c1", SourcePath: "c1.mp4", DurationSec: 8.0},
				},
			}},
		},
		ProjectDir:          dir,
		Clip:                ClipItem{ID: "c1", DurationSec: 8.0},
		Lines:               lines,
		GenerateExpressions: true,
		GenerateComments:    true,
		RunJSON: func(ctx context.Context, req ai.RunRequest) (ai.RawRunResult, error) {
			return ai.RawRunResult{
				JSON: []byte(`{
					"lineUpdates": [
						{"lineId": "line-002", "emotion": "frustration", "expression": {"fontFamily": "Anton", "color": "#FFE14D", "shadowStyle": "comic_hard", "rotation": 3}}
					],
					"comments": [
						{"timestampSec": 2.2, "durationSec": 2.0, "label": "Self flash", "text": "Certified *blind* teammate", "placement": "top-right"}
					]
				}`),
			}, nil
		},
	})
	if err != nil {
		t.Fatalf("RunExpressiveCaptionAndCommentPass: %v", err)
	}
	if len(gotLines) != 2 || gotLines[1].Expression == nil || gotLines[1].Emotion != "frustration" {
		t.Fatalf("expected expression applied on line-002, got %+v", gotLines)
	}
	// Clip c1 starts at seq=10.0s, so clip-local 2.2s maps to 12.2s with ClipID="c1".
	if len(gotComments) != 1 || gotComments[0].Kind != "comment" || gotComments[0].ClipID != "c1" || gotComments[0].TimestampS != 12.2 {
		t.Fatalf("expected 1 sequential-mapped comment at 12.2s for c1, got %+v", gotComments)
	}
}

func TestExpressiveJSON_ToleratesStringEncodedNumbersAndWeights(t *testing.T) {
	dir := t.TempDir()
	lines := []clips.CaptionLine{
		{ID: "line-001", StartSec: 0.4, EndSec: 2.4, Speaker: "You", Text: "What are you doing bro"},
	}
	gotLines, gotComments, err := RunExpressiveCaptionAndCommentPass(context.Background(), ExpressivePassOptions{
		Project:             Project{ID: "p1", Title: "Test", Format: FormatShort},
		ProjectDir:          dir,
		Clip:                ClipItem{ID: "c1", DurationSec: 5.0},
		Lines:               lines,
		GenerateExpressions: true,
		GenerateComments:    true,
		RunJSON: func(ctx context.Context, req ai.RunRequest) (ai.RawRunResult, error) {
			return ai.RawRunResult{
				JSON: []byte(`{
					"lineUpdates": [
						{
							"lineId": "line-001",
							"emotion": "shock",
							"expression": {
								"fontFamily": "Anton",
								"fontWeight": "bold",
								"pixelSize": "84px",
								"rotation": "-4deg",
								"scalePeak": "1.15",
								"yOffsetPct": "-5%",
								"italic": "true",
								"highlightPill": "true"
							}
						}
					],
					"comments": [
						{"timestampSec": "1.2s", "durationSec": "2.2", "text": "Bro *forgot* his own plan"}
					]
				}`),
			}, nil
		},
	})
	if err != nil {
		t.Fatalf("unexpected error on string-encoded JSON fields: %v", err)
	}
	ex := gotLines[0].Expression
	if ex == nil || ex.FontWeight != 700 || ex.PixelSize != 84 || ex.Rotation != -4 || ex.ScalePeak != 1.15 || ex.YOffsetPct != -5 || !ex.Italic || !ex.HighlightPill {
		t.Fatalf("unexpected parsed CaptionExpression: %+v", ex)
	}
	if len(gotComments) != 1 || gotComments[0].TimestampS != 1.2 || gotComments[0].DurationSec != 2.2 {
		t.Fatalf("unexpected parsed comment timings: %+v", gotComments)
	}
}

func TestRunSingleLineExpressionPass_TargetsExactLineAndRejectsEmpty(t *testing.T) {
	dir := t.TempDir()
	lines := []clips.CaptionLine{
		{ID: "line-001", StartSec: 0.4, EndSec: 1.8, Speaker: "You", Text: "Opening line"},
		{ID: "line-002", StartSec: 2.0, EndSec: 3.5, Speaker: "You", Text: "No way that missed!"},
	}

	// Verify prompt passes targetLineID and filters out mismatched updates.
	var capturedPrompt string
	updated, err := RunSingleLineExpressionPass(context.Background(), ExpressivePassOptions{
		Project:    Project{ID: "p1", Title: "Test", Format: FormatShort},
		ProjectDir: dir,
		Clip:       ClipItem{ID: "c1", DurationSec: 5.0},
		Lines:      lines,
		RunJSON: func(ctx context.Context, req ai.RunRequest) (ai.RawRunResult, error) {
			capturedPrompt = req.Prompt
			return ai.RawRunResult{
				JSON: []byte(`{
					"lineUpdates": [
						{"lineId": "line-001", "emotion": "wrong", "expression": {"color": "#FFFFFF"}},
						{"lineId": "line-002", "emotion": "disbelief", "expression": {"fontFamily": "Anton", "color": "#FFE14D", "shadowStyle": "comic_hard"}}
					]
				}`),
			}, nil
		},
	}, "line-002")
	if err != nil {
		t.Fatalf("RunSingleLineExpressionPass: %v", err)
	}
	if !strings.Contains(capturedPrompt, `"lineId": "line-002"`) {
		t.Fatalf("expected single-line schema prompt to reference target line-002")
	}
	if updated[0].Expression != nil || updated[1].Expression == nil || updated[1].Emotion != "disbelief" {
		t.Fatalf("expected only line-002 styled, got %+v", updated)
	}

	// Empty lineUpdates must return explicit error instead of silent no-op.
	_, emptyErr := RunSingleLineExpressionPass(context.Background(), ExpressivePassOptions{
		Project:    Project{ID: "p1", Title: "Test", Format: FormatShort},
		ProjectDir: dir,
		Clip:       ClipItem{ID: "c1", DurationSec: 5.0},
		Lines:      lines,
		RunJSON: func(ctx context.Context, req ai.RunRequest) (ai.RawRunResult, error) {
			return ai.RawRunResult{JSON: []byte(`{"lineUpdates": []}`)}, nil
		},
	}, "line-002")
	if emptyErr == nil {
		t.Fatalf("expected error when AI returns empty lineUpdates for target line")
	}
}

func TestRunExpressivePass_AcceptsStringSplitLinesAndComments(t *testing.T) {
	dir := t.TempDir()
	lines := []clips.CaptionLine{
		{ID: "line-001", StartSec: 0.6, EndSec: 3.6, Speaker: "You", Text: "Normal setup line"},
		{ID: "line-008", StartSec: 17.5, EndSec: 21.0, Speaker: "You", Text: "Ek bachcha nahi kar sakti, paanch chahiye, paanch."},
		{ID: "line-010", StartSec: 21.5, EndSec: 24.5, Speaker: "Teammate", Text: "Five-stack karna hai kya?"},
	}

	gotLines, gotComments, err := RunExpressiveCaptionAndCommentPass(context.Background(), ExpressivePassOptions{
		Project:             Project{ID: "p1", Title: "Test2v2", Format: FormatShort},
		ProjectDir:          dir,
		Clip:                ClipItem{ID: "c1", DurationSec: 41.0},
		Lines:               lines,
		GenerateExpressions: true,
		GenerateComments:    true,
		RunJSON: func(ctx context.Context, req ai.RunRequest) (ai.RawRunResult, error) {
			return ai.RawRunResult{
				JSON: []byte(`{
					"lineUpdates": [
						{
							"lineId": "line-008",
							"emotion": "frustration",
							"expression": {
								"emotion": "frustration",
								"fontFamily": "Anton",
								"fontWeight": 900,
								"pixelSize": 74,
								"color": "#FFE14D",
								"shadowStyle": "comic_hard",
								"multiline": true
							},
							"splitLines": ["Ek bachcha nahi kar sakti,", "paanch chahiye paanch."]
						},
						{
							"lineId": "line-010",
							"emotion": "sarcasm",
							"expression": {
								"emotion": "sarcasm",
								"fontFamily": "Montserrat",
								"fontWeight": 800,
								"pixelSize": 66,
								"color": "#FFFFFF",
								"highlightPill": true,
								"highlightColor": "#E11D48"
							},
							"splitLines": []
						}
					],
					"comments": [
						{"timestampSec": 21.5, "durationSec": 2.6, "label": "5-Stack Logic", "text": "Bro built a *Valorant* roster", "placement": "top-right"}
					]
				}`),
			}, nil
		},
	})
	if err != nil {
		t.Fatalf("expected string splitLines to parse cleanly, got error: %v", err)
	}
	if len(gotLines) != 3 {
		t.Fatalf("expected untimed string splitLines to keep 3 cues with multiline text, got %d", len(gotLines))
	}
	if gotLines[0].Expression != nil {
		t.Fatalf("expected line-001 to remain static")
	}
	if gotLines[1].Expression == nil || !gotLines[1].Multiline || gotLines[1].Text != "Ek bachcha nahi kar sakti,\npaanch chahiye paanch." {
		t.Fatalf("expected multiline expressive text on line-008, got %+v", gotLines[1])
	}
	if gotLines[2].Expression == nil || gotLines[2].Emotion != "sarcasm" {
		t.Fatalf("expected expression on line-010, got %+v", gotLines[2])
	}
	if len(gotComments) != 1 || gotComments[0].Text != "Bro built a *Valorant* roster" {
		t.Fatalf("expected comment preserved, got %+v", gotComments)
	}
}

func TestBuildTeammateCaptionOps_SupportsExpressiveStyling(t *testing.T) {
	items := []tmCapItem{
		{
			speaker: "TM1",
			chunk: CaptionChunk{
				LineID:   "tm-1",
				StartSec: 1.0,
				EndSec:   2.5,
				Speaker:  "TM1",
				Text:     "NO WAY BRO",
				Expression: &clips.CaptionExpression{
					Emotion:        "shock",
					FontFamily:     "Anton",
					Color:          "#FFE14D",
					HighlightPill:  true,
					HighlightColor: "#E11D48",
					Rotation:       -3.0,
					ShadowStyle:    "comic_hard",
				},
			},
		},
	}
	ops := buildTeammateCaptionOps(items, &CaptionBaseline{TeammateSide: "sides"}, DefaultChannelDNA(), 1080, 1920)
	raw, _ := json.Marshal(ops)
	blob := string(raw)
	for _, want := range []string{`"align":"left"`, `"fontFamily":"Anton"`, `"#ffe11d48"`, `"rotation":-3`, `"sf_tm:TM1:0"`} {
		if !strings.Contains(blob, want) {
			t.Fatalf("expected %s in teammate expressive ops: %s", want, blob)
		}
	}
}
