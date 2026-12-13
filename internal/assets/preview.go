package assets

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"short-flow/internal/cache"
	"short-flow/internal/drive"
	"short-flow/internal/sync2way"
	"strings"
)

// PreparePreview prepares inline preview content (text, zip entries, or loopback Range stream URL)
// for any local or Drive-only asset cleanly without touching the user's Assets folder on disk.
func (m *Manager) PreparePreview(
	ctx context.Context,
	cli drive.Client,
	cfg Config,
	itemKey string,
) (PreviewData, error) {
	live := m.ScanWithDrive(ctx, cli, cfg)
	_, item, ok := findAssetInState(live, itemKey)
	if !ok {
		return PreviewData{}, fmt.Errorf("asset %q no longer exists", itemKey)
	}

	preview := PreviewData{
		Key:         item.Key,
		FileName:    item.FileName,
		PreviewKind: item.PreviewKind,
		MimeType:    item.MimeType,
		DriveURL:    item.DriveURL,
		SizeBytes:   item.SizeBytes,
	}
	if item.IsGoogleDoc {
		return preview, nil
	}

	if item.PreviewKind == "text" {
		if item.LocalExists && item.LocalPath != "" {
			txt, err := sync2way.ReadLocalTextPreview(item.LocalPath, 64*1024)
			if err != nil {
				return PreviewData{}, err
			}
			preview.Text = txt
			preview.LocalPath = item.LocalPath
			return preview, nil
		}
		if item.DriveExists && item.DriveFileID != "" {
			txt, err := sync2way.ReadRemoteTextPreview(ctx, cli, item.DriveFileID, 64*1024)
			if err != nil {
				return PreviewData{}, err
			}
			preview.Text = txt
			return preview, nil
		}
	}

	localPath, err := m.resolvePreviewLocalPath(ctx, cli, item)
	if err != nil {
		return PreviewData{}, err
	}
	preview.LocalPath = localPath

	if item.PreviewKind == "zip" {
		entries, zErr := listZipEntries(localPath, 200)
		if zErr == nil {
			preview.ZipEntries = entries
		}
		return preview, nil
	}

	if m.media != nil && (item.PreviewKind == "image" || item.PreviewKind == "video" || item.PreviewKind == "audio" || item.PreviewKind == "font" || item.PreviewKind == "pdf") {
		mediaKey := "assets/" + strings.TrimLeft(item.Key, "/")
		if item.DriveFileID != "" {
			mediaKey = fmt.Sprintf("assets/%s/%s", item.DriveFileID, item.FileName)
		}
		preview.URL = m.media.Register(mediaKey, localPath)
	}
	return preview, nil
}

func (m *Manager) resolvePreviewLocalPath(ctx context.Context, cli drive.Client, item AssetItem) (string, error) {
	if item.LocalExists && item.LocalPath != "" {
		return item.LocalPath, nil
	}
	if !item.DriveExists || item.DriveFileID == "" {
		return "", fmt.Errorf("%s has no local or Drive copy", item.FileName)
	}
	if cli == nil {
		return "", errors.New("Google Drive client is not connected")
	}
	if m.cache == nil {
		return "", errors.New("preview cache manager unavailable")
	}
	spec := cache.Spec{
		Stage:        "assets_preview",
		ShortID:      item.DriveFileID,
		FileName:     filepath.Base(item.FileName),
		DriveFileID:  item.DriveFileID,
		ModifiedTime: item.ModifiedAt,
		SizeBytes:    item.DriveSizeBytes,
	}
	cachedPath, _, err := m.cache.EnsureCached(
		ctx,
		spec,
		func(dlCtx context.Context, fileID string, w io.Writer) error {
			return cli.DownloadFile(dlCtx, fileID, w)
		},
		nil,
	)
	if err != nil {
		return "", fmt.Errorf("cache remote preview for %s: %w", item.FileName, err)
	}
	return cachedPath, nil
}

func listZipEntries(zipPath string, maxCount int) ([]string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	out := make([]string, 0, min(maxCount, len(zr.File)))
	for i, f := range zr.File {
		if i >= maxCount {
			out = append(out, fmt.Sprintf("... and %d more item(s)", len(zr.File)-maxCount))
			break
		}
		if f.FileInfo().IsDir() {
			continue
		}
		out = append(out, fmt.Sprintf("%s (%s)", f.Name, sync2way.FormatBytesShort(int64(f.UncompressedSize64))))
	}
	return out, nil
}
