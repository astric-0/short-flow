package clips

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildWhisperArgsAndMultilingual(t *testing.T) {
	if IsMultilingualWhisperModel("ggml-base.en.bin") {
		t.Fatalf("expected ggml-base.en.bin to be English-only")
	}
	if !IsMultilingualWhisperModel("ggml-small.bin") {
		t.Fatalf("expected ggml-small.bin to be multilingual")
	}

	// English-only model must NEVER receive -l auto even if hinglish is requested
	enArgs := strings.Join(BuildWhisperArgs("ggml-base.en.bin", "in.wav", "out", "hinglish"), " ")
	if strings.Contains(enArgs, "-l auto") || !strings.Contains(enArgs, "-l en") {
		t.Fatalf("expected -l en for *.en.bin, got: %s", enArgs)
	}

	// Multilingual model in hinglish mode uses -l hi + Hinglish gaming --prompt + -sow + -dtw small; auto uses -l auto
	hiArgs := strings.Join(BuildWhisperArgs("ggml-small.bin", "in.wav", "out", "hinglish"), " ")
	if !strings.Contains(hiArgs, "-l hi") || !strings.Contains(hiArgs, "--prompt") || !strings.Contains(hiArgs, "headshot") {
		t.Fatalf("expected -l hi + Hinglish prompt for ggml-small.bin, got: %s", hiArgs)
	}
	autoArgs := strings.Join(BuildWhisperArgs("ggml-small.bin", "in.wav", "out", "auto"), " ")
	if !strings.Contains(autoArgs, "-l auto") {
		t.Fatalf("expected -l auto for explicit auto mode on ggml-small.bin, got: %s", autoArgs)
	}
	if !strings.Contains(hiArgs, "-sow") || !strings.Contains(hiArgs, "-dtw small") {
		t.Fatalf("expected -sow and -dtw small in BuildWhisperArgs, got: %s", hiArgs)
	}

	if got := WhisperDTWPreset("ggml-small.bin"); got != "small" {
		t.Fatalf("expected preset small, got %q", got)
	}
	if got := WhisperDTWPreset("ggml-base.en.bin"); got != "base.en" {
		t.Fatalf("expected preset base.en, got %q", got)
	}
	if got := WhisperDTWPreset("my-custom-hinglish.bin"); got != "" {
		t.Fatalf("expected empty preset for unknown custom model, got %q", got)
	}
	customArgs := strings.Join(BuildWhisperArgs("my-custom-hinglish.bin", "in.wav", "out", "hinglish"), " ")
	if strings.Contains(customArgs, "-dtw") || !strings.Contains(customArgs, "-sow") {
		t.Fatalf("expected custom model to omit -dtw and keep -sow, got: %s", customArgs)
	}
}

func TestDetectWhisperPrefersWhisperCLIOverMain(t *testing.T) {
	baseDir := t.TempDir()
	wDir := ManagedWhisperDir(baseDir)
	_ = os.MkdirAll(wDir, 0o755)
	_ = os.WriteFile(filepath.Join(wDir, "main.exe"), []byte("deprecated"), 0o644)
	cliPath := filepath.Join(wDir, "whisper-cli.exe")
	_ = os.WriteFile(cliPath, []byte("cli"), 0o644)

	st := DetectWhisper(baseDir, "", "small", "whisper_ai", nil)
	if !st.Installed || filepath.Clean(st.BinaryPath) != filepath.Clean(cliPath) {
		t.Fatalf("expected managed whisper-cli.exe preference, got %+v", st)
	}
	// Custom pointing at main.exe upgrades to sibling whisper-cli.exe
	stCustom := DetectWhisper(baseDir, filepath.Join(wDir, "main.exe"), "small", "whisper_ai", nil)
	if !stCustom.Installed || filepath.Clean(stCustom.BinaryPath) != filepath.Clean(cliPath) {
		t.Fatalf("expected custom main.exe to upgrade to sibling whisper-cli.exe, got %+v", stCustom)
	}
}

