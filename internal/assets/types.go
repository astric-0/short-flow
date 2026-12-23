package assets

// ItemStatus describes an asset's live state across Local and Google Drive.
type ItemStatus string

const (
	StatusSynced    ItemStatus = "synced"
	StatusLocalOnly ItemStatus = "local_only"
	StatusDriveOnly ItemStatus = "drive_only"
	StatusModified  ItemStatus = "modified"
	StatusConflict  ItemStatus = "conflict"
	StatusActive    ItemStatus = "active"
	StatusGoogleDoc ItemStatus = "google_doc"
)

// FolderPin controls intentional single-side storage per category folder (cascading to subfolders).
type FolderPin string

const (
	PinNone      FolderPin = ""
	PinTwoWay    FolderPin = "2way"
	PinDriveOnly FolderPin = "drive_only"
	PinLocalOnly FolderPin = "local_only"
)

// FolderStatus summarizes the sync state of a category or gateway folder.
type FolderStatus string

const (
	FolderSynced    FolderStatus = "synced"
	FolderOutOfSync FolderStatus = "out_of_sync"
	FolderDriveOnly FolderStatus = "drive_only"
	FolderLocalOnly FolderStatus = "local_only"
)

// ConflictResolution picks how to resolve a filename/size collision on upload or move.
type ConflictResolution string

const (
	ConflictAsk      ConflictResolution = ""
	ConflictReplace  ConflictResolution = "replace"
	ConflictKeepBoth ConflictResolution = "keep_both"
	ConflictSkip     ConflictResolution = "skip"
)

// TrashTarget chooses which side(s) are sent recoverably to Trash.
type TrashTarget string

const (
	TrashLocal TrashTarget = "local"
	TrashDrive TrashTarget = "drive"
	TrashBoth  TrashTarget = "both"
)

// Config pairs the local Assets folder with the mapped Google Drive Assets folder.
type Config struct {
	LocalDir        string
	DriveFolderID   string
	DriveFolderName string
}

// AssetItem represents one merged Local + Drive file inside Drafts, Root, or a nested Category folder.
type AssetItem struct {
	Key            string     `json:"key"`         // lower-cased normalized rel path ("drafts/hero.png", "sfx/hit.wav")
	RelDir         string     `json:"relDir"`      // "" root, "drafts", "SFX/Whooshes", etc.
	FileName       string     `json:"fileName"`
	PreviewKind    string     `json:"previewKind"` // "image" | "video" | "audio" | "font" | "text" | "pdf" | "zip" | "binary" | "google_doc"
	MimeType       string     `json:"mimeType"`
	LocalPath      string     `json:"localPath,omitempty"`
	LocalExists    bool       `json:"localExists"`
	DriveExists    bool       `json:"driveExists"`
	IsGoogleDoc    bool       `json:"isGoogleDoc,omitempty"`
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
	ThumbnailURL   string     `json:"thumbnailUrl,omitempty"`
	SyncedAt       string     `json:"syncedAt,omitempty"`
	NoteError      string     `json:"noteError,omitempty"`
	CanUpload      bool       `json:"canUpload"`
	CanDownload    bool       `json:"canDownload"`
	CanRename      bool       `json:"canRename"`
	CanTrash       bool       `json:"canTrash"`
	CanCategorize  bool       `json:"canCategorize"`
}

