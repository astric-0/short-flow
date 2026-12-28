package clips

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/store"
	"sort"
	"strings"
	"sync"
	"time"
)

// CaptionChunkPlan describes one contiguous silence-bounded audio/caption chunk.
type CaptionChunkPlan struct {
	Index    int     `json:"index"`
	StartSec float64 `json:"startSec"`
	EndSec   float64 `json:"endSec"`
}

// MediaCaptionOptions configures the shared media-to-captions pipeline used by Clips Studio & AI Editor.
type MediaCaptionOptions struct {
	MediaPath           string
	BaseDir             string
	VADModelPath        string
	WAVPath             string
	AIWorkDir           string
	BundleDir           string
	ClipID              string
	Title               string
	DurationSec         float64
	Mode                string // "whisper_ai" | "whisper_only" | "ai_only"
	Language            string // "hinglish" | "en" | "hi" | "auto"
	WhisperStatus       WhisperStatus
	Runner              ai.Runner
	Agent               store.AgentConfig
	Model               string
	Effort              string
	SpeakerAliases      map[string]string
	TranscriptFallback  []CaptionLine
	IncludeVerification bool
	MaxConcurrency      int
	CachedSilences      []AudioPeak
	ResumeFromSec       float64
	ExistingLines       []CaptionLine
	LookPath            func(string) (string, error)
	Now                 func() time.Time
	OnProgress          func(phase, detail string, step, total int)
	OnPercent           func(pct float64, stage, phase, detail string, step, total int)
	OnChunkReady        func(partialLines []CaptionLine, doneChunks, totalChunks int)
	LockWAV             func() func()

	// Optional test seams for deterministic offline testing without live ffmpeg/whisper binaries.
	ExtractChunkWAV func(ctx context.Context, srcPath string, startSec, durSec float64, outWAVPath string) error
	DetectSilences  func(ctx context.Context, wavPath string) ([]AudioPeak, error)
	RunWhisperChunk func(ctx context.Context, modelFile, wavPath string, opts WhisperRunOptions) ([]WhisperSegment, error)
}

// CaptionGenMeta reports metadata & fallback details produced by GenerateCaptionsForMediaFile.
type CaptionGenMeta struct {
	UsedWhisper           bool
	HallucinatedDiscarded bool
	ModelUsed             string
	SourceTag             string // "whisper_ai" | "whisper_only" | "ai_only" | "transcript"
	SpeechWindows         []AudioPeak
	Verification          VerificationVerdict
	VerificationNote      string
	FallbackLines         []CaptionLine
	PartialLines          []CaptionLine
	ChunkCount            int
}

type whisperSidecarMeta struct {
	SourcePath   string `json:"sourcePath"`
	SourceSize   int64  `json:"sourceSize"`
	SourceModSec int64  `json:"sourceModSec"`
	Model        string `json:"model"`
	Language     string `json:"language"`
	Hallucinated bool   `json:"hallucinated"`
}

// ResolveWhisperModelForLanguage picks the best installed GGML model for the target language.
// For Hinglish/Auto/Hindi, multilingual models (small, medium) are preferred over English-only (*.en) models.
func ResolveWhisperModelForLanguage(wst WhisperStatus, language string) (modelName, modelPath string) {
	lang := strings.ToLower(strings.TrimSpace(language))
	preferMultilingual := lang == "" || lang == "hinglish" || lang == "auto" || lang == "hi"

	statValidModel := func(fileName string) string {
		if strings.TrimSpace(wst.ModelsDir) == "" || strings.TrimSpace(fileName) == "" {
			return ""
		}
		cand := filepath.Join(wst.ModelsDir, fileName)
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Size() > 0 {
			return cand
		}
		return ""
	}

	if preferMultilingual {
		for _, spec := range wst.Catalog {
			if !IsMultilingualWhisperModel(spec.FileName) {
				continue
			}
			if p := statValidModel(spec.FileName); p != "" {
				return spec.Name, p
			}
		}
	}

	if active := strings.TrimSpace(wst.ActiveModel); active != "" {
		for _, spec := range wst.Catalog {
			if strings.EqualFold(spec.Name, active) {
				if p := statValidModel(spec.FileName); p != "" {
					return spec.Name, p
				}
				break
			}
		}
	}

	for _, spec := range wst.Catalog {
		if p := statValidModel(spec.FileName); p != "" {
			return spec.Name, p
		}
	}

	if strings.TrimSpace(wst.ModelsDir) != "" {
		if entries, err := os.ReadDir(wst.ModelsDir); err == nil {
			for _, ent := range entries {
				if !ent.IsDir() && strings.HasSuffix(strings.ToLower(ent.Name()), ".bin") {
					name := strings.TrimSuffix(strings.TrimPrefix(ent.Name(), "ggml-"), ".bin")
					return name, filepath.Join(wst.ModelsDir, ent.Name())
				}
			}
		}
	}
	return "", ""
}

// PlanCaptionChunks splits totalDur at silence midpoints into contiguous chunks (default maxChunkSec=85s,
// capping overshoot tolerance to <= maxChunkSec+10s when searching nearby silences).
func PlanCaptionChunks(silences []AudioPeak, totalDur, maxChunkSec float64) []CaptionChunkPlan {
	if maxChunkSec <= 0 {
		maxChunkSec = 85.0
	}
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
	round2 := func(v float64) float64 { return math.Round(v*100) / 100 }
	totalEnd := round2(totalDur)
	if totalDur <= maxChunkSec+5.0 {
		return []CaptionChunkPlan{{Index: 0, StartSec: 0, EndSec: totalEnd}}
	}

	type iv struct{ s, e float64 }
	var raw []iv
	for _, s := range silences {
		a := math.Max(0, s.StartSec)
		b := math.Min(totalDur, s.EndSec)
		if b > a+0.05 {
			raw = append(raw, iv{s: a, e: b})
		}
	}
	sort.Slice(raw, func(i, j int) bool { return raw[i].s < raw[j].s })
	var midpoints []float64
	for _, c := range raw {
		mid := round2((c.s + c.e) / 2.0)
		if mid > 1.0 && mid < totalDur-1.0 {
			midpoints = append(midpoints, mid)
		}
	}

	var chunks []CaptionChunkPlan
	cur := 0.0
	for cur < totalDur-0.5 {
		if totalDur-cur <= maxChunkSec+5.0 {
			chunks = append(chunks, CaptionChunkPlan{
				Index:    len(chunks),
				StartSec: round2(cur),
				EndSec:   totalEnd,
			})
			break
		}
		minEnd := cur + math.Min(25.0, maxChunkSec*0.35)
		hardLimit := cur + maxChunkSec
		softOverLimit := cur + maxChunkSec + 10.0

		bestCut := -1.0
		// Prefer latest silence midpoint inside [minEnd, hardLimit].
		for _, m := range midpoints {
			if m >= minEnd && m <= hardLimit {
				bestCut = m
			}
		}
		// Allow slight overshoot up to +10s to hit a clean silence pause rather than slicing mid-sentence.
		if bestCut < 0 {
			for _, m := range midpoints {
				if m > hardLimit && m <= softOverLimit && totalDur-m > 2.0 {
					bestCut = m
					break
				}
			}
		}
		if bestCut <= cur+1.0 {
			bestCut = math.Min(totalDur, hardLimit)
		}
		cut := round2(bestCut)
		chunks = append(chunks, CaptionChunkPlan{
			Index:    len(chunks),
			StartSec: round2(cur),
			EndSec:   cut,
		})
		cur = cut
	}
	return chunks
}