func TestParseWhisperDetailedJSON_TDTWAndOffsetsFallback(t *testing.T) {
	raw := []byte(`{
	  "transcription": [
	    {
	      "offsets": {"from": 25000, "to": 26000},
	      "text": " three two one",
	      "tokens": [
	        {"text": " three", "p": 0.91, "t_dtw": 2512, "offsets": {"from": 25000, "to": 25300}},
	        {"text": " two",   "p": 0.93, "t_dtw": 2545, "offsets": {"from": 25300, "to": 25600}},
	        {"text": " one",   "p": 0.95, "t_dtw": 2572, "offsets": {"from": 25600, "to": 25950}}
	      ]
	    },
	    {
	      "offsets": {"from": 27000, "to": 28000},
	      "text": " go now",
	      "tokens": [
	        {"text": " go",  "p": 0.90, "t_dtw": -1, "offsets": {"from": 27000, "to": 27400}},
	        {"text": " now", "p": 0.92, "t_dtw": 0,  "offsets": {"from": 27400, "to": 27900}}
	      ]
	    }
	  ]
	}`)
	segs, err := ParseWhisperDetailedJSON(raw)
	if err != nil {
		t.Fatalf("ParseWhisperDetailedJSON: %v", err)
	}
	if len(segs) != 2 {
		t.Fatalf("expected 2 segments, got %d", len(segs))
	}
	// First segment uses t_dtw centiseconds (2512 -> 25.12s, 2545 -> 25.45s, 2572 -> 25.72s)
	w0 := segs[0].Words
	if len(w0) != 3 || w0[0].StartSec != 25.12 || w0[1].StartSec != 25.45 || w0[2].StartSec != 25.72 {
		t.Fatalf("expected t_dtw centisecond timings [25.12, 25.45, 25.72], got %+v", w0)
	}
	// Second segment has t_dtw <= 0 so falls back to offsets ms/1000
	w1 := segs[1].Words
	if len(w1) != 2 || w1[0].StartSec != 27.0 || w1[1].StartSec != 27.4 || w1[1].EndSec != 27.9 {
		t.Fatalf("expected offsets fallback timings [27.0->27.4, 27.4->27.9], got %+v", w1)
	}
}

func TestParseWhisperDetailedJSON_PunctuationDTWAndCaptionLineWords(t *testing.T) {
	raw := []byte(`{
	  "transcription": [
	    {
	      "offsets": {"from": 1000, "to": 2500},
	      "text": " Seekh le, bhai!",
	      "tokens": [
	        {"text": " Seekh", "p": 0.91, "t_dtw": 105, "offsets": {"from": 1000, "to": 1400}},
	        {"text": " le",    "p": 0.92, "t_dtw": 142, "offsets": {"from": 1400, "to": 1750}},
	        {"text": ",",      "p": 0.50, "t_dtw": 0,   "offsets": {"from": 0,    "to": 0}},
	        {"text": " bhai",  "p": 0.95, "t_dtw": 182, "offsets": {"from": 1800, "to": 2300}},
	        {"text": "!",      "p": 0.60, "t_dtw": 0,   "offsets": {"from": 0,    "to": 0}}
	      ]
	    }
	  ]
	}`)
	segs, err := ParseWhisperDetailedJSON(raw)
	if err != nil || len(segs) != 1 {
		t.Fatalf("ParseWhisperDetailedJSON failed: len=%d err=%v", len(segs), err)
	}
	// CaptionLine.Words is directly populated (no shadowing by WhisperSegment.Words)
	if len(segs[0].CaptionLine.Words) != 3 {
		t.Fatalf("expected 3 CaptionLine.Words despite zero-DTW punctuation, got %+v", segs[0].CaptionLine.Words)
	}
	if segs[0].CaptionLine.Words[0].StartSec != 1.05 || segs[0].CaptionLine.Words[2].StartSec != 1.82 {
		t.Fatalf("expected DTW anchors [1.05, ..., 1.82] preserved, got %+v", segs[0].CaptionLine.Words)
	}
}

