package drive

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"golang.org/x/oauth2"
	gdrive "google.golang.org/api/drive/v3"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
)

const defaultFileFields = "id, name, mimeType, size, modifiedTime, createdTime, parents, webViewLink"

// GoogleClient implements Client over Google Drive API v3.
type GoogleClient struct {
	svc *gdrive.Service
}

func newGoogleClient(ctx context.Context, ts oauth2.TokenSource) (*GoogleClient, error) {
	svc, err := gdrive.NewService(ctx, option.WithTokenSource(ts))
	if err != nil {
		return nil, fmt.Errorf("create Google Drive service: %w", err)
	}
	return &GoogleClient{svc: svc}, nil
}

// ListTopFolders lists non-trashed folders directly under Google Drive My Drive root.
func (g *GoogleClient) ListTopFolders(ctx context.Context) ([]Item, error) {
	return g.ListSubfolders(ctx, "root")
}

// ListSubfolders lists non-trashed subfolders inside parentID (use "root" for My Drive).
func (g *GoogleClient) ListSubfolders(ctx context.Context, parentID string) ([]Item, error) {
	if strings.TrimSpace(parentID) == "" {
		parentID = "root"
	}
	q := fmt.Sprintf(
		"'%s' in parents and mimeType = '%s' and trashed = false",
		escapeQuery(parentID),
		FolderMimeType,
	)
	items, err := g.listQuery(ctx, q)
	if err != nil {
		return nil, err
	}
	sort.Slice(items, func(i, j int) bool {
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})
	return items, nil
}

// EnsureFolder returns an existing non-trashed folder under parentID or creates it.
func (g *GoogleClient) EnsureFolder(ctx context.Context, parentID, name string) (Item, error) {
	if parentID == "" {
		parentID = "root"
	}
	q := fmt.Sprintf(
		"'%s' in parents and name = '%s' and mimeType = '%s' and trashed = false",
		escapeQuery(parentID),
		escapeQuery(name),
		FolderMimeType,
	)
	items, err := g.listQuery(ctx, q)
	if err != nil {
		return Item{}, err
	}
	if len(items) > 0 {
		return items[0], nil
	}

	created, err := g.svc.Files.Create(&gdrive.File{
		Name:     name,
		MimeType: FolderMimeType,
		Parents:  []string{parentID},
	}).Fields(defaultFileFields).SupportsAllDrives(true).Context(ctx).Do()
	if err != nil {
		return Item{}, fmt.Errorf("create folder %q: %w", name, err)
	}
	return toItem(created), nil
}

// ListChildren returns all non-trashed items directly inside folderID.
func (g *GoogleClient) ListChildren(ctx context.Context, folderID string) ([]Item, error) {
	q := fmt.Sprintf("'%s' in parents and trashed = false", escapeQuery(folderID))
	return g.listQuery(ctx, q)
}

