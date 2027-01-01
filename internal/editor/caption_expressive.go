package editor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/clips"
	"short-flow/internal/store"
	"strconv"
	"strings"
	"time"
)

// ExpressivePassOptions configures the audio + low-res moment visual pass for
// expressive hotspot styling and/or contextual editor's comments.
type ExpressivePassOptions struct {
	Project             Project
	ProjectDir          string
	Clip                ClipItem
	Lines               []clips.CaptionLine
	WAVPath             string
	Intel               *ClipIntel
	Moments             []MomentArtifact
	FFmpegPath          string
	HumorLevel          int
	GenerateExpressions bool
	GenerateComments    bool
	RunJSON             func(context.Context, ai.RunRequest) (ai.RawRunResult, error)
	Agent               store.AgentConfig
	Model               string
	Effort              string
}

type flexFloat float64

func (f *flexFloat) UnmarshalJSON(data []byte) error {
	var num float64
	if json.Unmarshal(data, &num) == nil && !math.IsNaN(num) && !math.IsInf(num, 0) {
		*f = flexFloat(num)
		return nil
	}
	var s string
	if json.Unmarshal(data, &s) == nil {
		clean := strings.ToLower(strings.TrimSpace(s))
		clean = strings.TrimSuffix(clean, "s")
		if v, err := strconv.ParseFloat(strings.TrimSpace(clean), 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			*f = flexFloat(v)
			return nil
		}
	}
	*f = 0
	return nil
}

type flexBool bool

func (b *flexBool) UnmarshalJSON(data []byte) error {
	var v bool
	if json.Unmarshal(data, &v) == nil {
		*b = flexBool(v)
		return nil
	}
	var s string
	if json.Unmarshal(data, &s) == nil {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "true", "yes", "1":
			*b = true
		}
	}
	return nil
}

type expressiveSplitLine struct {
	StartSec   flexFloat                `json:"startSec"`
	EndSec     flexFloat                `json:"endSec"`
	Text       string                   `json:"text"`
	Multiline  bool                     `json:"multiline,omitempty"`
	Emotion    string                   `json:"emotion,omitempty"`
	Expression *clips.CaptionExpression `json:"expression,omitempty"`
}

func (s *expressiveSplitLine) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	if trimmed[0] == '"' {
		var str string
		if err := json.Unmarshal(trimmed, &str); err != nil {
			return err
		}
		*s = expressiveSplitLine{Text: str}
		return nil
	}
	type rawSplit struct {
		StartSec   flexFloat                `json:"startSec"`
		EndSec     flexFloat                `json:"endSec"`
		Text       string                   `json:"text"`
		Multiline  flexBool                 `json:"multiline,omitempty"`
		Emotion    string                   `json:"emotion,omitempty"`
		Expression *clips.CaptionExpression `json:"expression,omitempty"`
	}
	var r rawSplit
	if err := json.Unmarshal(trimmed, &r); err != nil {
		return err
	}
	*s = expressiveSplitLine{
		StartSec:   r.StartSec,
		EndSec:     r.EndSec,
		Text:       r.Text,
		Multiline:  bool(r.Multiline),
		Emotion:    r.Emotion,
		Expression: r.Expression,
	}
	return nil
}

type expressiveLineUpdate struct {
	LineID     string                   `json:"lineId"`
	Emotion    string                   `json:"emotion,omitempty"`
	Expression *clips.CaptionExpression `json:"expression,omitempty"`
	SplitLines []expressiveSplitLine    `json:"splitLines,omitempty"`
}

type expressiveCommentOut struct {
	TimestampSec flexFloat `json:"timestampSec"`
	DurationSec  flexFloat `json:"durationSec,omitempty"`
	Label        string    `json:"label,omitempty"`
	Text         string    `json:"text"`
	Placement    string    `json:"placement,omitempty"`
	Reason       string    `json:"reason,omitempty"`
}

type expressiveTurnResponse struct {
	LineUpdates []expressiveLineUpdate `json:"lineUpdates,omitempty"`
	Comments    []expressiveCommentOut `json:"comments,omitempty"`
}

