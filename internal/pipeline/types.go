package pipeline

import (
	"short-flow/internal/ai"
	"short-flow/internal/drive"
)

// Stage identifies where a Short lives in the editorial lifecycle.
type Stage string

const (
	StageDraftNeedsReview      Stage = "draft_needs_review"
	StageDraftChangesRequested Stage = "draft_changes_requested"
	StageToBeUploaded          Stage = "to_be_uploaded"
	StageUploaded              Stage = "uploaded"
)

// AIStatus tracks packaging progress inside ToBeUploaded.
type AIStatus string

const (
	AINone    AIStatus = "none"
	AIPending AIStatus = "pending"
	AIRunning AIStatus = "running"
	AIDone    AIStatus = "done"
	AIFailed  AIStatus = "failed"
	AIReady   AIStatus = "ready"
)

// VersionInfo describes one video cut inside a Short folder.
type VersionInfo struct {
	Version      int    `json:"version"`
	FileName     string `json:"fileName"`
	DriveFileID  string `json:"driveFileId"`
	SizeBytes    int64  `json:"sizeBytes"`
	ModifiedTime string `json:"modifiedTime"`
	UploadedAt   string `json:"uploadedAt"`
	Cached       bool   `json:"cached"`
}

// FeedbackNote captures one timestamped revision note on a draft cut.
type FeedbackNote struct {
	TimestampSec   int    `json:"timestampSec"`
	TimestampLabel string `json:"timestampLabel"`
	Text           string `json:"text"`
}

// FeedbackRound records one review pass sent back to the editor.
type FeedbackRound struct {
	Version   int            `json:"version"`
	CreatedAt string         `json:"createdAt"`
	Summary   string         `json:"summary"`
	Notes     []FeedbackNote `json:"notes"`
}

// AIBrief holds per-Short creative steering context entered before or between AI runs.
type AIBrief struct {
	PresetID    string   `json:"presetId,omitempty"`
	AngleNotes  string   `json:"angleNotes,omitempty"`
	ScriptNotes string   `json:"scriptNotes,omitempty"`
	StyleChips  []string `json:"styleChips"`
}

// ShortState mirrors state.json stored alongside the video bundle in Google Drive.
type ShortState struct {
	SchemaVersion        int             `json:"schemaVersion"`
	ShortID              string          `json:"shortId"`
	DisplayName          string          `json:"displayName,omitempty"`
	Editor               string          `json:"editor"`
	Stage                Stage           `json:"stage"`
	AIStatus             AIStatus        `json:"aiStatus"`
	LatestVersion        int             `json:"latestVersion"`
	ApprovedVersion      int             `json:"approvedVersion"`
	Versions             []VersionInfo   `json:"versions"`
	FeedbackRounds       []FeedbackRound `json:"feedbackRounds"`
	SingleShortConfirmed bool            `json:"singleShortConfirmed,omitempty"`
	HasDistinctGroups    bool            `json:"hasDistinctGroups,omitempty"`
	AIBrief              *AIBrief        `json:"aiBrief,omitempty"`
	LastConversationID   string          `json:"lastConversationId,omitempty"`
	Meta                 *ai.MetaData    `json:"meta,omitempty"`
	AIError              string          `json:"aiError,omitempty"`
	DriveFolderID        string          `json:"driveFolderId,omitempty"`
	DriveFolderURL       string          `json:"driveFolderUrl,omitempty"`
	YouTubeURL           string          `json:"youtubeUrl,omitempty"`
	PublishedAt          string          `json:"publishedAt,omitempty"`
	UpdatedAt            string          `json:"updatedAt"`
}

// LooseFile represents a raw video file dropped directly into drafts/<editor>/ outside a Short subfolder.
type LooseFile struct {
	DriveFileID  string `json:"driveFileId"`
	Name         string `json:"name"`
	Editor       string `json:"editor"`
	ParentID     string `json:"parentId"`
	SizeBytes    int64  `json:"sizeBytes"`
	ModifiedTime string `json:"modifiedTime"`
	WebViewLink  string `json:"webViewLink,omitempty"`
}

// Snapshot is the complete UI-ready pipeline state persisted locally and emitted on sync/changes.
type Snapshot struct {
	Layout       drive.RootLayout `json:"layout"`
	Drafts       []ShortState     `json:"drafts"`
	ToBeUploaded []ShortState     `json:"toBeUploaded"`
	Uploaded     []ShortState     `json:"uploaded"`
	LooseDrafts  []LooseFile      `json:"looseDrafts"`
	LastSyncedAt string           `json:"lastSyncedAt,omitempty"`
}

// PlaybackResult holds the tokenized 127.0.0.1 HTTP Range URL and cache metadata for a video cut.
type PlaybackResult struct {
	URL       string `json:"url"`
	LocalPath string `json:"localPath"`
	CacheHit  bool   `json:"cacheHit"`
	FileName  string `json:"fileName"`
	SizeBytes int64  `json:"sizeBytes"`
}

// FeedbackResult returns the updated Short state and ready-to-paste chat message.
type FeedbackResult struct {
	State       ShortState `json:"state"`
	CopyMessage string     `json:"copyMessage"`
}

// AgentPromptInfo contains context.json paths and a copy-ready prompt for manual agent runs.
type AgentPromptInfo struct {
	ShortID     string `json:"shortId"`
	BundleDir   string `json:"bundleDir"`
	VideoPath   string `json:"videoPath"`
	ContextPath string `json:"contextPath"`
	OutputPath  string `json:"outputPath"`
	Prompt      string `json:"prompt"`
	CLIHint     string `json:"cliHint"`
}
