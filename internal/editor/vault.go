package editor

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"short-flow/internal/clips"
	"sort"
	"strings"
	"time"
)

const vaultFileName = "editor_asset_vault.json"

type VaultAsset struct {
	RelPath             string   `json:"relPath"`
	LocalPath           string   `json:"localPath"`
	Category            string   `json:"category"`
	Kind                string   `json:"kind"` // "gif" | "video" | "image" | "sfx"
	SizeBytes           int64    `json:"sizeBytes"`
	ModTimeUnix         int64    `json:"modTimeUnix"`
	DurationSec         float64  `json:"durationSec,omitempty"`
	Width               int      `json:"width,omitempty"`
	Height              int      `json:"height,omitempty"`
	HasAudio            bool     `json:"hasAudio,omitempty"`
	HasAlpha            bool     `json:"hasAlpha,omitempty"`
	HasTransparentBG    bool     `json:"hasTransparentBg,omitempty"`
	CutoutPath          string   `json:"cutoutPath,omitempty"`
	ThumbPath           string   `json:"thumbPath,omitempty"`
	Meaning             string   `json:"meaning,omitempty"`
	BestUsedWhen        string   `json:"bestUsedWhen,omitempty"`
	Tags                []string `json:"tags,omitempty"`
	PeakOffsetSec       float64  `json:"peakOffsetSec,omitempty"`
	RecommendedDelivery string   `json:"recommendedDelivery,omitempty"`
}

type vaultStoreDoc struct {
	UpdatedAt time.Time    `json:"updatedAt"`
	Items     []VaultAsset `json:"items"`
}

var excludedVaultDirs = map[string]bool{
	"drafts":                        true,
	"wallpaper":                     true,
	"finished_thumbnails_reference": true,
	"stream_packages":               true,
	"mascot":                        true,
}

var allowedImageVaultDirs = map[string]bool{
	"memes":     true,
	"gifs":      true,
	"sfx":       true,
	"overlays":  true,
	"reactions": true,
}

func VaultJSONPath(cacheDir string) string {
	return filepath.Join(cacheDir, vaultFileName)
}

func VaultThumbsDir(cacheDir string) string {
	return filepath.Join(cacheDir, "vault_thumbs")
}

func LoadAssetVault(cacheDir string) []VaultAsset {
	var doc vaultStoreDoc
	if err := readJSON(VaultJSONPath(cacheDir), &doc); err != nil {
		return nil
	}
	return doc.Items
}

func isExcludedVaultRel(relSlash string) bool {
	parts := strings.Split(strings.ToLower(relSlash), "/")
	for _, seg := range parts[:maxInt(0, len(parts)-1)] {
		if excludedVaultDirs[seg] || strings.HasPrefix(seg, ".") {
			return true
		}
	}
	return false
}

func isImageVaultFolder(relSlash string) bool {
	parts := strings.Split(strings.ToLower(relSlash), "/")
	for _, seg := range parts[:maxInt(0, len(parts)-1)] {
		if allowedImageVaultDirs[seg] {
			return true
		}
	}
	return false
}

var bgmVaultDirs = map[string]bool{
	"bgm":    true,
	"music":  true,
	"tracks": true,
}

func isBGMVaultFolder(relSlash string) bool {
	parts := strings.Split(strings.ToLower(relSlash), "/")
	for _, seg := range parts[:maxInt(0, len(parts)-1)] {
		if bgmVaultDirs[seg] {
			return true
		}
	}
	return false
}

func classifyVaultExt(ext, relSlash string) (kind string, ok bool) {
	switch strings.ToLower(ext) {
	case ".gif":
		return "gif", true
	case ".mp3", ".wav", ".ogg", ".m4a":
		if isBGMVaultFolder(relSlash) {
			return "bgm", true
		}
		return "sfx", true
	case ".mp4", ".webm":
		return "video", true
	case ".png", ".jpg", ".jpeg", ".webp":
		if isImageVaultFolder(relSlash) {
			return "image", true
		}
		return "", false
	default:
		return "", false
	}
}