func TestIsHallucinatedWhisperOutput(t *testing.T) {
	hallucinated := []CaptionLine{
		{Text: "I'm going to go back to the next one."},
		{Text: "I'm going to go back to the next one."},
		{Text: "I'm going to go back to the next one."},
		{Text: "I'm going to go back to the next one."},
		{Text: "I'm going to go back to the next one."},
		{Text: "I'm going to go back to the next one."},
	}
	if !IsHallucinatedWhisperOutput(hallucinated) {
		t.Fatalf("expected repeated English lines to be flagged as hallucinated")
	}
	normal := []CaptionLine{
		{Text: "Headshot toh nahi laga."},
		{Text: "Yeh hota hai headshot!"},
		{Text: "Seekh le."},
	}
	if IsHallucinatedWhisperOutput(normal) {
		t.Fatalf("did not expect distinct Hinglish lines to be flagged as hallucinated")
	}
}

func TestWhisperFastModeAndDisableDTWFlags(t *testing.T) {
	fastArgs := strings.Join(buildWhisperArgsWithOpts("ggml-small.bin", "chunk.wav", "out", WhisperRunOptions{
		Language:     "hinglish",
		FastMode:     true,
		DisableDTW:   true,
		Threads:      4,
		VADModelPath: "ggml-silero-v5.1.2.bin",
	}, true, true, true), " ")
	for _, want := range []string{"-t 4", "-bo 1", "-bs 1", "-mc 64", "-sow", "-l hi", "--vad", "-vm ggml-silero-v5.1.2.bin", "-vt 0.30", "-vp 300", "-vspd 150", "-vsd 200", "-vmsd 5.5"} {
		if !strings.Contains(fastArgs, want) {
			t.Fatalf("expected %q in FastMode args, got: %s", want, fastArgs)
		}
	}
	if strings.Contains(fastArgs, "-dtw") {
		t.Fatalf("expected -dtw omitted when DisableDTW=true, got: %s", fastArgs)
	}
	if !strings.Contains(fastArgs, "-np") {
		t.Fatalf("expected -np when OnPercent==nil, got: %s", fastArgs)
	}

	ppArgs := strings.Join(buildWhisperArgsWithOpts("ggml-small.bin", "chunk.wav", "out", WhisperRunOptions{
		Language:     "hinglish",
		FastMode:     true,
		VADModelPath: "ggml-silero-v5.1.2.bin",
		OnPercent:    func(int) {},
	}, true, true, true), " ")
	if !strings.Contains(ppArgs, "-pp") || strings.Contains(ppArgs, "-np") {
		t.Fatalf("expected -pp and omitted -np when OnPercent!=nil, got: %s", ppArgs)
	}

	// English-only models keep -l en even if hinglish is requested.
	enModelArgs := strings.Join(buildWhisperArgsWithOpts("ggml-base.en.bin", "chunk.wav", "out", WhisperRunOptions{
		Language: "hinglish",
	}, false, false, false), " ")
	if !strings.Contains(enModelArgs, "-l en") || strings.Contains(enModelArgs, "--vad") {
		t.Fatalf("expected -l en and no --vad on disabled run, got: %s", enModelArgs)
	}

	// Default mode retains -dtw and omits fast decode overrides
	defArgs := strings.Join(BuildWhisperArgs("ggml-small.bin", "chunk.wav", "out", "hinglish"), " ")
	if !strings.Contains(defArgs, "-dtw small") || strings.Contains(defArgs, "-bo 1") {
		t.Fatalf("expected default -dtw small without -bo 1, got: %s", defArgs)
	}
}

func TestWhisperModelCatalogNoQ5_1(t *testing.T) {
	for _, m := range WhisperModelCatalog() {
		if strings.Contains(strings.ToLower(m.Name), "q5_1") || strings.Contains(strings.ToLower(m.FileName), "q5_1") {
			t.Fatalf("catalog must not offer q5_1 quantized models (slow/inaccurate DTW): %+v", m)
		}
	}
}

