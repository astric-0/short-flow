package clips

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"short-flow/internal/drive"
	"short-flow/internal/logs"
	"short-flow/internal/media"
	"short-flow/internal/store"
	"short-flow/internal/sync2way"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	sessionFilename = "session.json"
	videosDirName   = "videos"
	captionsDirName = "captions"
	cacheDirName    = "cache"
)

var (
	slugNonAlnum = regexp.MustCompile(`[^a-zA-Z0-9]+`)
	ytIDPattern  = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
)

type ledgerDoc struct {
	LastSyncedAt string                 `json:"lastSyncedAt,omitempty"`
	Entries      map[string]LedgerEntry `json:"entries"`
}

// Manager coordinates Clips Studio project workspaces, caption Markdown files,
// portable session/chat restoration, and optional Google Drive sync (always excluding cache/).
type Manager struct {
	mu         sync.Mutex
	baseDir    string
	ledgerPath string
	ledger     ledgerDoc
	media      *media.Server
	logger     *logs.Logger
	now        func() time.Time
	trashLocal func(path string) error
}

// NewManager initializes the Clips Studio manager and loads its sync ledger.
func NewManager(baseDir string, mediaSrv *media.Server, logger *logs.Logger) (*Manager, error) {
	m := &Manager{
		baseDir:    baseDir,
		ledgerPath: filepath.Join(baseDir, "clips_sync_ledger.json"),
		ledger:     ledgerDoc{Entries: map[string]LedgerEntry{}},
		media:      mediaSrv,
		logger:     logger,
		now:        time.Now,
		trashLocal: sync2way.MoveToRecycleBin,
	}
	raw, err := os.ReadFile(m.ledgerPath)
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read clips ledger: %w", err)
	}
	if len(strings.TrimSpace(string(raw))) > 0 {
		var doc ledgerDoc
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, fmt.Errorf("parse clips ledger: %w", err)
		}
		if doc.Entries == nil {
			doc.Entries = map[string]LedgerEntry{}
		}
		m.ledger = doc
	}
	return m, nil
}

// ExtractYouTubeVideoID normalizes common YouTube URL formats and returns (videoID, canonicalURL, error).
func ExtractYouTubeVideoID(raw string) (string, string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", errors.New("YouTube URL cannot be empty")
	}
	if ytIDPattern.MatchString(s) {
		return s, "https://www.youtube.com/watch?v=" + s, nil
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", "", fmt.Errorf("invalid URL: %w", err)
	}
	host := strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
	host = strings.TrimPrefix(host, "m.")
	var id string
	switch host {
	case "youtu.be":
		id = strings.Trim(u.Path, "/")
		if idx := strings.Index(id, "/"); idx > 0 {
			id = id[:idx]
		}
	case "youtube.com", "music.youtube.com", "youtube-nocookie.com":
		if q := strings.TrimSpace(u.Query().Get("v")); q != "" {
			id = q
		} else {
			parts := strings.Split(strings.Trim(u.Path, "/"), "/")
			if len(parts) >= 2 && (parts[0] == "live" || parts[0] == "shorts" || parts[0] == "embed" || parts[0] == "v") {
				id = parts[1]
			}
		}
	default:
		return "", "", fmt.Errorf("unsupported host %q (expected youtube.com or youtu.be)", host)
	}
	id = strings.TrimSpace(id)
	if !ytIDPattern.MatchString(id) {
		return "", "", fmt.Errorf("could not extract a valid 11-character YouTube video ID from %q", raw)
	}
	return id, "https://www.youtube.com/watch?v=" + id, nil
}

// CreateProject scaffolds a self-contained project folder under cfg.LocalDir.
func (m *Manager) CreateProject(cfg Config, title, goal string) (Project, error) {
	localRoot := strings.TrimSpace(cfg.LocalDir)
	if localRoot == "" {
		return Project{}, errors.New("configure a Clips Projects local folder first")
	}
	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" {
		cleanTitle = "Untitled Clip Session"
	}
	if err := os.MkdirAll(localRoot, 0o755); err != nil {
		return Project{}, fmt.Errorf("create Clips Projects root: %w", err)
	}
	now := m.now()
	nowISO := now.UTC().Format(time.RFC3339)
	folderBase := fmt.Sprintf("%s - %s", now.Local().Format("2006-01-02"), slugify(cleanTitle, 48))
	projectDir, _ := sync2way.NextAvailablePath(localRoot, folderBase)
	folderName := filepath.Base(projectDir)

	for _, sub := range []string{videosDirName, captionsDirName, cacheDirName} {
		if err := os.MkdirAll(filepath.Join(projectDir, sub), 0o755); err != nil {
			return Project{}, fmt.Errorf("create project %s dir: %w", sub, err)
		}
	}

	proj := Project{
		ID:             newShortID("proj"),
		FolderName:     folderName,
		LocalDir:       projectDir,
		Title:          cleanTitle,
		Goal:           strings.TrimSpace(goal),
		CreatedAt:      nowISO,
		UpdatedAt:      nowISO,
		SyncStatus:     SyncLocalOnly,
		HasLocal:       true,
		SpeakerAliases: map[string]string{},
		Videos:         []VideoSource{},
		Clips:          []ClipItem{},
		ChatLog:        []ChatMessage{},
	}
	if err := m.writeSession(proj); err != nil {
		return Project{}, err
	}
	return proj, nil
}

