package clips

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/store"
	"sort"
	"strings"
	"time"
)

// TriageCaptionsOptions configures Pass-2 caption triage (1-shot text polish or surgical audio repair).
type TriageCaptionsOptions struct {
	Lines       []CaptionLine
	MediaPath   string
	WAVPath     string
	AIWorkDir   string
	BundleDir   string
	ClipID      string
	Title       string
	DurationSec float64
	Language    string // "hinglish" | "en" | "hi" | "auto"
	Runner      ai.Runner
	Agent       store.AgentConfig
	Model       string
	LookPath    func(string) (string, error)
	Now         func() time.Time
	OnProgress  func(phase, detail string, step, total int)

	// Optional offline test seams.
	ExtractSliceWAV func(ctx context.Context, srcPath string, startSec, durSec float64, outWAV string) error
	ConcatWithGaps  func(ctx context.Context, sliceWAVs []string, gapSec float64, outWAV string) error
}

type polishLineIn struct {
	ID      string `json:"id"`
	Text    string `json:"text"`
	Unclear bool   `json:"unclear,omitempty"`
}

type polishResponse struct {
	Lines []struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	} `json:"lines"`
}

// PolishCaptionsTextOnly runs a fast zero-audio 1-shot AI text pass (effort=low, compact JSON,
// batching at 160 lines only for huge videos) to fix Hinglish spelling and Romanize Devanagari stragglers
// while preserving original StartSec/EndSec/Effect/Placement/Unclear and remapping Words[].
func PolishCaptionsTextOnly(ctx context.Context, opts TriageCaptionsOptions) ([]CaptionLine, error) {
	if len(opts.Lines) == 0 {
		return nil, errors.New("no captions to polish")
	}
	if opts.Runner == nil {
		return nil, errors.New("AI runner is not configured")
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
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
	lang := strings.ToLower(strings.TrimSpace(opts.Language))
	if lang == "" {
		lang = "hinglish"
	}

	out := append([]CaptionLine(nil), opts.Lines...)
	const batchLimit = 160
	totalBatches := (len(out) + batchLimit - 1) / batchLimit

	for bi := 0; bi < totalBatches; bi++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		lo := bi * batchLimit
		hi := lo + batchLimit
		if hi > len(out) {
			hi = len(out)
		}
		if opts.OnProgress != nil {
			detail := "Polishing Hinglish spelling (text-only)..."
			if totalBatches > 1 {
				detail = fmt.Sprintf("Polishing Hinglish spelling batch %d/%d...", bi+1, totalBatches)
			}
			opts.OnProgress("planning", detail, bi+1, totalBatches)
		}

		payload := make([]polishLineIn, 0, hi-lo)
		for _, ln := range out[lo:hi] {
			payload = append(payload, polishLineIn{
				ID:      ln.ID,
				Text:    ln.Text,
				Unclear: ln.Unclear,
			})
		}
		rawIn, _ := json.Marshal(payload)
		outPath := filepath.Join(workDir, fmt.Sprintf("cap_polish_%s_b%d_%d.json", opts.ClipID, bi+1, nowFn().UnixNano()))

		var b strings.Builder
		b.WriteString("You are lightly polishing phonetic Hinglish / gaming caption drafts.\n")
		b.WriteString(fmt.Sprintf("Target language/style: %s.\n", lang))
		b.WriteString("Rules:\n")
		b.WriteString("1. Fix obvious phonetic spelling typos (e.g. 'kela'->'khela', 'tum go'->'tumko', 'skew smoke yaa'->'kyu smoke kiya', 'karo'->'karo') and Romanize any Devanagari words cleanly into crisp Hinglish.\n")
		b.WriteString("2. NEVER invent completely unrelated dialogue, NEVER add emojis inside text, and DO NOT merge or delete line IDs.\n")
		b.WriteString("3. Return ONLY valid JSON written to " + outPath + ` matching {"lines":[{"id":"line-001","text":"..."}]}` + "\n\n")
		b.WriteString("Draft lines:\n")
		b.Write(rawIn)

		res, err := opts.Runner.RunJSON(ctx, ai.RunRequest{
			Agent:      opts.Agent,
			Model:      opts.Model,
			Effort:     "low",
			BundleDir:  bundleDir,
			OutputPath: outPath,
			ShortID:    opts.ClipID,
			Prompt:     b.String(),
		})
		if err != nil {
			return nil, err
		}
		var parsed polishResponse
		if jErr := json.Unmarshal(res.JSON, &parsed); jErr != nil {
			return nil, fmt.Errorf("parse polished caption JSON: %w", jErr)
		}
		byID := make(map[string]string, len(parsed.Lines))
		for _, pl := range parsed.Lines {
			if id := strings.TrimSpace(pl.ID); id != "" {
				byID[id] = strings.TrimSpace(pl.Text)
			}
		}
		for i := lo; i < hi; i++ {
			newTxt, ok := byID[out[i].ID]
			if !ok || newTxt == "" {
				continue
			}
			cleanNew := StripCaptionMetaTags(StripEmojisFromDialogue(newTxt))
			if cleanNew == "" || cleanNew == out[i].Text {
				continue
			}
			origWords := out[i].Words
			out[i].Text = cleanNew
			if len(origWords) > 0 {
				out[i].Words = RemapWordTimingsToText(cleanNew, out[i].StartSec, out[i].EndSec, out[i].Confidence, origWords)
			} else {
				out[i].Words = InterpolateWordTimings(cleanNew, out[i].StartSec, out[i].EndSec, out[i].Confidence)
			}
		}
	}
	return SanitizeCaptionLines(out), nil
}

