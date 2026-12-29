package clips

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/store"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type stubMediaCapRunner struct {
	mu      sync.Mutex
	prompts []string
	handler func(idx int, req ai.RunRequest) (ai.RawRunResult, error)
}

func (s *stubMediaCapRunner) Run(ctx context.Context, req ai.RunRequest) (ai.RunResult, error) {
	return ai.RunResult{}, nil
}

func (s *stubMediaCapRunner) RunJSON(_ context.Context, req ai.RunRequest) (ai.RawRunResult, error) {
	s.mu.Lock()
	idx := len(s.prompts)
	s.prompts = append(s.prompts, req.Prompt)
	s.mu.Unlock()
	return s.handler(idx, req)
}

func TestResolveWhisperModelForLanguage(t *testing.T) {
	modelsDir := t.TempDir()
	for _, fn := range []string{"ggml-base.en.bin", "ggml-small.bin"} {
		if err := os.WriteFile(filepath.Join(modelsDir, fn), make([]byte, 2048), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	wst := WhisperStatus{
		Installed:       true,
		ModelsDir:       modelsDir,
		ActiveModel:     "base.en",
		InstalledModels: []string{"base.en", "small"},
		Catalog:         WhisperModelCatalog(),
	}

	nameHi, pathHi := ResolveWhisperModelForLanguage(wst, "hinglish")
	if nameHi != "small" || !strings.HasSuffix(pathHi, "ggml-small.bin") {
		t.Fatalf("expected multilingual 'small' for hinglish, got %q (%q)", nameHi, pathHi)
	}

	nameEn, pathEn := ResolveWhisperModelForLanguage(wst, "en")
	if nameEn != "base.en" || !strings.HasSuffix(pathEn, "ggml-base.en.bin") {
		t.Fatalf("expected active 'base.en' for English, got %q (%q)", nameEn, pathEn)
	}
}

func TestPlanCaptionChunksContiguousAlongSilence(t *testing.T) {
	silences := []AudioPeak{
		{StartSec: 78.0, EndSec: 81.0},
		{StartSec: 162.0, EndSec: 165.0},
		{StartSec: 245.0, EndSec: 248.0},
		{StartSec: 330.0, EndSec: 333.0},
		{StartSec: 410.0, EndSec: 413.0},
		{StartSec: 495.0, EndSec: 499.0},
		{StartSec: 575.0, EndSec: 578.0},
	}
	total := 625.7
	chunks := PlanCaptionChunks(silences, total, 85.0)
	if len(chunks) < 7 {
		t.Fatalf("expected >=7 chunks for %.1fs clip, got %d (%+v)", total, len(chunks), chunks)
	}
	if chunks[0].StartSec != 0 || chunks[len(chunks)-1].EndSec != 625.7 {
		t.Fatalf("expected contiguous span [0, 625.7], got %+v", chunks)
	}
	for i, ch := range chunks {
		if ch.EndSec-ch.StartSec > 95.01 {
			t.Fatalf("chunk %d exceeded max 95s: %.2fs", i, ch.EndSec-ch.StartSec)
		}
		if i > 0 && ch.StartSec != chunks[i-1].EndSec {
			t.Fatalf("gap/overlap between chunks %d and %d: %.2f vs %.2f", i-1, i, chunks[i-1].EndSec, ch.StartSec)
		}
	}
}

func TestGenerateCaptionsForMediaFile_ChunkedAIOnlyAndPromptStripping(t *testing.T) {
	dir := t.TempDir()
	wav := filepath.Join(dir, "clip_16k.wav")
	_ = os.WriteFile(wav, make([]byte, 2048), 0o644)

	silences := []AudioPeak{
		{StartSec: 0.0, EndSec: 1.5},
		{StartSec: 79.0, EndSec: 81.0}, // midpoint 80.0
		{StartSec: 158.0, EndSec: 162.0},
	}
	runner := &stubMediaCapRunner{
		handler: func(_ int, req ai.RunRequest) (ai.RawRunResult, error) {
			if strings.Contains(req.Prompt, "chunk 1/2") {
				return ai.RawRunResult{
					JSON: []byte(`{"clipId":"c1","lines":[{"startSec":1.5,"endSec":3.0,"speaker":"You","text":"Pehla chunk line","words":[{"word":"Pehla","startSec":1.5,"endSec":2.0},{"word":"chunk","startSec":2.0,"endSec":2.5},{"word":"line","startSec":2.5,"endSec":3.0}]}]}`),
				}, nil
			}
			return ai.RawRunResult{
				JSON: []byte(`{"clipId":"c1","lines":[{"startSec":2.0,"endSec":4.0,"speaker":"You","text":"Doosra chunk line","words":[{"word":"Doosra","startSec":2.0,"endSec":2.6},{"word":"chunk","startSec":2.6,"endSec":3.2},{"word":"line","startSec":3.2,"endSec":4.0}]}]}`),
			}, nil
		},
	}

	var slicedMu sync.Mutex
	var slicedOffsets []float64
	lines, meta, err := GenerateCaptionsForMediaFile(context.Background(), MediaCaptionOptions{
		MediaPath:   "",
		WAVPath:     wav,
		AIWorkDir:   filepath.Join(dir, "ai"),
		ClipID:      "c1",
		Title:       "Long Highlight",
		DurationSec: 150.0,
		Mode:        "ai_only",
		Language:    "hinglish",
		Runner:      runner,
		Agent:       store.AgentConfig{ID: "claude"},
		ExtractChunkWAV: func(_ context.Context, _ string, startSec, durSec float64, outWAVPath string) error {
			slicedMu.Lock()
			slicedOffsets = append(slicedOffsets, startSec)
			slicedMu.Unlock()
			return os.WriteFile(outWAVPath, make([]byte, 128), 0o644)
		},
		DetectSilences: func(context.Context, string) ([]AudioPeak, error) {
			return silences, nil
		},
	})
	if err != nil {
		t.Fatalf("GenerateCaptionsForMediaFile(ai_only chunked): %v", err)
	}
	if meta.ChunkCount != 2 || len(slicedOffsets) != 2 {
		t.Fatalf("expected 2 chunks + 2 WAV slices, got chunkCount=%d slices=%+v", meta.ChunkCount, slicedOffsets)
	}
	if len(lines) != 2 {
		t.Fatalf("expected 2 merged lines, got %d", len(lines))
	}
	// Chunk 2 started at 80.0s -> returned relative [2.0, 4.0] must shift by +80.0 to [82.0, 84.0]
	if lines[1].StartSec != 82.0 || lines[1].EndSec != 84.0 || lines[1].Words[0].StartSec != 82.0 {
		t.Fatalf("expected chunk 2 offset +80.0 applied cleanly, got %+v", lines[1])
	}

	// Verify buildMediaCaptionPrompt strips bulky Words[] from draftLines JSON
	drafts := []CaptionLine{{
		ID:       "line-001",
		StartSec: 1.0,
		EndSec:   2.0,
		Text:     "Hello",
		Words:    []WordTiming{{Word: "Hello", StartSec: 1.0, EndSec: 2.0, Confidence: 0.99}},
	}}
	prompt := buildMediaCaptionPrompt(mediaCaptionPromptOptions{
		Title:       "Test",
		ClipID:      "c1",
		DurationSec: 5.0,
		DraftLines:  drafts,
		OutputPath:  "out.json",
	})
	if strings.Contains(prompt, `"confidence"`) || strings.Contains(prompt, `"words"`) {
		t.Fatalf("expected Words[] stripped from prompt draft JSON, got:\n%s", prompt)
	}

	// whisper_only mode rejects missing Whisper cleanly instead of silent nil
	_, _, err = GenerateCaptionsForMediaFile(context.Background(), MediaCaptionOptions{
		ClipID: "c1",
		Mode:   "whisper_only",
	})
	if err == nil {
		t.Fatalf("expected error for whisper_only when Whisper isn't installed")
	}
	_ = json.Valid([]byte(`{}`))
}

func TestGenerateCaptionsForMediaFile_StreamingAndMidRunCancel(t *testing.T) {
	dir := t.TempDir()
	workDir := filepath.Join(dir, "ai_turns")
	_ = os.MkdirAll(workDir, 0o755)
	wav := filepath.Join(dir, "long_16k.wav")
	_ = os.WriteFile(wav, make([]byte, 2048), 0o644)

	silences := []AudioPeak{
		{StartSec: 79.0, EndSec: 81.0},  // cut ~80s
		{StartSec: 159.0, EndSec: 161.0}, // cut ~160s -> 3 chunks (~240s total)
	}

	var maxActive int32
	var curActive int32
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	chunk1Done := make(chan struct{})
	runner := &stubMediaCapRunner{
		handler: func(idx int, req ai.RunRequest) (ai.RawRunResult, error) {
			active := atomic.AddInt32(&curActive, 1)
			defer atomic.AddInt32(&curActive, -1)
			for {
				prev := atomic.LoadInt32(&maxActive)
				if active <= prev || atomic.CompareAndSwapInt32(&maxActive, prev, active) {
					break
				}
			}
			if strings.Contains(req.Prompt, "chunk 1/3") {
				close(chunk1Done)
				return ai.RawRunResult{
					JSON: []byte(`{"clipId":"c1","lines":[{"startSec":1.0,"endSec":3.0,"speaker":"You","text":"Chunk one survived"}]}`),
				}, nil
			}
			// Wait for chunk 1 completion signal then stall until ctx cancel hits.
			<-chunk1Done
			time.Sleep(80 * time.Millisecond)
			cancel()
			<-ctx.Done()
			return ai.RawRunResult{}, ctx.Err()
		},
	}

	var partialCalls int
	var mu sync.Mutex
	var lastPartial []CaptionLine
	var tempPaths []string
	_, meta, err := GenerateCaptionsForMediaFile(ctx, MediaCaptionOptions{
		WAVPath:        wav,
		AIWorkDir:      workDir,
		ClipID:         "c1",
		Title:          "Long",
		DurationSec:    240.0,
		Mode:           "ai_only",
		Language:       "hinglish",
		MaxConcurrency: 2,
		CachedSilences: silences,
		Runner:         runner,
		Agent:          store.AgentConfig{ID: "claude"},
		ExtractChunkWAV: func(_ context.Context, _ string, _, _ float64, outWAVPath string) error {
			mu.Lock()
			tempPaths = append(tempPaths, outWAVPath)
			mu.Unlock()
			return os.WriteFile(outWAVPath, make([]byte, 128), 0o644)
		},
		OnChunkReady: func(partial []CaptionLine, doneChunks, totalChunks int) {
			mu.Lock()
			partialCalls++
			lastPartial = append([]CaptionLine(nil), partial...)
			mu.Unlock()
		},
	})
	if err == nil {
		t.Fatalf("expected cancellation error on mid-run cancel")
	}
	if atomic.LoadInt32(&maxActive) > 2 {
		t.Fatalf("expected concurrency <= 2, got %d", maxActive)
	}
	if partialCalls == 0 || len(lastPartial) != 1 || lastPartial[0].Text != "Chunk one survived" {
		t.Fatalf("expected OnChunkReady to preserve completed chunk 1, calls=%d lastPartial=%+v", partialCalls, lastPartial)
	}
	if len(meta.PartialLines) != 1 || meta.PartialLines[0].Text != "Chunk one survived" {
		t.Fatalf("expected meta.PartialLines populated on cancel, got %+v", meta.PartialLines)
	}
	for _, tp := range tempPaths {
		if _, stErr := os.Stat(tp); !os.IsNotExist(stErr) {
			t.Fatalf("expected temp chunk WAV %s cleaned up after cancel", tp)
		}
	}
}

func TestGenerateCaptionsLongClip_StreamsWhisperAndOneShotPolish(t *testing.T) {
	tmp := t.TempDir()
	wav := filepath.Join(tmp, "long_16k.wav")
	modelsDir := filepath.Join(tmp, "models")
	_ = os.MkdirAll(modelsDir, 0o755)
	fakeBin := filepath.Join(tmp, "whisper-cli.exe")
	fakeModel := filepath.Join(modelsDir, "ggml-small.bin")
	fakeVAD := filepath.Join(tmp, "ggml-silero-v5.1.2.bin")
	for _, p := range []string{wav, fakeBin, fakeModel, fakeVAD} {
		_ = os.WriteFile(p, make([]byte, 1024), 0o644)
	}

	silences := []AudioPeak{
		{StartSec: 79.0, EndSec: 81.0},
		{StartSec: 159.0, EndSec: 161.0},
	}

	var whisperCalls int32
	var seenVAD string
	runner := &stubMediaCapRunner{
		handler: func(_ int, req ai.RunRequest) (ai.RawRunResult, error) {
			// Should only be called ONCE for the 1-shot text polish, with low effort.
			if req.Effort != "low" {
				t.Fatalf("expected 1-shot polish Effort='low', got %q", req.Effort)
			}
			return ai.RawRunResult{
				JSON: []byte(`{"lines":[
					{"id":"line-001","text":"Bhai zone aa raha hai"},
					{"id":"line-002","text":"Quick smoke lagao"},
					{"id":"line-003","text":"Clutch nikal gaya!"}
				]}`),
			}, nil
		},
	}

	var partialCount int
	var mu sync.Mutex
	lines, meta, err := GenerateCaptionsForMediaFile(context.Background(), MediaCaptionOptions{
		WAVPath:      wav,
		AIWorkDir:    tmp,
		ClipID:       "c1",
		Title:        "Long",
		DurationSec:  240.0,
		Mode:         "whisper_ai",
		Language:     "hinglish",
		VADModelPath: fakeVAD,
		WhisperStatus: WhisperStatus{
			Installed:       true,
			BinaryPath:      fakeBin,
			ModelsDir:       modelsDir,
			ActiveModel:     "small",
			InstalledModels: []string{"small"},
			CaptionMode:     "whisper_ai",
			Catalog:         WhisperModelCatalog(),
		},
		MaxConcurrency:   2,
		CachedSilences:   silences,
		Runner:           runner,
		Agent:            store.AgentConfig{ID: "claude"},
		ExtractChunkWAV: func(_ context.Context, _ string, _, _ float64, outWAVPath string) error {
			return os.WriteFile(outWAVPath, make([]byte, 128), 0o644)
		},
		RunWhisperChunk: func(_ context.Context, _ string, _ string, opts WhisperRunOptions) ([]WhisperSegment, error) {
			n := atomic.AddInt32(&whisperCalls, 1)
			mu.Lock()
			seenVAD = opts.VADModelPath
			mu.Unlock()
			switch n {
			case 1:
				return []WhisperSegment{{StartSec: 2.0, EndSec: 5.0, Text: "bhai jone aa raha hai", Confidence: 0.9}}, nil
			case 2:
				return []WhisperSegment{{StartSec: 3.0, EndSec: 6.0, Text: "kwik smoke lagao", Confidence: 0.9}}, nil
			default:
				return []WhisperSegment{{StartSec: 4.0, EndSec: 7.0, Text: "klutch nikal gaya!", Confidence: 0.9}}, nil
			}
		},
		OnChunkReady: func(_ []CaptionLine, _, _ int) {
			mu.Lock()
			partialCount++
			mu.Unlock()
		},
	})
	if err != nil {
		t.Fatalf("GenerateCaptionsForMediaFile: %v", err)
	}
	if seenVAD != fakeVAD {
		t.Fatalf("expected VADModelPath %q forwarded to Whisper chunk run, got %q", fakeVAD, seenVAD)
	}
	if !meta.UsedWhisper || len(runner.prompts) != 1 {
		t.Fatalf("expected UsedWhisper=true and exactly 1 text-polish AI call (got %d calls)", len(runner.prompts))
	}
	if partialCount < 3 {
		t.Fatalf("expected live OnChunkReady calls for Whisper chunks + polish, got %d", partialCount)
	}
	if len(lines) != 3 || lines[0].Text != "Bhai zone aa raha hai" || lines[2].Text != "Clutch nikal gaya!" {
		t.Fatalf("expected 3 polished Whisper lines, got %+v", lines)
	}
}

func TestGenerateCaptionsLongClip_ResumePreservesExistingAndPolishesNew(t *testing.T) {
	tmp := t.TempDir()
	wav := filepath.Join(tmp, "long_16k.wav")
	modelsDir := filepath.Join(tmp, "models")
	_ = os.MkdirAll(modelsDir, 0o755)
	fakeBin := filepath.Join(tmp, "whisper-cli.exe")
	fakeModel := filepath.Join(modelsDir, "ggml-small.bin")
	_ = os.WriteFile(wav, make([]byte, 1024), 0o644)
	_ = os.WriteFile(fakeBin, make([]byte, 1024), 0o644)
	_ = os.WriteFile(fakeModel, make([]byte, 1024), 0o644)

	silences := []AudioPeak{
		{StartSec: 79.0, EndSec: 81.0},
		{StartSec: 159.0, EndSec: 161.0},
	}

	var mu sync.Mutex
	var extractStarts []float64
	var polishPrompts []string
	var details []string
	var stages []string
	var maxPct float64

	runner := &stubMediaCapRunner{
		handler: func(_ int, req ai.RunRequest) (ai.RawRunResult, error) {
			mu.Lock()
			polishPrompts = append(polishPrompts, req.Prompt)
			mu.Unlock()
			return ai.RawRunResult{
				JSON: []byte(`{"lines":[
					{"id":"line-001","text":"Aage cover le!"},
					{"id":"line-002","text":"Clutch nikal gaya!"}
				]}`),
			}, nil
		},
	}

	existing := []CaptionLine{
		{ID: "line-001", StartSec: 4.0, EndSec: 7.0, Speaker: "You", Text: "Pehle se polished line."},
	}
	var chunkSeq int32
	lines, _, err := GenerateCaptionsForMediaFile(context.Background(), MediaCaptionOptions{
		WAVPath:      wav,
		AIWorkDir:    tmp,
		ClipID:       "c1",
		Title:        "Resume",
		DurationSec:  240.0,
		Mode:         "whisper_ai",
		Language:     "hinglish",
		WhisperStatus: WhisperStatus{
			Installed:       true,
			BinaryPath:      fakeBin,
			ModelsDir:       modelsDir,
			ActiveModel:     "small",
			InstalledModels: []string{"small"},
			CaptionMode:     "whisper_ai",
			Catalog:         WhisperModelCatalog(),
		},
		MaxConcurrency: 2,
		CachedSilences: silences,
		ResumeFromSec:  80.0,
		ExistingLines:  existing,
		Runner:         runner,
		Agent:          store.AgentConfig{ID: "claude"},
		ExtractChunkWAV: func(_ context.Context, _ string, startSec, _ float64, outWAVPath string) error {
			mu.Lock()
			extractStarts = append(extractStarts, startSec)
			mu.Unlock()
			return os.WriteFile(outWAVPath, make([]byte, 128), 0o644)
		},
		RunWhisperChunk: func(_ context.Context, _ string, _ string, _ WhisperRunOptions) ([]WhisperSegment, error) {
			idx := atomic.AddInt32(&chunkSeq, 1)
			if idx == 1 {
				return []WhisperSegment{{StartSec: 5.0, EndSec: 8.0, Text: "aage kaver le", Confidence: 0.9}}, nil
			}
			return []WhisperSegment{{StartSec: 4.0, EndSec: 7.0, Text: "klutch nikal gaya", Confidence: 0.9}}, nil
		},
		OnPercent: func(pct float64, stage, _, detail string, _, _ int) {
			mu.Lock()
			stages = append(stages, stage)
			details = append(details, detail)
			if pct > maxPct {
				maxPct = pct
			}
			mu.Unlock()
		},
	})
	if err != nil {
		t.Fatalf("GenerateCaptionsForMediaFile resume failed: %v", err)
	}
	for _, s := range extractStarts {
		if s < 79.0 {
			t.Fatalf("expected resumed chunks starting >= 79s, got chunk start %.2fs", s)
		}
	}
	if len(polishPrompts) != 1 || strings.Contains(polishPrompts[0], "Pehle se polished line.") {
		t.Fatalf("expected Stage 2 polish only sent new lines (not existing prefix), prompts=%+v", polishPrompts)
	}
	if len(lines) != 3 {
		t.Fatalf("expected 3 merged lines (1 existing + 2 new), got %d: %+v", len(lines), lines)
	}
	if lines[0].ID != "line-001" || lines[0].Text != "Pehle se polished line." || lines[1].ID != "line-002" || lines[2].ID != "line-003" {
		t.Fatalf("unexpected merged/renumbered resume lines: %+v", lines)
	}
	if maxPct < 99.9 {
		t.Fatalf("expected progress to reach 100%%, got %.1f%%", maxPct)
	}
	joinedStages := strings.Join(stages, " | ")
	joinedDetails := strings.Join(details, " | ")
	if !strings.Contains(joinedStages, "stage1") || !strings.Contains(joinedStages, "stage2") {
		t.Fatalf("expected stage1 and stage2 codes, got %q", joinedStages)
	}
	if !strings.Contains(joinedDetails, "Stage 1/2") || !strings.Contains(joinedDetails, "Stage 2/2") {
		t.Fatalf("expected Stage 1/2 and Stage 2/2 details, got %q", joinedDetails)
	}
}

func TestGenerateCaptionsAIOnly_ParallelBurstAndTransientRetry(t *testing.T) {
	tmp := t.TempDir()
	wav := filepath.Join(tmp, "long_16k.wav")
	_ = os.WriteFile(wav, make([]byte, 2048), 0o644)

	silences := []AudioPeak{
		{StartSec: 79.0, EndSec: 81.0},
		{StartSec: 159.0, EndSec: 161.0},
		{StartSec: 239.0, EndSec: 241.0},
	}

	var curActive, maxActive int32
	var chunk0Calls int32
	barrier := make(chan struct{})
	var barrierOnce sync.Once
	var arrived int32

	runner := &stubMediaCapRunner{
		handler: func(_ int, req ai.RunRequest) (ai.RawRunResult, error) {
			active := atomic.AddInt32(&curActive, 1)
			for {
				prev := atomic.LoadInt32(&maxActive)
				if active <= prev || atomic.CompareAndSwapInt32(&maxActive, prev, active) {
					break
				}
			}
			defer atomic.AddInt32(&curActive, -1)

			// Verify 3+ chunks run simultaneously when MaxConcurrency allows.
			if atomic.AddInt32(&arrived, 1) >= 3 {
				barrierOnce.Do(func() { close(barrier) })
			}
			select {
			case <-barrier:
			case <-time.After(1500 * time.Millisecond):
			}

			if strings.Contains(req.Prompt, "chunk 1/4") {
				if atomic.AddInt32(&chunk0Calls, 1) == 1 {
					return ai.RawRunResult{}, errors.New("transient 429")
				}
			}
			return ai.RawRunResult{
				JSON: []byte(`{"clipId":"c1","lines":[{"startSec":1.0,"endSec":3.0,"speaker":"You","text":"Clean parallel line"}]}`),
			}, nil
		},
	}

	lines, meta, err := GenerateCaptionsForMediaFile(context.Background(), MediaCaptionOptions{
		WAVPath:        wav,
		AIWorkDir:      tmp,
		ClipID:         "c1",
		Title:          "ParallelAI",
		DurationSec:    320.0,
		Mode:           "ai_only",
		Language:       "hinglish",
		MaxConcurrency: 4,
		CachedSilences: silences,
		Runner:         runner,
		Agent:          store.AgentConfig{ID: "claude"},
		ExtractChunkWAV: func(_ context.Context, _ string, _, _ float64, outWAVPath string) error {
			return os.WriteFile(outWAVPath, make([]byte, 128), 0o644)
		},
	})
	if err != nil {
		t.Fatalf("expected transient retry to succeed cleanly, got %v", err)
	}
	if meta.ChunkCount != 4 || len(lines) != 4 {
		t.Fatalf("expected 4 chunks & 4 lines, got chunkCount=%d lines=%d", meta.ChunkCount, len(lines))
	}
	if atomic.LoadInt32(&maxActive) < 3 {
		t.Fatalf("expected >= 3 concurrent AI workers, got maxActive=%d", maxActive)
	}
	if atomic.LoadInt32(&chunk0Calls) != 2 {
		t.Fatalf("expected chunk 1 retried once on transient error, got calls=%d", chunk0Calls)
	}
}
