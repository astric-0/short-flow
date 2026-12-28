package editor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	IncompetechPiecesURL    = "https://incompetech.com/music/royalty-free/pieces.json"
	IncompetechMP3Prefix    = "https://incompetech.com/music/royalty-free/mp3-royaltyfree/"
	incompetechCatalogFile  = "incompetech_catalog.json"
	incompetechIndexFile    = "incompetech_index.tsv"
	incompetechCatalogTTL   = 7 * 24 * time.Hour
	incompetechDefaultCreds = "Music: Kevin MacLeod (incompetech.com) | Licensed under Creative Commons: By Attribution 4.0 License"
)

// IncompetechIndexPath returns the path to the compact 1-line-per-track TSV index.
func IncompetechIndexPath(cacheDir string) string {
	return filepath.Join(cacheDir, incompetechIndexFile)
}

func writeIncompetechIndexTSV(cacheDir string, tracks []FreeArchiveTrack) {
	if strings.TrimSpace(cacheDir) == "" || len(tracks) == 0 {
		return
	}
	var b strings.Builder
	b.WriteString("Title\tFeel\tBPM\tDurationSec\tInstruments\n")
	cleanCol := func(s string) string {
		return strings.TrimSpace(strings.NewReplacer("\t", " ", "\r", " ", "\n", " ").Replace(s))
	}
	for _, tr := range tracks {
		fmt.Fprintf(&b, "%s\t%s\t%d\t%.0f\t%s\n",
			cleanCol(tr.Title), cleanCol(tr.Feel), tr.BPM, tr.DurationSec, cleanCol(tr.Instruments))
	}
	dst := IncompetechIndexPath(cacheDir)
	_ = os.MkdirAll(filepath.Dir(dst), 0o755)
	tmp := dst + ".tmp"
	if os.WriteFile(tmp, []byte(b.String()), 0o644) == nil {
		_ = os.Rename(tmp, dst)
	}
}

type FreeArchiveTrack struct {
	ID              string  `json:"id"`
	Title           string  `json:"title"`
	Artist          string  `json:"artist"`
	Filename        string  `json:"filename"`
	MP3URL          string  `json:"mp3Url"`
	Feel            string  `json:"feel,omitempty"`
	Genre           string  `json:"genre,omitempty"`
	Instruments     string  `json:"instruments,omitempty"`
	Description     string  `json:"description,omitempty"`
	BPM             int     `json:"bpm,omitempty"`
	DurationSec     float64 `json:"durationSec,omitempty"`
	License         string  `json:"license"`
	AttributionText string  `json:"attributionText"`
}

type incompetechCacheDoc struct {
	FetchedAt time.Time          `json:"fetchedAt"`
	Tracks    []FreeArchiveTrack `json:"tracks"`
}

// ValidateFreeArchiveURL enforces the strict Incompetech MP3 prefix and rejects path traversal.
func ValidateFreeArchiveURL(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, IncompetechMP3Prefix) {
		return fmt.Errorf("URL must start with %s", IncompetechMP3Prefix)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	if u.Scheme != "https" || !strings.EqualFold(u.Host, "incompetech.com") {
		return errors.New("invalid host or scheme")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return errors.New("unexpected query or fragment")
	}
	if strings.Contains(u.Path, "..") || strings.Contains(trimmed, "..") {
		return errors.New("path traversal not allowed")
	}
	rest := strings.TrimPrefix(trimmed, IncompetechMP3Prefix)
	if rest == "" || strings.ContainsAny(rest, `/\`) {
		return errors.New("invalid MP3 filename")
	}
	return nil
}

func parseHMSDuration(raw string) float64 {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 3 {
		return 0
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	s, err3 := strconv.ParseFloat(parts[2], 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0
	}
	return float64(h*3600+m*60) + s
}

// ParseIncompetechPiecesJSON parses incompetech.com/music/royalty-free/pieces.json into FreeArchiveTrack items.
func ParseIncompetechPiecesJSON(raw []byte) ([]FreeArchiveTrack, error) {
	var rows []struct {
		Title       string `json:"title"`
		Filename    string `json:"filename"`
		Length      string `json:"length"`
		Instruments string `json:"instruments"`
		Genre       string `json:"genre"`
		BPM         string `json:"bpm"`
		Description string `json:"description"`
		Feel        string `json:"feel"`
		ISRC        string `json:"isrc"`
		URL         string `json:"url"`
		Credit      string `json:"credit"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("parse pieces.json: %w", err)
	}
	out := make([]FreeArchiveTrack, 0, len(rows))
	for _, r := range rows {
		title := strings.TrimSpace(r.Title)
		fn := strings.TrimSpace(r.Filename)
		if title == "" || fn == "" {
			continue
		}
		mp3URL := strings.TrimSpace(r.URL)
		if mp3URL == "" {
			mp3URL = IncompetechMP3Prefix + url.PathEscape(fn)
		}
		if ValidateFreeArchiveURL(mp3URL) != nil {
			continue
		}
		bpm, _ := strconv.Atoi(strings.TrimSpace(r.BPM))
		id := strings.TrimSpace(r.ISRC)
		if id == "" {
			id = slugify(title)
		}
		credit := strings.TrimSpace(r.Credit)
		if credit == "" {
			credit = fmt.Sprintf("%q Kevin MacLeod (incompetech.com)\nLicensed under Creative Commons: By Attribution 4.0 License\nhttp://creativecommons.org/licenses/by/4.0/", title)
		}
		out = append(out, FreeArchiveTrack{
			ID:              id,
			Title:           title,
			Artist:          "Kevin MacLeod",
			Filename:        fn,
			MP3URL:          mp3URL,
			Feel:            strings.TrimSpace(r.Feel),
			Genre:           strings.TrimSpace(r.Genre),
			Instruments:     strings.TrimSpace(r.Instruments),
			Description:     strings.TrimSpace(r.Description),
			BPM:             bpm,
			DurationSec:     parseHMSDuration(r.Length),
			License:         "CC BY 4.0",
			AttributionText: credit,
		})
	}
	return out, nil
}