type mediaCaptionPromptOptions struct {
	Title               string
	ClipID              string
	DurationSec         float64
	Language            string
	WAVPath             string
	HasWAV              bool
	UsedWhisper         bool
	DraftLines          []CaptionLine
	SpeechWindows       []AudioPeak
	SpeakerAliases      map[string]string
	IncludeVerification bool
	OutputPath          string
	ChunkLabel          string
}

func stripWordsForPrompt(lines []CaptionLine) []CaptionLine {
	if len(lines) == 0 {
		return nil
	}
	out := make([]CaptionLine, len(lines))
	for i, ln := range lines {
		cl := ln
		cl.Words = nil
		out[i] = cl
	}
	return out
}

func buildMediaCaptionPrompt(opts mediaCaptionPromptOptions) string {
	var b strings.Builder
	b.WriteString("You are generating accurate, speaker-labeled, timestamped captions for a YouTube/Shorts clip.\n\n")
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		title = opts.ClipID
	}
	if title != "" || opts.ChunkLabel != "" {
		b.WriteString(fmt.Sprintf("Clip: %s (duration %.1fs", title, opts.DurationSec))
		if opts.ChunkLabel != "" {
			b.WriteString(", " + opts.ChunkLabel)
		}
		b.WriteString(")\n")
	}
	if lang := strings.TrimSpace(opts.Language); lang != "" {
		b.WriteString("Target language/style: " + lang + " (keep spoken Hinglish in crisp Romanized Latin unless spoken cleanly in English)\n")
	}
	if len(opts.SpeakerAliases) > 0 {
		raw, _ := json.Marshal(opts.SpeakerAliases)
		b.WriteString("Known speaker aliases: " + string(raw) + "\n")
	}
	if opts.HasWAV && strings.TrimSpace(opts.WAVPath) != "" {
		b.WriteString("Local audio WAV path (16kHz mono): " + opts.WAVPath + "\n")
	}
	if len(opts.SpeechWindows) > 0 {
		lim := len(opts.SpeechWindows)
		if lim > 24 {
			lim = 24
		}
		var swParts []string
		for _, sw := range opts.SpeechWindows[:lim] {
			swParts = append(swParts, fmt.Sprintf("%.2fs-%.2fs", sw.StartSec, sw.EndSec))
		}
		b.WriteString("Detected speech_windows (FFmpeg silencedetect): " + strings.Join(swParts, ", ") + "\n")
	}
	stripped := stripWordsForPrompt(opts.DraftLines)
	if opts.UsedWhisper {
		b.WriteString("Draft below came from local whisper.cpp (lines with unclear=true had low confidence — verify carefully):\n")
	} else if len(stripped) > 0 {
		b.WriteString("Draft transcript slice (timestamps relative to 0s):\n")
	}
	if len(stripped) > 0 {
		raw, _ := json.Marshal(stripped)
		b.WriteString(string(raw) + "\n")
	} else {
		b.WriteString("(no draft transcript available — transcribe directly from the audio WAV)\n")
	}
	b.WriteString("\nStrict Rules:\n")
	b.WriteString("1. Label every audible speaker (You, TM1, TM2, or known alias). Include teammates/Discord voice.\n")
	b.WriteString("2. If speech is muffled, overlapping, or uncertain, DO NOT guess — write [inaudible] or [overlapping / unclear] and set unclear:true.\n")
	b.WriteString("3. Put ZERO emojis inside text. Put optional suggested emojis strictly inside emojis[] per line.\n")
	b.WriteString("4. Keep timestamps relative to the provided audio start (0.0s .. duration) and anchor spoken lines strictly inside detected speech_windows (never start captions during opening silence).\n")
	if opts.IncludeVerification {
		b.WriteString("5. Keep verificationNote to ONE short sentence max (no ffmpeg/technical tool logs).\n")
		b.WriteString("6. Write ONLY valid JSON to " + opts.OutputPath + " matching:\n")
		b.WriteString(`{"clipId":"` + opts.ClipID + `","verification":"verified|sarcasm_or_meme|false_claim|unverified","verificationNote":"...","lines":[{"startSec":0,"endSec":2.5,"speaker":"You","text":"...","unclear":false,"emojis":["🔥"]}]}`)
	} else {
		b.WriteString("5. Write ONLY valid JSON to " + opts.OutputPath + " matching:\n")
		b.WriteString(`{"clipId":"` + opts.ClipID + `","lines":[{"startSec":0,"endSec":2.5,"speaker":"You","text":"...","unclear":false,"emojis":["🔥"]}]}`)
	}
	return b.String()
}

func wordMatchRatioAgainstAudio(lines []CaptionLine, audioWords []WordTiming) float64 {
	if len(lines) == 0 || len(audioWords) == 0 {
		return 0
	}
	totalWords := 0
	matchedWords := 0
	for _, ln := range lines {
		fields := strings.Fields(strings.TrimSpace(ln.Text))
		if len(fields) == 0 {
			continue
		}
		var anchors []WordTiming
		for _, aw := range audioWords {
			if aw.EndSec >= ln.StartSec-1.5 && aw.StartSec <= ln.EndSec+1.5 {
				anchors = append(anchors, aw)
			}
		}
		totalWords += len(fields)
		if len(anchors) == 0 {
			continue
		}
		_, matched := alignWordsMonotonic(fields, anchors, ln.StartSec, ln.EndSec, ln.Confidence)
		matchedWords += matched
	}
	if totalWords == 0 {
		return 0
	}
	return float64(matchedWords) / float64(totalWords)
}

