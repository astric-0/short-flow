package sync2way

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"short-flow/internal/drive"
	"strings"
)

// MediaRegistrar registers a local file with an HTTP Range streaming server.
type MediaRegistrar interface {
	Register(key, filePath string) string
}

// EnsureRemoteCachedFunc downloads/caches a Drive file cleanly and returns the local cached path.
type EnsureRemoteCachedFunc func(
	ctx context.Context,
	stage, fileID, fileName, modifiedAt string,
	sizeBytes int64,
	downloadFn func(context.Context, string, io.Writer) error,
) (string, error)

// CountPinMigration counts ledger entries and folder pins matching oldDriveFolderID.
func CountPinMigration(oldID string, entryRootIDs []string, pinKeys []string) (entryCount int, pinCount int) {
	trimmed := strings.TrimSpace(oldID)
	if trimmed == "" {
		return 0, 0
	}
	for _, r := range entryRootIDs {
		if r == trimmed {
			entryCount++
		}
	}
	prefix := trimmed + "::"
	for _, k := range pinKeys {
		if strings.HasPrefix(k, prefix) {
			pinCount++
		}
	}
	return entryCount, pinCount
}

// VerifySyncedPair verifies a local + Drive file pair matches cleanly (size, lock state, and byte equality for text)
// before freeing either side.
func VerifySyncedPair(
	ctx context.Context,
	cli drive.Client,
	localPath, fileName, driveFileID string,
	driveSizeBytes int64,
	localExists, driveExists, isText bool,
	checkBusy func(path string, st os.FileInfo) bool,
) (string, bool) {
	if driveFileID == "" || !localExists || !driveExists {
		return fmt.Sprintf("%s skipped: missing on local or Drive", fileName), false
	}
	st, err := os.Stat(localPath)
	if err != nil {
		return fmt.Sprintf("%s skipped: %v", fileName, err), false
	}
	if checkBusy != nil && checkBusy(localPath, st) {
		return fmt.Sprintf("%s skipped: actively locked by another app", fileName), false
	}
	if st.Size() != driveSizeBytes {
		return fmt.Sprintf("%s skipped: local size (%d) differs from Drive (%d)", fileName, st.Size(), driveSizeBytes), false
	}
	if isText {
		localRaw, rErr := os.ReadFile(localPath)
		if rErr != nil {
			return fmt.Sprintf("%s skipped: read local failed: %v", fileName, rErr), false
		}
		remoteRaw, dErr := cli.ReadFile(ctx, driveFileID)
		if dErr != nil {
			return fmt.Sprintf("%s skipped: verify Drive content failed: %v", fileName, dErr), false
		}
		if !bytes.Equal(localRaw, remoteRaw) {
			return fmt.Sprintf("%s skipped: text contents differ between local and Drive", fileName), false
		}
	}
	return "", true
}

