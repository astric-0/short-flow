package assets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"short-flow/internal/cache"
	"short-flow/internal/drive"
	"short-flow/internal/sync2way"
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
	var reg sync2way.MediaRegistrar
	if m.media != nil {
		reg = m.media
	}
	res, err := sync2way.PreparePreview(ctx, cli, func(c context.Context, stage, fileID, fileName, modifiedAt string, sizeBytes int64, dl func(context.Context, string, io.Writer) error) (string, error) {
		if m.cache == nil {
			return "", errors.New("preview cache manager unavailable")
		}
		p, _, err := m.cache.EnsureCached(c, cache.Spec{
			Stage: stage, ShortID: fileID, FileName: fileName, DriveFileID: fileID, ModifiedTime: modifiedAt, SizeBytes: sizeBytes,
		}, dl, nil)
		return p, err
	}, reg, sync2way.PreviewRequest{
		Stage:          "assets_preview",
		MediaPrefix:    "assets",
		Key:            item.Key,
		FileName:       item.FileName,
		PreviewKind:    item.PreviewKind,
		MimeType:       item.MimeType,
		LocalExists:    item.LocalExists,
		LocalPath:      item.LocalPath,
		DriveExists:    item.DriveExists,
		DriveFileID:    item.DriveFileID,
		DriveSizeBytes: item.DriveSizeBytes,
		DriveURL:       item.DriveURL,
		ModifiedAt:     item.ModifiedAt,
		SizeBytes:      item.SizeBytes,
		IsGoogleDoc:    item.IsGoogleDoc,
	})
	if err != nil {
		return PreviewData{}, err
	}
	return PreviewData{
		Key:         res.Key,
		FileName:    res.FileName,
		PreviewKind: res.PreviewKind,
		MimeType:    res.MimeType,
		URL:         res.URL,
		Text:        res.Text,
		ZipEntries:  res.ZipEntries,
		LocalPath:   res.LocalPath,
		DriveURL:    res.DriveURL,
		SizeBytes:   res.SizeBytes,
	}, nil
}