func TestParseWhisperDetailedJSON_UnclearSignals(t *testing.T) {
	// Case 1: Hinglish transcript where segment 0 is clear Latin, segment 1 has low avg conf (<0.48),
	// segment 2 is sparse (<1.2 tok/s over >=3.0s), and segment 3 slips into Devanagari in a Latin-dominant clip.
	raw := []byte(`{
		"transcription": [
			{
				"offsets": {"from": 0, "to": 2000},
				"text": "Bhai cover de",
				"tokens": [
					{"text": "Bhai", "p": 0.91, "offsets": {"from": 0, "to": 500}},
					{"text": "cover", "p": 0.88, "offsets": {"from": 500, "to": 1200}},
					{"text": "de", "p": 0.92, "offsets": {"from": 1200, "to": 2000}}
				]
			},
			{
				"offsets": {"from": 2200, "to": 4200},
				"text": "maybe muffled",
				"tokens": [
					{"text": "maybe", "p": 0.31, "offsets": {"from": 2200, "to": 3100}},
					{"text": "muffled", "p": 0.42, "offsets": {"from": 3100, "to": 4200}}
				]
			},
			{
				"offsets": {"from": 5000, "to": 9000},
				"text": "okay",
				"tokens": [
					{"text": "okay", "p": 0.95, "offsets": {"from": 5000, "to": 6000}}
				]
			},
			{
				"offsets": {"from": 9500, "to": 11500},
				"text": "अरे भाई",
				"tokens": [
					{"text": "अरे", "p": 0.85, "offsets": {"from": 9500, "to": 10300}},
					{"text": "भाई", "p": 0.84, "offsets": {"from": 10300, "to": 11500}}
				]
			}
		]
	}`)
	segs, err := ParseWhisperDetailedJSON(raw)
	if err != nil {
		t.Fatalf("ParseWhisperDetailedJSON failed: %v", err)
	}
	if len(segs) != 4 {
		t.Fatalf("expected 4 segments, got %d", len(segs))
	}
	if segs[0].Unclear {
		t.Fatalf("expected clear Latin segment not unclear: %+v", segs[0])
	}
	if !segs[1].Unclear {
		t.Fatalf("expected low confidence (<0.48) segment flagged unclear: %+v", segs[1])
	}
	if !segs[2].Unclear {
		t.Fatalf("expected sparse (<1.2 tok/s over 4s) segment flagged unclear: %+v", segs[2])
	}
	if !segs[3].Unclear {
		t.Fatalf("expected Devanagari-in-Latin flip flagged unclear: %+v", segs[3])
	}

	// Case 2: Pure Hindi transcript (Devanagari dominant) must NOT flag Devanagari segments via script-flip.
	pureHindi := []byte(`{
		"transcription": [
			{"offsets": {"from": 0, "to": 2000}, "text": "अरे भाई जल्दी आओ", "tokens": [
				{"text": "अरे", "p": 0.90, "offsets": {"from": 0, "to": 400}},
				{"text": "भाई", "p": 0.90, "offsets": {"from": 400, "to": 900}},
				{"text": "जल्दी", "p": 0.90, "offsets": {"from": 900, "to": 1400}},
				{"text": "आओ", "p": 0.90, "offsets": {"from": 1400, "to": 2000}}
			]}
		]
	}`)
	hiSegs, err := ParseWhisperDetailedJSON(pureHindi)
	if err != nil {
		t.Fatalf("ParseWhisperDetailedJSON pureHindi failed: %v", err)
	}
	if len(hiSegs) != 1 || hiSegs[0].Unclear {
		t.Fatalf("expected pure Devanagari Hindi clip not flagged by script-flip: %+v", hiSegs)
	}
}

