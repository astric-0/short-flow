package editor

import (
	"context"
	"os"
	"path/filepath"
	"short-flow/internal/clips"
	"testing"
)

func TestScanAssetVaultExclusionsAndCaching(t *testing.T) {
	assetsDir := t.TempDir()
	cacheDir := t.TempDir()

	// Should be excluded
	for _, sub := range []string{"drafts", "Wallpaper", "Finished_Thumbnails_Reference", "Stream_Packages", "Mascot"} {
		d := filepath.Join(assetsDir, sub)
		_ = os.MkdirAll(d, 0o755)
		_ = os.WriteFile(filepath.Join(d, "skip.gif"), []byte("gif"), 0o644)
	}

	// Should be included
	memesDir := filepath.Join(assetsDir, "Memes")
	sfxDir := filepath.Join(assetsDir, "SFX")
	bgmDir := filepath.Join(assetsDir, "BGM")
	_ = os.MkdirAll(memesDir, 0o755)
	_ = os.MkdirAll(sfxDir, 0o755)
	_ = os.MkdirAll(bgmDir, 0o755)
	gifPath := filepath.Join(memesDir, "shock.gif")
	pngPath := filepath.Join(memesDir, "react.png")
	sfxPath := filepath.Join(sfxDir, "boom.mp3")
	bgmPath := filepath.Join(bgmDir, "lofi_chill.mp3")
	_ = os.WriteFile(gifPath, []byte("GIF89a-dummy"), 0o644)
	_ = os.WriteFile(pngPath, []byte("PNG-dummy"), 0o644)
	_ = os.WriteFile(sfxPath, []byte("MP3-dummy"), 0o644)
	_ = os.WriteFile(bgmPath, []byte("MP3-bgm"), 0o644)

	// Image outside allowed image folders should be skipped
	miscDir := filepath.Join(assetsDir, "Random")
	_ = os.MkdirAll(miscDir, 0o755)
	_ = os.WriteFile(filepath.Join(miscDir, "ignore.png"), []byte("PNG"), 0o644)

	items, err := ScanAssetVault(context.Background(), assetsDir, cacheDir, clips.ToolPaths{}, false)
	if err != nil {
		t.Fatalf("ScanAssetVault: %v", err)
	}
	if len(items) != 4 {
		t.Fatalf("expected 4 vault items (shock.gif, react.png, boom.mp3, lofi_chill.mp3), got %d: %+v", len(items), items)
	}
	for _, it := range items {
		if it.RelPath == "BGM/lofi_chill.mp3" && it.Kind != "bgm" {
			t.Fatalf("expected BGM/lofi_chill.mp3 classified as bgm, got %q", it.Kind)
		}
		if it.RelPath == "SFX/boom.mp3" && it.Kind != "sfx" {
			t.Fatalf("expected SFX/boom.mp3 classified as sfx, got %q", it.Kind)
		}
	}

	// Persist semantic annotation and verify cache hit preserves it on re-scan
	if err := UpsertVaultSemantics(cacheDir, "Memes/shock.gif", "Shocked cat face", "fail", []string{"cat"}, 0.4, "overlay"); err != nil {
		t.Fatalf("UpsertVaultSemantics: %v", err)
	}
	items2, err := ScanAssetVault(context.Background(), assetsDir, cacheDir, clips.ToolPaths{}, false)
	if err != nil {
		t.Fatalf("ScanAssetVault cached: %v", err)
	}
	var found bool
	for _, it := range items2 {
		if it.RelPath == "Memes/shock.gif" {
			found = true
			if it.Meaning != "Shocked cat face" {
				t.Fatalf("expected cached Meaning preserved, got %+v", it)
			}
		}
	}
	if !found {
		t.Fatalf("shock.gif missing on second scan")
	}

	// Modify file size -> cache miss, semantics still preserved across refresh
	_ = os.WriteFile(gifPath, []byte("GIF89a-dummy-modified-longer"), 0o644)
	items3, err := ScanAssetVault(context.Background(), assetsDir, cacheDir, clips.ToolPaths{}, false)
	if err != nil {
		t.Fatalf("ScanAssetVault after size change: %v", err)
	}
	for _, it := range items3 {
		if it.RelPath == "Memes/shock.gif" && it.SizeBytes != int64(len("GIF89a-dummy-modified-longer")) {
			t.Fatalf("expected updated SizeBytes on cache miss, got %d", it.SizeBytes)
		}
	}
}
