package notes

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// NoteMeta stores parsed YAML frontmatter values inside note.md.
type NoteMeta struct {
	Title      string
	Status     NoteStatus
	Context    string
	DateTime   string
	CreatedAt  string
	UpdatedAt  string
	CoverImage string
	SessionID  string
}

var (
	multiDashRe   = regexp.MustCompile(`-{2,}`)
	folderDateRe  = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})[_T ](\d{2})[-:](\d{2})`)
	nonSlugCharRe = regexp.MustCompile(`[^a-z0-9-]+`)
)

// DefaultNoteTemplate provides structured starter headings tailored to default sections.
func DefaultNoteTemplate(section string) string {
	switch strings.ToLower(strings.TrimSpace(section)) {
	case "streams":
		return strings.TrimSpace(`## Final Title

## Thumbnail Concept

## Description

## Tags

## Pinned Comment

## YouTube Community Post

## Discord Going-Live Promo

## Instagram Story Promo`) + "\n"
	case "clip-caption":
		return strings.TrimSpace(`## Clip Hook

## Caption

## Hashtags

## Source Clip`) + "\n"
	default:
		return ""
	}
}

// NormalizeStatus validates a NoteStatus defaulting cleanly to StatusDraft.
func NormalizeStatus(s NoteStatus) NoteStatus {
	switch strings.ToLower(strings.TrimSpace(string(s))) {
	case string(StatusReady):
		return StatusReady
	case string(StatusUsed):
		return StatusUsed
	default:
		return StatusDraft
	}
}

// NormalizePin validates a SectionPin defaulting cleanly to PinNone.
func NormalizePin(p SectionPin) SectionPin {
	switch strings.ToLower(strings.TrimSpace(string(p))) {
	case string(PinTwoWay):
		return PinTwoWay
	case string(PinDriveOnly):
		return PinDriveOnly
	case string(PinLocalOnly):
		return PinLocalOnly
	default:
		return PinNone
	}
}

// FormatFolderName produces an immutable, Windows-safe folder name:
// "<YYYY-MM-DD_HH-mm> - <safe-slug> - <context>" (omitting context suffix if empty).
func FormatFolderName(when time.Time, title, context string) string {
	if when.IsZero() {
		when = time.Now()
	}
	stamp := when.Local().Format("2006-01-02_15-04")
	titleSlug := slugify(title, 44)
	if titleSlug == "" {
		titleSlug = "untitled-note"
	}
	ctxSlug := slugify(context, 24)
	if ctxSlug == "" {
		return stamp + " - " + titleSlug
	}
	return stamp + " - " + titleSlug + " - " + ctxSlug
}

func slugify(raw string, maxLen int) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	for _, r := range lower {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
		case r == '-' || r == '_' || unicode.IsSpace(r):
			b.WriteByte('-')
		default:
			// Replace other ASCII punctuation cleanly with hyphens; skip non-ASCII emoji.
			if r < 128 {
				b.WriteByte('-')
			}
		}
	}
	clean := nonSlugCharRe.ReplaceAllString(b.String(), "-")
	clean = multiDashRe.ReplaceAllString(clean, "-")
	clean = strings.Trim(clean, "-")
	if maxLen > 0 && len(clean) > maxLen {
		clean = strings.TrimRight(clean[:maxLen], "-")
	}
	return clean
}

// ParseFolderFallback derives readable dateTime, title, and context from folderName
// when a folder's note.md lacks YAML frontmatter or is Drive-only previewed.
func ParseFolderFallback(folderName string) (dateTime, title, context string) {
	trimmed := strings.TrimSpace(folderName)
	rest := trimmed
	if m := folderDateRe.FindStringSubmatch(trimmed); len(m) == 4 {
		dateTime = fmt.Sprintf("%s %s:%s", m[1], m[2], m[3])
		rest = strings.TrimSpace(trimmed[len(m[0]):])
		rest = strings.TrimPrefix(rest, "-")
		rest = strings.TrimSpace(rest)
	}
	parts := strings.Split(rest, " - ")
	if len(parts) >= 2 {
		context = strings.TrimSpace(parts[len(parts)-1])
		titlePart := strings.Join(parts[:len(parts)-1], " - ")
		title = humanizeSlug(titlePart)
	} else {
		title = humanizeSlug(rest)
	}
	if title == "" {
		title = trimmed
	}
	return dateTime, title, context
}

func humanizeSlug(raw string) string {
	s := strings.TrimSpace(strings.ReplaceAll(raw, "-", " "))
	s = strings.Join(strings.Fields(s), " ")
	return s
}