// ScanAssetVault indexes editor-usable memes, GIFs, overlays, and SFX from assetsLocalDir
// into <cacheDir>/editor_asset_vault.json, reusing cached semantics and generating 2x2 strips.
func ScanAssetVault(
	ctx context.Context,
	assetsLocalDir, cacheDir string,
	tools clips.ToolPaths,
	force bool,
) ([]VaultAsset, error) {
	cleanRoot := strings.TrimSpace(assetsLocalDir)
	if cleanRoot == "" {
		return nil, nil
	}
	if st, err := os.Stat(cleanRoot); err != nil || !st.IsDir() {
		return nil, nil
	}
	if tools.FFmpeg == "" && tools.FFprobe == "" {
		tools = clips.DetectMediaTools(nil)
	}

	existing := LoadAssetVault(cacheDir)
	byRel := make(map[string]VaultAsset, len(existing))
	for _, it := range existing {
		byRel[strings.ToLower(filepath.ToSlash(it.RelPath))] = it
	}

	var out []VaultAsset
	err := filepath.WalkDir(cleanRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		rel, rErr := filepath.Rel(cleanRoot, path)
		if rErr != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if d.IsDir() {
			if relSlash != "." && isExcludedVaultRel(relSlash+"/x") {
				return filepath.SkipDir
			}
			return nil
		}
		if isExcludedVaultRel(relSlash) {
			return nil
		}
		kind, ok := classifyVaultExt(filepath.Ext(d.Name()), relSlash)
		if !ok {
			return nil
		}
		info, iErr := d.Info()
		if iErr != nil || info.Size() == 0 {
			return nil
		}
		key := strings.ToLower(relSlash)
		if !force {
			if cached, hit := byRel[key]; hit &&
				cached.SizeBytes == info.Size() &&
				cached.ModTimeUnix == info.ModTime().Unix() {
				if cached.ThumbPath == "" {
					cached.LocalPath = path
					out = append(out, cached)
					return nil
				}
				if ts, tErr := os.Stat(cached.ThumbPath); tErr == nil && ts.Size() > 0 {
					cached.LocalPath = path
					out = append(out, cached)
					return nil
				}
			}
		}

		cat := "root"
		if idx := strings.Index(relSlash, "/"); idx > 0 {
			cat = relSlash[:idx]
		}
		item := VaultAsset{
			RelPath:     relSlash,
			LocalPath:   path,
			Category:    cat,
			Kind:        kind,
			SizeBytes:   info.Size(),
			ModTimeUnix: info.ModTime().Unix(),
		}
		// Preserve any existing semantic annotations across file refreshes.
		if prev, had := byRel[key]; had {
			item.Meaning = prev.Meaning
			item.BestUsedWhen = prev.BestUsedWhen
			item.Tags = prev.Tags
			item.PeakOffsetSec = prev.PeakOffsetSec
			item.RecommendedDelivery = prev.RecommendedDelivery
		}

		if tools.FFprobe != "" {
			if meta, pErr := ProbeClipMeta(ctx, tools, path); pErr == nil {
				item.DurationSec = meta.DurationSec
				item.Width = meta.Width
				item.Height = meta.Height
				item.HasAudio = meta.HasAudio
			}
		}
		if (item.Kind == "sfx" || item.Kind == "bgm") && (item.DurationSec > 15.0 || isBGMVaultFolder(relSlash)) {
			item.Kind = "bgm"
		} else if item.Kind == "bgm" && item.DurationSec > 0 && item.DurationSec <= 15.0 && !isBGMVaultFolder(relSlash) {
			item.Kind = "sfx"
		}
		// Skip long full-length videos (> 25s) so vault stays focused on short meme/overlay clips.
		if kind == "video" && item.DurationSec > 25.0 {
			return nil
		}
		if kind == "video" && strings.EqualFold(filepath.Ext(d.Name()), ".webm") {
			item.HasAlpha = true
		}

		if tools.FFmpeg != "" && (kind == "gif" || kind == "video") {
			if thumb, tErr := buildVaultStripThumb(ctx, tools.FFmpeg, path, cacheDir, relSlash); tErr == nil {
				item.ThumbPath = thumb
			}
		}
		out = append(out, item)
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(out, func(i, j int) bool { return out[i].RelPath < out[j].RelPath })
	if strings.TrimSpace(cacheDir) != "" {
		_ = writeJSONAtomic(VaultJSONPath(cacheDir), vaultStoreDoc{
			UpdatedAt: time.Now().UTC(),
			Items:     out,
		})
	}
	return out, nil
}

func buildVaultStripThumb(ctx context.Context, ffmpegBin, srcPath, cacheDir, relSlash string) (string, error) {
	if strings.TrimSpace(cacheDir) == "" {
		return "", fmt.Errorf("cacheDir empty")
	}
	sum := sha1.Sum([]byte(strings.ToLower(relSlash)))
	name := hex.EncodeToString(sum[:6]) + ".jpg"
	outDir := VaultThumbsDir(cacheDir)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", err
	}
	outPath := filepath.Join(outDir, name)
	cmd := exec.CommandContext(ctx, ffmpegBin,
		"-y", "-i", filepath.Clean(srcPath),
		"-frames:v", "1",
		"-vf", "fps=2,scale=240:-1,tile=2x2",
		"-q:v", "5",
		outPath,
	)
	applyHideWindow(cmd)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("vault thumb: %s", strings.TrimSpace(errBuf.String()))
	}
	return outPath, nil
}