// LoadProject loads a project by its ID or folderName from cfg.LocalDir, backfills any orphan clip video sources,
// resolves real YouTube titles via lightweight oEmbed if placeholders exist, and attaches media preview URLs.
func (m *Manager) LoadProject(cfg Config, idOrFolder string) (Project, error) {
	proj, err := m.findLocalProject(cfg.LocalDir, idOrFolder)
	if err != nil {
		return Project{}, err
	}
	dirty := ensureVideosForClips(&proj, m.now().UTC().Format(time.RFC3339))
	if resolvePlaceholderVideoTitles(&proj) {
		dirty = true
	}
	if dirty {
		_ = m.writeSession(proj)
	}
	m.attachPreviewURLs(&proj)
	return proj, nil
}

// resolvePlaceholderVideoTitles resolves real YouTube titles/authors via fast oEmbed (no yt-dlp required)
// for any VideoSource whose title is empty or a placeholder like "YouTube Video (xxxxxxxxxxx)".
func resolvePlaceholderVideoTitles(proj *Project) bool {
	if proj == nil || len(proj.Videos) == 0 {
		return false
	}
	cli := &http.Client{Timeout: 4 * time.Second}
	changed := false
	for i := range proj.Videos {
		v := &proj.Videos[i]
		t := strings.TrimSpace(v.Title)
		if t != "" && !strings.HasPrefix(t, "YouTube Video (") {
			continue
		}
		if title, author, thumb := fetchYouTubeOEmbed(cli, v.ID); title != "" {
			v.Title = title
			if author != "" && v.Channel == "" {
				v.Channel = author
			}
			if thumb != "" && v.ThumbnailURL == "" {
				v.ThumbnailURL = thumb
			}
			changed = true
		}
	}
	return changed
}