// ParseNoteMarkdown parses optional YAML frontmatter from note.md and returns metadata + body.
func ParseNoteMarkdown(raw, folderName string) (NoteMeta, string) {
	fbDate, fbTitle, fbCtx := ParseFolderFallback(folderName)
	meta := NoteMeta{
		Title:    fbTitle,
		Status:   StatusDraft,
		Context:  fbCtx,
		DateTime: fbDate,
	}
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		if normalized == "---" {
			return meta, ""
		}
		return meta, strings.TrimSpace(normalized)
	}
	endIdx := strings.Index(normalized[4:], "\n---")
	if endIdx < 0 {
		return meta, strings.TrimSpace(normalized)
	}
	header := normalized[4 : 4+endIdx]
	bodyStart := 4 + endIdx + 4
	body := ""
	if bodyStart < len(normalized) {
		body = strings.TrimLeft(normalized[bodyStart:], "\n")
	}
	for _, line := range strings.Split(header, "\n") {
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:colon]))
		val := unquoteYAML(strings.TrimSpace(line[colon+1:]))
		switch key {
		case "title":
			if val != "" {
				meta.Title = val
			}
		case "status":
			meta.Status = NormalizeStatus(NoteStatus(val))
		case "context", "game":
			meta.Context = val
		case "datetime", "date":
			if val != "" {
				meta.DateTime = val
			}
		case "createdat":
			meta.CreatedAt = val
		case "updatedat":
			meta.UpdatedAt = val
		case "coverimage", "cover":
			meta.CoverImage = filepath.Base(val)
		case "sessionid":
			meta.SessionID = val
		}
	}
	if meta.DateTime == "" && meta.CreatedAt != "" {
		if t, err := time.Parse(time.RFC3339, meta.CreatedAt); err == nil {
			meta.DateTime = t.Local().Format("2006-01-02 15:04")
		}
	}
	return meta, strings.TrimRight(body, "\n")
}

// FormatNoteMarkdown serializes metadata as clean YAML frontmatter followed by Markdown body.
func FormatNoteMarkdown(meta NoteMeta, body string) string {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("title: " + quoteYAML(meta.Title) + "\n")
	b.WriteString("status: " + string(NormalizeStatus(meta.Status)) + "\n")
	b.WriteString("context: " + quoteYAML(meta.Context) + "\n")
	b.WriteString("dateTime: " + quoteYAML(meta.DateTime) + "\n")
	if strings.TrimSpace(meta.CreatedAt) != "" {
		b.WriteString("createdAt: " + quoteYAML(meta.CreatedAt) + "\n")
	}
	if strings.TrimSpace(meta.UpdatedAt) != "" {
		b.WriteString("updatedAt: " + quoteYAML(meta.UpdatedAt) + "\n")
	}
	if strings.TrimSpace(meta.CoverImage) != "" {
		b.WriteString("coverImage: " + quoteYAML(filepath.Base(meta.CoverImage)) + "\n")
	}
	if strings.TrimSpace(meta.SessionID) != "" {
		b.WriteString("sessionId: " + quoteYAML(meta.SessionID) + "\n")
	}
	b.WriteString("---\n\n")
	trimmedBody := strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	if trimmedBody != "" {
		b.WriteString(trimmedBody)
		b.WriteByte('\n')
	}
	return b.String()
}

func quoteYAML(s string) string {
	clean := strings.ReplaceAll(strings.TrimSpace(s), "\n", " ")
	return strconv.Quote(clean)
}

func unquoteYAML(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		if u, err := strconv.Unquote(s); err == nil {
			return u
		}
	}
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
	}
	return s
}

// ExtractCopyBlocks pulls non-empty "## Heading" sections so note cards expose 1-click Copy actions.
func ExtractCopyBlocks(body string) []CopyBlock {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	var blocks []CopyBlock
	curLabel := ""
	var curLines []string

	flush := func() {
		if curLabel == "" {
			return
		}
		val := strings.TrimSpace(strings.Join(curLines, "\n"))
		// Prefer inner fenced code block payload when a section includes one so 1-click Copy gives clean raw text.
		if fenceStart := strings.Index(val, "```"); fenceStart >= 0 {
			afterFence := val[fenceStart+3:]
			if nl := strings.IndexByte(afterFence, '\n'); nl >= 0 {
				bodyAfterLang := afterFence[nl+1:]
				if fenceEnd := strings.Index(bodyAfterLang, "\n```"); fenceEnd >= 0 {
					if inner := strings.TrimSpace(bodyAfterLang[:fenceEnd]); inner != "" {
						val = inner
					}
				} else if strings.HasSuffix(strings.TrimSpace(bodyAfterLang), "```") {
					trimmedBody := strings.TrimSpace(bodyAfterLang)
					if inner := strings.TrimSpace(strings.TrimSuffix(trimmedBody, "```")); inner != "" {
						val = inner
					}
				}
			}
		}
		if val != "" {
			blocks = append(blocks, CopyBlock{Label: curLabel, Value: val})
		}
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			flush()
			curLabel = strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))
			curLines = nil
			continue
		}
		if curLabel != "" {
			curLines = append(curLines, line)
		}
	}
	flush()
	return blocks
}

// ExtractSnippet produces a concise single-paragraph plain preview for Keep-style note cards.
func ExtractSnippet(body string) string {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	parts := make([]string, 0, 4)
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if t == "" || t == "---" || strings.HasPrefix(t, "```") {
			continue
		}
		if strings.HasPrefix(t, "#") {
			continue
		}
		t = strings.TrimLeft(t, "-*> ")
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		parts = append(parts, t)
		if len(strings.Join(parts, " ")) >= 180 {
			break
		}
	}
	out := strings.Join(parts, " ")
	if len(out) > 180 {
		return strings.TrimSpace(out[:177]) + "..."
	}
	return out
}
