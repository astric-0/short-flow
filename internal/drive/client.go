package drive

import (
	"context"
	"io"
)

const (
	// FolderMimeType is Google Drive's standard folder MIME type.
	FolderMimeType = "application/vnd.google-apps.folder"
	// DriveReadWriteScope grants full Drive access required to read editor-uploaded files inside shared folders.
	DriveReadWriteScope = "https://www.googleapis.com/auth/drive"
)

// Item represents a file or folder inside Google Drive.
type Item struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	MimeType      string   `json:"mimeType"`
	SizeBytes     int64    `json:"sizeBytes"`
	ModifiedTime  string   `json:"modifiedTime"`
	CreatedTime   string   `json:"createdTime"`
	Parents       []string `json:"parents,omitempty"`
	WebViewLink   string   `json:"webViewLink,omitempty"`
	ThumbnailLink string   `json:"thumbnailLink,omitempty"`
}

// ThumbnailFetcher is optionally implemented by Drive clients capable of fetching authenticated thumbnails.
type ThumbnailFetcher interface {
	FetchThumbnail(ctx context.Context, fileID, hintURL string) ([]byte, string, error)
}

// RootLayout records the resolved Drive folder IDs for a ShortFlow root.
type RootLayout struct {
	RootID          string            `json:"rootId"`
	RootName        string            `json:"rootName"`
	DumpID          string            `json:"dumpId"`
	DraftsID        string            `json:"draftsId"`
	EditorIDs       map[string]string `json:"editorIds"`
	ToBeUploadedID  string            `json:"toBeUploadedId"`
	ArchiveID       string            `json:"archiveId"`
	ArchiveDraftsID string            `json:"archiveDraftsId"`
	UploadedID      string            `json:"uploadedId"`
}

// Client abstracts Google Drive operations so pipeline sync & promotion logic is unit-testable offline.
type Client interface {
	ListTopFolders(ctx context.Context) ([]Item, error)
	ListSubfolders(ctx context.Context, parentID string) ([]Item, error)
	EnsureFolder(ctx context.Context, parentID, name string) (Item, error)
	ListChildren(ctx context.Context, folderID string) ([]Item, error)
	ReadFile(ctx context.Context, fileID string) ([]byte, error)
	DownloadFile(ctx context.Context, fileID string, w io.Writer) error
	UploadFile(ctx context.Context, parentID, name, mimeType string, r io.Reader, sizeBytes int64, onProgress func(uploaded, total int64)) (Item, error)
	UpsertTextFile(ctx context.Context, parentID, name, mimeType string, data []byte) (Item, error)
	MoveFile(ctx context.Context, fileID, fromParentID, toParentID, newName string) (Item, error)
	CopyFile(ctx context.Context, fileID, toParentID, newName string) (Item, error)
	ReplaceFile(ctx context.Context, fileID, mimeType string, r io.Reader, sizeBytes int64, onProgress func(uploaded, total int64)) (Item, error)
	TrashFile(ctx context.Context, fileID string) error
}

// FolderURL returns the canonical browser URL for a Google Drive folder ID.
func FolderURL(folderID string) string {
	if folderID == "" {
		return ""
	}
	return "https://drive.google.com/drive/folders/" + folderID
}