func TestParseWhisperProgressChunk(t *testing.T) {
	cases := []struct {
		in     string
		want   int
		wantOK bool
	}{
		{"whisper_print_progress: progress =   5%", 5, true},
		{"whisper_print_progress: progress = 100%", 100, true},
		{"progress=42%", 42, true},
		{"whisper_full_with_state: auto-detected language", 0, false},
	}
	for _, tc := range cases {
		got, ok := parseWhisperProgressChunk(tc.in)
		if ok != tc.wantOK || got != tc.want {
			t.Fatalf("parseWhisperProgressChunk(%q) = (%d, %v), want (%d, %v)", tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestParseWhisperDetailedJSON_VADTokenRebasePauseSplitAndLoop(t *testing.T) {
	// 1. Upstream #4046/#3754 VAD token-timeline rebase guard:
	// Segment sits at 6.75..9.76s while compressed VAD token offsets start near 0..270ms.
	// 2. Internal >= 0.35s pause split on > 3.5s segment + trailing pad tighten.
	// 3. In-segment consecutive 2-3 word repetition triggers Unclear=true.
	raw := []byte(`{
		"transcription": [
			{
				"offsets": {"from": 6750, "to": 9760},
				"text": "Bhai peek mat kar",
				"tokens": [
					{"text": "Bhai", "p": 0.92, "offsets": {"from": 0, "to": 70}},
					{"text": " peek", "p": 0.91, "offsets": {"from": 70, "to": 140}},
					{"text": " mat", "p": 0.90, "offsets": {"from": 140, "to": 200}},
					{"text": " kar", "p": 0.93, "offsets": {"from": 200, "to": 270}}
				]
			},
			{
				"offsets": {"from": 10000, "to": 16000},
				"text": "Left dekh bhai smoke hai",
				"tokens": [
					{"text": "Left", "p": 0.94, "offsets": {"from": 10050, "to": 10550}},
					{"text": " dekh", "p": 0.93, "offsets": {"from": 10560, "to": 11100}},
					{"text": " bhai", "p": 0.92, "offsets": {"from": 11120, "to": 11600}},
					{"text": " smoke", "p": 0.92, "offsets": {"from": 12400, "to": 13500}},
					{"text": " hai", "p": 0.91, "offsets": {"from": 13520, "to": 14500}}
				]
			},
			{
				"offsets": {"from": 16000, "to": 19500},
				"text": "rush kar bhai rush kar bhai rush kar bhai",
				"tokens": [
					{"text": "rush", "p": 0.85, "offsets": {"from": 16050, "to": 16300}},
					{"text": " kar", "p": 0.85, "offsets": {"from": 16300, "to": 16550}},
					{"text": " bhai", "p": 0.85, "offsets": {"from": 16550, "to": 16800}},
					{"text": " rush", "p": 0.85, "offsets": {"from": 16850, "to": 17100}},
					{"text": " kar", "p": 0.85, "offsets": {"from": 17100, "to": 17350}},
					{"text": " bhai", "p": 0.85, "offsets": {"from": 17350, "to": 17600}},
					{"text": " rush", "p": 0.85, "offsets": {"from": 17650, "to": 17900}},
					{"text": " kar", "p": 0.85, "offsets": {"from": 17900, "to": 18150}},
					{"text": " bhai", "p": 0.85, "offsets": {"from": 18150, "to": 18400}}
				]
			}
		]
	}`)
	segs, err := ParseWhisperDetailedJSON(raw)
	if err != nil {
		t.Fatalf("ParseWhisperDetailedJSON failed: %v", err)
	}
	if len(segs) != 4 {
		t.Fatalf("expected 4 segments after split (1 rebased + 2 split + 1 loop), got %d: %+v", len(segs), segs)
	}
	for _, w := range segs[0].Words {
		if w.StartSec < 6.75 || w.EndSec > 9.76 {
			t.Fatalf("expected VAD-rebased word inside [6.75, 9.76], got %+v", w)
		}
	}
	if segs[1].Text != "Left dekh bhai" || segs[2].Text != "smoke hai" {
		t.Fatalf("expected pause-split phrases ['Left dekh bhai', 'smoke hai'], got [%q, %q]", segs[1].Text, segs[2].Text)
	}
	if segs[2].EndSec > 14.70 {
		t.Fatalf("expected trailing pad tightened near last token (14.50 + 0.12), got %.2f", segs[2].EndSec)
	}
	if !segs[3].Unclear {
		t.Fatalf("expected in-segment 2-3w repeated loop flagged Unclear=true: %+v", segs[3])
	}
}
