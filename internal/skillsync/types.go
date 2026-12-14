package skillsync

import "short-flow/internal/store"

// ItemStatus mirrors ShortFlow's 2-way sync vocabulary across Local and Google Drive.
type ItemStatus string

const (
	StatusSynced    ItemStatus = "synced"
	StatusLocalOnly ItemStatus = "local_only"
	StatusDriveOnly ItemStatus = "drive_only"
	StatusModified  ItemStatus = "modified"
	StatusConflict  ItemStatus = "conflict"
	StatusGoogleDoc ItemStatus = "google_doc"
)

// FolderPin controls per-skill storage policy.
type FolderPin string

const (
	PinNone      FolderPin = ""
	PinTwoWay    FolderPin = "2way"
	PinDriveOnly FolderPin = "drive_only"
	PinLocalOnly FolderPin = "local_only"
)

// FolderStatus summarizes the sync state of a skill or source bucket.
type FolderStatus string

const (
	FolderSynced    FolderStatus = "synced"
	FolderOutOfSync FolderStatus = "out_of_sync"
	FolderDriveOnly FolderStatus = "drive_only"
	FolderLocalOnly FolderStatus = "local_only"
)

// ConflictResolution selects how collisions are resolved on push/pull.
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

// Config configures Skill Sync across local agent sources, Brand Brain, and Google Drive.
type Config struct {
	DriveFolderID   string                    `json:"driveFolderId"`
	DriveFolderName string                    `json:"driveFolderName"`
	PipelineRootID  string                    `json:"pipelineRootId,omitempty"`
	IncludeEnv      bool                      `json:"includeEnv"`
	AutoManifest    bool                      `json:"autoManifest"`
	Sources         []store.SkillSourceConfig `json:"sources"`
}

// CLIDependency describes an external command-line runtime or tool required by a skill.
type CLIDependency struct {
	Command      string `json:"command"`
	Required     bool   `json:"required"`
	Installed    bool   `json:"installed"`
	ResolvedPath string `json:"resolvedPath,omitempty"`
	InstallHint  string `json:"installHint,omitempty"`
	Notes        string `json:"notes,omitempty"`
}

// CustomDependency describes a user-owned local file or directory (outside the skill folder)
// that can be backed up under <DriveSkillsRoot>/_custom-deps/<id>/ and restored onto another PC.
type CustomDependency struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	LocalPath     string     `json:"localPath"`
	DriveRelPath  string     `json:"driveRelPath"`
	Kind          string     `json:"kind"` // "file" | "dir"
	RestoreTarget string     `json:"restoreTarget,omitempty"`
	Notes         string     `json:"notes,omitempty"`
	SkillKeys     []string   `json:"skillKeys,omitempty"`
	LocalExists   bool       `json:"localExists"`
	DriveExists   bool       `json:"driveExists"`
	LocalBytes    int64      `json:"localBytes"`
	DriveBytes    int64      `json:"driveBytes"`
	FileCount     int        `json:"fileCount"`
	DriveFolderID string     `json:"driveFolderId,omitempty"`
	DriveURL      string     `json:"driveUrl,omitempty"`
	Status        ItemStatus `json:"status"`
}

// SkillFileItem represents one merged Local + Drive file inside a skill folder (or Brand Brain).
type SkillFileItem struct {
	Key            string     `json:"key"`      // "<sourceId>/<skillName>/<relPath>"
	SkillKey       string     `json:"skillKey"` // "<sourceId>/<skillName>"
	RelPath        string     `json:"relPath"`  // "SKILL.md", "scripts/audit.ps1"
	FileName       string     `json:"fileName"`
	PreviewKind    string     `json:"previewKind"`
	MimeType       string     `json:"mimeType"`
	LocalPath      string     `json:"localPath,omitempty"`
	LocalExists    bool       `json:"localExists"`
	DriveExists    bool       `json:"driveExists"`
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
}

