package sync2way

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"short-flow/internal/drive"
	"short-flow/internal/store"
	"strings"
	"time"
)

// ValidateFilename sanitizes and validates a file or folder segment against Windows naming rules.
// If preserveMissingExt is true and rawNew lacks an extension while oldName has one, oldName's extension is kept.
func ValidateFilename(oldName, rawNew string, preserveMissingExt bool) (string, error) {
	clean := strings.TrimSpace(rawNew)
	if clean == "" {
		return "", errors.New("name cannot be empty")
	}
	if strings.ContainsAny(clean, `<>:"/\|?*`) || strings.Contains(clean, "..") {
		return "", errors.New(`name contains invalid characters (< > : " / \ | ? *)`)
	}
	if strings.HasSuffix(clean, ".") || strings.HasSuffix(clean, " ") {
		return "", errors.New("name cannot end with a space or dot")
	}
	if preserveMissingExt {
		oldExt := filepath.Ext(oldName)
		if filepath.Ext(clean) == "" && oldExt != "" {
			clean += oldExt
		}
	}
	stem := strings.ToUpper(strings.TrimSuffix(clean, filepath.Ext(clean)))
	if isReservedWindowsName(stem) {
		return "", fmt.Errorf("%q is a reserved Windows device name", stem)
	}
	return clean, nil
}

