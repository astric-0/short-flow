package obs

// ItemStatus describes a file's live reconciliation state across Local and Google Drive.
type ItemStatus string

const (
	StatusSynced    ItemStatus = "synced"
	StatusLocalOnly ItemStatus = "local_only"
	StatusDriveOnly ItemStatus = "drive_only"
	StatusModified  ItemStatus = "modified"
	StatusConflict  ItemStatus = "conflict"
	StatusActive    ItemStatus = "active"
)

// FolderPin stores an explicit user rule suppressing out-of-sync alarms for a date folder.
type FolderPin string

const (
	PinNone      FolderPin = ""
	PinDriveOnly FolderPin = "drive_only"
	PinLocalOnly FolderPin = "local_only"
)

// FolderStatus summarizes whether a session date folder matches across Local and Drive.
type FolderStatus string

const (
	FolderSynced    FolderStatus = "synced"
	FolderOutOfSync FolderStatus = "out_of_sync"
	FolderDriveOnly FolderStatus = "drive_only"
	FolderLocalOnly FolderStatus = "local_only"
)

// ConflictResolution chooses how to resolve a same-filename size mismatch on Drive.
type ConflictResolution string

const (
	ConflictAsk      ConflictResolution = ""
	ConflictReplace  ConflictResolution = "replace"
	ConflictKeepBoth ConflictResolution = "keep_both"
	ConflictSkip     ConflictResolution = "skip"
)

// TrashTarget selects which side(s) to move to recoverable Trash / Recycle Bin.
type TrashTarget string

const (
	TrashLocal TrashTarget = "local"
	TrashDrive TrashTarget = "drive"
	TrashBoth  TrashTarget = "both"
)

// ClipItem represents a merged Local + Drive view of one OBS video clip or time-range note.
type ClipItem struct {
	Key            string     `json:"key"`         // Unique row key ("YYYY-MM-DD/name" or "...@root" on local name collision)
	SessionDate    string     `json:"sessionDate"` // "YYYY-MM-DD" using 4:00 AM rollover
	FileName       string     `json:"fileName"`
	Kind           string     `json:"kind"` // "video" | "notes"
	SourcePath     string     `json:"sourcePath,omitempty"`
	RootPath       string     `json:"rootPath,omitempty"`
	OrganizedPath  string     `json:"organizedPath,omitempty"`
	AtRoot         bool       `json:"atRoot"`
	LocalExists    bool       `json:"localExists"`
	DriveExists    bool       `json:"driveExists"`
	IsActiveWriter bool       `json:"isActiveWriter"`
	LocalSizeBytes int64      `json:"localSizeBytes"`
	DriveSizeBytes int64      `json:"driveSizeBytes"`
	SizeBytes      int64      `json:"sizeBytes"`
	ModifiedAt     string     `json:"modifiedAt"`
	ModifiedUnix   int64      `json:"modifiedUnix"`
	Status         ItemStatus `json:"status"`
	DriveFolderID  string     `json:"driveFolderId,omitempty"`
	DriveFileID    string     `json:"driveFileId,omitempty"`
	DriveURL       string     `json:"driveUrl,omitempty"`
	SyncedAt       string     `json:"syncedAt,omitempty"`
	NoteError      string     `json:"noteError,omitempty"`
	CanUpload      bool       `json:"canUpload"`
	CanDownload    bool       `json:"canDownload"`
	CanRename      bool       `json:"canRename"`
	CanTrash       bool       `json:"canTrash"`
}

// SessionGroup collects clips and notes for one stream session day, sorted out-of-sync first.
type SessionGroup struct {
	SessionDate    string       `json:"sessionDate"`
	DriveFolderID  string       `json:"driveFolderId,omitempty"`
	DriveURL       string       `json:"driveUrl,omitempty"`
	Pin            FolderPin    `json:"pin"`
	FolderStatus   FolderStatus `json:"folderStatus"`
	AutoExpanded   bool         `json:"autoExpanded"`
	OutOfSyncCount int          `json:"outOfSyncCount"`
	LocalOnlyCount int          `json:"localOnlyCount"`
	DriveOnlyCount int          `json:"driveOnlyCount"`
	ModifiedCount  int          `json:"modifiedCount"`
	ConflictCount  int          `json:"conflictCount"`
	ActiveCount    int          `json:"activeCount"`
	SyncedCount        int          `json:"syncedCount"`
	OpenRootCount      int          `json:"openRootCount"`
	FreeableLocalCount int          `json:"freeableLocalCount"`
	FreeableLocalBytes int64        `json:"freeableLocalBytes"`
	FreeableDriveCount int          `json:"freeableDriveCount"`
	FreeableDriveBytes int64        `json:"freeableDriveBytes"`
	Items              []ClipItem   `json:"items"`
}

