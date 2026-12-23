package clips

import (
	"html"
	"math"
	"regexp"
	"sort"
	"strings"
)

// RawComment represents one normalized YouTube comment pulled via yt-dlp.
type RawComment struct {
	ID         string `json:"id"`
	Author     string `json:"author"`
	Text       string `json:"text"`
	LikeCount  int    `json:"likeCount"`
	ReplyCount int    `json:"replyCount,omitempty"`
	IsPinned   bool   `json:"isPinned,omitempty"`
	Timestamp  int64  `json:"timestamp,omitempty"`
}

// CommentCluster groups timestamped viewer comments referencing roughly the same moment in a VOD.
type CommentCluster struct {
	CenterSec    float64  `json:"centerSec"`
	StartSec     float64  `json:"startSec"`
	EndSec       float64  `json:"endSec"`
	TotalLikes   int      `json:"totalLikes"`
	CommentCount int      `json:"commentCount"`
	Samples      []string `json:"samples"`
}

// VideoDigest is the compact local cache artifact fed to the AI Scout without bloating prompts.
type VideoDigest struct {
	VideoID        string           `json:"videoId"`
	Title          string           `json:"title"`
	DurationSec    float64          `json:"durationSec"`
	CommentsTotal  int              `json:"commentsTotal"`
	Clusters       []CommentCluster `json:"clusters,omitempty"`
	GeneralIdeas   []string         `json:"generalIdeas,omitempty"`
	TranscriptRows int              `json:"transcriptRows"`
	AudioPeaks     []AudioPeak      `json:"audioPeaks,omitempty"`
}

// AudioPeak marks a loud/energetic audio window detected via ffmpeg.
type AudioPeak struct {
	StartSec float64 `json:"startSec"`
	EndSec   float64 `json:"endSec"`
	PeakDB   float64 `json:"peakDb,omitempty"`
	Label    string  `json:"label"` // "loud_spike" | "silence"
}

var (
	commentTSRegex = regexp.MustCompile(`\b(?:(\d{1,2}):)?(\d{1,2}):(\d{2})\b`)
	vttCueRegex    = regexp.MustCompile(`^(\d{1,2}:\d{2}:\d{2}\.\d{3}|\d{1,2}:\d{2}\.\d{3})\s*-->\s*(\d{1,2}:\d{2}:\d{2}\.\d{3}|\d{1,2}:\d{2}\.\d{3})`)
	vttTagRegex    = regexp.MustCompile(`<[^>]+>`)
)

// ExtractCommentTimestamps finds all MM:SS or H:MM:SS timestamps mentioned inside a comment.
func ExtractCommentTimestamps(text string, maxDurationSec float64) []float64 {
	matches := commentTSRegex.FindAllString(text, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := map[int]bool{}
	out := make([]float64, 0, len(matches))
	for _, m := range matches {
		sec, ok := ParseTimestamp(m)
		if !ok || sec < 0 {
			continue
		}
		if maxDurationSec > 0 && sec > maxDurationSec+5 {
			continue
		}
		bucket := int(math.Round(sec))
		if seen[bucket] {
			continue
		}
		seen[bucket] = true
		out = append(out, sec)
	}
	return out
}

// ClusterCommentsByTimestamp groups comments referencing moments within ±windowSec and ranks by engagement.
func ClusterCommentsByTimestamp(comments []RawComment, maxDurationSec, windowSec float64, maxClusters int) []CommentCluster {
	if windowSec <= 0 {
		windowSec = 15
	}
	if maxClusters <= 0 {
		maxClusters = 15
	}
	type mention struct {
		sec     float64
		comment RawComment
	}
	var mentions []mention
	for _, c := range comments {
		if strings.TrimSpace(c.Text) == "" {
			continue
		}
		tsList := ExtractCommentTimestamps(c.Text, maxDurationSec)
		for _, sec := range tsList {
			mentions = append(mentions, mention{sec: sec, comment: c})
		}
	}
	if len(mentions) == 0 {
		return nil
	}
	sort.Slice(mentions, func(i, j int) bool { return mentions[i].sec < mentions[j].sec })

	type rawCluster struct {
		sumSec   float64
		count    int
		likes    int
		comments []RawComment
		minSec   float64
		maxSec   float64
	}
	var groups []rawCluster
	for _, m := range mentions {
		if len(groups) == 0 || m.sec-groups[len(groups)-1].maxSec > windowSec {
			groups = append(groups, rawCluster{
				sumSec:   m.sec,
				count:    1,
				likes:    m.comment.LikeCount,
				comments: []RawComment{m.comment},
				minSec:   m.sec,
				maxSec:   m.sec,
			})
			continue
		}
		g := &groups[len(groups)-1]
		g.sumSec += m.sec
		g.count++
		g.likes += m.comment.LikeCount
		g.comments = append(g.comments, m.comment)
		if m.sec > g.maxSec {
			g.maxSec = m.sec
		}
	}

	out := make([]CommentCluster, 0, len(groups))
	for _, g := range groups {
		center := g.sumSec / float64(g.count)
		start := math.Max(0, g.minSec-10)
		end := g.maxSec + 20
		if maxDurationSec > 0 && end > maxDurationSec {
			end = maxDurationSec
		}
		sort.Slice(g.comments, func(i, j int) bool { return g.comments[i].LikeCount > g.comments[j].LikeCount })
		samples := make([]string, 0, 3)
		for i := 0; i < len(g.comments) && i < 3; i++ {
			t := strings.Join(strings.Fields(g.comments[i].Text), " ")
			if len(t) > 160 {
				t = t[:160] + "..."
			}
			samples = append(samples, t)
		}
		out = append(out, CommentCluster{
			CenterSec:    center,
			StartSec:     start,
			EndSec:       end,
			TotalLikes:   g.likes,
			CommentCount: g.count,
			Samples:      samples,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		scoreI := out[i].TotalLikes + out[i].CommentCount*15
		scoreJ := out[j].TotalLikes + out[j].CommentCount*15
		return scoreI > scoreJ
	})
	if len(out) > maxClusters {
		out = out[:maxClusters]
	}
	return out
}

// ExtractGeneralIdeas returns top-liked non-timestamped viewer comments for "Content / Video Ideas" discussion.
func ExtractGeneralIdeas(comments []RawComment, limit int) []string {
	if limit <= 0 {
		limit = 12
	}
	var cands []RawComment
	for _, c := range comments {
		txt := strings.TrimSpace(c.Text)
		if len(txt) < 12 {
			continue
		}
		if len(ExtractCommentTimestamps(txt, 0)) > 0 {
			continue
		}
		cands = append(cands, c)
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].LikeCount > cands[j].LikeCount })
	seen := map[string]bool{}
	var out []string
	for _, c := range cands {
		clean := strings.Join(strings.Fields(c.Text), " ")
		if len(clean) > 180 {
			clean = clean[:180] + "..."
		}
		lk := strings.ToLower(clean)
		if seen[lk] {
			continue
		}
		seen[lk] = true
		out = append(out, clean)
		if len(out) >= limit {
			break
		}
	}
	return out
}