// SkillEntry represents a single skill folder under a source (or the Brand Brain bundle).
type SkillEntry struct {
	Key                string             `json:"key"` // "<sourceId>/<skillName>"
	SourceID           string             `json:"sourceId"`
	SourceLabel        string             `json:"sourceLabel"`
	AgentType          string             `json:"agentType"`
	SkillName          string             `json:"skillName"`
	Description        string             `json:"description,omitempty"`
	Summary            string             `json:"summary,omitempty"`
	LocalDir           string             `json:"localDir,omitempty"`
	LocalExists        bool               `json:"localExists"`
	DriveFolderID      string             `json:"driveFolderId,omitempty"`
	DriveURL           string             `json:"driveUrl,omitempty"`
	Pin                FolderPin          `json:"pin"`
	FolderStatus       FolderStatus       `json:"folderStatus"`
	OutOfSyncCount     int                `json:"outOfSyncCount"`
	LocalOnlyCount     int                `json:"localOnlyCount"`
	DriveOnlyCount     int                `json:"driveOnlyCount"`
	ModifiedCount      int                `json:"modifiedCount"`
	ConflictCount      int                `json:"conflictCount"`
	SyncedCount        int                `json:"syncedCount"`
	FreeableLocalCount int                `json:"freeableLocalCount"`
	FreeableLocalBytes int64              `json:"freeableLocalBytes"`
	FreeableDriveCount int                `json:"freeableDriveCount"`
	FreeableDriveBytes int64              `json:"freeableDriveBytes"`
	HasSkillMD         bool               `json:"hasSkillMd"`
	CLIDeps            []CLIDependency    `json:"cliDeps"`
	MissingCLICount    int                `json:"missingCliCount"`
	CustomDepIDs       []string           `json:"customDepIds,omitempty"`
	CustomDeps         []CustomDependency `json:"customDeps,omitempty"`
	Warnings           []string           `json:"warnings,omitempty"`
	AnalyzedAt         string             `json:"analyzedAt,omitempty"`
	Files              []SkillFileItem    `json:"files"`
}

// SkillSourceState summarizes one configured local skill root (agent or Brand Brain).
type SkillSourceState struct {
	ID             string `json:"id"`
	Label          string `json:"label"`
	AgentType      string `json:"agentType"`
	LocalDir       string `json:"localDir"`
	LocalExists    bool   `json:"localExists"`
	Enabled        bool   `json:"enabled"`
	BuiltIn        bool   `json:"builtIn"`
	DriveFolderID  string `json:"driveFolderId,omitempty"`
	DriveURL       string `json:"driveUrl,omitempty"`
	SkillCount     int    `json:"skillCount"`
	OutOfSyncCount int    `json:"outOfSyncCount"`
}

// ScanState is the complete snapshot rendered by the Skills tab.
type ScanState struct {
	Config                 Config             `json:"config"`
	DriveScanned           bool               `json:"driveScanned"`
	DriveRootWarning       string             `json:"driveRootWarning,omitempty"`
	DriveFolderURL         string             `json:"driveFolderUrl,omitempty"`
	Sources                []SkillSourceState `json:"sources"`
	Skills                 []SkillEntry       `json:"skills"`
	CustomDeps             []CustomDependency `json:"customDeps"`
	TotalSkillsCount       int                `json:"totalSkillsCount"`
	PushLocalCount         int                `json:"pushLocalCount"`
	PullDriveCount         int                `json:"pullDriveCount"`
	OutOfSyncCount         int                `json:"outOfSyncCount"`
	SyncedCount            int                `json:"syncedCount"`
	MissingCLISkillsCount  int                `json:"missingCliSkillsCount"`
	CustomDepsOutOfSync    int                `json:"customDepsOutOfSync"`
	LastScannedAt          string             `json:"lastScannedAt,omitempty"`
	ScanError              string             `json:"scanError,omitempty"`
}

// ConflictItem describes a push conflict on a skill file.
type ConflictItem struct {
	Key            string `json:"key"`
	SkillKey       string `json:"skillKey"`
	RelPath        string `json:"relPath"`
	FileName       string `json:"fileName"`
	LocalSizeBytes int64  `json:"localSizeBytes"`
	DriveSizeBytes int64  `json:"driveSizeBytes"`
	DriveFileID    string `json:"driveFileId"`
	Reason         string `json:"reason"`
}

// ActionResult returns the refreshed ScanState and optional interactive prompt details.
type ActionResult struct {
	State         ScanState      `json:"state"`
	NeedsConfirm  bool           `json:"needsConfirm,omitempty"`
	ConfirmReason string         `json:"confirmReason,omitempty"`
	Message       string         `json:"message,omitempty"`
	Conflicts     []ConflictItem `json:"conflicts,omitempty"`
	Warnings      []string       `json:"warnings,omitempty"`
}