// ScanState is the live merged view across the local OBS folder, Google Drive, and local ledger.
type ScanState struct {
	LocalDir           string         `json:"localDir"`
	DriveFolderID      string         `json:"driveFolderId"`
	DriveFolderName    string         `json:"driveFolderName"`
	OrganizeLocal      bool           `json:"organizeLocal"`
	DriveScanned       bool           `json:"driveScanned"`
	CurrentSessionDate string         `json:"currentSessionDate"`
	LastSyncedAt       string         `json:"lastSyncedAt,omitempty"`
	OpenRootCount      int            `json:"openRootCount"`
	PushLocalCount     int            `json:"pushLocalCount"`
	PullDriveCount     int            `json:"pullDriveCount"`
	OutOfSyncCount     int            `json:"outOfSyncCount"`
	LocalOnlyCount     int            `json:"localOnlyCount"`
	DriveOnlyCount     int            `json:"driveOnlyCount"`
	ModifiedCount      int            `json:"modifiedCount"`
	ConflictCount      int            `json:"conflictCount"`
	ActiveCount        int            `json:"activeCount"`
	SyncedCount        int            `json:"syncedCount"`
	FreeableLocalCount int            `json:"freeableLocalCount"`
	FreeableLocalBytes int64          `json:"freeableLocalBytes"`
	ScanError          string         `json:"scanError,omitempty"`
	Sessions           []SessionGroup `json:"sessions"`
}

// Config pairs the local OBS drop folder with the mapped Google Drive destination.
type Config struct {
	LocalDir        string
	DriveFolderID   string
	DriveFolderName string
	OrganizeLocal   bool
}

// LedgerEntry persists one synced OBS file record to accelerate matching across scans.
type LedgerEntry struct {
	Key           string `json:"key"`
	SessionDate   string `json:"sessionDate"`
	FileName      string `json:"fileName"`
	Kind          string `json:"kind"`
	SizeBytes     int64  `json:"sizeBytes"`
	ModifiedUnix  int64  `json:"modifiedUnix"`
	DriveRootID   string `json:"driveRootId"`
	DriveFolderID string `json:"driveFolderId"`
	DriveFileID   string `json:"driveFileId"`
	SyncedAt      string `json:"syncedAt"`
}

// ConflictItem describes a Drive filename collision requiring explicit user resolution.
type ConflictItem struct {
	Key            string `json:"key"`
	SessionDate    string `json:"sessionDate"`
	FileName       string `json:"fileName"`
	LocalSizeBytes int64  `json:"localSizeBytes"`
	DriveSizeBytes int64  `json:"driveSizeBytes"`
	DriveFileID    string `json:"driveFileId"`
	Reason         string `json:"reason"`
}

// ActionResult returns updated live state along with any confirmation/conflict prompt or warnings.
type ActionResult struct {
	State         ScanState      `json:"state"`
	NeedsConfirm  bool           `json:"needsConfirm,omitempty"`
	ConfirmReason string         `json:"confirmReason,omitempty"` // "drive_collision" | "overwrite_local" | "pin_drive_only_unbacked" | "pin_local_only_remote"
	Message       string         `json:"message,omitempty"`
	Conflicts     []ConflictItem `json:"conflicts,omitempty"`
	Warnings      []string       `json:"warnings,omitempty"`
}

// MigrationInfo tells the UI whether an older Drive destination has ledger history or folder pins.
type MigrationInfo struct {
	OldDriveFolderID string `json:"oldDriveFolderId"`
	EntryCount       int    `json:"entryCount"`
	PinCount         int    `json:"pinCount"`
	HasData          bool   `json:"hasData"`
}

// FreeUpResult reports how many verified-synced copies were moved to Windows Recycle Bin or Drive Trash.
type FreeUpResult struct {
	State       ScanState `json:"state"`
	FreedCount  int       `json:"freedCount"`
	FreedBytes  int64     `json:"freedBytes"`
	PinnedDates []string  `json:"pinnedDates,omitempty"`
	Warnings    []string  `json:"warnings,omitempty"`
}

// PreviewData supplies inline-preview content or local loopback stream URL for OBS notes or video clips.
type PreviewData struct {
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