// UpsertVaultSemantics updates semantic metadata on a cached VaultAsset in editor_asset_vault.json.
func UpsertVaultSemantics(
	cacheDir, relOrPath, meaning, bestUsedWhen string,
	tags []string,
	peakOffsetSec float64,
	recommendedDelivery string,
) error {
	if strings.TrimSpace(cacheDir) == "" {
		return nil
	}
	var doc vaultStoreDoc
	if err := readJSON(VaultJSONPath(cacheDir), &doc); err != nil {
		return nil
	}
	targetKey := NormalizeAssetKey(relOrPath)
	updated := false
	for i := range doc.Items {
		it := &doc.Items[i]
		if NormalizeAssetKey(it.RelPath) == targetKey || NormalizeAssetKey(it.LocalPath) == targetKey {
			if strings.TrimSpace(meaning) != "" {
				it.Meaning = strings.TrimSpace(meaning)
			}
			if strings.TrimSpace(bestUsedWhen) != "" {
				it.BestUsedWhen = strings.TrimSpace(bestUsedWhen)
			}
			if len(tags) > 0 {
				it.Tags = tags
			}
			if peakOffsetSec > 0 {
				it.PeakOffsetSec = peakOffsetSec
			}
			if strings.TrimSpace(recommendedDelivery) != "" {
				it.RecommendedDelivery = strings.TrimSpace(recommendedDelivery)
			}
			updated = true
			break
		}
	}
	if !updated {
		return nil
	}
	doc.UpdatedAt = time.Now().UTC()
	return writeJSONAtomic(VaultJSONPath(cacheDir), doc)
}

// FormatVaultDigest formats up to maxItems compact lines for buildEditorDirectorPrompt.
func FormatVaultDigest(items []VaultAsset, maxItems int) string {
	if len(items) == 0 {
		return ""
	}
	if maxItems <= 0 {
		maxItems = 50
	}
	if len(items) > maxItems {
		items = items[:maxItems]
	}
	var b strings.Builder
	for _, it := range items {
		fmt.Fprintf(&b, "- [%s] `%s` (path=`%s`", it.Kind, it.RelPath, it.LocalPath)
		if it.DurationSec > 0 {
			fmt.Fprintf(&b, ", %.1fs", it.DurationSec)
		}
		if it.HasAudio {
			b.WriteString(", audio")
		}
		b.WriteByte(')')
		if it.Meaning != "" {
			fmt.Fprintf(&b, " — %s", it.Meaning)
		} else if it.ThumbPath != "" {
			fmt.Fprintf(&b, " — (unlabeled; inspect thumb `%s`)", it.ThumbPath)
		}
		if it.BestUsedWhen != "" {
			fmt.Fprintf(&b, " [use: %s]", it.BestUsedWhen)
		}
		b.WriteByte('\n')
	}
	return b.String()
}