// RunExpressiveCaptionAndCommentPass asks the configured AI agent (with WAV audio + low-res peak moments)
// to identify genuine emotional hotspots (leaving normal speech static) and/or write contextual editor comments.
func RunExpressiveCaptionAndCommentPass(ctx context.Context, opts ExpressivePassOptions) ([]clips.CaptionLine, []Note, error) {
	if opts.RunJSON == nil || len(opts.Lines) == 0 {
		return opts.Lines, nil, nil
	}
	if !opts.GenerateExpressions && !opts.GenerateComments {
		return opts.Lines, nil, nil
	}

	workDir := filepath.Join(opts.ProjectDir, "cache", "ai_turns")
	momentsDir := filepath.Join(opts.ProjectDir, "cache", "moments", opts.Clip.ID)
	_ = os.MkdirAll(workDir, 0o755)
	_ = os.MkdirAll(momentsDir, 0o755)
	outPath := filepath.Join(workDir, fmt.Sprintf("expr_%d.json", time.Now().UnixNano()))

	prompt := buildExpressivePrompt(opts, momentsDir, outPath)
	extraDirs := []string{momentsDir}
	if opts.ProjectDir != "" {
		extraDirs = append(extraDirs, IntelDir(opts.ProjectDir), filepath.Join(opts.ProjectDir, "captions"))
	}

	res, err := opts.RunJSON(ctx, ai.RunRequest{
		Agent:      opts.Agent,
		Model:      opts.Model,
		Effort:     opts.Effort,
		BundleDir:  opts.ProjectDir,
		ExtraDirs:  extraDirs,
		OutputPath: outPath,
		ShortID:    opts.Project.ID,
		Prompt:     prompt,
	})
	if err != nil {
		return opts.Lines, nil, err
	}

	var parsed expressiveTurnResponse
	if uErr := json.Unmarshal(res.JSON, &parsed); uErr != nil {
		return opts.Lines, nil, fmt.Errorf("parse expressive response: %w", uErr)
	}

	mergedLines := opts.Lines
	if opts.GenerateExpressions && len(parsed.LineUpdates) > 0 {
		mergedLines = ApplyExpressiveLineUpdates(opts.Lines, parsed.LineUpdates)
	}

	var newComments []Note
	if opts.GenerateComments && len(parsed.Comments) > 0 {
		seqStart, trimStart, trimEnd, hasSpan := ResolveClipTimelineSpan(opts.Project, opts.Clip.ID)
		totalDur := trimEnd
		if totalDur <= 0 {
			totalDur = opts.Clip.DurationSec
		}
		now := time.Now().UTC()
		for i, cm := range parsed.Comments {
			txt := strings.TrimSpace(cm.Text)
			if txt == "" {
				continue
			}
			ts := math.Max(0, float64(cm.TimestampSec))
			if hasSpan {
				if ts < trimStart-0.25 || ts > trimEnd+0.25 {
					continue
				}
				if ts < trimStart {
					ts = trimStart
				}
				if ts > trimEnd {
					ts = trimEnd
				}
				ts = seqStart + (ts - trimStart)
			}
			dur := float64(cm.DurationSec)
			if dur <= 0.3 {
				dur = 2.4
			}
			plc := strings.TrimSpace(cm.Placement)
			if plc == "" {
				plc = "auto"
			}
			note := Note{
				ID:          fmt.Sprintf("cmt-%d-%d", now.UnixNano(), i),
				ClipID:      opts.Clip.ID,
				TimestampS:  round3(ts),
				DurationSec: round3(dur),
				Author:      "ai",
				Origin:      "ai",
				Kind:        "comment",
				Label:       strings.TrimSpace(cm.Label),
				Text:        txt,
				Placement:   plc,
				Reason:      strings.TrimSpace(cm.Reason),
				CreatedAt:   now,
			}
			ClampNoteFields(&note, totalDur+seqStart)
			newComments = append(newComments, note)
		}
	}
	return mergedLines, newComments, nil
}