// FolderGroup represents the Drafts gateway, Unsorted root, or a nested Category folder.
type FolderGroup struct {
	RelPath            string       `json:"relPath"`
	DisplayName        string       `json:"displayName"`
	Depth              int          `json:"depth"`
	IsDrafts           bool         `json:"isDrafts"`
	IsRoot             bool         `json:"isRoot"`
	LocalExists        bool         `json:"localExists"`
	DriveFolderID      string       `json:"driveFolderId,omitempty"`
	DriveURL           string       `json:"driveUrl,omitempty"`
	Pin                FolderPin    `json:"pin"`
	EffectivePin       FolderPin    `json:"effectivePin"`
	InheritedFrom      string       `json:"inheritedFrom,omitempty"`
	FolderStatus       FolderStatus `json:"folderStatus"`
	AutoExpanded       bool         `json:"autoExpanded"`
	OutOfSyncCount     int          `json:"outOfSyncCount"`
	LocalOnlyCount     int          `json:"localOnlyCount"`
	DriveOnlyCount     int          `json:"driveOnlyCount"`
	ModifiedCount      int          `json:"modifiedCount"`
	ConflictCount      int          `json:"conflictCount"`
	ActiveCount        int          `json:"activeCount"`
	SyncedCount        int          `json:"syncedCount"`
	FreeableLocalCount int          `json:"freeableLocalCount"`
	FreeableLocalBytes int64        `json:"freeableLocalBytes"`
	FreeableDriveCount int          `json:"freeableDriveCount"`
	FreeableDriveBytes int64        `json:"freeableDriveBytes"`
	Items              []AssetItem  `json:"items"`
}

// ScanState is the live merged view across Local Assets and Google Drive Assets.
type ScanState struct {
	LocalDir            string        `json:"localDir"`
	DriveFolderID       string        `json:"driveFolderId"`
	DriveFolderName     string        `json:"driveFolderName"`
	DriveScanned        bool          `json:"driveScanned"`
	LastSyncedAt        string        `json:"lastSyncedAt,omitempty"`
	PushLocalCount      int           `json:"pushLocalCount"`
	PullDriveCount      int           `json:"pullDriveCount"`
	OutOfSyncCount      int           `json:"outOfSyncCount"`
	LocalOnlyCount      int           `json:"localOnlyCount"`
	DriveOnlyCount      int           `json:"driveOnlyCount"`
	ModifiedCount       int           `json:"modifiedCount"`
	ConflictCount       int           `json:"conflictCount"`
	ActiveCount         int           `json:"activeCount"`
	SyncedCount         int           `json:"syncedCount"`
	DraftsCount         int           `json:"draftsCount"`
	DraftsNewDriveCount int           `json:"draftsNewDriveCount"`
	FreeableLocalCount  int           `json:"freeableLocalCount"`
	FreeableLocalBytes  int64         `json:"freeableLocalBytes"`
	Categories          []string      `json:"categories"`
	ScanError           string        `json:"scanError,omitempty"`
	Drafts              []FolderGroup `json:"drafts"`
	Folders             []FolderGroup `json:"folders"`
}

// LedgerEntry records one synced asset file baseline for conflict vs local-edit distinction.
type LedgerEntry struct {
	Key           string `json:"key"`
	RelDir        string `json:"relDir"`
	FileName      string `json:"fileName"`
	SizeBytes     int64  `json:"sizeBytes"`
	ModifiedUnix  int64  `json:"modifiedUnix"`
	DriveRootID   string `json:"driveRootId"`
	DriveFolderID string `json:"driveFolderId"`
	DriveFileID   string `json:"driveFileId"`
	SyncedAt      string `json:"syncedAt"`
}

// ConflictItem describes a collision during upload or categorization requiring user choice.
type ConflictItem struct {
	Key            string `json:"key"`
	RelDir         string `json:"relDir"`
	FileName       string `json:"fileName"`
	LocalSizeBytes int64  `json:"localSizeBytes"`
	DriveSizeBytes int64  `json:"driveSizeBytes"`
	DriveFileID    string `json:"driveFileId"`
	Reason         string `json:"reason"`
}

// ActionResult returns updated live scan state and any confirmation/conflict prompt or warnings.
type ActionResult struct {
	State         ScanState      `json:"state"`
	NeedsConfirm  bool           `json:"needsConfirm,omitempty"`
	ConfirmReason string         `json:"confirmReason,omitempty"`
	Message       string         `json:"message,omitempty"`
	Conflicts     []ConflictItem `json:"conflicts,omitempty"`
	Warnings      []string       `json:"warnings,omitempty"`
}

// FreeUpResult reports how many verified-synced copies were freed or trashed.
type FreeUpResult struct {
	State       ScanState `json:"state"`
	FreedCount  int       `json:"freedCount"`
	FreedBytes  int64     `json:"freedBytes"`
	PinnedPaths []string  `json:"pinnedPaths,omitempty"`
	Warnings    []string  `json:"warnings,omitempty"`
}