// EnsureNestedDriveFolder ensures each nested segment under rootID and returns the leaf Drive folder ID.
func EnsureNestedDriveFolder(ctx context.Context, cli drive.Client, rootID, relDir string) (string, error) {
	clean := strings.Trim(strings.ReplaceAll(strings.TrimSpace(relDir), `\`, `/`), "/")
	if clean == "" || clean == "." {
		return rootID, nil
	}
	cur := rootID
	for _, seg := range strings.Split(clean, "/") {
		seg = strings.TrimSpace(seg)
		if seg == "" || seg == "." {
			continue
		}
		item, err := cli.EnsureFolder(ctx, cur, seg)
		if err != nil {
			return "", err
		}
		cur = item.ID
	}
	return cur, nil
}

// UploadOrReplaceLocalFile streams a local file cleanly to Drive (creating or replacing driveFileID).
func UploadOrReplaceLocalFile(
	ctx context.Context,
	cli drive.Client,
	parentID, fileName, mimeType, localPath, driveFileID string,
	replaceExisting bool,
	onProgress func(uploaded, total int64),
) (drive.Item, error) {
	f, err := os.Open(localPath)
	if err != nil {
		return drive.Item{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return drive.Item{}, err
	}
	if replaceExisting && driveFileID != "" {
		return cli.ReplaceFile(ctx, driveFileID, mimeType, f, st.Size(), onProgress)
	}
	return cli.UploadFile(ctx, parentID, fileName, mimeType, f, st.Size(), onProgress)
}

// PreviewRequest describes a local or Drive-backed file to render inside the inline preview drawer.
type PreviewRequest struct {
	Stage          string // "assets_preview" | "obs_preview"
	MediaPrefix    string // "assets" | "obs"
	Key            string
	FileName       string
	PreviewKind    string // "text" | "zip" | "video" | "image" | "audio" | "font" | "pdf" | "binary"
	MimeType       string
	LocalExists    bool
	LocalPath      string
	DriveExists    bool
	DriveFileID    string
	DriveSizeBytes int64
	DriveURL       string
	ModifiedAt     string
	SizeBytes      int64
	IsGoogleDoc    bool
}

// PreviewResult contains text content, archive entries, or loopback media URL ready for WebView2 playback.
type PreviewResult struct {
	Key         string   `json:"key"`
	FileName    string   `json:"fileName"`
	PreviewKind string   `json:"previewKind"`
	MimeType    string   `json:"mimeType"`
	URL         string   `json:"url,omitempty"`
	Text        string   `json:"text,omitempty"`
	ZipEntries  []string `json:"zipEntries,omitempty"`
	LocalPath   string   `json:"localPath,omitempty"`
	DriveURL    string   `json:"driveUrl,omitempty"`
	SizeBytes   int64    `json:"sizeBytes"`
}

// PreparePreview loads text content, lists zip entries, or caches remote media into the loopback Range HTTP server.
func PreparePreview(
	ctx context.Context,
	cli drive.Client,
	ensureCached EnsureRemoteCachedFunc,
	mediaSrv MediaRegistrar,
	req PreviewRequest,
) (PreviewResult, error) {
	out := PreviewResult{
		Key:         req.Key,
		FileName:    req.FileName,
		PreviewKind: req.PreviewKind,
		MimeType:    req.MimeType,
		DriveURL:    req.DriveURL,
		SizeBytes:   req.SizeBytes,
	}
	if req.IsGoogleDoc {
		return out, nil
	}

	if req.PreviewKind == "text" {
		if req.LocalExists && req.LocalPath != "" {
			txt, err := ReadLocalTextPreview(req.LocalPath, 64*1024)
			if err != nil {
				return PreviewResult{}, err
			}
			out.Text = txt
			out.LocalPath = req.LocalPath
			return out, nil
		}
		if req.DriveExists && req.DriveFileID != "" {
			txt, err := ReadRemoteTextPreview(ctx, cli, req.DriveFileID, 64*1024)
			if err != nil {
				return PreviewResult{}, err
			}
			out.Text = txt
			return out, nil
		}
	}

	localPath, err := ResolvePreviewLocalPath(ctx, cli, ensureCached, req)
	if err != nil {
		return PreviewResult{}, err
	}
	out.LocalPath = localPath

	if req.PreviewKind == "zip" {
		if entries, zErr := listZipEntries(localPath, 200); zErr == nil {
			out.ZipEntries = entries
		}
		return out, nil
	}

	if mediaSrv != nil && (req.PreviewKind == "image" || req.PreviewKind == "video" || req.PreviewKind == "audio" || req.PreviewKind == "font" || req.PreviewKind == "pdf") {
		prefix := strings.Trim(req.MediaPrefix, "/")
		if prefix == "" {
			prefix = "preview"
		}
		mediaKey := prefix + "/" + strings.TrimLeft(req.Key, "/")
		if req.DriveFileID != "" {
			mediaKey = fmt.Sprintf("%s/%s/%s", prefix, req.DriveFileID, req.FileName)
		}
		out.URL = mediaSrv.Register(mediaKey, localPath)
	}
	return out, nil
}

// ResolvePreviewLocalPath returns an existing local file path or caches a Drive-only file cleanly via ensureCached.
func ResolvePreviewLocalPath(
	ctx context.Context,
	cli drive.Client,
	ensureCached EnsureRemoteCachedFunc,
	req PreviewRequest,
) (string, error) {
	if req.LocalExists && req.LocalPath != "" {
		return req.LocalPath, nil
	}
	if !req.DriveExists || req.DriveFileID == "" {
		return "", fmt.Errorf("%s has no local or Drive copy", req.FileName)
	}
	if cli == nil {
		return "", errors.New("Google Drive client is not connected")
	}
	if ensureCached == nil {
		return "", errors.New("preview cache manager unavailable")
	}
	stage := strings.TrimSpace(req.Stage)
	if stage == "" {
		stage = "assets_preview"
	}
	cachedPath, err := ensureCached(
		ctx,
		stage,
		req.DriveFileID,
		filepath.Base(req.FileName),
		req.ModifiedAt,
		req.DriveSizeBytes,
		func(dlCtx context.Context, fileID string, w io.Writer) error {
			return cli.DownloadFile(dlCtx, fileID, w)
		},
	)
	if err != nil {
		return "", fmt.Errorf("cache remote preview for %s: %w", req.FileName, err)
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
		out = append(out, fmt.Sprintf("%s (%s)", f.Name, FormatBytesShort(int64(f.UncompressedSize64))))
	}
	return out, nil
}
