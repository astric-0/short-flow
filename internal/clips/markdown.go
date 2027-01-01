package clips

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var (
	tsRegex          = regexp.MustCompile(`^(?:(\d{1,2}):)?(\d{1,2}):(\d{2})(?:\.(\d{1,3}))?$`)
	captionMetaTagRe = regexp.MustCompile(`(?i)\[\s*(?:overlapping\s*/\s*unclear|inaudible|unclear|blank_audio|silence|music|applause|laughter|crosstalk|[^\[\]/]{1,24}\s*/\s*[^\[\]]{1,24})\s*\]`)
)

// StripCaptionMetaTags removes bracketed Whisper/AI uncertainty & non-speech meta-tags from dialogue.
func StripCaptionMetaTags(raw string) string {
	cleaned := captionMetaTagRe.ReplaceAllString(raw, " ")
	return strings.Join(strings.Fields(cleaned), " ")
}

// FormatTimestamp renders seconds as MM:SS (or H:MM:SS when >= 1 hour).
func FormatTimestamp(sec float64) string {
	if sec < 0 || math.IsNaN(sec) || math.IsInf(sec, 0) {
		sec = 0
	}
	total := int(math.Floor(sec + 0.5))
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

// FormatSRTTimestamp renders seconds as HH:MM:SS,mmm for .srt export.
func FormatSRTTimestamp(sec float64) string {
	if sec < 0 || math.IsNaN(sec) || math.IsInf(sec, 0) {
		sec = 0
	}
	msTotal := int64(math.Round(sec * 1000))
	h := msTotal / 3600000
	msTotal %= 3600000
	m := msTotal / 60000
	msTotal %= 60000
	s := msTotal / 1000
	ms := msTotal % 1000
	return fmt.Sprintf("%02d:%02d:%02d,%03d", h, m, s, ms)
}

// ParseTimestamp parses MM:SS, H:MM:SS, or MM:SS.mmm into seconds.
func ParseTimestamp(raw string) (float64, bool) {
	clean := strings.Trim(strings.TrimSpace(raw), "`[]()")
	m := tsRegex.FindStringSubmatch(clean)
	if len(m) == 0 {
		return 0, false
	}
	var h, min, s int
	var frac float64
	if m[1] != "" {
		h, _ = strconv.Atoi(m[1])
	}
	min, _ = strconv.Atoi(m[2])
	s, _ = strconv.Atoi(m[3])
	if m[4] != "" {
		msStr := m[4]
		for len(msStr) < 3 {
			msStr += "0"
		}
		msVal, _ := strconv.Atoi(msStr[:3])
		frac = float64(msVal) / 1000.0
	}
	return float64(h*3600+min*60+s) + frac, true
}

// isEmojiRune returns true for Unicode pictographic/emoji runes that must never stay inside pure dialogue text.
func isEmojiRune(r rune) bool {
	if r == '\u200d' || r == '\ufe0f' || r == '\ufe0e' {
		return true
	}
	switch {
	case r >= 0x1F300 && r <= 0x1FAFF:
		return true
	case r >= 0x2600 && r <= 0x27BF:
		return true
	case r >= 0x1F1E6 && r <= 0x1F1FF:
		return true
	case r >= 0x2300 && r <= 0x23FF:
		return true
	case r == 0x203C || r == 0x2049 || r == 0x2139 || r == 0x2B50 || r == 0x2B55 || r == 0x3030 || r == 0x303D || r == 0x3297 || r == 0x3299:
		return true
	}
	return false
}

// StripEmojisFromDialogue removes emoji pictographs from spoken dialogue while preserving normal punctuation and [inaudible].
func StripEmojisFromDialogue(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	lastSpace := false
	for _, r := range text {
		if isEmojiRune(r) {
			continue
		}
		if unicode.IsSpace(r) {
			if !lastSpace && b.Len() > 0 {
				b.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		b.WriteRune(r)
		lastSpace = false
	}
	return strings.TrimSpace(b.String())
}

func captionWordsMatchText(text string, words []WordTiming) bool {
	fields := strings.Fields(strings.TrimSpace(text))
	if len(fields) == 0 {
		return len(words) == 0
	}
	if len(words) != len(fields) {
		return false
	}
	for i, f := range fields {
		if strings.TrimSpace(words[i].Word) != f {
			return false
		}
	}
	return true
}

func captionWordsWithinBounds(words []WordTiming, startSec, endSec float64) bool {
	if len(words) == 0 || endSec <= startSec {
		return true
	}
	return words[0].StartSec >= startSec-0.02 &&
		words[len(words)-1].EndSec <= endSec+0.02 &&
		words[len(words)-1].EndSec >= startSec
}

// SanitizeCaptionLines enforces pure dialogue separation: removes emojis and bracketed
// non-speech/uncertainty meta-tags, drops empty lines, and rebuilds word timings when text or bounds change.
func SanitizeCaptionLines(lines []CaptionLine) []CaptionLine {
	out := make([]CaptionLine, 0, len(lines))
	for i, l := range lines {
		cl := l
		if strings.TrimSpace(cl.ID) == "" {
			cl.ID = fmt.Sprintf("line-%03d", i+1)
		}
		if strings.TrimSpace(cl.Speaker) == "" {
			cl.Speaker = "You"
		} else {
			cl.Speaker = strings.TrimSpace(cl.Speaker)
		}
		origText := strings.TrimSpace(cl.Text)
		if cl.Multiline || (cl.Expression != nil && cl.Expression.Multiline) || strings.Contains(origText, "\n") {
			rawParts := strings.Split(strings.ReplaceAll(origText, "\r\n", "\n"), "\n")
			var cleanParts []string
			for _, part := range rawParts {
				cp := StripCaptionMetaTags(StripEmojisFromDialogue(part))
				if cp != "" {
					cleanParts = append(cleanParts, cp)
				}
			}
			cl.Text = strings.Join(cleanParts, "\n")
			if len(cleanParts) > 1 {
				cl.Multiline = true
			}
		} else {
			cl.Text = StripCaptionMetaTags(StripEmojisFromDialogue(cl.Text))
		}
		if cl.Text == "" {
			continue
		}
		if cl.EndSec < cl.StartSec {
			cl.EndSec = cl.StartSec
		}
		if len(cl.Words) == 0 {
			cl.Words = InterpolateWordTimings(cl.Text, cl.StartSec, cl.EndSec, cl.Confidence)
		} else {
			outOfBounds := !captionWordsWithinBounds(cl.Words, cl.StartSec, cl.EndSec)
			if outOfBounds && cl.EndSec > cl.StartSec {
				oldS := cl.Words[0].StartSec
				oldE := cl.Words[len(cl.Words)-1].EndSec
				if oldE > oldS+0.02 {
					cl.Words = RescaleLineWords(cl, oldS, oldE, cl.StartSec, cl.EndSec)
				} else {
					cl.Words = InterpolateWordTimings(cl.Text, cl.StartSec, cl.EndSec, cl.Confidence)
				}
			}
			if cl.Text != origText || !captionWordsMatchText(cl.Text, cl.Words) {
				cl.Words = RemapWordTimingsToText(cl.Text, cl.StartSec, cl.EndSec, cl.Confidence, cl.Words)
			}
		}
		if len(cl.Emojis) > 0 {
			cleanEmojis := make([]string, 0, len(cl.Emojis))
			seen := map[string]bool{}
			for _, em := range cl.Emojis {
				e := strings.TrimSpace(em)
				if e == "" || seen[e] {
					continue
				}
				seen[e] = true
				cleanEmojis = append(cleanEmojis, e)
			}
			cl.Emojis = cleanEmojis
		}
		out = append(out, cl)
	}
	return out
}

// FormatPureDialogue returns pure dialogue lines (zero emojis) formatted for 1-click clipboard copy.
func FormatPureDialogue(lines []CaptionLine, includeTimestamps, includeSpeakers bool) string {
	clean := SanitizeCaptionLines(lines)
	parts := make([]string, 0, len(clean))
	for _, l := range clean {
		if l.Text == "" {
			continue
		}
		var sb strings.Builder
		if includeTimestamps {
			sb.WriteByte('[')
			sb.WriteString(FormatTimestamp(l.StartSec))
			sb.WriteString("] ")
		}
		if includeSpeakers && l.Speaker != "" {
			sb.WriteString(l.Speaker)
			sb.WriteString(": ")
		}
		sb.WriteString(l.Text)
		parts = append(parts, sb.String())
	}
	return strings.Join(parts, "\n")
}

// FormatSRT exports pure dialogue lines as a valid SubRip (.srt) timeline file (zero emojis).
func FormatSRT(lines []CaptionLine, includeSpeakers bool) string {
	clean := SanitizeCaptionLines(lines)
	var b strings.Builder
	seq := 1
	for _, l := range clean {
		if l.Text == "" {
			continue
		}
		endSec := l.EndSec
		if endSec <= l.StartSec {
			endSec = l.StartSec + 1.5
		}
		b.WriteString(strconv.Itoa(seq))
		b.WriteByte('\n')
		b.WriteString(FormatSRTTimestamp(l.StartSec))
		b.WriteString(" --> ")
		b.WriteString(FormatSRTTimestamp(endSec))
		b.WriteByte('\n')
		if includeSpeakers && l.Speaker != "" {
			b.WriteString(l.Speaker)
			b.WriteString(": ")
		}
		b.WriteString(l.Text)
		b.WriteString("\n\n")
		seq++
	}
	return b.String()
}

// FormatClipMarkdown renders a portable, human-readable Markdown file for captions/<slug>.md.
// Pure dialogue is isolated from emoji suggestions in both the code block and separate table column.
func FormatClipMarkdown(proj *Project, clip *ClipItem) string {
	var b strings.Builder
	sourceURL := ""
	if proj != nil {
		for _, v := range proj.Videos {
			if v.ID == clip.VideoID {
				sourceURL = v.URL
				break
			}
		}
	}
	b.WriteString("---\n")
	b.WriteString("title: " + strconv.Quote(clip.Title) + "\n")
	if proj != nil {
		b.WriteString("projectId: " + strconv.Quote(proj.ID) + "\n")
	}
	b.WriteString("clipId: " + strconv.Quote(clip.ID) + "\n")
	b.WriteString("videoId: " + strconv.Quote(clip.VideoID) + "\n")
	if sourceURL != "" {
		b.WriteString("sourceUrl: " + strconv.Quote(sourceURL) + "\n")
	}
	b.WriteString(fmt.Sprintf("startSec: %.2f\n", clip.StartSec))
	b.WriteString(fmt.Sprintf("endSec: %.2f\n", clip.EndSec))
	b.WriteString("status: " + string(clip.CaptionStatus) + "\n")
	b.WriteString("verification: " + string(clip.Verification) + "\n")
	if len(clip.Tags) > 0 {
		b.WriteString("tags: " + strconv.Quote(strings.Join(clip.Tags, ", ")) + "\n")
	}
	b.WriteString("---\n\n")

	b.WriteString(fmt.Sprintf("# %s (`%s - %s`)\n\n", clip.Title, FormatTimestamp(clip.StartSec), FormatTimestamp(clip.EndSec)))
	if strings.TrimSpace(clip.Reason) != "" {
		b.WriteString("## Why This Works\n")
		b.WriteString(strings.TrimSpace(clip.Reason) + "\n\n")
	}
	if strings.TrimSpace(clip.VerificationNote) != "" {
		b.WriteString(fmt.Sprintf("## Comment / Audio Check (`%s`)\n", clip.Verification))
		b.WriteString(strings.TrimSpace(clip.VerificationNote) + "\n\n")
	}

	cleanLines := SanitizeCaptionLines(clip.Lines)
	b.WriteString("## Full Dialogue (Pure Text — No Emojis)\n")
	b.WriteString("```text\n")
	if len(cleanLines) > 0 {
		b.WriteString(FormatPureDialogue(cleanLines, true, true))
		b.WriteByte('\n')
	}
	b.WriteString("```\n\n")

	b.WriteString("## Line-by-Line Captions & Separate Emojis\n")
	b.WriteString("| Time | Speaker | Dialogue | Emojis (copy separately) |\n")
	b.WriteString("| :--- | :--- | :--- | :--- |\n")
	for _, l := range cleanLines {
		safeText := strings.ReplaceAll(l.Text, "|", "\\|")
		safeSpeaker := strings.ReplaceAll(l.Speaker, "|", "\\|")
		emojiCell := strings.Join(l.Emojis, " ")
		b.WriteString(fmt.Sprintf("| `%s` | %s | %s | %s |\n",
			FormatTimestamp(l.StartSec), safeSpeaker, safeText, emojiCell))
	}
	return b.String()
}

// ParseClipMarkdownTable extracts CaptionLine rows back from a captions/*.md file if edited externally.
func ParseClipMarkdownTable(raw string) []CaptionLine {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	inTable := false
	out := []CaptionLine{}
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "## Line-by-Line Captions") {
			inTable = true
			continue
		}
		if !inTable {
			continue
		}
		if strings.HasPrefix(trim, "## ") {
			break
		}
		if !strings.HasPrefix(trim, "|") {
			continue
		}
		if strings.Contains(trim, "---") || strings.Contains(strings.ToLower(trim), "| time |") {
			continue
		}
		cols := splitMarkdownTableCols(trim)
		if len(cols) < 3 {
			continue
		}
		ts, ok := ParseTimestamp(cols[0])
		if !ok {
			continue
		}
		speaker := strings.ReplaceAll(strings.TrimSpace(cols[1]), `\|`, "|")
		text := StripEmojisFromDialogue(strings.ReplaceAll(strings.TrimSpace(cols[2]), `\|`, "|"))
		var emojis []string
		if len(cols) >= 4 && strings.TrimSpace(cols[3]) != "" {
			for _, tok := range strings.Fields(cols[3]) {
				emojis = append(emojis, tok)
			}
		}
		unclear := strings.Contains(strings.ToLower(text), "[inaudible]") || strings.Contains(strings.ToLower(text), "[unclear")
		out = append(out, CaptionLine{
			ID:       fmt.Sprintf("line-%03d", len(out)+1),
			StartSec: ts,
			EndSec:   ts + 2.0,
			Speaker:  speaker,
			Text:     text,
			Unclear:  unclear,
			Emojis:   emojis,
		})
	}
	for i := 0; i+1 < len(out); i++ {
		if out[i+1].StartSec > out[i].StartSec {
			out[i].EndSec = out[i+1].StartSec
		}
	}
	return out
}

func splitMarkdownTableCols(row string) []string {
	s := strings.TrimSpace(row)
	s = strings.TrimPrefix(s, "|")
	s = strings.TrimSuffix(s, "|")
	var cols []string
	var cur strings.Builder
	escaped := false
	for _, r := range s {
		if escaped {
			cur.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			cur.WriteRune(r)
			continue
		}
		if r == '|' {
			cols = append(cols, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteRune(r)
	}
	cols = append(cols, strings.TrimSpace(cur.String()))
	return cols
}