func sweepStaleCaptionTempFiles(dirs ...string) {
	seen := map[string]bool{}
	for _, d := range dirs {
		clean := strings.TrimSpace(d)
		if clean == "" || seen[clean] {
			continue
		}
		seen[clean] = true
		entries, err := os.ReadDir(clean)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			low := strings.ToLower(ent.Name())
			if strings.Contains(low, "_chunk_") && strings.HasSuffix(low, ".wav") ||
				strings.HasSuffix(low, ".part.wav") {
				_ = os.Remove(filepath.Join(clean, ent.Name()))
			}
		}
	}
}

func readWhisperCacheIfValid(wavPath, mediaPath, modelName, lang string) ([]WhisperSegment, bool, bool) {
	prefix := strings.TrimSuffix(wavPath, filepath.Ext(wavPath)) + "_whisper"
	rawMeta, err := os.ReadFile(prefix + ".meta.json")
	if err != nil {
		return nil, false, false
	}
	var m whisperSidecarMeta
	if json.Unmarshal(rawMeta, &m) != nil {
		return nil, false, false
	}
	if !strings.EqualFold(m.Model, modelName) || !strings.EqualFold(m.Language, lang) {
		return nil, false, false
	}
	if strings.TrimSpace(mediaPath) != "" {
		info, stErr := os.Stat(mediaPath)
		if stErr != nil || info.Size() != m.SourceSize || info.ModTime().Unix() != m.SourceModSec {
			return nil, false, false
		}
	}
	if m.Hallucinated {
		return nil, true, true
	}
	rawJSON, err := os.ReadFile(prefix + ".json")
	if err != nil {
		return nil, false, false
	}
	segs, err := ParseWhisperDetailedJSON(rawJSON)
	if err != nil || len(segs) == 0 {
		return nil, false, false
	}
	return segs, false, true
}

func writeWhisperCacheMeta(wavPath, mediaPath, modelName, lang string, hallucinated bool) {
	prefix := strings.TrimSuffix(wavPath, filepath.Ext(wavPath)) + "_whisper"
	var sz, mod int64
	if strings.TrimSpace(mediaPath) != "" {
		if info, err := os.Stat(mediaPath); err == nil {
			sz = info.Size()
			mod = info.ModTime().Unix()
		}
	}
	m := whisperSidecarMeta{
		SourcePath:   mediaPath,
		SourceSize:   sz,
		SourceModSec: mod,
		Model:        modelName,
		Language:     lang,
		Hallucinated: hallucinated,
	}
	if data, err := json.Marshal(m); err == nil {
		_ = store.WriteAtomic(prefix+".meta.json", data)
	}
}

func shiftCaptionLinesAndWords(lines []CaptionLine, offsetSec float64) []CaptionLine {
	if offsetSec == 0 {
		return lines
	}
	out := make([]CaptionLine, len(lines))
	for i, ln := range lines {
		cl := ln
		cl.StartSec = math.Round((cl.StartSec+offsetSec)*100) / 100
		cl.EndSec = math.Round((cl.EndSec+offsetSec)*100) / 100
		if len(cl.Words) > 0 {
			words := make([]WordTiming, len(cl.Words))
			for wi, w := range cl.Words {
				words[wi] = WordTiming{
					Word:       w.Word,
					StartSec:   math.Round((w.StartSec+offsetSec)*1000) / 1000,
					EndSec:     math.Round((w.EndSec+offsetSec)*1000) / 1000,
					Confidence: w.Confidence,
				}
			}
			cl.Words = words
		}
		out[i] = cl
	}
	return out
}

func normalizeMergedChunkLines(chunkResults [][]CaptionLine) []CaptionLine {
	var merged []CaptionLine
	for _, lines := range chunkResults {
		if len(lines) > 0 {
			merged = append(merged, lines...)
		}
	}
	if len(merged) == 0 {
		return nil
	}
	sort.SliceStable(merged, func(i, j int) bool {
		return merged[i].StartSec < merged[j].StartSec
	})
	prevEnd := 0.0
	for i := range merged {
		merged[i].ID = fmt.Sprintf("line-%03d", i+1)
		if merged[i].StartSec < prevEnd {
			merged[i].StartSec = prevEnd
		}
		if merged[i].EndSec <= merged[i].StartSec {
			merged[i].EndSec = merged[i].StartSec + 0.3
		}
		prevEnd = merged[i].EndSec
	}
	return merged
}