// LoadOrFetchIncompetechCatalog returns cached Incompetech tracks (7-day TTL),
// fetching pieces.json when stale/missing and falling back gracefully to stale cache if offline.
func LoadOrFetchIncompetechCatalog(ctx context.Context, cacheDir string, client *http.Client) ([]FreeArchiveTrack, error) {
	cachePath := filepath.Join(cacheDir, incompetechCatalogFile)
	var cached incompetechCacheDoc
	hasCached := readJSON(cachePath, &cached) == nil && len(cached.Tracks) > 0
	if hasCached && time.Since(cached.FetchedAt) < incompetechCatalogTTL {
		if _, err := os.Stat(IncompetechIndexPath(cacheDir)); err != nil {
			writeIncompetechIndexTSV(cacheDir, cached.Tracks)
		}
		return cached.Tracks, nil
	}

	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, IncompetechPiecesURL, nil)
	if err != nil {
		if hasCached {
			return cached.Tracks, nil
		}
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		if hasCached {
			return cached.Tracks, nil
		}
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if hasCached {
			return cached.Tracks, nil
		}
		return nil, fmt.Errorf("fetch pieces.json: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		if hasCached {
			return cached.Tracks, nil
		}
		return nil, err
	}
	tracks, err := ParseIncompetechPiecesJSON(body)
	if err != nil {
		if hasCached {
			return cached.Tracks, nil
		}
		return nil, err
	}
	if strings.TrimSpace(cacheDir) != "" {
		_ = writeJSONAtomic(cachePath, incompetechCacheDoc{
			FetchedAt: time.Now().UTC(),
			Tracks:    tracks,
		})
		writeIncompetechIndexTSV(cacheDir, tracks)
	}
	return tracks, nil
}

func normalizeTrackKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// MatchFreeArchiveTrack matches a track by normalized title (and optional artist).
func MatchFreeArchiveTrack(tracks []FreeArchiveTrack, title, artist string) (*FreeArchiveTrack, bool) {
	wantTitle := normalizeTrackKey(title)
	if wantTitle == "" {
		return nil, false
	}
	wantArtist := normalizeTrackKey(artist)
	if wantArtist != "" && !strings.Contains(wantArtist, "kevin") && !strings.Contains(wantArtist, "macleod") {
		// Still allow exact title match if artist wasn't Kevin MacLeod? Keep exact title match when artist empty or Kevin MacLeod.
		wantArtist = ""
	}
	for i := range tracks {
		if normalizeTrackKey(tracks[i].Title) == wantTitle {
			cp := tracks[i]
			return &cp, true
		}
	}
	return nil, false
}