// ReadFile downloads a small metadata/text file completely into memory.
func (g *GoogleClient) ReadFile(ctx context.Context, fileID string) ([]byte, error) {
	var buf bytes.Buffer
	if err := g.DownloadFile(ctx, fileID, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// DownloadFile streams fileID contents into w.
func (g *GoogleClient) DownloadFile(ctx context.Context, fileID string, w io.Writer) error {
	resp, err := g.svc.Files.Get(fileID).SupportsAllDrives(true).Context(ctx).Download()
	if err != nil {
		return fmt.Errorf("download Drive file %s: %w", fileID, err)
	}
	defer resp.Body.Close()
	if _, err := io.Copy(w, resp.Body); err != nil {
		return fmt.Errorf("read Drive stream %s: %w", fileID, err)
	}
	return nil
}

// UploadFile streams a file from r into parentID using chunked resumable Drive uploads with progress callbacks.
func (g *GoogleClient) UploadFile(
	ctx context.Context,
	parentID, name, mimeType string,
	r io.Reader,
	sizeBytes int64,
	onProgress func(uploaded, total int64),
) (Item, error) {
	if strings.TrimSpace(parentID) == "" {
		parentID = "root"
	}
	mimeType = normalizeMimeType(mimeType)
	pr := &uploadProgressReader{
		ctx:        ctx,
		r:          r,
		total:      sizeBytes,
		onProgress: onProgress,
	}
	meta := &gdrive.File{
		Name:     name,
		MimeType: mimeType,
		Parents:  []string{parentID},
	}
	call := g.svc.Files.Create(meta).
		Media(pr, googleapi.ChunkSize(2*1024*1024), googleapi.ContentType(mimeType)).
		ProgressUpdater(makeProgressUpdater(sizeBytes, onProgress)).
		Fields(defaultFileFields).
		SupportsAllDrives(true).
		Context(ctx)

	created, err := call.Do()
	if err != nil {
		return Item{}, fmt.Errorf("upload Drive file %q: %w", name, err)
	}
	if onProgress != nil && sizeBytes > 0 {
		onProgress(sizeBytes, sizeBytes)
	}
	return toItem(created), nil
}

type uploadProgressReader struct {
	ctx        context.Context
	r          io.Reader
	total      int64
	readBytes  int64
	lastEmit   time.Time
	onProgress func(uploaded, total int64)
}

func (u *uploadProgressReader) Read(p []byte) (int, error) {
	if u.ctx != nil && u.ctx.Err() != nil {
		return 0, u.ctx.Err()
	}
	n, err := u.r.Read(p)
	if n > 0 {
		u.readBytes += int64(n)
		if u.onProgress != nil && (time.Since(u.lastEmit) >= 100*time.Millisecond || (u.total > 0 && u.readBytes >= u.total)) {
			u.lastEmit = time.Now()
			u.onProgress(u.readBytes, u.total)
		}
	}
	return n, err
}

// UpsertTextFile updates a matching named file in parentID or creates a new file.
func (g *GoogleClient) UpsertTextFile(ctx context.Context, parentID, name, mimeType string, data []byte) (Item, error) {
	q := fmt.Sprintf(
		"'%s' in parents and name = '%s' and mimeType != '%s' and trashed = false",
		escapeQuery(parentID),
		escapeQuery(name),
		FolderMimeType,
	)
	items, err := g.listQuery(ctx, q)
	if err != nil {
		return Item{}, err
	}
	if len(items) > 0 {
		updated, err := g.svc.Files.Update(items[0].ID, &gdrive.File{
			Name:     name,
			MimeType: mimeType,
		}).Media(bytes.NewReader(data)).Fields(defaultFileFields).SupportsAllDrives(true).Context(ctx).Do()
		if err != nil {
			return Item{}, fmt.Errorf("update Drive file %q: %w", name, err)
		}
		return toItem(updated), nil
	}

	created, err := g.svc.Files.Create(&gdrive.File{
		Name:     name,
		MimeType: mimeType,
		Parents:  []string{parentID},
	}).Media(bytes.NewReader(data)).Fields(defaultFileFields).SupportsAllDrives(true).Context(ctx).Do()
	if err != nil {
		return Item{}, fmt.Errorf("create Drive file %q: %w", name, err)
	}
	return toItem(created), nil
}

// MoveFile moves fileID from fromParentID to toParentID and optionally renames it.
func (g *GoogleClient) MoveFile(ctx context.Context, fileID, fromParentID, toParentID, newName string) (Item, error) {
	meta := &gdrive.File{}
	if newName != "" {
		meta.Name = newName
	}
	call := g.svc.Files.Update(fileID, meta).
		Fields(defaultFileFields).
		SupportsAllDrives(true).
		Context(ctx)
	if toParentID != "" && toParentID != fromParentID {
		call = call.AddParents(toParentID)
		if fromParentID != "" {
			call = call.RemoveParents(fromParentID)
		}
	}
	updated, err := call.Do()
	if err != nil {
		return Item{}, fmt.Errorf("move Drive item %s: %w", fileID, err)
	}
	return toItem(updated), nil
}

// CopyFile creates a server-side copy of fileID inside toParentID under newName.
func (g *GoogleClient) CopyFile(ctx context.Context, fileID, toParentID, newName string) (Item, error) {
	meta := &gdrive.File{
		Name:    newName,
		Parents: []string{toParentID},
	}
	copied, err := g.svc.Files.Copy(fileID, meta).
		Fields(defaultFileFields).
		SupportsAllDrives(true).
		Context(ctx).
		Do()
	if err != nil {
		return Item{}, fmt.Errorf("copy Drive file %s: %w", fileID, err)
	}
	return toItem(copied), nil
}

// ReplaceFile overwrites the binary content of an existing Drive file while preserving its ID.
func (g *GoogleClient) ReplaceFile(
	ctx context.Context,
	fileID, mimeType string,
	r io.Reader,
	sizeBytes int64,
	onProgress func(uploaded, total int64),
) (Item, error) {
	mimeType = normalizeMimeType(mimeType)
	pr := &uploadProgressReader{
		ctx:        ctx,
		r:          r,
		total:      sizeBytes,
		onProgress: onProgress,
	}
	updated, err := g.svc.Files.Update(fileID, &gdrive.File{
		MimeType: mimeType,
	}).
		Media(pr, googleapi.ChunkSize(2*1024*1024), googleapi.ContentType(mimeType)).
		ProgressUpdater(makeProgressUpdater(sizeBytes, onProgress)).
		Fields(defaultFileFields).
		SupportsAllDrives(true).
		Context(ctx).
		Do()
	if err != nil {
		return Item{}, fmt.Errorf("replace Drive file %s: %w", fileID, err)
	}
	if onProgress != nil && sizeBytes > 0 {
		onProgress(sizeBytes, sizeBytes)
	}
	return toItem(updated), nil
}

// TrashFile moves fileID into Google Drive's recoverable Trash.
func (g *GoogleClient) TrashFile(ctx context.Context, fileID string) error {
	_, err := g.svc.Files.Update(fileID, &gdrive.File{
		Trashed: true,
	}).
		SupportsAllDrives(true).
		Context(ctx).
		Do()
	if err != nil {
		return fmt.Errorf("trash Drive file %s: %w", fileID, err)
	}
	return nil
}

func normalizeMimeType(mimeType string) string {
	if strings.TrimSpace(mimeType) == "" {
		return "application/octet-stream"
	}
	return mimeType
}

func makeProgressUpdater(sizeBytes int64, onProgress func(uploaded, total int64)) func(current, total int64) {
	return func(current, total int64) {
		if onProgress == nil {
			return
		}
		if total <= 0 {
			total = sizeBytes
		}
		onProgress(current, total)
	}
}

func (g *GoogleClient) listQuery(ctx context.Context, q string) ([]Item, error) {
	out := []Item{}
	pageToken := ""
	for {
		call := g.svc.Files.List().
			Q(q).
			PageSize(200).
			IncludeItemsFromAllDrives(true).
			SupportsAllDrives(true).
			Fields("nextPageToken, files(" + defaultFileFields + ")").
			Context(ctx)
		if pageToken != "" {
			call = call.PageToken(pageToken)
		}
		res, err := call.Do()
		if err != nil {
			return nil, fmt.Errorf("list Drive files: %w", err)
		}
		for _, f := range res.Files {
			out = append(out, toItem(f))
		}
		if res.NextPageToken == "" {
			break
		}
		pageToken = res.NextPageToken
	}
	return out, nil
}

func toItem(f *gdrive.File) Item {
	return Item{
		ID:           f.Id,
		Name:         f.Name,
		MimeType:     f.MimeType,
		SizeBytes:    f.Size,
		ModifiedTime: f.ModifiedTime,
		CreatedTime:  f.CreatedTime,
		Parents:      f.Parents,
		WebViewLink:  f.WebViewLink,
	}
}

func escapeQuery(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `'`, `\'`)
	return s
}
