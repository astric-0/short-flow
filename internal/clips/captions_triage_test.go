package clips

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/store"
	"strings"
	"testing"
)

func TestPolishCaptionsTextOnly_PreservesTimingsAndUnclear(t *testing.T) {
	var seenReq ai.RunRequest
	runner := &stubMediaCapRunner{
		handler: func(_ int, req ai.RunRequest) (ai.RawRunResult, error) {
			seenReq = req
			return ai.RawRunResult{
				JSON: []byte(`{"lines":[{"id":"l1","text":"Bhai skew smoke kiya?"},{"id":"l2","text":"muffled noise 😊"}]}`),
			}, nil
		},
	}
	in := []CaptionLine{
		{
			ID:       "l1",
			StartSec: 1.5,
			EndSec:   3.5,
			Speaker:  "You",
			Text:     "Bhai kyu smoke yaa?",
			Effect:   "slam",
			Words: []WordTiming{
				{Word: "Bhai", StartSec: 1.5, EndSec: 2.0, Confidence: 0.9},
				{Word: "kyu", StartSec: 2.0, EndSec: 2.5, Confidence: 0.9},
				{Word: "smoke", StartSec: 2.5, EndSec: 3.0, Confidence: 0.9},
				{Word: "yaa?", StartSec: 3.0, EndSec: 3.5, Confidence: 0.9},
			},
		},
		{
			ID:       "l2",
			StartSec: 4.0,
			EndSec:   6.0,
			Speaker:  "You",
			Text:     "mafal noise",
			Unclear:  true,
		},
	}

	got, err := PolishCaptionsTextOnly(context.Background(), TriageCaptionsOptions{
		Lines:     in,
		AIWorkDir: t.TempDir(),
		BundleDir: t.TempDir(),
		ClipID:    "c1",
		Language:  "hinglish",
		Runner:    runner,
		Agent:     store.AgentConfig{ID: "claude"},
	})
	if err != nil {
		t.Fatalf("PolishCaptionsTextOnly: %v", err)
	}
	if seenReq.Effort != "low" {
		t.Fatalf("expected effort='low', got %q", seenReq.Effort)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 lines preserved, got %d", len(got))
	}
	if got[0].Text != "Bhai skew smoke kiya?" || got[0].StartSec != 1.5 || got[0].EndSec != 3.5 || got[0].Effect != "slam" {
		t.Fatalf("unexpected polished line 0: %+v", got[0])
	}
	if len(got[0].Words) != 4 || got[0].Words[1].Word != "skew" {
		t.Fatalf("expected Words remapped cleanly, got %+v", got[0].Words)
	}
	if !got[1].Unclear || got[1].Text != "muffled noise" {
		t.Fatalf("expected line 1 to preserve Unclear=true and strip emoji, got %+v", got[1])
	}
}

func TestFixUnclearCaptionsWithAudio_WindowMergeBatchAndCleanup(t *testing.T) {
	workDir := t.TempDir()
	wavPath := filepath.Join(workDir, "src_16k.wav")
	_ = os.WriteFile(wavPath, make([]byte, 2048), 0o644)

	var sliceCalls int
	var concatSlices []string
	var concatGap float64
	var seenPrompt string

	runner := &stubMediaCapRunner{
		handler: func(_ int, req ai.RunRequest) (ai.RawRunResult, error) {
			seenPrompt = req.Prompt
			return ai.RawRunResult{
				JSON: []byte(`{
					"updates":[
						{"lineId":"u1","text":"Bhai revive de jaldi!","stillUnclear":false},
						{"lineId":"u2","text":"Cover pe aa","stillUnclear":false},
						{"lineId":"u3","text":"[inaudible]","stillUnclear":true}
					]
				}`),
			}, nil
		},
	}

	in := []CaptionLine{
		{ID: "c1", StartSec: 2.0, EndSec: 5.0, Text: "Untouched clear start"},
		{ID: "u1", StartSec: 10.0, EndSec: 12.0, Text: "bhai reevav...", Unclear: true},
		{ID: "u2", StartSec: 12.5, EndSec: 14.0, Text: "kavar pe", Unclear: true},
		{ID: "c2", StartSec: 20.0, EndSec: 23.0, Text: "Untouched clear middle"},
		{ID: "u3", StartSec: 40.0, EndSec: 42.0, Text: "gunfire static", Unclear: true},
	}

	got, err := FixUnclearCaptionsWithAudio(context.Background(), TriageCaptionsOptions{
		Lines:       in,
		WAVPath:     wavPath,
		AIWorkDir:   workDir,
		BundleDir:   workDir,
		ClipID:      "c1",
		DurationSec: 50.0,
		Language:    "hinglish",
		Runner:      runner,
		Agent:       store.AgentConfig{ID: "claude"},
		ExtractSliceWAV: func(_ context.Context, _ string, _, _ float64, outWAV string) error {
			sliceCalls++
			return os.WriteFile(outWAV, make([]byte, 256), 0o644)
		},
		ConcatWithGaps: func(_ context.Context, sliceWAVs []string, gapSec float64, outWAV string) error {
			concatSlices = append([]string(nil), sliceWAVs...)
			concatGap = gapSec
			return os.WriteFile(outWAV, make([]byte, 512), 0o644)
		},
	})
	if err != nil {
		t.Fatalf("FixUnclearCaptionsWithAudio: %v", err)
	}
	// u1 [9.5..12.5] + u2 [12.0..14.5] merge into 1 window; u3 [39.5..42.5] stays separate -> 2 slices.
	if sliceCalls != 2 || len(concatSlices) != 2 || concatGap != 0.5 {
		t.Fatalf("expected 2 merged windows concatenated with 0.5s gap, got slices=%d concat=%d gap=%.2f", sliceCalls, len(concatSlices), concatGap)
	}
	if !strings.Contains(seenPrompt, `"lineIds":["u1","u2"]`) {
		t.Fatalf("expected merged manifest for u1+u2, prompt=%s", seenPrompt)
	}
	if got[0].Text != "Untouched clear start" || got[3].Text != "Untouched clear middle" {
		t.Fatalf("expected non-unclear lines untouched, got %+v", got)
	}
	if got[1].Text != "Bhai revive de jaldi!" || got[1].Unclear {
		t.Fatalf("expected u1 fixed and unclear cleared, got %+v", got[1])
	}
	if got[2].Text != "Cover pe aa" || got[2].Unclear {
		t.Fatalf("expected u2 fixed and unclear cleared, got %+v", got[2])
	}
	if !got[4].Unclear {
		t.Fatalf("expected u3 still marked Unclear=true, got %+v", got[4])
	}

	// Verify temporary batch directory was cleaned up.
	entries, _ := os.ReadDir(workDir)
	for _, ent := range entries {
		if strings.HasPrefix(ent.Name(), "unclear_") {
			t.Fatalf("expected temp batch directory %s removed after completion", ent.Name())
		}
	}
}

var _ = json.Valid
