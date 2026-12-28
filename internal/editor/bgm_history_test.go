package editor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestBGMHistoryUpsertAndRemove(t *testing.T) {
	projDir := t.TempDir()
	dl := "https://incompetech.com/music/royalty-free/mp3-royaltyfree/Sneaky%20Snitch.mp3"

	list, err := UpsertBGMHistory(projDir, []BGMHistoryItem{
		{Title: "Sneaky Snitch", Artist: "Kevin MacLeod", Source: "incompetech", DownloadURL: dl},
		{Title: "Sneaky Snitch", Artist: "Kevin MacLeod", Source: "incompetech", DownloadURL: dl}, // duplicate
	})
	if err != nil {
		t.Fatalf("UpsertBGMHistory: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected deduplicated 1 item, got %d", len(list))
	}

	after, err := RemoveBGMHistoryItem(projDir, list[0].ID)
	if err != nil {
		t.Fatalf("RemoveBGMHistoryItem: %v", err)
	}
	if len(after) != 0 {
		t.Fatalf("expected 0 items after remove, got %d", len(after))
	}
}

func TestBGMHistoryInPlacePromotionAndReadDedup(t *testing.T) {
	projDir := t.TempDir()
	dl := "https://incompetech.com/music/royalty-free/mp3-royaltyfree/Sneaky%20Snitch.mp3"

	list, err := UpsertBGMHistory(projDir, []BGMHistoryItem{
		{
			Title:           "Sneaky Snitch",
			Artist:          "Kevin MacLeod",
			Source:          "incompetech",
			DownloadURL:     dl,
			Reason:          "Playful tension",
			AttributionText: "Music: Kevin MacLeod",
		},
	})
	if err != nil || len(list) != 1 {
		t.Fatalf("initial upsert failed: len=%d err=%v", len(list), err)
	}

	// Downloading track promotes catalog entry in place without creating a second entry
	promoted, err := UpsertBGMHistory(projDir, []BGMHistoryItem{
		{
			Title:     "Sneaky Snitch — Kevin MacLeod",
			Artist:    "Kevin MacLeod",
			Source:    "local",
			AssetPath: filepath.Join(projDir, "bgm", "sneaky_snitch.mp3"),
		},
	})
	if err != nil {
		t.Fatalf("promotion upsert failed: %v", err)
	}
	if len(promoted) != 1 {
		t.Fatalf("expected 1 promoted item, got %d: %+v", len(promoted), promoted)
	}
	if promoted[0].Source != "local" || promoted[0].AssetPath == "" || promoted[0].Reason != "Playful tension" || promoted[0].DownloadURL != dl {
		t.Fatalf("expected in-place promotion preserving metadata, got %+v", promoted[0])
	}

	// Legacy duplicate pairs on disk are deduplicated by LoadBGMHistory
	legacy := []BGMHistoryItem{
		{ID: "1", Title: "Monkeys Spinning Monkeys", Source: "incompetech", DownloadURL: "https://example.com/msm.mp3", Reason: "Silly vibe"},
		{ID: "2", Title: "Monkeys Spinning Monkeys", Source: "local", AssetPath: filepath.Join(projDir, "bgm", "msm.mp3")},
	}
	raw, _ := json.Marshal(legacy)
	if err := os.WriteFile(filepath.Join(projDir, "bgm_history.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadBGMHistory(projDir)
	if err != nil {
		t.Fatalf("LoadBGMHistory: %v", err)
	}
	if len(loaded) != 1 || loaded[0].Source != "local" || loaded[0].Reason != "Silly vibe" {
		t.Fatalf("expected LoadBGMHistory to dedup legacy pair, got %+v", loaded)
	}
}