// GenerateCaptionsForMediaFile runs the unified Whisper + silence-island + AI Hinglish cleanup pipeline
// for a single media file, including bounded-parallel chunking and progressive streaming for >120s videos.
func GenerateCaptionsForMediaFile(ctx context.Context, opts MediaCaptionOptions) ([]CaptionLine, CaptionGenMeta, error) {
	meta := CaptionGenMeta{
		Verification: VerdictUnverified,
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	notify := func(phase, detail string, step, total int) {
		if opts.OnProgress != nil {
			opts.OnProgress(phase, detail, step, total)
		}
	}
	emitPct := func(pct float64, stage, phase, detail string, step, total int) {
		if opts.OnPercent != nil {
			opts.OnPercent(pct, stage, phase, detail, step, total)
			return
		}
		notify(phase, detail, step, total)
	}
	if ctx.Err() != nil {
		return nil, meta, ctx.Err()
	}

	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = strings.ToLower(strings.TrimSpace(opts.WhisperStatus.CaptionMode))
	}
	if mode == "" {
		mode = "whisper_ai"
	}
	lang := strings.ToLower(strings.TrimSpace(opts.Language))
	if lang == "" {
		lang = "hinglish"
	}

	tools := DetectMediaTools(opts.LookPath)
	wavPath := strings.TrimSpace(opts.WAVPath)
	if wavPath == "" && opts.AIWorkDir != "" {
		wavPath = filepath.Join(opts.AIWorkDir, fmt.Sprintf("%s_16k.wav", opts.ClipID))
	}
	workDir := strings.TrimSpace(opts.AIWorkDir)
	if workDir == "" {
		workDir = os.TempDir()
	}
	_ = os.MkdirAll(workDir, 0o755)
	bundleDir := strings.TrimSpace(opts.BundleDir)
	if bundleDir == "" {
		bundleDir = filepath.Dir(workDir)
	}
	sweepStaleCaptionTempFiles(workDir, filepath.Dir(wavPath))

	hasWAV := false
	checkWAVValid := func() bool {
		if wavPath == "" {
			return false
		}
		wInfo, wErr := os.Stat(wavPath)
		if wErr != nil || wInfo.IsDir() || wInfo.Size() < 1024 {
			return false
		}
		if opts.MediaPath == "" {
			return true
		}
		if mInfo, mErr := os.Stat(opts.MediaPath); mErr != nil || !wInfo.ModTime().Before(mInfo.ModTime()) {
			return true
		}
		return false
	}
	hasWAV = checkWAVValid()

	ensureWAV := func() bool {
		if hasWAV || checkWAVValid() {
			hasWAV = true
			return true
		}
		if wavPath == "" || opts.MediaPath == "" || tools.FFmpeg == "" {
			return false
		}
		var unlock func()
		if opts.LockWAV != nil {
			unlock = opts.LockWAV()
		}
		if unlock != nil {
			defer unlock()
		}
		if ctx.Err() != nil {
			return false
		}
		if checkWAVValid() {
			hasWAV = true
			return true
		}
		notifyStage := "Stage 1/2"
		if mode == "whisper_only" {
			notifyStage = "whisper_only"
		}
		if opts.MediaPath == "" {
			emitPct(1.5, notifyStage, "analyzing", "Preparing audio...", 1, 3)
			return false
		}
		unlockMsg := "Extracting 16 kHz mono WAV audio..."
		if mode == "whisper_ai" {
			unlockMsg = "Stage 1/2 · Extracting vocal-tuned 16k WAV..."
		}
		emitPct(1.5, notifyStage, "analyzing", unlockMsg, 1, 3)
		if err := ExtractAudioFile16kMonoWAV(ctx, tools.FFmpeg, opts.MediaPath, wavPath); err != nil {
			return false
		}
		hasWAV = true
		return true
	}

	var draftLines []CaptionLine
	var audioWords []WordTiming

	isLongClip := opts.DurationSec > 120.0
	isResume := isLongClip && opts.ResumeFromSec > 0 && len(opts.ExistingLines) > 0
	var existingPrefix []CaptionLine
	if isResume {
		for _, ln := range opts.ExistingLines {
			if ln.EndSec <= opts.ResumeFromSec+0.25 {
				existingPrefix = append(existingPrefix, ln)
			}
		}
		if len(existingPrefix) == 0 {
			isResume = false
		}
	}

	// Stage 1 (Short Clips <= 120s): Single-pass Whisper with companion meta cache reuse.
	// Long clips (> 120s) run Whisper per ~85s chunk inside Stage 4 so Chunk 1 streams live without blocking!
	modelName, modelFile := "", ""
	vadPath := strings.TrimSpace(opts.VADModelPath)
	if mode != "ai_only" && opts.WhisperStatus.Installed && (opts.WhisperStatus.BinaryPath != "" || opts.RunWhisperChunk != nil) {
		modelName, modelFile = ResolveWhisperModelForLanguage(opts.WhisperStatus, lang)
		if vadPath == "" && strings.TrimSpace(opts.BaseDir) != "" && (modelFile != "" || opts.RunWhisperChunk != nil) {
			if vp, vErr := EnsureSileroVADModel(ctx, opts.BaseDir, func(msg string) {
				emitPct(2.5, "stage1", "analyzing", msg, 1, 3)
			}); vErr == nil {
				vadPath = vp
			}
		}
	}
	if !isLongClip && !isResume && mode != "ai_only" && (modelFile != "" || opts.RunWhisperChunk != nil) && ensureWAV() {
		if cachedSegs, cachedHallucinated, cacheHit := readWhisperCacheIfValid(wavPath, opts.MediaPath, modelName, lang); cacheHit {
			if cachedHallucinated {
				meta.HallucinatedDiscarded = true
				notify("analyzing", fmt.Sprintf("Reusing cached check (%s hallucinated on speech — skipping).", modelName), 1, 3)
			} else {
				for _, s := range cachedSegs {
					draftLines = append(draftLines, s.CaptionLine)
					audioWords = append(audioWords, s.Words...)
				}
				meta.UsedWhisper = true
				meta.ModelUsed = modelName
			}
		} else {
			shortLabel := fmt.Sprintf("Running local whisper.cpp (%s)...", modelName)
			if mode == "whisper_ai" {
				shortLabel = fmt.Sprintf("Stage 1/2 · Whisper Draft (%s)...", modelName)
			}
			emitPct(3.0, "stage1", "analyzing", shortLabel, 1, 3)
			whisperInput := wavPath
			var tempVocal string
			if tools.FFmpeg != "" && opts.RunWhisperChunk == nil {
				candVocal := filepath.Join(workDir, fmt.Sprintf("%s_vocal_%d.wav", opts.ClipID, nowFn().UnixNano()))
				srcM := opts.MediaPath
				if srcM == "" {
					srcM = wavPath
				}
				if ExtractVocalFile16kMonoWAV(ctx, tools.FFmpeg, srcM, candVocal) == nil {
					whisperInput = candVocal
					tempVocal = candVocal
				}
			}
			defer func() {
				if tempVocal != "" {
					_ = os.Remove(tempVocal)
				}
			}()

			span := 95.0
			if mode == "whisper_ai" {
				span = 82.0
			}
			wOpts := WhisperRunOptions{
				Language:     lang,
				VADModelPath: vadPath,
				OnPercent: func(p int) {
					emitPct(3.0+span*float64(p)/100.0, "stage1", "planning", fmt.Sprintf("%s (%d%%)", shortLabel, p), p, 100)
				},
			}
			var segs []WhisperSegment
			var wErr error
			if opts.RunWhisperChunk != nil {
				segs, wErr = opts.RunWhisperChunk(ctx, modelFile, whisperInput, wOpts)
			} else {
				segs, wErr = RunWhisperWithOptions(ctx, opts.WhisperStatus.BinaryPath, modelFile, whisperInput, wOpts)
			}
			if ctx.Err() != nil {
				return nil, meta, ctx.Err()
			}
			if wErr == nil && len(segs) > 0 {
				wLines := make([]CaptionLine, len(segs))
				var words []WordTiming
				for i, s := range segs {
					wLines[i] = s.CaptionLine
					words = append(words, s.Words...)
				}
				if IsHallucinatedWhisperOutput(wLines) {
					meta.HallucinatedDiscarded = true
					writeWhisperCacheMeta(wavPath, opts.MediaPath, modelName, lang, true)
					notify("analyzing", fmt.Sprintf("Whisper (%s) hallucinated on non-English speech — discarded.", modelName), 1, 3)
				} else {
					draftLines = wLines
					audioWords = words
					meta.UsedWhisper = true
					meta.ModelUsed = modelName
					writeWhisperCacheMeta(wavPath, opts.MediaPath, modelName, lang, false)
				}
			}
		}
	}

	// Stage 2: Optional transcript fallback (used by Clips Studio when Whisper isn't available).
	if len(draftLines) == 0 && len(opts.TranscriptFallback) > 0 {
		draftLines = append([]CaptionLine(nil), opts.TranscriptFallback...)
		meta.SourceTag = "transcript"
	}

	// Stage 3: Silence & speech island detection (reuse CachedSilences when valid to skip redundant FFmpeg passes).
	if mode != "whisper_only" || len(draftLines) > 0 || isLongClip {
		ensureWAV()
	}
	if ctx.Err() != nil {
		return nil, meta, ctx.Err()
	}

	var silences []AudioPeak
	if opts.DetectSilences != nil && len(opts.CachedSilences) == 0 && (hasWAV || wavPath != "") {
		if sils, err := opts.DetectSilences(ctx, wavPath); err == nil {
			silences = sils
		}
	} else {
		silences = DetectAdaptiveSilenceWindows(ctx, wavPath, opts.DurationSec, opts.CachedSilences, opts.LookPath)
	}
	if ctx.Err() != nil {
		return nil, meta, ctx.Err()
	}

	totalDur := opts.DurationSec
	if totalDur <= 0 {
		for _, ln := range draftLines {
			if ln.EndSec > totalDur {
				totalDur = ln.EndSec
			}
		}
		for _, s := range silences {
			if s.EndSec > totalDur {
				totalDur = s.EndSec
			}
		}
	}
	var speechWindows []AudioPeak
	if totalDur > 0 && (len(silences) > 0 || hasWAV) {
		speechWindows = ComputeSpeechWindows(silences, totalDur)
		meta.SpeechWindows = speechWindows
	}

	// Validation before launching long/AI runs.
	if mode == "whisper_only" && !isLongClip {
		if len(draftLines) == 0 {
			if meta.HallucinatedDiscarded {
				return nil, meta, fmt.Errorf("Whisper model %q hallucinated on non-English speech; try AI Audio mode or download the multilingual 'small' model in Settings", opts.WhisperStatus.ActiveModel)
			}
			return nil, meta, errors.New("no Whisper or transcript lines available — install Whisper in Settings or switch to AI Audio mode")
		}
		if len(speechWindows) > 0 {
			if snapped, ok := DetectAndSnapCaptionSilenceDrift(draftLines, speechWindows); ok {
				draftLines = snapped
			}
		}
		if meta.UsedWhisper {
			meta.SourceTag = "whisper_only"
		}
		return SanitizeCaptionLines(draftLines), meta, nil
	}

	if mode == "whisper_only" && isLongClip && !opts.WhisperStatus.Installed && opts.RunWhisperChunk == nil && len(draftLines) == 0 {
		return nil, meta, errors.New("no Whisper or transcript lines available — install Whisper in Settings or switch to AI Audio mode")
	}

	if mode != "whisper_only" && opts.Runner == nil {
		if len(draftLines) > 0 {
			if len(speechWindows) > 0 {
				if snapped, ok := DetectAndSnapCaptionSilenceDrift(draftLines, speechWindows); ok {
					draftLines = snapped
				}
			}
			meta.SourceTag = "whisper_only"
			return SanitizeCaptionLines(draftLines), meta, nil
		}
		if meta.HallucinatedDiscarded {
			return nil, meta, errors.New("Whisper hallucinated on non-English speech and no AI runner is configured; configure an AI agent or install the multilingual 'small' Whisper model in Settings")
		}
		return nil, meta, errors.New("AI runner is not configured yet and no local Whisper draft was generated")
	}

	if opts.Runner != nil && mode == "ai_only" && !hasWAV {
		if opts.MediaPath == "" && opts.ExtractChunkWAV == nil {
			return nil, meta, errors.New("local video file path missing for AI Audio captions")
		}
		if opts.ExtractChunkWAV == nil && !ensureWAV() {
			return nil, meta, errors.New("ffmpeg is required to extract audio for AI Audio caption generation")
		}
	}

	runChunkAI := func(runCtx context.Context, chunkIdx, totalChunks int, ch CaptionChunkPlan, cDraft []CaptionLine, cSpeech []AudioPeak, cWAV string, cHasWAV bool, offsetSec float64, usedWhisperChunk bool) (CaptionUpdate, error) {
		outPath := filepath.Join(workDir, fmt.Sprintf("cap_%s_c%d_%d.json", opts.ClipID, chunkIdx+1, nowFn().UnixNano()))
		cDur := ch.EndSec - ch.StartSec
		if cDur <= 0 {
			cDur = totalDur
		}
		chunkLabel := ""
		if totalChunks > 1 {
			chunkLabel = fmt.Sprintf("chunk %d/%d (%.1fs-%.1fs)", chunkIdx+1, totalChunks, ch.StartSec, ch.EndSec)
		}
		prompt := buildMediaCaptionPrompt(mediaCaptionPromptOptions{
			Title:               opts.Title,
			ClipID:              opts.ClipID,
			DurationSec:         cDur,
			Language:            lang,
			WAVPath:             cWAV,
			HasWAV:              cHasWAV,
			UsedWhisper:         usedWhisperChunk,
			DraftLines:          cDraft,
			SpeechWindows:       cSpeech,
			SpeakerAliases:      opts.SpeakerAliases,
			IncludeVerification: opts.IncludeVerification,
			OutputPath:          outPath,
			ChunkLabel:          chunkLabel,
		})
		res, err := opts.Runner.RunJSON(runCtx, ai.RunRequest{
			Agent:      opts.Agent,
			Model:      opts.Model,
			Effort:     opts.Effort,
			BundleDir:  bundleDir,
			OutputPath: outPath,
			ShortID:    opts.ClipID,
			Prompt:     prompt,
		})
		if err != nil {
			return CaptionUpdate{}, err
		}
		var upd CaptionUpdate
		if err := json.Unmarshal(res.JSON, &upd); err != nil {
			return CaptionUpdate{}, fmt.Errorf("parse caption JSON: %w", err)
		}
		if offsetSec > 0 {
			upd.Lines = shiftCaptionLinesAndWords(upd.Lines, offsetSec)
		}
		return upd, nil
	}

	var mergedLines []CaptionLine
	if totalDur > 120.0 {
		resumeOffset := 0.0
		var chunks []CaptionChunkPlan
		if isResume && opts.ResumeFromSec < totalDur-2.0 {
			resumeOffset = opts.ResumeFromSec
			var remSil []AudioPeak
			for _, s := range silences {
				if s.EndSec > resumeOffset && s.StartSec < totalDur {
					remSil = append(remSil, AudioPeak{
						StartSec: math.Max(0, s.StartSec-resumeOffset),
						EndSec:   math.Max(0, s.EndSec-resumeOffset),
						Label:    s.Label,
					})
				}
			}
			subChunks := PlanCaptionChunks(remSil, totalDur-resumeOffset, 85.0)
			for i, sc := range subChunks {
				chunks = append(chunks, CaptionChunkPlan{
					Index:    i,
					StartSec: math.Round((sc.StartSec+resumeOffset)*100) / 100,
					EndSec:   math.Round((sc.EndSec+resumeOffset)*100) / 100,
				})
			}
		} else {
			chunks = PlanCaptionChunks(silences, totalDur, 85.0)
		}
		if len(chunks) == 0 {
			if len(existingPrefix) > 0 {
				return SanitizeCaptionLines(existingPrefix), meta, nil
			}
			chunks = []CaptionChunkPlan{{Index: 0, StartSec: 0, EndSec: totalDur}}
		}
		meta.ChunkCount = len(chunks)
		workerCount := opts.MaxConcurrency
		if workerCount <= 0 {
			if mode == "ai_only" {
				workerCount = RecommendAIAudioConcurrency(DetectHardwareCapacity())
			} else {
				workerCount = 2
			}
		}
		if workerCount > len(chunks) {
			workerCount = len(chunks)
		}

		stagePrefix := "Stage 1/2 · Whisper Draft"
		if mode == "whisper_only" {
			stagePrefix = "Whisper + VAD"
		} else if mode == "ai_only" {
			stagePrefix = fmt.Sprintf("AI Audio (%dx parallel)", workerCount)
		}
		pctSpan := 95.0
		if mode == "whisper_ai" {
			pctSpan = 82.0
		}

		emitPct(3.0, "stage1", "analyzing", fmt.Sprintf("%s (0/%d chunks)...", stagePrefix, len(chunks)), 0, len(chunks))

		chunkResults := make([][]CaptionLine, len(chunks))
		chunkPcts := make([]float64, len(chunks))
		var chunkAudioWords [][]WordTiming
		if mode != "ai_only" {
			chunkAudioWords = make([][]WordTiming, len(chunks))
		}
		var chunkMu sync.Mutex
		var completedCount int
		var lastMerged []CaptionLine
		var anyUsedWhisper bool
		var firstErr error
		var cancelOnce sync.Once
		runCtx, cancelWorkers := context.WithCancel(ctx)
		defer cancelWorkers()

		computeOverallPct := func() float64 {
			var sum float64
			for _, p := range chunkPcts {
				sum += p
			}
			return 3.0 + pctSpan*(sum/100.0/float64(len(chunks)))
		}
		combineWithPrefix := func(newLines []CaptionLine) []CaptionLine {
			if !isResume || len(existingPrefix) == 0 {
				return newLines
			}
			combined := make([]CaptionLine, 0, len(existingPrefix)+len(newLines))
			combined = append(combined, existingPrefix...)
			combined = append(combined, newLines...)
			return normalizeMergedChunkLines([][]CaptionLine{combined})
		}

		// Serialize CPU Whisper across chunks (1-at-a-time) while AI turns run up to workerCount concurrently.
		whSem := make(chan struct{}, 1)
		jobs := make(chan int, len(chunks))
		for ci := range chunks {
			jobs <- ci
		}
		close(jobs)

		var wg sync.WaitGroup
		for wi := 0; wi < workerCount; wi++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for ci := range jobs {
					if runCtx.Err() != nil {
						return
					}
					ch := chunks[ci]
					cSpeech := make([]AudioPeak, 0)
					for _, sw := range speechWindows {
						s := math.Max(ch.StartSec, sw.StartSec)
						e := math.Min(ch.EndSec, sw.EndSec)
						if e-s >= 0.15 {
							cSpeech = append(cSpeech, AudioPeak{
								StartSec: math.Round((s-ch.StartSec)*100) / 100,
								EndSec:   math.Round((e-ch.StartSec)*100) / 100,
								Label:    sw.Label,
							})
						}
					}

					chunkWAV := filepath.Join(workDir, fmt.Sprintf("%s_chunk_%d_%d.wav", opts.ClipID, ci+1, nowFn().UnixNano()))
					chunkVocalWAV := ""
					whisperChunkIn := chunkWAV
					needChunkWAV := mode == "ai_only" || (mode != "ai_only" && (modelFile != "" || opts.RunWhisperChunk != nil))
					if needChunkWAV {
						srcForChunk := opts.MediaPath
						if srcForChunk == "" {
							srcForChunk = wavPath
						}
						var sliceErr error
						if opts.ExtractChunkWAV != nil {
							srcRaw := wavPath
							if srcRaw == "" {
								srcRaw = opts.MediaPath
							}
							sliceErr = opts.ExtractChunkWAV(runCtx, srcRaw, ch.StartSec, ch.EndSec-ch.StartSec, chunkWAV)
						} else if mode != "ai_only" && tools.FFmpeg != "" {
							// Extract vocal-leveled chunk directly for Whisper + Silero VAD; raw chunk extracted only if AI fallback needed.
							chunkVocalWAV = filepath.Join(workDir, fmt.Sprintf("%s_vchunk_%d_%d.wav", opts.ClipID, ci+1, nowFn().UnixNano()))
							whisperChunkIn = chunkVocalWAV
							sliceErr = ExtractVocalChunk16kMonoWAV(runCtx, tools.FFmpeg, srcForChunk, ch.StartSec, ch.EndSec-ch.StartSec, chunkVocalWAV)
						} else {
							sliceErr = ExtractAudioChunk16kMonoWAV(runCtx, tools.FFmpeg, srcForChunk, ch.StartSec, ch.EndSec-ch.StartSec, chunkWAV)
						}
						if sliceErr != nil {
							chunkMu.Lock()
							if firstErr == nil {
								firstErr = sliceErr
							}
							chunkMu.Unlock()
							cancelOnce.Do(cancelWorkers)
							return
						}
					}
					cleanupChunk := func(paths ...string) {
						for _, p := range paths {
							if p != "" {
								_ = os.Remove(p)
							}
						}
					}

					var cDraft []CaptionLine
					var cWords []WordTiming
					usedWhisperChunk := false
					if mode != "ai_only" && (modelFile != "" || opts.RunWhisperChunk != nil) && needChunkWAV {
						select {
						case whSem <- struct{}{}:
						case <-runCtx.Done():
							cleanupChunk(chunkWAV, chunkVocalWAV)
							return
						}
						wOpts := WhisperRunOptions{
							Language:     lang,
							FastMode:     true,
							DisableDTW:   true,
							VADModelPath: vadPath,
							OnPercent: func(p int) {
								chunkMu.Lock()
								if float64(p) > chunkPcts[ci] {
									chunkPcts[ci] = float64(p)
								}
								ov := computeOverallPct()
								doneNow := completedCount
								chunkMu.Unlock()
								detail := fmt.Sprintf("%s (%d/%d chunks · %.0f%%)", stagePrefix, doneNow, len(chunks), ov)
								if mode == "whisper_ai" {
									detail = fmt.Sprintf("Stage 1/2 · Whisper Draft (%d/%d · %.0f%% · will auto-polish)", doneNow, len(chunks), ov)
								}
								emitPct(ov, "stage1", "planning", detail, doneNow, len(chunks))
							},
						}
						var segs []WhisperSegment
						var wErr error
						if opts.RunWhisperChunk != nil {
							segs, wErr = opts.RunWhisperChunk(runCtx, modelFile, whisperChunkIn, wOpts)
						} else {
							segs, wErr = RunWhisperWithOptions(runCtx, opts.WhisperStatus.BinaryPath, modelFile, whisperChunkIn, wOpts)
						}
						<-whSem
						if runCtx.Err() != nil {
							cleanupChunk(chunkWAV, chunkVocalWAV)
							return
						}
						if wErr == nil && len(segs) > 0 {
							wLines := make([]CaptionLine, len(segs))
							for si, s := range segs {
								wLines[si] = s.CaptionLine
							}
							if !IsHallucinatedWhisperOutput(wLines) {
								usedWhisperChunk = true
								cDraft = wLines
								for _, wl := range wLines {
									cWords = append(cWords, wl.Words...)
								}
							} else {
								chunkMu.Lock()
								meta.HallucinatedDiscarded = true
								chunkMu.Unlock()
							}
						}
					}

					if len(cDraft) == 0 && len(draftLines) > 0 {
						for _, ln := range draftLines {
							mid := (ln.StartSec + ln.EndSec) / 2.0
							if mid >= ch.StartSec && (mid < ch.EndSec || (ci == len(chunks)-1 && mid <= ch.EndSec+0.5)) {
								cl := ln
								cl.StartSec = math.Max(0, math.Round((ln.StartSec-ch.StartSec)*100)/100)
								cl.EndSec = math.Max(cl.StartSec+0.05, math.Round((ln.EndSec-ch.StartSec)*100)/100)
								cDraft = append(cDraft, cl)
							}
						}
					}

					var finalChunkLines []CaptionLine
					// 80/20 Pass 1 fast path: in whisper_only OR when Whisper succeeded on this chunk
					// (without hallucination), stream the chunk directly (saving slow per-chunk audio AI turns)
					// and finish with a single 1-shot text-only PolishCaptionsTextOnly pass below.
					if mode == "whisper_only" || usedWhisperChunk {
						cleanupChunk(chunkWAV, chunkVocalWAV)
						if len(cDraft) > 0 {
							shifted := shiftCaptionLinesAndWords(cDraft, ch.StartSec)
							finalChunkLines = SanitizeCaptionLines(shifted)
							if usedWhisperChunk && len(cWords) > 0 {
								chunkAudioWords[ci] = shiftCaptionLinesAndWords([]CaptionLine{{Words: cWords}}, ch.StartSec)[0].Words
							}
						}
					} else {
						// Fallback: ensure clean raw chunkWAV exists for AI Audio (avoid feeding dynaudnorm artifact to AI).
						fallbackWAV := chunkWAV
						if chunkVocalWAV != "" {
							srcRaw := wavPath
							if srcRaw == "" {
								srcRaw = opts.MediaPath
							}
							if ExtractAudioChunk16kMonoWAV(runCtx, tools.FFmpeg, srcRaw, ch.StartSec, ch.EndSec-ch.StartSec, chunkWAV) != nil {
								fallbackWAV = chunkVocalWAV
							}
						}
						upd, err := runChunkAI(runCtx, ci, len(chunks), ch, cDraft, cSpeech, fallbackWAV, needChunkWAV, ch.StartSec, usedWhisperChunk)
						if err != nil && mode == "ai_only" && runCtx.Err() == nil {
							select {
							case <-time.After(750 * time.Millisecond):
								upd, err = runChunkAI(runCtx, ci, len(chunks), ch, cDraft, cSpeech, fallbackWAV, needChunkWAV, ch.StartSec, usedWhisperChunk)
							case <-runCtx.Done():
								err = runCtx.Err()
							}
						}
						cleanupChunk(chunkWAV, chunkVocalWAV)
						if err != nil {
							chunkMu.Lock()
							if firstErr == nil {
								firstErr = err
							}
							chunkMu.Unlock()
							cancelOnce.Do(cancelWorkers)
							return
						}
						if upd.Verification != "" && upd.Verification != VerdictUnverified {
							chunkMu.Lock()
							meta.Verification = upd.Verification
							if upd.VerificationNote != "" {
								meta.VerificationNote = upd.VerificationNote
							}
							chunkMu.Unlock()
						}
						chunkOut := upd.Lines
						if usedWhisperChunk && len(cWords) > 0 && len(chunkOut) > 0 {
							shiftedWords := shiftCaptionLinesAndWords([]CaptionLine{{Words: cWords}}, ch.StartSec)[0].Words
							if wordMatchRatioAgainstAudio(chunkOut, shiftedWords) >= 0.35 {
								chunkOut = AlignCaptionLinesToWhisperWords(chunkOut, shiftedWords)
							}
							chunkAudioWords[ci] = shiftedWords
						}
						finalChunkLines = SanitizeCaptionLines(chunkOut)
					}

					chunkMu.Lock()
					if usedWhisperChunk {
						anyUsedWhisper = true
						meta.UsedWhisper = true
						meta.ModelUsed = modelName
					}
					chunkResults[ci] = finalChunkLines
					chunkPcts[ci] = 100.0
					completedCount++
					doneNow := completedCount
					mergedNew := normalizeMergedChunkLines(chunkResults)
					mergedAll := combineWithPrefix(mergedNew)
					lastMerged = mergedAll
					ov := computeOverallPct()
					chunkMu.Unlock()

					doneDetail := fmt.Sprintf("%s (%d/%d chunks · %d lines)", stagePrefix, doneNow, len(chunks), len(mergedAll))
					if mode == "whisper_ai" {
						doneDetail = fmt.Sprintf("Stage 1/2 · Whisper Draft (%d/%d ready · will auto-polish)", doneNow, len(chunks))
					}
					emitPct(ov, "stage1", "planning", doneDetail, doneNow, len(chunks))
					if opts.OnChunkReady != nil && len(mergedAll) > 0 {
						opts.OnChunkReady(SanitizeCaptionLines(mergedAll), doneNow, len(chunks))
					}
				}
			}()
		}
		wg.Wait()

		if firstErr != nil || ctx.Err() != nil {
			if len(lastMerged) > 0 {
				partial := SanitizeCaptionLines(lastMerged)
				meta.PartialLines = partial
				meta.FallbackLines = partial
			} else if isResume && len(existingPrefix) > 0 {
				partial := SanitizeCaptionLines(existingPrefix)
				meta.PartialLines = partial
				meta.FallbackLines = partial
			} else if len(draftLines) > 0 {
				meta.FallbackLines = SanitizeCaptionLines(draftLines)
			}
			if ctx.Err() != nil {
				return nil, meta, ctx.Err()
			}
			return nil, meta, firstErr
		}
		if anyUsedWhisper {
			for _, w := range chunkAudioWords {
				audioWords = append(audioWords, w...)
			}
		}
		mergedNew := normalizeMergedChunkLines(chunkResults)
		if mode == "whisper_ai" && anyUsedWhisper && opts.Runner != nil && len(mergedNew) > 0 {
			emitPct(86.0, "stage2", "planning", "Stage 2/2 · Polishing Hinglish spelling (text-only)...", len(chunks), len(chunks))
			if polished, pErr := PolishCaptionsTextOnly(ctx, TriageCaptionsOptions{
				Lines:     mergedNew,
				AIWorkDir: workDir,
				BundleDir: bundleDir,
				ClipID:    opts.ClipID,
				Title:     opts.Title,
				Language:  lang,
				Runner:    opts.Runner,
				Agent:     opts.Agent,
				Model:     opts.Model,
				Now:       nowFn,
				OnProgress: func(_ string, d string, st, tot int) {
					p := 88.0
					if tot > 0 && st > 0 {
						p = 86.0 + 12.0*(float64(st)/float64(tot))
					}
					emitPct(p, "stage2", "planning", "Stage 2/2 · "+d, st, tot)
				},
			}); pErr == nil && len(polished) > 0 {
				mergedNew = polished
			} else if ctx.Err() != nil {
				fullPartial := SanitizeCaptionLines(combineWithPrefix(mergedNew))
				meta.PartialLines = fullPartial
				meta.FallbackLines = fullPartial
				return nil, meta, ctx.Err()
			}
		}
		mergedLines = combineWithPrefix(mergedNew)
		if opts.OnChunkReady != nil && len(mergedLines) > 0 {
			opts.OnChunkReady(SanitizeCaptionLines(mergedLines), len(chunks), len(chunks))
		}
	} else {
		meta.ChunkCount = 1
		notify("planning", "Generating speaker-labeled Hinglish captions...", 2, 3)
		singleChunk := CaptionChunkPlan{Index: 0, StartSec: 0, EndSec: totalDur}
		upd, err := runChunkAI(ctx, 0, 1, singleChunk, draftLines, speechWindows, wavPath, hasWAV, 0, meta.UsedWhisper)
		if err != nil {
			if len(draftLines) > 0 {
				meta.FallbackLines = SanitizeCaptionLines(draftLines)
			}
			return nil, meta, err
		}
		if upd.Verification != "" {
			meta.Verification = upd.Verification
		}
		meta.VerificationNote = upd.VerificationNote
		mergedLines = upd.Lines
	}

	if len(mergedLines) == 0 && len(draftLines) > 0 {
		mergedLines = append([]CaptionLine(nil), draftLines...)
	}
	if mode == "whisper_only" && len(mergedLines) == 0 {
		if meta.HallucinatedDiscarded {
			return nil, meta, fmt.Errorf("Whisper model %q hallucinated on non-English speech; try AI Audio mode or download the multilingual 'small' model in Settings", opts.WhisperStatus.ActiveModel)
		}
		return nil, meta, errors.New("no Whisper or transcript lines available — install Whisper in Settings or switch to AI Audio mode")
	}

	// Enforce monotonic IDs & boundaries.
	sort.SliceStable(mergedLines, func(i, j int) bool {
		return mergedLines[i].StartSec < mergedLines[j].StartSec
	})
	prevEnd := 0.0
	for i := range mergedLines {
		mergedLines[i].ID = fmt.Sprintf("line-%03d", i+1)
		if mergedLines[i].StartSec < prevEnd {
			mergedLines[i].StartSec = prevEnd
		}
		if mergedLines[i].EndSec <= mergedLines[i].StartSec {
			mergedLines[i].EndSec = mergedLines[i].StartSec + 0.3
		}
		prevEnd = mergedLines[i].EndSec
	}

	// Post-AI alignment: re-anchor to Whisper DTW words when match rate >= 35%, else snap silence drift.
	if meta.UsedWhisper && len(audioWords) > 0 && len(mergedLines) > 0 {
		if wordMatchRatioAgainstAudio(mergedLines, audioWords) >= 0.35 {
			mergedLines = AlignCaptionLinesToWhisperWords(mergedLines, audioWords)
		}
	}
	if len(speechWindows) > 0 && len(mergedLines) > 0 {
		if snapped, ok := DetectAndSnapCaptionSilenceDrift(mergedLines, speechWindows); ok {
			mergedLines = snapped
		}
	}

	if meta.UsedWhisper {
		meta.SourceTag = "whisper_ai"
	} else if mode == "ai_only" {
		meta.SourceTag = "ai_only"
	} else {
		meta.SourceTag = "ai_transcript"
	}
	finalOut := SanitizeCaptionLines(mergedLines)
	emitPct(100.0, "done", "planning", fmt.Sprintf("Generated %d caption lines", len(finalOut)), meta.ChunkCount, meta.ChunkCount)
	return finalOut, meta, nil
}