func fetchYouTubeOEmbed(cli *http.Client, videoID string) (title, author, thumb string) {
	if !ytIDPattern.MatchString(strings.TrimSpace(videoID)) {
		return "", "", ""
	}
	endpoint := "https://www.youtube.com/oembed?format=json&url=" + url.QueryEscape("https://www.youtube.com/watch?v="+videoID)
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return "", "", ""
	}
	req.Header.Set("User-Agent", "ShortFlow-Desktop")
	resp, err := cli.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			_ = resp.Body.Close()
		}
		return "", "", ""
	}
	defer resp.Body.Close()
	var data struct {
		Title        string `json:"title"`
		AuthorName   string `json:"author_name"`
		ThumbnailURL string `json:"thumbnail_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return "", "", ""
	}
	return strings.TrimSpace(data.Title), strings.TrimSpace(data.AuthorName), strings.TrimSpace(data.ThumbnailURL)
}

// ensureVideosForClips guarantees every clip.VideoID has a corresponding VideoSource entry in proj.Videos.
func ensureVideosForClips(proj *Project, nowISO string) bool {
	if proj == nil || len(proj.Clips) == 0 {
		return false
	}
	known := make(map[string]bool, len(proj.Videos))
	for _, v := range proj.Videos {
		known[v.ID] = true
	}
	changed := false
	for _, c := range proj.Clips {
		vid := strings.TrimSpace(c.VideoID)
		if vid == "" || known[vid] {
			continue
		}
		if id, canonURL, err := ExtractYouTubeVideoID(vid); err == nil {
			known[vid] = true
			proj.Videos = append(proj.Videos, VideoSource{
				ID:           id,
				URL:          canonURL,
				Title:        "YouTube Video (" + id + ")",
				ThumbnailURL: "https://i.ytimg.com/vi/" + id + "/mqdefault.jpg",
				EmbedAllowed: true,
				IngestStatus: "pending",
				AddedAt:      nowISO,
			})
			changed = true
		}
	}
	return changed
}

// SaveProject persists session.json atomically and updates updatedAt.
func (m *Manager) SaveProject(proj Project) (Project, error) {
	if strings.TrimSpace(proj.LocalDir) == "" {
		return Project{}, errors.New("project localDir is empty")
	}
	proj.UpdatedAt = m.now().UTC().Format(time.RFC3339)
	proj.HasLocal = true
	if err := m.writeSession(proj); err != nil {
		return Project{}, err
	}
	m.attachPreviewURLs(&proj)
	return proj, nil
}

// AddVideo adds a YouTube video URL to a project and notifies the Left Pane AI via PendingEvents & ChatLog.
func (m *Manager) AddVideo(cfg Config, projectID, rawURL, customTitle string) (Project, VideoSource, error) {
	videoID, canonURL, err := ExtractYouTubeVideoID(rawURL)
	if err != nil {
		return Project{}, VideoSource{}, err
	}
	proj, err := m.findLocalProject(cfg.LocalDir, projectID)
	if err != nil {
		return Project{}, VideoSource{}, err
	}
	for _, v := range proj.Videos {
		if v.ID == videoID {
			return proj, v, fmt.Errorf("video %s is already in this project", videoID)
		}
	}
	nowISO := m.now().UTC().Format(time.RFC3339)
	title := strings.TrimSpace(customTitle)
	author := ""
	thumb := "https://i.ytimg.com/vi/" + videoID + "/mqdefault.jpg"
	if title == "" {
		if t, a, th := fetchYouTubeOEmbed(&http.Client{Timeout: 4 * time.Second}, videoID); t != "" {
			title = t
			author = a
			if th != "" {
				thumb = th
			}
		} else {
			title = "YouTube Video (" + videoID + ")"
		}
	}
	vid := VideoSource{
		ID:           videoID,
		URL:          canonURL,
		Title:        title,
		Channel:      author,
		ThumbnailURL: thumb,
		EmbedAllowed: true,
		IngestStatus: "pending",
		AddedAt:      nowISO,
	}
	proj.Videos = append(proj.Videos, vid)
	proj.PendingEvents = append(proj.PendingEvents, "new_video_added:"+videoID)
	proj.ChatLog = append(proj.ChatLog, ChatMessage{
		ID:        newShortID("msg"),
		Role:      "system",
		Text:      fmt.Sprintf("Added YouTube video %q (%s). Ready to ingest or analyze.", title, canonURL),
		Timestamp: nowISO,
		EventTag:  "new_video_added",
	})
	saved, err := m.SaveProject(proj)
	return saved, vid, err
}

// RemoveVideo removes a video (and optionally leaves/removes its clips) from a project.
func (m *Manager) RemoveVideo(cfg Config, projectID, videoID string, removeClips bool) (Project, error) {
	proj, err := m.findLocalProject(cfg.LocalDir, projectID)
	if err != nil {
		return Project{}, err
	}
	kept := proj.Videos[:0]
	for _, v := range proj.Videos {
		if v.ID != videoID {
			kept = append(kept, v)
		}
	}
	proj.Videos = kept
	if removeClips {
		kc := proj.Clips[:0]
		for _, c := range proj.Clips {
			if c.VideoID != videoID {
				kc = append(kc, c)
			}
		}
		proj.Clips = kc
	}
	return m.SaveProject(proj)
}

// UpsertClip adds or updates a clip in a project cleanly, keeping captions pure (zero emojis in dialogue).
func (m *Manager) UpsertClip(cfg Config, projectID string, clip ClipItem) (Project, ClipItem, error) {
	proj, err := m.findLocalProject(cfg.LocalDir, projectID)
	if err != nil {
		return Project{}, ClipItem{}, err
	}
	nowISO := m.now().UTC().Format(time.RFC3339)
	if strings.TrimSpace(clip.ID) == "" {
		clip.ID = newShortID("clip")
		clip.CreatedAt = nowISO
	}
	if strings.TrimSpace(clip.Title) == "" {
		clip.Title = fmt.Sprintf("Clip %s-%s", FormatTimestamp(clip.StartSec), FormatTimestamp(clip.EndSec))
	}
	if clip.StartSec < 0 {
		clip.StartSec = 0
	}
	if clip.EndSec <= clip.StartSec {
		clip.EndSec = clip.StartSec + 10
	}
	if clip.Status == "" {
		clip.Status = ClipCandidate
	}
	if clip.CaptionStatus == "" {
		clip.CaptionStatus = CaptionNone
	}
	if clip.Verification == "" {
		clip.Verification = VerdictUnverified
	}
	if clip.Source == "" {
		clip.Source = "manual"
	}
	if len(clip.Lines) > 0 {
		clip.Lines = SanitizeCaptionLines(clip.Lines)
	}
	clip.UpdatedAt = nowISO

	idx := -1
	for i := range proj.Clips {
		if proj.Clips[i].ID == clip.ID {
			idx = i
			break
		}
	}
	if idx >= 0 {
		if clip.CreatedAt == "" {
			clip.CreatedAt = proj.Clips[idx].CreatedAt
		}
		if clip.Order == 0 {
			clip.Order = proj.Clips[idx].Order
		}
		if clip.CaptionFileName == "" {
			clip.CaptionFileName = proj.Clips[idx].CaptionFileName
		}
		proj.Clips[idx] = clip
	} else {
		clip.Order = len(proj.Clips) + 1
		proj.Clips = append(proj.Clips, clip)
	}
	if len(clip.Lines) > 0 {
		if err := m.writeClipMarkdown(&proj, &clip); err != nil {
			return Project{}, ClipItem{}, err
		}
		for i := range proj.Clips {
			if proj.Clips[i].ID == clip.ID {
				proj.Clips[i].CaptionFileName = clip.CaptionFileName
				break
			}
		}
	}
	saved, err := m.SaveProject(proj)
	return saved, clip, err
}

// RemoveClip removes a clip record from session.json (moves any local caption/video files only when trashFiles is true).
func (m *Manager) RemoveClip(cfg Config, projectID, clipID string, trashFiles bool) (Project, error) {
	proj, err := m.findLocalProject(cfg.LocalDir, projectID)
	if err != nil {
		return Project{}, err
	}
	var removed *ClipItem
	kept := make([]ClipItem, 0, len(proj.Clips))
	for _, c := range proj.Clips {
		if c.ID == clipID {
			cc := c
			removed = &cc
			continue
		}
		kept = append(kept, c)
	}
	if removed == nil {
		return proj, fmt.Errorf("clip %q not found", clipID)
	}
	for i := range kept {
		kept[i].Order = i + 1
	}
	proj.Clips = kept

	if trashFiles && proj.LocalDir != "" {
		if removed.CaptionFileName != "" {
			_ = m.trashLocal(filepath.Join(proj.LocalDir, captionsDirName, removed.CaptionFileName))
		}
		if removed.VideoFileName != "" {
			_ = m.trashLocal(filepath.Join(proj.LocalDir, videosDirName, removed.VideoFileName))
		}
		if removed.SRTFileName != "" {
			_ = m.trashLocal(filepath.Join(proj.LocalDir, videosDirName, removed.SRTFileName))
		}
	}
	return m.SaveProject(proj)
}

// MarkClipDownloaded records a completed MP4 filename on a project clip and refreshes preview URLs.
func (m *Manager) MarkClipDownloaded(cfg Config, projectID, clipID, fileName string) (Project, error) {
	proj, err := m.findLocalProject(cfg.LocalDir, projectID)
	if err != nil {
		return Project{}, err
	}
	for i := range proj.Clips {
		if proj.Clips[i].ID == clipID {
			proj.Clips[i].VideoFileName = fileName
			proj.Clips[i].Status = ClipDownloaded
			proj.Clips[i].UpdatedAt = m.now().UTC().Format(time.RFC3339)
			return m.SaveProject(proj)
		}
	}
	return proj, fmt.Errorf("clip %q not found", clipID)
}

// ReorderClips updates storyboard ordering across a project's clips.
func (m *Manager) ReorderClips(cfg Config, projectID string, orderedIDs []string) (Project, error) {
	proj, err := m.findLocalProject(cfg.LocalDir, projectID)
	if err != nil {
		return Project{}, err
	}
	byID := make(map[string]ClipItem, len(proj.Clips))
	for _, c := range proj.Clips {
		byID[c.ID] = c
	}
	reordered := make([]ClipItem, 0, len(proj.Clips))
	used := map[string]bool{}
	for _, id := range orderedIDs {
		if c, ok := byID[id]; ok && !used[id] {
			used[id] = true
			c.Order = len(reordered) + 1
			reordered = append(reordered, c)
		}
	}
	for _, c := range proj.Clips {
		if !used[c.ID] {
			c.Order = len(reordered) + 1
			reordered = append(reordered, c)
		}
	}
	proj.Clips = reordered
	return m.SaveProject(proj)
}

// SaveClipCaptions sanitizes pure dialogue lines, writes captions/<slug>.md, and optionally exports videos/<stem>.srt.
func (m *Manager) SaveClipCaptions(cfg Config, projectID, clipID string, lines []CaptionLine, status CaptionStatus, writeSRT bool) (Project, ClipItem, error) {
	proj, err := m.findLocalProject(cfg.LocalDir, projectID)
	if err != nil {
		return Project{}, ClipItem{}, err
	}
	idx := -1
	for i := range proj.Clips {
		if proj.Clips[i].ID == clipID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Project{}, ClipItem{}, fmt.Errorf("clip %q not found", clipID)
	}
	clip := &proj.Clips[idx]
	clip.Lines = SanitizeCaptionLines(lines)
	if status != "" {
		clip.CaptionStatus = status
	} else if clip.CaptionStatus == CaptionNone {
		clip.CaptionStatus = CaptionReady
	}
	clip.UpdatedAt = m.now().UTC().Format(time.RFC3339)

	if err := m.writeClipMarkdown(&proj, clip); err != nil {
		return Project{}, ClipItem{}, err
	}
	if writeSRT && len(clip.Lines) > 0 {
		if err := m.writeClipSRT(&proj, clip); err != nil {
			return Project{}, ClipItem{}, err
		}
	}
	saved, err := m.SaveProject(proj)
	return saved, *clip, err
}

// SetCaptionStatus updates a clip's review/usage state ("none" | "whisper" | "ready" | "used") and refreshes captions/*.md.
func (m *Manager) SetCaptionStatus(cfg Config, projectID, clipID string, status CaptionStatus) (Project, error) {
	proj, err := m.findLocalProject(cfg.LocalDir, projectID)
	if err != nil {
		return Project{}, err
	}
	for i := range proj.Clips {
		if proj.Clips[i].ID == clipID {
			proj.Clips[i].CaptionStatus = status
			proj.Clips[i].UpdatedAt = m.now().UTC().Format(time.RFC3339)
			if len(proj.Clips[i].Lines) > 0 || proj.Clips[i].CaptionFileName != "" {
				_ = m.writeClipMarkdown(&proj, &proj.Clips[i])
			}
			return m.SaveProject(proj)
		}
	}
	return Project{}, fmt.Errorf("clip %q not found", clipID)
}

// RenameSpeakerGlobal renames oldName -> newName across one clip (or all clips when clipID == "") and updates captions/*.md.
func (m *Manager) RenameSpeakerGlobal(cfg Config, projectID, clipID, oldName, newName string) (Project, error) {
	from := strings.TrimSpace(oldName)
	to := strings.TrimSpace(newName)
	if from == "" || to == "" {
		return Project{}, errors.New("speaker names cannot be empty")
	}
	proj, err := m.findLocalProject(cfg.LocalDir, projectID)
	if err != nil {
		return Project{}, err
	}
	if proj.SpeakerAliases == nil {
		proj.SpeakerAliases = map[string]string{}
	}
	if clipID == "" {
		proj.SpeakerAliases[from] = to
	}
	for i := range proj.Clips {
		if clipID != "" && proj.Clips[i].ID != clipID {
			continue
		}
		if proj.Clips[i].SpeakerAliases == nil {
			proj.Clips[i].SpeakerAliases = map[string]string{}
		}
		proj.Clips[i].SpeakerAliases[from] = to
		changed := false
		for j := range proj.Clips[i].Lines {
			if strings.EqualFold(proj.Clips[i].Lines[j].Speaker, from) {
				proj.Clips[i].Lines[j].Speaker = to
				changed = true
			}
		}
		if changed {
			proj.Clips[i].UpdatedAt = m.now().UTC().Format(time.RFC3339)
			if err := m.writeClipMarkdown(&proj, &proj.Clips[i]); err != nil {
				return Project{}, err
			}
		}
	}
	return m.SaveProject(proj)
}

// AppendChatMessage records a chat turn inside session.json (portable history across restarts and machines).
func (m *Manager) AppendChatMessage(cfg Config, projectID, role, text, eventTag string) (Project, error) {
	proj, err := m.findLocalProject(cfg.LocalDir, projectID)
	if err != nil {
		return Project{}, err
	}
	proj.ChatLog = append(proj.ChatLog, ChatMessage{
		ID:        newShortID("msg"),
		Role:      strings.TrimSpace(role),
		Text:      strings.TrimSpace(text),
		Timestamp: m.now().UTC().Format(time.RFC3339),
		EventTag:  strings.TrimSpace(eventTag),
	})
	return m.SaveProject(proj)
}

// BuildProjectContextDigest returns a dense text digest for seeding/restoring AI context on any machine.
func BuildProjectContextDigest(proj Project) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("Project: %s (ID: %s)\n", proj.Title, proj.ID))
	if proj.Goal != "" {
		b.WriteString("Goal: " + proj.Goal + "\n")
	}
	if len(proj.PendingEvents) > 0 {
		b.WriteString("Pending events since last AI turn: " + strings.Join(proj.PendingEvents, ", ") + "\n")
	}
	b.WriteString(fmt.Sprintf("Videos (%d):\n", len(proj.Videos)))
	for _, v := range proj.Videos {
		b.WriteString(fmt.Sprintf("- [%s] %s (%s) status=%s transcript=%v comments=%d\n",
			v.ID, v.Title, v.URL, v.IngestStatus, v.HasTranscript, v.CommentsCount))
	}
	b.WriteString(fmt.Sprintf("Clips (%d):\n", len(proj.Clips)))
	for _, c := range proj.Clips {
		b.WriteString(fmt.Sprintf("- [%s] %s (video=%s %s-%s) status=%s caption=%s verification=%s lines=%d\n",
			c.ID, c.Title, c.VideoID, FormatTimestamp(c.StartSec), FormatTimestamp(c.EndSec),
			c.Status, c.CaptionStatus, c.Verification, len(c.Lines)))
	}
	if len(proj.SpeakerAliases) > 0 {
		pairs := make([]string, 0, len(proj.SpeakerAliases))
		for k, v := range proj.SpeakerAliases {
			pairs = append(pairs, k+"="+v)
		}
		sort.Strings(pairs)
		b.WriteString("Speaker aliases: " + strings.Join(pairs, ", ") + "\n")
	}
	if len(proj.ContentIdeas) > 0 {
		b.WriteString("Comment ideas: " + strings.Join(proj.ContentIdeas, " | ") + "\n")
	}
	if len(proj.ChatLog) > 0 {
		start := 0
		if len(proj.ChatLog) > 10 {
			start = len(proj.ChatLog) - 10
		}
		b.WriteString("Recent conversation:\n")
		for _, msg := range proj.ChatLog[start:] {
			txt := msg.Text
			if len(txt) > 220 {
				txt = txt[:220] + "..."
			}
			b.WriteString(fmt.Sprintf("  %s: %s\n", msg.Role, txt))
		}
	}
	return b.String()
}

// ScanLocal lists local Clips Studio projects without contacting Google Drive.
func (m *Manager) ScanLocal(cfg Config) ScanState {
	return m.scan(context.Background(), nil, cfg, false)
}

// ScanWithDrive merges local projects with mapped Google Drive folders (ignoring cache/).
func (m *Manager) ScanWithDrive(ctx context.Context, cli drive.Client, cfg Config) ScanState {
	return m.scan(ctx, cli, cfg, cli != nil && strings.TrimSpace(cfg.DriveFolderID) != "")
}

func (m *Manager) scan(ctx context.Context, cli drive.Client, cfg Config, includeDrive bool) ScanState {
	localRoot := strings.TrimSpace(cfg.LocalDir)
	state := ScanState{
		LocalDir:        localRoot,
		DriveFolderID:   strings.TrimSpace(cfg.DriveFolderID),
		DriveFolderName: strings.TrimSpace(cfg.DriveFolderName),
		DriveConnected:  includeDrive,
		Projects:        []ProjectSummary{},
	}
	m.mu.Lock()
	state.LastSyncedAt = m.ledger.LastSyncedAt
	entriesCopy := make(map[string]LedgerEntry, len(m.ledger.Entries))
	for k, v := range m.ledger.Entries {
		entriesCopy[k] = v
	}
	m.mu.Unlock()

	localMap := map[string]Project{}
	if localRoot != "" {
		if entries, err := os.ReadDir(localRoot); err == nil {
			for _, ent := range entries {
				if !ent.IsDir() || strings.HasPrefix(ent.Name(), ".") {
					continue
				}
				pDir := filepath.Join(localRoot, ent.Name())
				proj, err := readSession(pDir)
				if err != nil {
					continue
				}
				proj.FolderName = ent.Name()
				proj.LocalDir = pDir
				proj.HasLocal = true
				localMap[strings.ToLower(ent.Name())] = proj
			}
		}
	}

	driveFolders := map[string]drive.Item{}
	if includeDrive {
		if items, err := cli.ListSubfolders(ctx, state.DriveFolderID); err != nil {
			state.Error = err.Error()
		} else {
			for _, it := range items {
				if strings.HasPrefix(it.Name, ".") {
					continue
				}
				driveFolders[strings.ToLower(it.Name)] = it
			}
		}
	}

	keySet := map[string]bool{}
	for k := range localMap {
		keySet[k] = true
	}
	for k := range driveFolders {
		keySet[k] = true
	}
	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		lp, hasL := localMap[k]
		df, hasD := driveFolders[k]
		sum := ProjectSummary{
			HasLocal: hasL,
			HasDrive: hasD,
		}
		if hasL {
			sum.ID = lp.ID
			sum.FolderName = lp.FolderName
			sum.LocalDir = lp.LocalDir
			sum.Title = lp.Title
			sum.Goal = lp.Goal
			sum.CreatedAt = lp.CreatedAt
			sum.UpdatedAt = lp.UpdatedAt
			sum.VideoCount = len(lp.Videos)
			sum.ClipCount = len(lp.Clips)
			for _, c := range lp.Clips {
				if c.Status == ClipDownloaded || c.VideoFileName != "" {
					sum.DownloadedCnt++
				}
				if c.CaptionStatus == CaptionReady || c.CaptionStatus == CaptionWhisper {
					sum.ReadyCapCount++
				}
				if c.CaptionStatus == CaptionUsed {
					sum.UsedCapCount++
				}
				sum.Clips = append(sum.Clips, ClipRef{
					ID:            c.ID,
					VideoID:       c.VideoID,
					Title:         c.Title,
					StartSec:      c.StartSec,
					EndSec:        c.EndSec,
					Status:        c.Status,
					CaptionStatus: c.CaptionStatus,
					LineCount:     len(c.Lines),
				})
			}
		} else {
			sum.ID = df.Name
			sum.FolderName = df.Name
			sum.Title = df.Name
			sum.UpdatedAt = df.ModifiedTime
		}
		if hasD {
			sum.DriveFolderID = df.ID
			sum.DriveURL = drive.FolderURL(df.ID)
		}
		switch {
		case hasL && !hasD:
			sum.SyncStatus = SyncLocalOnly
			state.OutOfSyncCount++
		case !hasL && hasD:
			sum.SyncStatus = SyncDriveOnly
			state.OutOfSyncCount++
		default:
			sum.SyncStatus = SyncSynced
			if ent, ok := entriesCopy[sync2way.PinKey(state.DriveFolderID, k+"/"+sessionFilename)]; ok && hasL {
				if st, sErr := os.Stat(filepath.Join(lp.LocalDir, sessionFilename)); sErr == nil && st.Size() != ent.LocalSizeBytes {
					sum.SyncStatus = SyncModified
					state.OutOfSyncCount++
				}
			}
		}
		state.Projects = append(state.Projects, sum)
	}
	state.TotalProjects = len(state.Projects)
	sort.Slice(state.Projects, func(i, j int) bool {
		if state.Projects[i].UpdatedAt != state.Projects[j].UpdatedAt {
			return state.Projects[i].UpdatedAt > state.Projects[j].UpdatedAt
		}
		return state.Projects[i].FolderName > state.Projects[j].FolderName
	})
	return state
}

// PushProject uploads session.json, videos/*, and captions/* to Drive, STRICTLY skipping cache/.
func (m *Manager) PushProject(ctx context.Context, cli drive.Client, cfg Config, idOrFolder string) ActionResult {
	res := ActionResult{Action: "push"}
	if cli == nil || strings.TrimSpace(cfg.DriveFolderID) == "" {
		res.Failed = 1
		res.Message = "Google Drive Clips Projects folder not connected"
		res.State = m.ScanLocal(cfg)
		return res
	}
	proj, err := m.findLocalProject(cfg.LocalDir, idOrFolder)
	if err != nil {
		res.Failed = 1
		res.Message = err.Error()
		res.State = m.ScanWithDrive(ctx, cli, cfg)
		return res
	}
	nowISO := m.now().UTC().Format(time.RFC3339)

	// Enumerate ONLY session.json, videos/, and captions/ — cache/ is strictly excluded.
	type uploadTarget struct {
		relDir    string
		name      string
		localPath string
		relKey    string
	}
	targets := []uploadTarget{
		{
			relDir:    proj.FolderName,
			name:      sessionFilename,
			localPath: filepath.Join(proj.LocalDir, sessionFilename),
			relKey:    strings.ToLower(proj.FolderName + "/" + sessionFilename),
		},
	}
	for _, sub := range []string{videosDirName, captionsDirName} {
		subPath := filepath.Join(proj.LocalDir, sub)
		entries, rErr := os.ReadDir(subPath)
		if rErr != nil {
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() || strings.HasPrefix(ent.Name(), ".") {
				continue
			}
			targets = append(targets, uploadTarget{
				relDir:    proj.FolderName + "/" + sub,
				name:      ent.Name(),
				localPath: filepath.Join(subPath, ent.Name()),
				relKey:    strings.ToLower(proj.FolderName + "/" + sub + "/" + ent.Name()),
			})
		}
	}

	folderCache := map[string]string{}
	childCache := map[string]map[string]drive.Item{}
	for _, t := range targets {
		parentID, ok := folderCache[t.relDir]
		if !ok {
			fid, fErr := sync2way.EnsureNestedDriveFolder(ctx, cli, cfg.DriveFolderID, t.relDir)
			if fErr != nil {
				res.Failed++
				res.Details = append(res.Details, t.relDir+": "+fErr.Error())
				continue
			}
			parentID = fid
			folderCache[t.relDir] = fid
			existing := map[string]drive.Item{}
			if chs, lErr := cli.ListChildren(ctx, fid); lErr == nil {
				for _, ch := range chs {
					existing[strings.ToLower(ch.Name)] = ch
				}
			}
			childCache[fid] = existing
		}
		ex := childCache[parentID][strings.ToLower(t.name)]
		mt := mime.TypeByExtension(filepath.Ext(t.name))
		if mt == "" {
			mt = sync2way.DetectMimeType(t.name)
		}
		st, sErr := os.Stat(t.localPath)
		if sErr != nil {
			res.Failed++
			res.Details = append(res.Details, t.name+": "+sErr.Error())
			continue
		}
		up, uErr := sync2way.UploadOrReplaceLocalFile(ctx, cli, parentID, t.name, mt, t.localPath, ex.ID, ex.ID != "", nil)
		if uErr != nil {
			res.Failed++
			res.Details = append(res.Details, t.name+": "+uErr.Error())
			continue
		}
		m.recordSyncedFile(cfg.DriveFolderID, t.relKey, up.ID, st.Size(), up.SizeBytes, up.ModifiedTime, nowISO)
		res.Succeeded++
	}
	m.markLastSynced(nowISO)
	res.State = m.ScanWithDrive(ctx, cli, cfg)
	if res.Failed > 0 {
		res.Message = fmt.Sprintf("Pushed %d file(s) with %d error(s)", res.Succeeded, res.Failed)
	} else {
		res.Message = fmt.Sprintf("Pushed %d file(s) for %q (cache/ excluded)", res.Succeeded, proj.Title)
	}
	return res
}

// PullProject downloads session.json, videos/*, and captions/* from Drive (always ignoring cache/).
func (m *Manager) PullProject(ctx context.Context, cli drive.Client, cfg Config, folderName string) ActionResult {
	res := ActionResult{Action: "pull"}
	if cli == nil || strings.TrimSpace(cfg.DriveFolderID) == "" || strings.TrimSpace(cfg.LocalDir) == "" {
		res.Failed = 1
		res.Message = "Configure both local Clips Projects folder and Drive folder first"
		res.State = m.ScanLocal(cfg)
		return res
	}
	folders, err := cli.ListSubfolders(ctx, cfg.DriveFolderID)
	if err != nil {
		res.Failed = 1
		res.Message = err.Error()
		res.State = m.ScanWithDrive(ctx, cli, cfg)
		return res
	}
	var target drive.Item
	for _, f := range folders {
		if strings.EqualFold(f.Name, folderName) {
			target = f
			break
		}
	}
	if target.ID == "" {
		res.Failed = 1
		res.Message = fmt.Sprintf("Drive project folder %q not found", folderName)
		res.State = m.ScanWithDrive(ctx, cli, cfg)
		return res
	}
	localProjDir := filepath.Join(cfg.LocalDir, target.Name)
	for _, sub := range []string{videosDirName, captionsDirName, cacheDirName} {
		if err := os.MkdirAll(filepath.Join(localProjDir, sub), 0o755); err != nil {
			res.Failed++
			res.Details = append(res.Details, err.Error())
		}
	}
	nowISO := m.now().UTC().Format(time.RFC3339)

	topChildren, err := cli.ListChildren(ctx, target.ID)
	if err != nil {
		res.Failed = 1
		res.Message = err.Error()
		res.State = m.ScanWithDrive(ctx, cli, cfg)
		return res
	}
	for _, ch := range topChildren {
		if ch.MimeType == drive.FolderMimeType {
			// Strictly ignore cache/ even if someone created one manually on Drive.
			if strings.EqualFold(ch.Name, cacheDirName) {
				res.Skipped++
				continue
			}
			if !strings.EqualFold(ch.Name, videosDirName) && !strings.EqualFold(ch.Name, captionsDirName) {
				continue
			}
			subLocal := filepath.Join(localProjDir, ch.Name)
			subItems, sErr := cli.ListChildren(ctx, ch.ID)
			if sErr != nil {
				res.Failed++
				res.Details = append(res.Details, ch.Name+": "+sErr.Error())
				continue
			}
			for _, sf := range subItems {
				if sf.MimeType == drive.FolderMimeType || strings.HasPrefix(sf.Name, ".") {
					continue
				}
				dest := filepath.Join(subLocal, sf.Name)
				if err := downloadToFile(ctx, cli, sf.ID, dest); err != nil {
					res.Failed++
					res.Details = append(res.Details, sf.Name+": "+err.Error())
					continue
				}
				if st, sErr := os.Stat(dest); sErr == nil {
					m.recordSyncedFile(cfg.DriveFolderID, strings.ToLower(target.Name+"/"+ch.Name+"/"+sf.Name), sf.ID, st.Size(), sf.SizeBytes, sf.ModifiedTime, nowISO)
				}
				res.Succeeded++
			}
			continue
		}
		if strings.EqualFold(ch.Name, sessionFilename) {
			dest := filepath.Join(localProjDir, sessionFilename)
			if err := downloadToFile(ctx, cli, ch.ID, dest); err != nil {
				res.Failed++
				res.Details = append(res.Details, ch.Name+": "+err.Error())
				continue
			}
			if st, sErr := os.Stat(dest); sErr == nil {
				m.recordSyncedFile(cfg.DriveFolderID, strings.ToLower(target.Name+"/"+sessionFilename), ch.ID, st.Size(), ch.SizeBytes, ch.ModifiedTime, nowISO)
			}
			res.Succeeded++
		}
	}
	m.markLastSynced(nowISO)
	res.State = m.ScanWithDrive(ctx, cli, cfg)
	res.Message = fmt.Sprintf("Pulled %d file(s) for %q", res.Succeeded, target.Name)
	return res
}

// DeleteProject moves a project folder recoverably to Recycle Bin and/or Google Drive Trash.
func (m *Manager) DeleteProject(ctx context.Context, cli drive.Client, cfg Config, idOrFolder string, target TrashTarget) ActionResult {
	res := ActionResult{Action: "delete"}
	proj, lErr := m.findLocalProject(cfg.LocalDir, idOrFolder)
	folderName := idOrFolder
	if lErr == nil {
		folderName = proj.FolderName
	}
	if (target == TrashLocal || target == TrashBoth) && lErr == nil && proj.LocalDir != "" {
		if err := m.trashLocal(proj.LocalDir); err != nil && !errors.Is(err, os.ErrNotExist) {
			res.Failed++
			res.Details = append(res.Details, "local: "+err.Error())
		} else {
			res.Succeeded++
		}
	}
	if (target == TrashDrive || target == TrashBoth) && cli != nil && strings.TrimSpace(cfg.DriveFolderID) != "" {
		if folders, err := cli.ListSubfolders(ctx, cfg.DriveFolderID); err == nil {
			for _, f := range folders {
				if strings.EqualFold(f.Name, folderName) {
					if tErr := cli.TrashFile(ctx, f.ID); tErr != nil {
						res.Failed++
						res.Details = append(res.Details, "drive: "+tErr.Error())
					} else {
						res.Succeeded++
					}
					break
				}
			}
		}
	}
	res.State = m.ScanWithDrive(ctx, cli, cfg)
	if res.Failed > 0 {
		res.Message = "Deleted with warnings: " + strings.Join(res.Details, "; ")
	} else {
		res.Message = fmt.Sprintf("Moved project %q to Trash", folderName)
	}
	return res
}

func (m *Manager) writeSession(proj Project) error {
	if err := os.MkdirAll(proj.LocalDir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(proj, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteAtomic(filepath.Join(proj.LocalDir, sessionFilename), append(raw, '\n'))
}

func (m *Manager) writeClipMarkdown(proj *Project, clip *ClipItem) error {
	capDir := filepath.Join(proj.LocalDir, captionsDirName)
	if err := os.MkdirAll(capDir, 0o755); err != nil {
		return err
	}
	if strings.TrimSpace(clip.CaptionFileName) == "" {
		clip.CaptionFileName = fmt.Sprintf("%02d_%s.md", max(clip.Order, 1), slugify(clip.Title, 42))
	}
	md := FormatClipMarkdown(proj, clip)
	return store.WriteAtomic(filepath.Join(capDir, clip.CaptionFileName), []byte(md))
}

func (m *Manager) writeClipSRT(proj *Project, clip *ClipItem) error {
	vidDir := filepath.Join(proj.LocalDir, videosDirName)
	if err := os.MkdirAll(vidDir, 0o755); err != nil {
		return err
	}
	if strings.TrimSpace(clip.SRTFileName) == "" {
		stem := strings.TrimSuffix(clip.VideoFileName, filepath.Ext(clip.VideoFileName))
		if stem == "" {
			stem = fmt.Sprintf("%02d_%s", max(clip.Order, 1), slugify(clip.Title, 42))
		}
		clip.SRTFileName = stem + ".srt"
	}
	return store.WriteAtomic(filepath.Join(vidDir, clip.SRTFileName), []byte(FormatSRT(clip.Lines, true)))
}

func (m *Manager) attachPreviewURLs(proj *Project) {
	if m.media == nil || proj.LocalDir == "" {
		return
	}
	for i := range proj.Clips {
		c := &proj.Clips[i]
		if c.VideoFileName == "" {
			c.VideoPreviewURL = ""
			continue
		}
		full := filepath.Join(proj.LocalDir, videosDirName, c.VideoFileName)
		if st, err := os.Stat(full); err == nil && !st.IsDir() {
			c.VideoPreviewURL = m.media.RegisterSafe("clips", proj.ID+"|"+c.ID+"|"+strconv.FormatInt(st.ModTime().Unix(), 10), full)
		} else {
			c.VideoPreviewURL = ""
		}
	}
}

func (m *Manager) findLocalProject(localRoot, idOrFolder string) (Project, error) {
	cleanRoot := strings.TrimSpace(localRoot)
	target := strings.TrimSpace(idOrFolder)
	if cleanRoot == "" {
		return Project{}, errors.New("configure a Clips Projects local folder first")
	}
	if target == "" {
		return Project{}, errors.New("project ID cannot be empty")
	}
	direct := filepath.Join(cleanRoot, target)
	if p, err := readSession(direct); err == nil {
		p.FolderName = filepath.Base(direct)
		p.LocalDir = direct
		p.HasLocal = true
		return p, nil
	}
	entries, err := os.ReadDir(cleanRoot)
	if err != nil {
		return Project{}, fmt.Errorf("read Clips Projects folder: %w", err)
	}
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		pDir := filepath.Join(cleanRoot, ent.Name())
		p, rErr := readSession(pDir)
		if rErr != nil {
			continue
		}
		if strings.EqualFold(p.ID, target) || strings.EqualFold(ent.Name(), target) {
			p.FolderName = ent.Name()
			p.LocalDir = pDir
			p.HasLocal = true
			return p, nil
		}
	}
	return Project{}, fmt.Errorf("project %q not found", target)
}

func readSession(projectDir string) (Project, error) {
	raw, err := os.ReadFile(filepath.Join(projectDir, sessionFilename))
	if err != nil {
		return Project{}, err
	}
	var p Project
	if err := json.Unmarshal(raw, &p); err != nil {
		return Project{}, err
	}
	if p.SpeakerAliases == nil {
		p.SpeakerAliases = map[string]string{}
	}
	return p, nil
}

func downloadToFile(ctx context.Context, cli drive.Client, fileID, destPath string) error {
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	tmp := destPath + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if err := cli.DownloadFile(ctx, fileID, f); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, destPath)
}

func (m *Manager) recordSyncedFile(driveRootID, relKey, driveFileID string, localSize, driveSize int64, modTime, syncedAt string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ledger.Entries == nil {
		m.ledger.Entries = map[string]LedgerEntry{}
	}
	m.ledger.Entries[sync2way.PinKey(driveRootID, relKey)] = LedgerEntry{
		LocalSizeBytes: localSize,
		DriveSizeBytes: driveSize,
		DriveFileID:    driveFileID,
		ModifiedTime:   modTime,
		SyncedAt:       syncedAt,
	}
}

func (m *Manager) markLastSynced(nowISO string) {
	m.mu.Lock()
	m.ledger.LastSyncedAt = nowISO
	_ = m.saveLedgerLocked()
	m.mu.Unlock()
}

func (m *Manager) saveLedgerLocked() error {
	raw, err := json.MarshalIndent(m.ledger, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteAtomic(m.ledgerPath, append(raw, '\n'))
}

func slugify(s string, maxLen int) string {
	low := strings.ToLower(strings.TrimSpace(s))
	slug := strings.Trim(slugNonAlnum.ReplaceAllString(low, "-"), "-")
	if slug == "" {
		slug = "clip"
	}
	if maxLen > 0 && len(slug) > maxLen {
		slug = strings.Trim(slug[:maxLen], "-")
	}
	return slug
}

func newShortID(prefix string) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return prefix + "-" + hex.EncodeToString(b)
}