// MigrationInfo tells the UI whether an older Drive destination has stored ledger data or category pins.
type MigrationInfo struct {
	OldDriveFolderID string `json:"oldDriveFolderId"`
	EntryCount       int    `json:"entryCount"`
	PinCount         int    `json:"pinCount"`
	HasData          bool   `json:"hasData"`
}

// PreviewData supplies inline-preview content or local loopback stream URL for any asset.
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

// OrganizeDraftProposal holds one AI triage recommendation for an item in Drafts or Root.
type OrganizeDraftProposal struct {
	ItemKey        string `json:"itemKey"`
	FileName       string `json:"fileName"`
	RelDir         string `json:"relDir"`
	Status         string `json:"status"`
	LocalPath      string `json:"localPath,omitempty"`
	PreviewURL     string `json:"previewUrl,omitempty"`
	Width          int    `json:"width,omitempty"`
	Height         int    `json:"height,omitempty"`
	SizeBytes      int64  `json:"sizeBytes"`
	IsDuplicate    bool   `json:"isDuplicate"`
	DuplicateOf    string `json:"duplicateOf,omitempty"`
	Action         string `json:"action"` // "move" | "skip" | "trash_duplicate"
	Description    string `json:"description"`
	TargetCategory string `json:"targetCategory"`
	CreateFolder   bool   `json:"createFolder"`
	NewFileName    string `json:"newFileName"`
	Reason         string `json:"reason"`
}

// OrganizeDraftPlan is the reviewed AI triage batch produced from AnalyzeDraftsWithAI.
type OrganizeDraftPlan struct {
	Summary            string                  `json:"summary"`
	ExistingCategories []string                `json:"existingCategories"`
	Proposals          []OrganizeDraftProposal `json:"proposals"`
	Warnings           []string                `json:"warnings,omitempty"`
}

// OrganizeApplyItem describes one user-confirmed organization action from the triage modal.
type OrganizeApplyItem struct {
	ItemKey        string `json:"itemKey"`
	Action         string `json:"action"` // "move" | "skip" | "trash_duplicate"
	TargetCategory string `json:"targetCategory"`
	NewFileName    string `json:"newFileName"`
}

// OrganizeApplyResult summarizes all Local + Drive moves, renames, folder creations, and trash actions.
type OrganizeApplyResult struct {
	State          ScanState `json:"state"`
	MovedCount     int       `json:"movedCount"`
	TrashedCount   int       `json:"trashedCount"`
	SkippedCount   int       `json:"skippedCount"`
	CreatedFolders []string  `json:"createdFolders,omitempty"`
	Message        string    `json:"message"`
	Warnings       []string  `json:"warnings,omitempty"`
}

// OrganizeProgressItem tracks one draft item's live triage status while inspecting.
type OrganizeProgressItem struct {
	ItemKey  string `json:"itemKey"`
	FileName string `json:"fileName"`
	Status   string `json:"status"` // "pending" | "checking" | "done" | "duplicate"
	Detail   string `json:"detail,omitempty"`
}

// OrganizeProgress streams live scan/hash/AI inspection state to AssetsSyncView & OrganizeDraftsModal.
type OrganizeProgress struct {
	TaskID      string                 `json:"taskId,omitempty"`
	Stage       string                 `json:"stage"` // "scanning" | "hashing" | "analyzing" | "complete" | "cancelled" | "error"
	Message     string                 `json:"message"`
	CurrentItem string                 `json:"currentItem,omitempty"`
	CurrentTool string                 `json:"currentTool,omitempty"`
	DoneCount   int                    `json:"doneCount"`
	TotalCount  int                    `json:"totalCount"`
	BatchIndex  int                    `json:"batchIndex,omitempty"`
	BatchTotal  int                    `json:"batchTotal,omitempty"`
	ElapsedSec  int                    `json:"elapsedSec"`
	Items       []OrganizeProgressItem `json:"items,omitempty"`
}
