package notes

// NoteStatus tracks the lifecycle of one note card on the board.
type NoteStatus string

const (
	StatusDraft NoteStatus = "draft"
	StatusReady NoteStatus = "ready"
	StatusUsed  NoteStatus = "used"
)

// SyncStatus summarizes Local <-> Google Drive sync state across all files inside a note folder.
type SyncStatus string

const (
	SyncSynced    SyncStatus = "synced"
	SyncLocalOnly SyncStatus = "local_only"
	SyncDriveOnly SyncStatus = "drive_only"
	SyncModified  SyncStatus = "modified"
	SyncConflict  SyncStatus = "conflict"
)

// SectionPin controls 2-way vs single-side Drive sync per section folder.
type SectionPin string

const (
	PinNone      SectionPin = ""
	PinTwoWay    SectionPin = "2way"
	PinDriveOnly SectionPin = "drive_only"
	PinLocalOnly SectionPin = "local_only"
)

// TrashTarget chooses which side(s) receive deletion when deleting a note folder.
type TrashTarget string

const (
	TrashLocal TrashTarget = "local"
	TrashDrive TrashTarget = "drive"
	TrashBoth  TrashTarget = "both"
)

// Config pairs the local Notes root directory with the mapped Google Drive Notes folder.
type Config struct {
	LocalDir        string
	DriveFolderID   string
	DriveFolderName string
}

// CopyBlock holds one extracted "## Heading" section for 1-click copy from a Note card or modal.
type CopyBlock struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// NoteImage represents one image file attached inside a Note folder.
type NoteImage struct {
	FileName    string     `json:"fileName"`
	LocalPath   string     `json:"localPath,omitempty"`
	PreviewURL  string     `json:"previewUrl,omitempty"`
	SizeBytes   int64      `json:"sizeBytes"`
	ModifiedAt  string     `json:"modifiedAt,omitempty"`
	DriveFileID string     `json:"driveFileId,omitempty"`
	LocalExists bool       `json:"localExists"`
	DriveExists bool       `json:"driveExists"`
	Status      SyncStatus `json:"status"`
	IsCover     bool       `json:"isCover"`
}

// NoteSection represents one top-level category folder inside Notes (e.g. "streams", "clip-caption", custom).
type NoteSection struct {
	Name           string     `json:"name"`
	DisplayName    string     `json:"displayName"`
	IsDefault      bool       `json:"isDefault"`
	LocalExists    bool       `json:"localExists"`
	DriveFolderID  string     `json:"driveFolderId,omitempty"`
	DriveURL       string     `json:"driveUrl,omitempty"`
	Pin            SectionPin `json:"pin"`
	NoteCount      int        `json:"noteCount"`
	OutOfSyncCount int        `json:"outOfSyncCount"`
}

// NoteCard represents one atomic folder-backed note ({note.md + images}) displayed on the Keep board.
type NoteCard struct {
	ID             string      `json:"id"` // "<section>/<folderName>"
	Section        string      `json:"section"`
	FolderName     string      `json:"folderName"`
	LocalDir       string      `json:"localDir,omitempty"`
	NoteFilePath   string      `json:"noteFilePath,omitempty"`
	DriveFolderID  string      `json:"driveFolderId,omitempty"`
	DriveURL       string      `json:"driveUrl,omitempty"`
	Title          string      `json:"title"`
	Context        string      `json:"context,omitempty"`
	Status         NoteStatus  `json:"status"`
	DateTime       string      `json:"dateTime"`
	CreatedAt      string      `json:"createdAt,omitempty"`
	UpdatedAt      string      `json:"updatedAt,omitempty"`
	CoverImage     string      `json:"coverImage,omitempty"`
	CoverURL       string      `json:"coverUrl,omitempty"`
	Images         []NoteImage `json:"images,omitempty"`
	BodyMarkdown   string      `json:"bodyMarkdown"`
	Snippet        string      `json:"snippet,omitempty"`
	CopyBlocks     []CopyBlock `json:"copyBlocks,omitempty"`
	SessionID      string      `json:"sessionId,omitempty"`
	Pin            SectionPin  `json:"pin"`
	EffectivePin   SectionPin  `json:"effectivePin"`
	InheritedFrom  string      `json:"inheritedFrom,omitempty"`
	SyncStatus     SyncStatus  `json:"syncStatus"`
	OutOfSyncFiles int         `json:"outOfSyncFiles"`
	HasLocal       bool        `json:"hasLocal"`
	HasDrive       bool        `json:"hasDrive"`
}