// ParseVTTTranscript parses YouTube WebVTT subtitles into deduplicated timestamped lines.
func ParseVTTTranscript(raw string) []CaptionLine {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var out []CaptionLine
	var curStart, curEnd float64
	inCue := false
	var cueText []string
	lastClean := ""

	flush := func() {
		if !inCue || len(cueText) == 0 {
			cueText = nil
			inCue = false
			return
		}
		joined := strings.Join(cueText, " ")
		joined = vttTagRegex.ReplaceAllString(joined, "")
		joined = html.UnescapeString(joined)
		joined = strings.Join(strings.Fields(joined), " ")
		cueText = nil
		inCue = false
		if joined == "" || strings.EqualFold(joined, lastClean) {
			return
		}
		// YouTube auto-subs often emit rolling two-line cues where the second repeats the previous text.
		if lastClean != "" && strings.HasPrefix(strings.ToLower(joined), strings.ToLower(lastClean)+" ") {
			trimmed := strings.TrimSpace(joined[len(lastClean):])
			if trimmed == "" {
				return
			}
			lastClean = joined
			joined = trimmed
		} else {
			lastClean = joined
		}
		unclear := strings.Contains(strings.ToLower(joined), "[inaudible]") ||
			strings.Contains(strings.ToLower(joined), "[music]") ||
			strings.Contains(strings.ToLower(joined), "[applause]")
		out = append(out, CaptionLine{
			ID:       "",
			StartSec: curStart,
			EndSec:   curEnd,
			Speaker:  "",
			Text:     joined,
			Unclear:  unclear,
		})
	}

	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "" {
			flush()
			continue
		}
		if m := vttCueRegex.FindStringSubmatch(trim); len(m) == 3 {
			flush()
			s, ok1 := ParseTimestamp(m[1])
			e, ok2 := ParseTimestamp(m[2])
			if ok1 && ok2 {
				curStart = s
				curEnd = e
				inCue = true
			}
			continue
		}
		if strings.HasPrefix(trim, "WEBVTT") || strings.HasPrefix(trim, "Kind:") || strings.HasPrefix(trim, "Language:") || strings.HasPrefix(trim, "NOTE") {
			continue
		}
		if inCue {
			cueText = append(cueText, trim)
		}
	}
	flush()
	return out
}

// SliceTranscriptLines extracts transcript lines overlapping [startSec, endSec], re-based to 0s if rebase is true.
func SliceTranscriptLines(lines []CaptionLine, startSec, endSec float64, rebase bool) []CaptionLine {
	var out []CaptionLine
	for _, l := range lines {
		if l.EndSec < startSec || l.StartSec > endSec {
			continue
		}
		cl := l
		if rebase {
			cl.StartSec = math.Max(0, cl.StartSec-startSec)
			cl.EndSec = math.Max(cl.StartSec+0.5, math.Min(endSec, cl.EndSec)-startSec)
		}
		out = append(out, cl)
	}
	return out
}