type unclearWindow struct {
	StartSec float64
	EndSec   float64
	LineIDs  []string
	Drafts   []string
}

type stitchedManifestItem struct {
	ConcatStartSec float64  `json:"concatStartSec"`
	ConcatEndSec   float64  `json:"concatEndSec"`
	OrigStartSec   float64  `json:"origStartSec"`
	OrigEndSec     float64  `json:"origEndSec"`
	LineIDs        []string `json:"lineIds"`
	Drafts         []string `json:"drafts"`
}

type fixUnclearResponse struct {
	Updates []struct {
		LineID       string `json:"lineId"`
		Text         string `json:"text"`
		StillUnclear bool   `json:"stillUnclear,omitempty"`
	} `json:"updates"`
}

func mergeUnclearWindows(lines []CaptionLine, maxDur float64) []unclearWindow {
	var raw []unclearWindow
	for _, ln := range lines {
		if !ln.Unclear {
			continue
		}
		s := math.Max(0, ln.StartSec-0.5)
		e := ln.EndSec + 0.5
		if maxDur > 0 && e > maxDur {
			e = maxDur
		}
		if e <= s+0.05 {
			e = s + 0.5
		}
		raw = append(raw, unclearWindow{
			StartSec: math.Round(s*100) / 100,
			EndSec:   math.Round(e*100) / 100,
			LineIDs:  []string{ln.ID},
			Drafts:   []string{fmt.Sprintf("%s: %s", ln.ID, ln.Text)},
		})
	}
	if len(raw) == 0 {
		return nil
	}
	sort.Slice(raw, func(i, j int) bool { return raw[i].StartSec < raw[j].StartSec })
	merged := []unclearWindow{raw[0]}
	for _, w := range raw[1:] {
		last := &merged[len(merged)-1]
		if w.StartSec <= last.EndSec+0.6 {
			if w.EndSec > last.EndSec {
				last.EndSec = w.EndSec
			}
			last.LineIDs = append(last.LineIDs, w.LineIDs...)
			last.Drafts = append(last.Drafts, w.Drafts...)
		} else {
			merged = append(merged, w)
		}
	}
	return merged
}

func batchUnclearWindows(windows []unclearWindow, maxBatchSec float64) [][]unclearWindow {
	if len(windows) == 0 {
		return nil
	}
	if maxBatchSec <= 0 {
		maxBatchSec = 60.0
	}
	var batches [][]unclearWindow
	var cur []unclearWindow
	curDur := 0.0
	for _, w := range windows {
		wDur := w.EndSec - w.StartSec
		if len(cur) > 0 && curDur+wDur > maxBatchSec {
			batches = append(batches, cur)
			cur = nil
			curDur = 0
		}
		cur = append(cur, w)
		curDur += wDur
	}
	if len(cur) > 0 {
		batches = append(batches, cur)
	}
	return batches
}