// NoteSummary provides compact note metadata injected into AI Studio TurnInputEnvelope.
type NoteSummary struct {
	ID         string     `json:"id"`
	Section    string     `json:"section"`
	FolderName string     `json:"folderName"`
	Title      string     `json:"title"`
	Status     NoteStatus `json:"status"`
	Context    string     `json:"context,omitempty"`
	DateTime   string     `json:"dateTime"`
	LocalDir   string     `json:"localDir,omitempty"`
	CoverImage string     `json:"coverImage,omitempty"`
	Snippet    string     `json:"snippet,omitempty"`
}

// ScanState is the complete Notes snapshot exposed to the frontend and sidebar.
type ScanState struct {
	LocalDir        string        `json:"localDir"`
	LocalExists     bool          `json:"localExists"`
	DriveFolderID   string        `json:"driveFolderId,omitempty"`
	DriveFolderName string        `json:"driveFolderName,omitempty"`
	DriveConnected  bool          `json:"driveConnected"`
	DriveURL        string        `json:"driveUrl,omitempty"`
	ScannedAt       string        `json:"scannedAt"`
	LastSyncedAt    string        `json:"lastSyncedAt,omitempty"`
	Sections        []NoteSection `json:"sections"`
	Notes           []NoteCard    `json:"notes"`
	TotalNotes      int           `json:"totalNotes"`
	UsedCount       int           `json:"usedCount"`
	OutOfSyncCount  int           `json:"outOfSyncCount"`
	LocalOnlyCount  int           `json:"localOnlyCount"`
	DriveOnlyCount  int           `json:"driveOnlyCount"`
	ModifiedCount   int           `json:"modifiedCount"`
	Error           string        `json:"error,omitempty"`
}

// CreateNoteRequest creates a brand-new folder-backed note inside a section.
type CreateNoteRequest struct {
	Section          string     `json:"section"`
	Title            string     `json:"title"`
	Context          string     `json:"context,omitempty"`
	Status           NoteStatus `json:"status,omitempty"`
	BodyMarkdown     string     `json:"bodyMarkdown,omitempty"`
	SessionID        string     `json:"sessionId,omitempty"`
	DateTime         string     `json:"dateTime,omitempty"`
	AttachImagePaths []string   `json:"attachImagePaths,omitempty"`
}

// SaveNoteRequest updates metadata and Markdown content inside an existing note folder.
type SaveNoteRequest struct {
	ID           string     `json:"id"`
	Title        string     `json:"title"`
	Context      string     `json:"context,omitempty"`
	Status       NoteStatus `json:"status"`
	CoverImage   string     `json:"coverImage,omitempty"`
	BodyMarkdown string     `json:"bodyMarkdown"`
	SessionID    string     `json:"sessionId,omitempty"`
}

// LedgerEntry records the last verified synced state for one file inside a Note folder.
type LedgerEntry struct {
	RelKey         string `json:"relKey"` // "<section>/<folderName>/<fileName>" lowercased
	DriveRootID    string `json:"driveRootId"`
	DriveFileID    string `json:"driveFileId"`
	LocalSizeBytes int64  `json:"localSizeBytes"`
	DriveSizeBytes int64  `json:"driveSizeBytes"`
	DriveModTime   string `json:"driveModTime,omitempty"`
	SyncedAt       string `json:"syncedAt"`
}

// ActionResult summarizes a Push, Pull, or Delete batch operation on Notes.
type ActionResult struct {
	Action    string    `json:"action"`
	Succeeded int       `json:"succeeded"`
	Skipped   int       `json:"skipped"`
	Failed    int       `json:"failed"`
	Message   string    `json:"message"`
	Details   []string  `json:"details,omitempty"`
	State     ScanState `json:"state"`
}