// SearchFreeArchiveBGM filters catalog tracks by query and mood/feel keywords.
func SearchFreeArchiveBGM(tracks []FreeArchiveTrack, query, mood string, limit int) []FreeArchiveTrack {
	if limit <= 0 {
		limit = 25
	}
	q := strings.ToLower(strings.TrimSpace(query))
	m := strings.ToLower(strings.TrimSpace(mood))
	var out []FreeArchiveTrack
	for _, t := range tracks {
		hay := strings.ToLower(t.Title + " " + t.Feel + " " + t.Instruments + " " + t.Description)
		if q != "" && !strings.Contains(hay, q) {
			continue
		}
		if m != "" && !strings.Contains(hay, m) {
			continue
		}
		out = append(out, t)
		if len(out) >= limit {
			break
		}
	}
	return out
}

// FormatFreeArchiveDigest builds a compact prompt list of verified Incompetech tracks tailored to vibe.
func FormatFreeArchiveDigest(tracks []FreeArchiveTrack, vibe string, limit int) string {
	if len(tracks) == 0 {
		return ""
	}
	if limit <= 0 {
		limit = 25
	}
	var keywords []string
	switch strings.ToLower(strings.TrimSpace(vibe)) {
	case "gaming_fail":
		keywords = []string{"quirky", "comedy", "humorous", "sneaky", "bouncy", "awkward"}
	case "hype_clutch":
		keywords = []string{"action", "driving", "epic", "intense", "energetic", "aggressive"}
	case "chat_roast", "storytime":
		keywords = []string{"relaxed", "groovy", "chill", "quirky", "light", "calming"}
	default:
		keywords = []string{"groovy", "quirky", "action", "relaxed", "uplifting"}
	}

	seen := make(map[string]bool)
	var picked []FreeArchiveTrack
	for _, kw := range keywords {
		for _, t := range tracks {
			if seen[t.ID] {
				continue
			}
			if strings.Contains(strings.ToLower(t.Feel+" "+t.Description), kw) {
				seen[t.ID] = true
				picked = append(picked, t)
				if len(picked) >= limit {
					break
				}
			}
		}
		if len(picked) >= limit {
			break
		}
	}
	for _, t := range tracks {
		if len(picked) >= limit {
			break
		}
		if !seen[t.ID] {
			seen[t.ID] = true
			picked = append(picked, t)
		}
	}

	var b strings.Builder
	for _, t := range picked {
		fmt.Fprintf(&b, "- [incompetech] %q by %s | feel=%s | bpm=%d | dur=%.0fs | url=`%s`\n",
			t.Title, t.Artist, t.Feel, t.BPM, t.DurationSec, t.MP3URL)
	}
	return b.String()
}

// DownloadedFreeArchivePath returns the deterministic local vault path for a downloaded Incompetech MP3.
func DownloadedFreeArchivePath(assetsLocalDir, trackURL, title string) string {
	cleanAssets := strings.TrimSpace(assetsLocalDir)
	if cleanAssets == "" {
		return ""
	}
	nameSlug := slugify(title)
	if nameSlug == "" || nameSlug == "untitled" {
		base := strings.TrimSuffix(filepath.Base(strings.TrimPrefix(trackURL, IncompetechMP3Prefix)), ".mp3")
		if decoded, err := url.PathUnescape(base); err == nil {
			nameSlug = slugify(decoded)
		} else {
			nameSlug = slugify(base)
		}
	}
	return filepath.Join(cleanAssets, "BGM", nameSlug+".mp3")
}

// DownloadFreeArchiveMP3 atomically downloads a validated Incompetech MP3 into <assetsLocalDir>/BGM/<slug>.mp3.
func DownloadFreeArchiveMP3(
	ctx context.Context,
	client *http.Client,
	trackURL, assetsLocalDir, title string,
) (string, error) {
	if err := ValidateFreeArchiveURL(trackURL); err != nil {
		return "", err
	}
	destPath := DownloadedFreeArchivePath(assetsLocalDir, trackURL, title)
	if destPath == "" {
		return "", errors.New("Assets local folder is not configured in Settings")
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return "", err
	}
	if info, err := os.Stat(destPath); err == nil && !info.IsDir() && info.Size() > 1024 {
		return destPath, nil
	}

	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, trackURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download MP3 failed: HTTP %d", resp.StatusCode)
	}
	partPath := destPath + ".part"
	out, err := os.Create(partPath)
	if err != nil {
		return "", err
	}
	_, copyErr := io.Copy(out, resp.Body)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(partPath)
		return "", copyErr
	}
	if closeErr != nil {
		_ = os.Remove(partPath)
		return "", closeErr
	}
	if err := os.Rename(partPath, destPath); err != nil {
		_ = os.Remove(partPath)
		return "", err
	}
	return destPath, nil
}