// ValidateCategoryRelPath normalizes and validates a nested relative folder path such as "SFX/Whooshes".
func ValidateCategoryRelPath(raw string) (string, error) {
	normalized := strings.ReplaceAll(strings.TrimSpace(raw), `\`, `/`)
	normalized = strings.Trim(normalized, "/")
	if normalized == "" {
		return "", errors.New("category folder path cannot be empty")
	}
	parts := strings.Split(normalized, "/")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		seg := strings.TrimSpace(part)
		if seg == "" || seg == "." || seg == ".." {
			return "", errors.New("invalid category path segment")
		}
		validSeg, err := ValidateFilename("", seg, false)
		if err != nil {
			return "", err
		}
		out = append(out, validSeg)
	}
	return strings.Join(out, "/"), nil
}

func isReservedWindowsName(upperStem string) bool {
	switch upperStem {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return true
	default:
		return false
	}
}

// PinKey formats a storage key scoping folder pin rules to a Drive destination folder.
func PinKey(driveRootID, scopeKey string) string {
	return strings.TrimSpace(driveRootID) + "::" + strings.TrimSpace(scopeKey)
}

// NextAvailablePath returns dir/name if unused, or appends _2, _3... cleanly.
func NextAvailablePath(dir, name string) (string, bool) {
	candidate := filepath.Join(dir, name)
	if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
		return candidate, false
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 2; ; i++ {
		alt := filepath.Join(dir, fmt.Sprintf("%s_%d%s", stem, i, ext))
		if _, err := os.Stat(alt); errors.Is(err, os.ErrNotExist) {
			return alt, true
		}
	}
}

// NextAvailableNameBoth picks a filename unused on both Drive children list and localDir.
func NextAvailableNameBoth(localDir string, driveChildren []drive.Item, name string) string {
	used := make(map[string]bool, len(driveChildren))
	for _, c := range driveChildren {
		used[strings.ToLower(c.Name)] = true
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 2; ; i++ {
		alt := fmt.Sprintf("%s_%d%s", stem, i, ext)
		if used[strings.ToLower(alt)] {
			continue
		}
		if localDir != "" {
			if _, err := os.Stat(filepath.Join(localDir, alt)); err == nil {
				continue
			}
		}
		return alt
	}
}

// DetectMimeType returns an accurate MIME type for video, image, audio, font, text, and binary assets.
func DetectMimeType(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mkv":
		return "video/x-matroska"
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".mov":
		return "video/quicktime"
	case ".webm":
		return "video/webm"
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	case ".ogg":
		return "audio/ogg"
	case ".flac":
		return "audio/flac"
	case ".m4a", ".aac":
		return "audio/mp4"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".svg":
		return "image/svg+xml"
	case ".ttf":
		return "font/ttf"
	case ".otf":
		return "font/otf"
	case ".woff2":
		return "font/woff2"
	case ".woff":
		return "font/woff"
	case ".pdf":
		return "application/pdf"
	case ".zip":
		return "application/zip"
	case ".txt", ".srt", ".cube", ".log":
		return "text/plain"
	case ".md":
		return "text/markdown"
	case ".json":
		return "application/json"
	case ".csv":
		return "text/csv"
	default:
		if mt := mime.TypeByExtension(filepath.Ext(name)); mt != "" {
			return mt
		}
		return "application/octet-stream"
	}
}

// CopyFileAtomic writes src to dst safely and preserves modification timestamps.
func CopyFileAtomic(src, dst string) error {
	st, err := os.Stat(src)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := store.WriteAtomic(dst, data); err != nil {
		return err
	}
	_ = os.Chtimes(dst, st.ModTime(), st.ModTime())
	return nil
}

// DownloadToDirAtomic streams a Drive file to a temporary file inside targetDir, verifies expectedSize when > 0,
// runs optional preOverwrite hook (e.g. moving existing local file to Recycle Bin), and atomically moves into targetDir/fileName.
func DownloadToDirAtomic(
	ctx context.Context,
	cli drive.Client,
	driveFileID string,
	targetDir string,
	fileName string,
	expectedSize int64,
	modUnix int64,
	trashLocal func(string) error,
	preOverwrite func() error,
) (int64, error) {
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return 0, fmt.Errorf("create local folder %s: %w", targetDir, err)
	}
	destPath := filepath.Join(targetDir, fileName)
	discard := func(tmp string) {
		if trashLocal != nil {
			_ = trashLocal(tmp)
			return
		}
		_ = MoveToRecycleBin(tmp)
	}

	tmpFile, err := os.CreateTemp(targetDir, ".shortflow-dl-*.tmp")
	if err != nil {
		return 0, fmt.Errorf("create temp download file: %w", err)
	}
	tmpPath := tmpFile.Name()

	if dErr := cli.DownloadFile(ctx, driveFileID, tmpFile); dErr != nil {
		_ = tmpFile.Close()
		discard(tmpPath)
		return 0, dErr
	}
	stTmp, statErr := tmpFile.Stat()
	if closeErr := tmpFile.Close(); closeErr != nil {
		discard(tmpPath)
		return 0, fmt.Errorf("flush download %s: %w", fileName, closeErr)
	}
	if statErr != nil {
		discard(tmpPath)
		return 0, statErr
	}
	if expectedSize > 0 && stTmp.Size() != expectedSize {
		discard(tmpPath)
		return 0, fmt.Errorf("downloaded byte size mismatch for %s: got %d, expected %d", fileName, stTmp.Size(), expectedSize)
	}
	if preOverwrite != nil {
		if err := preOverwrite(); err != nil {
			discard(tmpPath)
			return 0, err
		}
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		discard(tmpPath)
		return 0, fmt.Errorf("finalize downloaded file %s: %w", destPath, err)
	}
	if modUnix > 0 {
		t := time.Unix(modUnix, 0)
		_ = os.Chtimes(destPath, t, t)
	}
	return stTmp.Size(), nil
}

// ReadLocalTextPreview reads up to maxBytes of a local text file cleanly.
func ReadLocalTextPreview(path string, maxBytes int64) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("path is empty")
	}
	if maxBytes <= 0 {
		maxBytes = 64 * 1024
	}
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	defer f.Close()
	buf, err := io.ReadAll(io.LimitReader(f, maxBytes))
	if err != nil {
		return "", err
	}
	return string(buf), nil
}

// ReadRemoteTextPreview reads up to maxBytes of a Drive text file cleanly.
func ReadRemoteTextPreview(ctx context.Context, cli drive.Client, driveFileID string, maxBytes int64) (string, error) {
	if cli == nil {
		return "", errors.New("Google Drive client is not connected")
	}
	if strings.TrimSpace(driveFileID) == "" {
		return "", errors.New("Drive file ID is empty")
	}
	if maxBytes <= 0 {
		maxBytes = 64 * 1024
	}
	raw, err := cli.ReadFile(ctx, driveFileID)
	if err != nil {
		return "", err
	}
	if int64(len(raw)) > maxBytes {
		raw = raw[:maxBytes]
	}
	return string(raw), nil
}

// ParseDriveTimeUnix parses RFC3339 timestamps returned by Google Drive API.
func ParseDriveTimeUnix(raw string) int64 {
	if raw == "" {
		return 0
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t.Unix()
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.Unix()
	}
	return 0
}

// FormatBytesShort formats byte counts into B, KB, MB, or GB.
func FormatBytesShort(b int64) string {
	if b >= 1024*1024*1024 {
		return fmt.Sprintf("%.2f GB", float64(b)/(1024*1024*1024))
	}
	if b >= 1024*1024 {
		return fmt.Sprintf("%.1f MB", float64(b)/(1024*1024))
	}
	if b >= 1024 {
		return fmt.Sprintf("%.1f KB", float64(b)/1024)
	}
	return fmt.Sprintf("%d B", b)
}

// AbsInt64 returns |v|.
func AbsInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// CalcPct computes clamped integer percentage (or -1 when total <= 0).
func CalcPct(done, total int64) int {
	if total <= 0 {
		return -1
	}
	pct := int((done * 100) / total)
	if pct > 100 {
		return 100
	}
	return pct
}

// ToMB converts bytes to megabytes.
func ToMB(b int64) float64 {
	return float64(b) / (1024.0 * 1024.0)
}