// FreeUpResult reports how many synced copies were freed.
type FreeUpResult struct {
	State       ScanState `json:"state"`
	FreedCount  int       `json:"freedCount"`
	FreedBytes  int64     `json:"freedBytes"`
	PinnedPaths []string  `json:"pinnedPaths,omitempty"`
	Warnings    []string  `json:"warnings,omitempty"`
}

// PreviewData holds content for the inline Skill / File preview drawer.
type PreviewData struct {
	SkillKey    string            `json:"skillKey"`
	SkillName   string            `json:"skillName"`
	SourceLabel string            `json:"sourceLabel"`
	AgentType   string            `json:"agentType"`
	Description string            `json:"description,omitempty"`
	Summary     string            `json:"summary,omitempty"`
	FileKey     string            `json:"fileKey"`
	FileName    string            `json:"fileName"`
	PreviewKind string            `json:"previewKind"`
	Text        string            `json:"text,omitempty"`
	LocalPath   string            `json:"localPath,omitempty"`
	DriveURL    string            `json:"driveUrl,omitempty"`
	SizeBytes   int64             `json:"sizeBytes"`
	CLIDeps     []CLIDependency   `json:"cliDeps"`
	CustomDeps  []CustomDependency `json:"customDeps"`
	Warnings    []string          `json:"warnings,omitempty"`
}

// ExportResult reports where a portable Skill Pack archive was written.
type ExportResult struct {
	SkillKey   string `json:"skillKey"`
	OutputPath string `json:"outputPath"`
	FileCount  int    `json:"fileCount"`
	SizeBytes  int64  `json:"sizeBytes"`
}

// AnalyzeResult reports dependency discovery output for one or more skills.
type AnalyzeResult struct {
	State         ScanState `json:"state"`
	AnalyzedCount int       `json:"analyzedCount"`
	Summary       string    `json:"summary,omitempty"`
	Warnings      []string  `json:"warnings,omitempty"`
}

// InstallPlanRequest selects source skill, destination agent source, and install mode.
type InstallPlanRequest struct {
	SourceSkillKey string `json:"sourceSkillKey"`
	TargetSourceID string `json:"targetSourceId"`
	Mode           string `json:"mode"` // "ai_port" | "direct"
}

// InstallStagedFile describes one file ready to copy into the destination agent skill folder.
type InstallStagedFile struct {
	RelPath   string `json:"relPath"`
	Action    string `json:"action"` // "adapted" | "copied"
	Note      string `json:"note,omitempty"`
	SizeBytes int64  `json:"sizeBytes"`
}

// InstallCustomDepChoice describes one backed-up custom dependency available during installation.
type InstallCustomDepChoice struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	StagedPath    string `json:"stagedPath,omitempty"`
	RestoreTarget string `json:"restoreTarget"`
	Available     bool   `json:"available"`
	Selected      bool   `json:"selected"`
	TargetExists  bool   `json:"targetExists"`
	Notes         string `json:"notes,omitempty"`
}

// InstallPlan is the staged installation plan presented to the user before writing to system folders.
type InstallPlan struct {
	PlanID            string                   `json:"planId"`
	SourceSkillKey    string                   `json:"sourceSkillKey"`
	SkillName         string                   `json:"skillName"`
	FromAgentType     string                   `json:"fromAgentType"`
	ToSourceID        string                   `json:"toSourceId"`
	ToAgentType       string                   `json:"toAgentType"`
	Mode              string                   `json:"mode"`
	TargetDir         string                   `json:"targetDir"`
	TargetExists      bool                     `json:"targetExists"`
	StagedDir         string                   `json:"stagedDir"`
	NeedsAdaptation   bool                     `json:"needsAdaptation"`
	AdaptationSummary string                   `json:"adaptationSummary"`
	SkillMDPreview    string                   `json:"skillMdPreview,omitempty"`
	StagedFiles       []InstallStagedFile      `json:"stagedFiles"`
	CustomDeps        []InstallCustomDepChoice `json:"customDeps"`
	CLIDeps           []CLIDependency          `json:"cliDeps"`
	Warnings          []string                 `json:"warnings,omitempty"`
	CreatedAt         string                   `json:"createdAt"`
}

// ExecuteInstallRequest confirms installation of a prepared InstallPlan.
type ExecuteInstallRequest struct {
	PlanID               string            `json:"planId"`
	OverwriteTarget      bool              `json:"overwriteTarget"`
	SelectedCustomDepIDs []string          `json:"selectedCustomDepIds"`
	CustomDepTargets     map[string]string `json:"customDepTargets,omitempty"`
}
