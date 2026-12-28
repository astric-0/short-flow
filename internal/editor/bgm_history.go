package editor

import (
	"path/filepath"
	"strings"
	"time"
)

const bgmHistoryFile = "bgm_history.json"

// BGMHistoryItem persists a searched or AI-suggested BGM track in <projectDir>/bgm_history.json.
type BGMHistoryItem struct {
	ID              string    `json:"id"`
	Title           string    `json:"title"`
	Artist          string    `json:"artist,omitempty"`
	Source          string    `json:"source"` // "local" | "incompetech" | "youtube_audio_library"
	AssetPath       string    `json:"assetPath,omitempty"`
	PreviewURL      string    `json:"previewUrl,omitempty"`
	DownloadURL     string    `json:"downloadUrl,omitempty"`
	License         string    `json:"license,omitempty"`
	AttributionText string    `json:"attributionText,omitempty"`
	DurationSec     float64   `json:"durationSec,omitempty"`
	BPM             int       `json:"bpm,omitempty"`
	Mood            string    `json:"mood,omitempty"`
	Reason          string    `json:"reason,omitempty"`
	VolumeDB        float64   `json:"volumeDb,omitempty"`
	SearchQuery     string    `json:"searchQuery,omitempty"`
	AddedAt         time.Time `json:"addedAt"`
}

func bgmHistoryCanonicalTitleKey(title, artist, assetPath string) string {
	raw := strings.TrimSpace(title)
	if raw == "" && strings.TrimSpace(assetPath) != "" {
		base := filepath.Base(assetPath)
		raw = strings.TrimSuffix(base, filepath.Ext(base))
	}
	for _, sep := range []string{" — ", " - "} {
		if idx := strings.Index(raw, sep); idx > 0 {
			tail := strings.TrimSpace(raw[idx+len(sep):])
			if artist == "" || strings.Contains(strings.ToLower(tail), strings.ToLower(strings.TrimSpace(artist))) {
				raw = raw[:idx]
			}
		}
	}
	for _, ext := range []string{".mp3", ".wav", ".m4a", ".ogg"} {
		if strings.HasSuffix(strings.ToLower(raw), ext) {
			raw = raw[:len(raw)-len(ext)]
		}
	}
	return normalizeTrackKey(raw)
}

func bgmHistoryMatches(a, b BGMHistoryItem) bool {
	dlA, dlB := strings.TrimSpace(a.DownloadURL), strings.TrimSpace(b.DownloadURL)
	if dlA != "" && dlB != "" && strings.EqualFold(dlA, dlB) {
		return true
	}
	apA, apB := strings.TrimSpace(a.AssetPath), strings.TrimSpace(b.AssetPath)
	if apA != "" && apB != "" && NormalizeAssetKey(apA) == NormalizeAssetKey(apB) {
		return true
	}
	tkA := bgmHistoryCanonicalTitleKey(a.Title, a.Artist, a.AssetPath)
	tkB := bgmHistoryCanonicalTitleKey(b.Title, b.Artist, b.AssetPath)
	return tkA != "" && tkA == tkB
}

func mergeBGMHistoryItem(existing, incoming BGMHistoryItem) BGMHistoryItem {
	merged := existing
	if strings.TrimSpace(incoming.Title) != "" {
		merged.Title = incoming.Title
	}
	if strings.TrimSpace(incoming.Artist) != "" {
		merged.Artist = incoming.Artist
	}
	if strings.TrimSpace(incoming.AssetPath) != "" {
		merged.AssetPath = incoming.AssetPath
		merged.Source = "local"
		merged.PreviewURL = ""
	} else if strings.TrimSpace(incoming.Source) != "" && merged.AssetPath == "" {
		merged.Source = incoming.Source
	}
	if strings.TrimSpace(incoming.PreviewURL) != "" && merged.AssetPath == "" {
		merged.PreviewURL = incoming.PreviewURL
	}
	if strings.TrimSpace(incoming.DownloadURL) != "" {
		merged.DownloadURL = incoming.DownloadURL
	}
	if strings.TrimSpace(incoming.License) != "" {
		merged.License = incoming.License
	}
	if strings.TrimSpace(incoming.AttributionText) != "" {
		merged.AttributionText = incoming.AttributionText
	}
	if incoming.DurationSec > 0 {
		merged.DurationSec = incoming.DurationSec
	}
	if incoming.BPM > 0 {
		merged.BPM = incoming.BPM
	}
	if strings.TrimSpace(incoming.Mood) != "" {
		merged.Mood = incoming.Mood
	}
	if strings.TrimSpace(incoming.Reason) != "" && !strings.EqualFold(strings.TrimSpace(incoming.Reason), "Local Vault") {
		merged.Reason = incoming.Reason
	}
	if incoming.VolumeDB != 0 {
		merged.VolumeDB = incoming.VolumeDB
	}
	if strings.TrimSpace(incoming.SearchQuery) != "" {
		merged.SearchQuery = incoming.SearchQuery
	}
	if merged.ID == "" {
		merged.ID = incoming.ID
	}
	return merged
}