// RunSingleLineExpressionPass extracts a tiny [t-2.5..t+2.5] low-res moment clip + WAV slice
// and asks the AI for a fresh, non-repetitive Spider-Verse-inspired expression for targetLineID.
func RunSingleLineExpressionPass(ctx context.Context, opts ExpressivePassOptions, targetLineID string) ([]clips.CaptionLine, error) {
	if opts.RunJSON == nil {
		return opts.Lines, fmt.Errorf("AI runner unavailable")
	}
	var targetIdx = -1
	for i, ln := range opts.Lines {
		if ln.ID == targetLineID {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		return opts.Lines, fmt.Errorf("caption line %q not found", targetLineID)
	}

	ln := opts.Lines[targetIdx]
	winStart := math.Max(0, ln.StartSec-2.5)
	winEnd := ln.EndSec + 2.5
	if opts.Clip.DurationSec > 0 && winEnd > opts.Clip.DurationSec {
		winEnd = opts.Clip.DurationSec
	}

	momentsDir := filepath.Join(opts.ProjectDir, "cache", "moments", opts.Clip.ID, "line_"+targetLineID)
	_ = os.MkdirAll(momentsDir, 0o755)
	var momentMP4, stripJPG, sliceWAV string
	if opts.FFmpegPath != "" && opts.Clip.SourcePath != "" {
		mp4Cand := filepath.Join(momentsDir, "moment.mp4")
		if ExtractMomentClip(ctx, opts.FFmpegPath, opts.Clip.SourcePath, winStart, winEnd, mp4Cand) == nil {
			momentMP4 = mp4Cand
		}
		jpgCand := filepath.Join(momentsDir, "strip.jpg")
		if ExtractMomentStrip(ctx, opts.FFmpegPath, opts.Clip.SourcePath, winStart, winEnd, jpgCand) == nil {
			stripJPG = jpgCand
		}
		wavCand := filepath.Join(momentsDir, "slice_16k.wav")
		if ExtractAudioSliceWAV(ctx, opts.FFmpegPath, opts.Clip.SourcePath, winStart, winEnd, wavCand) == nil {
			sliceWAV = wavCand
		}
	}

	workDir := filepath.Join(opts.ProjectDir, "cache", "ai_turns")
	_ = os.MkdirAll(workDir, 0o755)
	outPath := filepath.Join(workDir, fmt.Sprintf("expr_line_%d.json", time.Now().UnixNano()))

	ctxStart := targetIdx - 3
	if ctxStart < 0 {
		ctxStart = 0
	}
	ctxEnd := targetIdx + 4
	if ctxEnd > len(opts.Lines) {
		ctxEnd = len(opts.Lines)
	}

	var b strings.Builder
	b.WriteString("Design ONE fresh, emotion-grounded comic/editorial caption expression for the target line below.\n")
	b.WriteString("Inspiration: Spider-Man: Into the Spider-Verse — tasteful comic typography (font weight/case contrast, hard offset comic shadow, highlight pill, subtle tilt, multiline phrasing), NEVER cheesy pop-up bounce or jitter.\n\n")
	fmt.Fprintf(&b, "Target Line (%s): [%.2fs - %.2fs] %s: %q\n", ln.ID, ln.StartSec, ln.EndSec, ln.Speaker, ln.Text)
	if ln.Expression != nil {
		rawPrev, _ := json.Marshal(ln.Expression)
		fmt.Fprintf(&b, "Previous Expression (generate a DISTINCT variation — do NOT copy): %s\n", string(rawPrev))
	}
	b.WriteString("\nSurrounding Dialogue Context:\n")
	for i := ctxStart; i < ctxEnd; i++ {
		c := opts.Lines[i]
		fmt.Fprintf(&b, "- [%s] %.2fs-%.2fs (%s): %s\n", c.ID, c.StartSec, c.EndSec, c.Speaker, c.Text)
	}
	if sliceWAV != "" {
		fmt.Fprintf(&b, "\nAudio Slice (16kHz WAV): %s\n", sliceWAV)
	}
	if momentMP4 != "" {
		fmt.Fprintf(&b, "Low-Res Moment Clip: %s\n", momentMP4)
	}
	if stripJPG != "" {
		fmt.Fprintf(&b, "Moment Visual Strip (3x2): %s\n", stripJPG)
	}
	b.WriteString(expressionSchemaPrompt(outPath, false, targetLineID))

	res, err := opts.RunJSON(ctx, ai.RunRequest{
		Agent:      opts.Agent,
		Model:      opts.Model,
		Effort:     opts.Effort,
		BundleDir:  opts.ProjectDir,
		ExtraDirs:  []string{momentsDir},
		OutputPath: outPath,
		ShortID:    opts.Project.ID,
		Prompt:     b.String(),
	})
	if err != nil {
		return opts.Lines, err
	}
	var parsed expressiveTurnResponse
	if uErr := json.Unmarshal(res.JSON, &parsed); uErr != nil {
		return opts.Lines, fmt.Errorf("parse line expression: %w", uErr)
	}
	var matched []expressiveLineUpdate
	for _, u := range parsed.LineUpdates {
		id := strings.TrimSpace(u.LineID)
		if id == targetLineID || (id == "" && len(parsed.LineUpdates) == 1) {
			u.LineID = targetLineID
			if u.Expression != nil || len(u.SplitLines) >= 2 {
				matched = append(matched, u)
			}
		}
	}
	if len(matched) == 0 {
		return opts.Lines, fmt.Errorf("AI returned no expression update for line %q", targetLineID)
	}
	return ApplyExpressiveLineUpdates(opts.Lines, matched), nil
}

// ApplyExpressiveLineUpdates merges AI hotspot expressions and optional splitLines into lines safely.
func ApplyExpressiveLineUpdates(lines []clips.CaptionLine, updates []expressiveLineUpdate) []clips.CaptionLine {
	if len(lines) == 0 || len(updates) == 0 {
		return lines
	}
	byID := make(map[string]expressiveLineUpdate, len(updates))
	for _, u := range updates {
		if strings.TrimSpace(u.LineID) != "" {
			byID[strings.TrimSpace(u.LineID)] = u
		}
	}
	var out []clips.CaptionLine
	for _, ln := range lines {
		u, ok := byID[ln.ID]
		if !ok {
			out = append(out, ln)
			continue
		}
		out = append(out, applyLineExpressionUpdate(ln, u)...)
	}
	return clips.SanitizeCaptionLines(out)
}

func applyLineExpressionUpdate(ln clips.CaptionLine, u expressiveLineUpdate) []clips.CaptionLine {
	if len(u.SplitLines) > 0 {
		var parts []string
		hasTiming := false
		hasSplitExpr := false
		for _, sl := range u.SplitLines {
			txt := strings.TrimSpace(sl.Text)
			if txt == "" {
				continue
			}
			parts = append(parts, txt)
			if sl.StartSec > 0 || sl.EndSec > 0 {
				hasTiming = true
			}
			if sl.Expression != nil {
				hasSplitExpr = true
			}
		}
		// Plain string arrays or untimed breaks (e.g. splitLines: ["Line 1", "Line 2"]) describe
		// multiline visual phrasing for the single caption cue rather than timed splits.
		if len(parts) > 0 && ((!hasTiming && !hasSplitExpr) || len(parts) == 1) {
			cp := applySingleLineExpr(ln, u)
			cp.Text = strings.Join(parts, "\n")
			if len(parts) >= 2 {
				cp.Multiline = true
				if cp.Expression != nil {
					cp.Expression.Multiline = true
				}
			}
			return []clips.CaptionLine{cp}
		}
		if len(parts) >= 2 {
			return expandTimedSplitLines(ln, u, hasTiming)
		}
	}
	return []clips.CaptionLine{applySingleLineExpr(ln, u)}
}

func applySingleLineExpr(ln clips.CaptionLine, u expressiveLineUpdate) clips.CaptionLine {
	cp := ln
	if strings.TrimSpace(u.Emotion) != "" {
		cp.Emotion = strings.TrimSpace(u.Emotion)
	}
	if u.Expression != nil {
		cp.Expression = sanitizeExpression(u.Expression, cp.Emotion)
		if cp.Expression != nil && cp.Expression.Multiline {
			cp.Multiline = true
		}
	}
	return cp
}

func expandTimedSplitLines(ln clips.CaptionLine, u expressiveLineUpdate, hasTiming bool) []clips.CaptionLine {
	var valid []expressiveSplitLine
	for _, sl := range u.SplitLines {
		if strings.TrimSpace(sl.Text) != "" {
			valid = append(valid, sl)
		}
	}
	span := math.Max(0.24, ln.EndSec-ln.StartSec)
	step := span / float64(len(valid))
	out := make([]clips.CaptionLine, 0, len(valid))
	for si, sl := range valid {
		txt := strings.TrimSpace(sl.Text)
		s := float64(sl.StartSec)
		e := float64(sl.EndSec)
		if !hasTiming {
			s = ln.StartSec + float64(si)*step
			e = ln.StartSec + float64(si+1)*step
		} else {
			if s < ln.StartSec {
				s = ln.StartSec
			}
			if ln.EndSec > ln.StartSec+0.12 && s > ln.EndSec-0.12 {
				s = ln.EndSec - 0.12
			}
			if e <= s+0.12 {
				e = math.Max(s+0.12, math.Min(ln.EndSec, s+0.4))
			}
		}
		expr := sl.Expression
		if expr == nil {
			expr = u.Expression
		}
		emo := strings.TrimSpace(sl.Emotion)
		if emo == "" {
			emo = strings.TrimSpace(u.Emotion)
		}
		out = append(out, clips.CaptionLine{
			ID:         fmt.Sprintf("%s-s%d", ln.ID, si+1),
			StartSec:   round3(s),
			EndSec:     round3(e),
			Speaker:    ln.Speaker,
			Text:       txt,
			Multiline:  sl.Multiline || strings.Contains(txt, "\n"),
			Emotion:    emo,
			Expression: sanitizeExpression(expr, emo),
		})
	}
	return out
}

func sanitizeExpression(in *clips.CaptionExpression, fallbackEmotion string) *clips.CaptionExpression {
	if in == nil {
		return nil
	}
	cp := *in
	if strings.TrimSpace(cp.Emotion) == "" {
		cp.Emotion = strings.TrimSpace(fallbackEmotion)
	}
	if cp.Rotation < -10 {
		cp.Rotation = -10
	} else if cp.Rotation > 10 {
		cp.Rotation = 10
	}
	if cp.ScalePeak != 0 {
		if cp.ScalePeak < 0.85 {
			cp.ScalePeak = 0.85
		} else if cp.ScalePeak > 1.35 {
			cp.ScalePeak = 1.35
		}
	}
	if cp.Opacity != 0 {
		if cp.Opacity < 0.50 {
			cp.Opacity = 0.50
		} else if cp.Opacity > 1.0 {
			cp.Opacity = 1.0
		}
	}
	if cp.PixelSize != 0 {
		if cp.PixelSize < 28 {
			cp.PixelSize = 28
		} else if cp.PixelSize > 116 {
			cp.PixelSize = 116
		}
	}
	switch strings.TrimSpace(cp.AnimIn) {
	case "", "none", "fade", "wipe", "rise", "drop", "snap-together", "blur-in":
	default:
		cp.AnimIn = "none"
	}
	switch strings.TrimSpace(cp.AnimOut) {
	case "", "none", "fade", "fade-scale":
	default:
		cp.AnimOut = "none"
	}
	return &cp
}

func buildExpressivePrompt(opts ExpressivePassOptions, momentsDir, outPath string) string {
	var b strings.Builder
	b.WriteString("You are listening to a gaming/creator clip AND inspecting visual moment context to detect genuine speaker emotion hotspots and/or author witty Editor's Comments.\n\n")
	fmt.Fprintf(&b, "Project: %s (%s, vibe=%q)\n", opts.Project.Title, opts.Project.Format, opts.Project.Vibe)
	if strings.TrimSpace(opts.Project.Brief) != "" {
		fmt.Fprintf(&b, "Brief: %s\n", opts.Project.Brief)
	}
	if opts.WAVPath != "" {
		if st, sErr := os.Stat(opts.WAVPath); sErr == nil && !st.IsDir() {
			fmt.Fprintf(&b, "Audio WAV (listen for vocal tone, pitch spikes, whispers, frustration, laughter, deadpan): %s\n", opts.WAVPath)
		}
	}
	if len(opts.Moments) > 0 {
		b.WriteString("\nPre-extracted Low-Res Peak Moments (use read_file on strip JPGs / moment MP4s — do NOT run ffmpeg shell commands):\n")
		for _, m := range opts.Moments {
			fmt.Fprintf(&b, "- [%.1fs-%.1fs] %s | strip=%s | clip=%s\n", m.StartSec, m.EndSec, m.PeakLabel, m.StripJPG, m.ClipMP4)
		}
	} else if opts.Intel != nil && len(opts.Intel.ContactSheets) > 0 {
		b.WriteString("\nClip Contact Sheets:\n")
		for _, cs := range opts.Intel.ContactSheets {
			fmt.Fprintf(&b, "- [%.1fs-%.1fs] %s\n", cs.StartSec, cs.EndSec, cs.Path)
		}
	}

	b.WriteString("\nCaption Lines (with speaker labels — understand teammate banter too):\n")
	for _, ln := range opts.Lines {
		fmt.Fprintf(&b, "- [%s] %.2fs-%.2fs (%s): %s\n", ln.ID, ln.StartSec, ln.EndSec, ln.Speaker, ln.Text)
	}

	b.WriteString("\nCore Creative Rules:\n")
	if opts.GenerateExpressions {
		b.WriteString("1. LEAVE normal/bland speech Static (omit from lineUpdates — ~75-85% of lines stay on the clean Static Baseline).\n")
		b.WriteString("2. ONLY tag genuine emotional/expression hotspots (anger, frustration, panic, joy, hype, deadpan dullness, whisper, sarcasm, shock). Vary typography across hotspots (Spider-Verse-inspired comic editorial typography: font contrast, hard comic drop shadows, wordHighlight pills, subtle -6..+6 deg tilt, multiline breaks or splitLines) — NEVER generic pop-up bounce or jitter.\n")
	}
	if opts.GenerateComments {
		fmt.Fprintf(&b, "3. Generate 2-4 concise viewer-facing Editor's Comments (<= 7 words each, use *word* for yellow accent, grounded in BOTH speaker tone + teammate context + visuals). Humor rule: %s\n", humorNote(opts.HumorLevel))
	}
	b.WriteString(expressionSchemaPrompt(outPath, opts.GenerateComments, ""))
	return b.String()
}

func humorNote(level int) string {
	switch level {
	case 1:
		return "Chill & dry understatement."
	case 3:
		return "Sharp sarcasm calling out contradictions."
	case 4:
		return "Deadpan Hinglish roast calling out whiffs & overconfidence (YouTube-safe)."
	default:
		return "Light witty banter."
	}
}

func expressionSchemaPrompt(outPath string, withComments bool, sampleLineID string) string {
	if strings.TrimSpace(sampleLineID) == "" {
		sampleLineID = "line-001"
	}
	commentsBlock := ""
	if withComments {
		commentsBlock = `,
  "comments": [
    {"timestampSec": 4.2, "durationSec": 2.4, "label": "Short title", "text": "Viewer-facing *comment*", "placement": "auto|top-left|top-right|center-top", "reason": "why this moment landed"}
  ]`
	}
	return fmt.Sprintf(`
Write ONLY valid JSON (no markdown fences) to %s.
All numeric fields (fontWeight, pixelSize, letterSpacing, lineHeight, outlineWidth, rotation, scalePeak, opacity, yOffsetPct, startSec, endSec, timestampSec, durationSec) MUST be plain JSON numbers, NOT strings (e.g. fontWeight: 900, never "bold"):
{
  "lineUpdates": [
    {
      "lineId": %q,
      "emotion": "frustration|panic|deadpan|hype|whisper|joy|sarcasm|disbelief",
      "expression": {
        "emotion": "frustration",
        "rationale": "Voice cracks after teammate steals ace",
        "fontFamily": "Anton|Montserrat|Inter|Oswald|Archivo Black",
        "fontWeight": 900,
        "italic": false,
        "textCase": "none|upper|lower",
        "pixelSize": 76,
        "letterSpacing": 2,
        "lineHeight": 1.05,
        "color": "#FFE14D",
        "outlineColor": "#000000",
        "outlineWidth": 6,
        "shadowStyle": "comic_hard|soft|none",
        "shadowColor": "#000000",
        "accentRule": "firstWord|longestWord|karaoke|everyOther|none",
        "accentColor": "#FFFFFF",
        "highlightPill": true,
        "highlightColor": "#E11D48",
        "rotation": -3.5,
        "scalePeak": 1.12,
        "opacity": 1.0,
        "yOffsetPct": -4,
        "animIn": "none|fade|wipe|rise|drop|snap-together|blur-in",
        "animOut": "none|fade|fade-scale",
        "multiline": false
      },
      "splitLines": [] // Leave [] for a single cue (use multiline:true to wrap it); ONLY when splitting into separately-timed sub-cues pass objects: [{"startSec": 2.5, "endSec": 3.1, "text": "...", "emotion": "...", "expression": {...}}]
    }
  ]%s
}
`, outPath, sampleLineID, commentsBlock)
}