func concatWAVSlicesWithSilenceFFmpeg(ctx context.Context, ffmpegBin string, sliceWAVs []string, gapSec float64, outWAV string) error {
	if len(sliceWAVs) == 0 {
		return errors.New("no WAV slices to concatenate")
	}
	if len(sliceWAVs) == 1 {
		data, err := os.ReadFile(sliceWAVs[0])
		if err != nil {
			return err
		}
		return store.WriteAtomic(outWAV, data)
	}
	if strings.TrimSpace(ffmpegBin) == "" {
		return errors.New("ffmpeg not found on PATH")
	}
	args := []string{"-y"}
	for _, p := range sliceWAVs {
		args = append(args, "-i", filepath.Clean(p))
	}
	var filter strings.Builder
	totalInputs := 0
	for i := range sliceWAVs {
		if i > 0 {
			fmt.Fprintf(&filter, "aevalsrc=0:d=%.2f:s=16000:c=mono[g%d];", gapSec, i-1)
		}
	}
	for i := range sliceWAVs {
		if i > 0 {
			fmt.Fprintf(&filter, "[g%d]", i-1)
			totalInputs++
		}
		fmt.Fprintf(&filter, "[%d:a]", i)
		totalInputs++
	}
	fmt.Fprintf(&filter, "concat=n=%d:v=0:a=1[outa]", totalInputs)

	tmpOut := outWAV + ".part.wav"
	args = append(args, "-filter_complex", filter.String(), "-map", "[outa]", "-ar", "16000", "-ac", "1", "-c:a", "pcm_s16le", tmpOut)
	cmd := exec.CommandContext(ctx, ffmpegBin, args...)
	configureCancelTreeKill(cmd)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		_ = os.Remove(tmpOut)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("ffmpeg concat unclear WAVs: %s", strings.TrimSpace(errBuf.String()))
	}
	if err := os.Rename(tmpOut, outWAV); err != nil {
		_ = os.Remove(tmpOut)
		return err
	}
	return nil
}