func dedupeBGMHistoryItems(items []BGMHistoryItem) ([]BGMHistoryItem, bool) {
	if len(items) <= 1 {
		return items, false
	}
	out := make([]BGMHistoryItem, 0, len(items))
	changed := false
	for _, it := range items {
		matched := false
		for i := range out {
			if bgmHistoryMatches(out[i], it) {
				out[i] = mergeBGMHistoryItem(out[i], it)
				matched = true
				changed = true
				break
			}
		}
		if !matched {
			out = append(out, it)
		}
	}
	return out, changed
}

// LoadBGMHistory reads <projectDir>/bgm_history.json, deduplicating legacy pairs on read.
func LoadBGMHistory(projectDir string) ([]BGMHistoryItem, error) {
	var items []BGMHistoryItem
	if err := readJSON(filepath.Join(projectDir, bgmHistoryFile), &items); err != nil {
		return []BGMHistoryItem{}, nil
	}
	if items == nil {
		return []BGMHistoryItem{}, nil
	}
	deduped, changed := dedupeBGMHistoryItems(items)
	if changed {
		_ = SaveBGMHistory(projectDir, deduped)
	}
	return deduped, nil
}

// SaveBGMHistory atomically writes <projectDir>/bgm_history.json.
func SaveBGMHistory(projectDir string, items []BGMHistoryItem) error {
	if items == nil {
		items = []BGMHistoryItem{}
	}
	return writeJSONAtomic(filepath.Join(projectDir, bgmHistoryFile), items)
}

// UpsertBGMHistory merges new tracks into <projectDir>/bgm_history.json without duplicates,
// promoting existing Incompetech entries in place when downloaded locally.
func UpsertBGMHistory(projectDir string, incoming []BGMHistoryItem) ([]BGMHistoryItem, error) {
	existing, _ := LoadBGMHistory(projectDir)
	now := time.Now().UTC()
	for _, item := range incoming {
		if strings.TrimSpace(item.Title) == "" && strings.TrimSpace(item.AssetPath) == "" {
			continue
		}
		if item.AddedAt.IsZero() {
			item.AddedAt = now
		}
		if item.VolumeDB == 0 {
			item.VolumeDB = -18
		}
		matchedIdx := -1
		for i := range existing {
			if bgmHistoryMatches(existing[i], item) {
				matchedIdx = i
				break
			}
		}
		if matchedIdx >= 0 {
			existing[matchedIdx] = mergeBGMHistoryItem(existing[matchedIdx], item)
		} else {
			if strings.TrimSpace(item.ID) == "" {
				tk := bgmHistoryCanonicalTitleKey(item.Title, item.Artist, item.AssetPath)
				if tk == "" {
					tk = normalizeTrackKey(item.Title)
				}
				item.ID = "bgmh-" + tk
			}
			existing = append(existing, item)
		}
	}
	return existing, SaveBGMHistory(projectDir, existing)
}

// RemoveBGMHistoryItem removes a track by ID from <projectDir>/bgm_history.json.
func RemoveBGMHistoryItem(projectDir, id string) ([]BGMHistoryItem, error) {
	existing, _ := LoadBGMHistory(projectDir)
	clean := strings.TrimSpace(id)
	out := make([]BGMHistoryItem, 0, len(existing))
	for _, it := range existing {
		if it.ID == clean {
			continue
		}
		out = append(out, it)
	}
	return out, SaveBGMHistory(projectDir, out)
}