// FixUnclearCaptionsWithAudio performs surgical audio repair on ONLY Unclear=true caption lines:
// merges +-0.5s windows (gap<=0.6s), batches <=60s of audio slices interleaved with 0.5s silence dividers,
// sends each compact stitched WAV + manifest to AI (effort=low), and preserves clear lines untouched.
func FixUnclearCaptionsWithAudio(ctx context.Context, opts TriageCaptionsOptions) ([]CaptionLine, error) {
	if len(opts.Lines) == 0 {
		return nil, errors.New("no captions to inspect")
	}
	if opts.Runner == nil {
		return nil, errors.New("AI runner is not configured")
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	windows := mergeUnclearWindows(opts.Lines, opts.DurationSec)
	if len(windows) == 0 {
		return append([]CaptionLine(nil), opts.Lines...), nil
	}

	tools := DetectMediaTools(opts.LookPath)
	srcAudio := strings.TrimSpace(opts.WAVPath)
	if srcAudio != "" {
		if st, err := os.Stat(srcAudio); err != nil || st.IsDir() || st.Size() < 1024 {
			srcAudio = ""
		}
	}
	if srcAudio == "" {
		srcAudio = strings.TrimSpace(opts.MediaPath)
	}
	if srcAudio == "" && opts.ExtractSliceWAV == nil {
		return nil, errors.New("clip audio/video source missing for unclear repair")
	}
	if opts.ExtractSliceWAV == nil && tools.FFmpeg == "" {
		return nil, errors.New("ffmpeg is required to slice unclear audio windows")
	}

	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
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
	lang := strings.ToLower(strings.TrimSpace(opts.Language))
	if lang == "" {
		lang = "hinglish"
	}

	const dividerGapSec = 0.50
	batches := batchUnclearWindows(windows, 60.0)
	out := append([]CaptionLine(nil), opts.Lines...)
	idxByID := make(map[string]int, len(out))
	for i, ln := range out {
		idxByID[ln.ID] = i
	}

	for bi, batch := range batches {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if opts.OnProgress != nil {
			opts.OnProgress("planning", fmt.Sprintf("Fixing unclear lines batch %d/%d (%d windows)...", bi+1, len(batches), len(batch)), bi+1, len(batches))
		}

		batchDir := filepath.Join(workDir, fmt.Sprintf("unclear_%s_%d_%d", opts.ClipID, bi+1, nowFn().UnixNano()))
		if err := os.MkdirAll(batchDir, 0o755); err != nil {
			return nil, err
		}

		slicePaths := make([]string, 0, len(batch))
		manifest := make([]stitchedManifestItem, 0, len(batch))
		cursor := 0.0
		var batchErr error
		for wi, w := range batch {
			slicePath := filepath.Join(batchDir, fmt.Sprintf("s%02d.wav", wi+1))
			dur := w.EndSec - w.StartSec
			if opts.ExtractSliceWAV != nil {
				batchErr = opts.ExtractSliceWAV(ctx, srcAudio, w.StartSec, dur, slicePath)
			} else {
				batchErr = ExtractAudioChunk16kMonoWAV(ctx, tools.FFmpeg, srcAudio, w.StartSec, dur, slicePath)
			}
			if batchErr != nil {
				break
			}
			slicePaths = append(slicePaths, slicePath)
			manifest = append(manifest, stitchedManifestItem{
				ConcatStartSec: math.Round(cursor*100) / 100,
				ConcatEndSec:   math.Round((cursor+dur)*100) / 100,
				OrigStartSec:   w.StartSec,
				OrigEndSec:     w.EndSec,
				LineIDs:        w.LineIDs,
				Drafts:         w.Drafts,
			})
			cursor += dur + dividerGapSec
		}
		if batchErr != nil {
			_ = os.RemoveAll(batchDir)
			return nil, batchErr
		}

		stitchedWAV := filepath.Join(batchDir, "stitched.wav")
		if opts.ConcatWithGaps != nil {
			batchErr = opts.ConcatWithGaps(ctx, slicePaths, dividerGapSec, stitchedWAV)
		} else {
			batchErr = concatWAVSlicesWithSilenceFFmpeg(ctx, tools.FFmpeg, slicePaths, dividerGapSec, stitchedWAV)
		}
		if batchErr != nil {
			_ = os.RemoveAll(batchDir)
			return nil, batchErr
		}

		manifestJSON, _ := json.Marshal(manifest)
		outPath := filepath.Join(workDir, fmt.Sprintf("cap_fix_%s_b%d_%d.json", opts.ClipID, bi+1, nowFn().UnixNano()))
		var b strings.Builder
		b.WriteString("You are transcribing ONLY the flagged unclear caption lines from a compact stitched 16kHz mono WAV.\n")
		b.WriteString("Target language/style: " + lang + " (crisp Romanized Hinglish + English gaming terms; zero emojis inside text).\n")
		b.WriteString("Audio WAV path: " + stitchedWAV + "\n")
		b.WriteString("Segments in the WAV are separated by 0.5s silent gaps according to this exact manifest:\n")
		b.Write(manifestJSON)
		b.WriteString("\n\nRules:\n")
		b.WriteString("1. Listen carefully to each [concatStartSec..concatEndSec] slice and return corrected text per lineId.\n")
		b.WriteString("2. If speech is genuinely unintelligible noise/gunfire, write [inaudible] and set stillUnclear:true; otherwise set stillUnclear:false.\n")
		b.WriteString("3. Put ZERO emojis inside text and do NOT change timestamps.\n")
		b.WriteString("4. Write ONLY valid JSON to " + outPath + ` matching {"updates":[{"lineId":"line-005","text":"...","stillUnclear":false}]}`)

		res, runErr := opts.Runner.RunJSON(ctx, ai.RunRequest{
			Agent:      opts.Agent,
			Model:      opts.Model,
			Effort:     "low",
			BundleDir:  bundleDir,
			OutputPath: outPath,
			ShortID:    opts.ClipID,
			Prompt:     b.String(),
		})
		_ = os.RemoveAll(batchDir)
		if runErr != nil {
			return nil, runErr
		}

		var parsed fixUnclearResponse
		if jErr := json.Unmarshal(res.JSON, &parsed); jErr != nil {
			return nil, fmt.Errorf("parse unclear fix JSON: %w", jErr)
		}
		for _, u := range parsed.Updates {
			idx, ok := idxByID[strings.TrimSpace(u.LineID)]
			if !ok {
				continue
			}
			newTxt := strings.TrimSpace(u.Text)
			low := strings.ToLower(newTxt)
			isInaudible := u.StillUnclear || strings.Contains(low, "[inaudible]") || strings.Contains(low, "(inaudible)")
			cleanTxt := StripCaptionMetaTags(StripEmojisFromDialogue(newTxt))
			if cleanTxt == "" {
				if isInaudible {
					out[idx].Unclear = true
				}
				continue
			}
			out[idx].Unclear = isInaudible
			if cleanTxt != out[idx].Text {
				origWords := out[idx].Words
				out[idx].Text = cleanTxt
				if len(origWords) > 0 {
					out[idx].Words = RemapWordTimingsToText(cleanTxt, out[idx].StartSec, out[idx].EndSec, out[idx].Confidence, origWords)
				} else {
					out[idx].Words = InterpolateWordTimings(cleanTxt, out[idx].StartSec, out[idx].EndSec, out[idx].Confidence)
				}
			}
		}
	}
	return SanitizeCaptionLines(out), nil
}
