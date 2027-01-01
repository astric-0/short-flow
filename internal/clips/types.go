package clips

// ClipStatus tracks the lifecycle of one selected clip within a project.
type ClipStatus string

const (
	ClipCandidate  ClipStatus = "candidate"
	ClipKept       ClipStatus = "kept"
	ClipDownloaded ClipStatus = "downloaded"
)

// CaptionStatus tracks review/usage status of a clip's captions inside Clip Captions.
type CaptionStatus string

const (
	CaptionNone    CaptionStatus = "none"
	CaptionWhisper CaptionStatus = "whisper"
	CaptionReady   CaptionStatus = "ready"
	CaptionUsed    CaptionStatus = "used"
)

// VerificationVerdict records whether a comment-driven clip claim matched actual audio/transcript.
type VerificationVerdict string

const (
	VerdictUnverified    VerificationVerdict = "unverified"
	VerdictVerified      VerificationVerdict = "verified"
	VerdictSarcasmOrMeme VerificationVerdict = "sarcasm_or_meme"
	VerdictFalseClaim    VerificationVerdict = "false_claim"
)

// SyncStatus summarizes Local <-> Google Drive sync state for a project folder (excluding cache/).
type SyncStatus string

const (
	SyncSynced    SyncStatus = "synced"
	SyncLocalOnly SyncStatus = "local_only"
	SyncDriveOnly SyncStatus = "drive_only"
	SyncModified  SyncStatus = "modified"
	SyncConflict  SyncStatus = "conflict"
)

// TrashTarget chooses which side(s) receive recoverable deletion when removing a project.
type TrashTarget string

const (
	TrashLocal TrashTarget = "local"
	TrashDrive TrashTarget = "drive"
	TrashBoth  TrashTarget = "both"
)

// Config pairs the local Clips Projects root directory with an optional mapped Google Drive folder.
type Config struct {
	LocalDir        string
	DriveFolderID   string
	DriveFolderName string
}

// VideoSource represents one YouTube video/VOD queued inside a Clips Studio project.
type VideoSource struct {
	ID            string  `json:"id"` // YouTube video ID (e.g. dQw4w9WgXcQ)
	URL           string  `json:"url"`
	Title         string  `json:"title"`
	Channel       string  `json:"channel,omitempty"`
	DurationSec   float64 `json:"durationSec,omitempty"`
	ThumbnailURL  string  `json:"thumbnailUrl,omitempty"`
	PublishedAt   string  `json:"publishedAt,omitempty"`
	EmbedAllowed  bool    `json:"embedAllowed"`
	IngestStatus  string  `json:"ingestStatus"` // "pending" | "ingesting" | "ready" | "error"
	IngestError   string  `json:"ingestError,omitempty"`
	HasTranscript bool    `json:"hasTranscript"`
	HasComments   bool    `json:"hasComments"`
	CommentsCount int     `json:"commentsCount,omitempty"`
	HasAudioPeaks bool    `json:"hasAudioPeaks"`
	Summary       string  `json:"summary,omitempty"`
	AddedAt       string  `json:"addedAt"`
	AnalyzedAt    string  `json:"analyzedAt,omitempty"`
}

// CaptionExpression holds declarative, Spider-Verse-inspired comic/editorial styling
// for a single emotional hotspot caption line. Nil means use the project Static Baseline.
type CaptionExpression struct {
	Emotion        string  `json:"emotion,omitempty"`
	Rationale      string  `json:"rationale,omitempty"`
	FontFamily     string  `json:"fontFamily,omitempty"`
	FontWeight     int     `json:"fontWeight,omitempty"`
	Italic         bool    `json:"italic,omitempty"`
	TextCase       string  `json:"textCase,omitempty"` // "none" | "upper" | "lower"
	PixelSize      int     `json:"pixelSize,omitempty"`
	LetterSpacing  float64 `json:"letterSpacing,omitempty"`
	LineHeight     float64 `json:"lineHeight,omitempty"`
	Color          string  `json:"color,omitempty"`
	OutlineColor   string  `json:"outlineColor,omitempty"`
	OutlineWidth   float64 `json:"outlineWidth,omitempty"`
	ShadowStyle    string  `json:"shadowStyle,omitempty"` // "soft" | "comic_hard" | "none"
	ShadowColor    string  `json:"shadowColor,omitempty"`
	AccentRule     string  `json:"accentRule,omitempty"` // "karaoke" | "firstWord" | "longestWord" | "everyOther" | "none"
	AccentColor    string  `json:"accentColor,omitempty"`
	HighlightPill  bool    `json:"highlightPill,omitempty"`
	HighlightColor string  `json:"highlightColor,omitempty"`
	Rotation       float64 `json:"rotation,omitempty"`
	ScalePeak      float64 `json:"scalePeak,omitempty"`
	Opacity        float64 `json:"opacity,omitempty"`
	YOffsetPct     float64 `json:"yOffsetPct,omitempty"`
	AnimIn         string  `json:"animIn,omitempty"`  // "none" | "fade" | "wipe" | "rise" | "drop" | "snap-together" | "blur-in"
	AnimOut        string  `json:"animOut,omitempty"` // "none" | "fade" | "fade-scale"
	Multiline      bool    `json:"multiline,omitempty"`
}

// CaptionLine represents one timestamped dialogue entry.
// Text MUST remain pure copy-safe dialogue with zero emojis; Emojis holds optional separate recommendations.
type CaptionLine struct {
	ID                string             `json:"id"`
	StartSec          float64            `json:"startSec"`
	EndSec            float64            `json:"endSec"`
	Speaker           string             `json:"speaker"`
	Text              string             `json:"text"`
	Unclear           bool               `json:"unclear,omitempty"`
	Emojis            []string           `json:"emojis,omitempty"`
	Confidence        float64            `json:"confidence,omitempty"`
	Words             []WordTiming       `json:"words,omitempty"`
	Effect            string             `json:"effect,omitempty"`            // "" | "standard" | "countdown" | "scream_escalate" | "slam" | "whisper"
	Placement         string             `json:"placement,omitempty"`         // "" | "lower-center" | "lower-left" | "lower-right"
	Emotion           string             `json:"emotion,omitempty"`           // detected speaker emotion label
	Multiline         bool               `json:"multiline,omitempty"`         // preserve explicit line breaks
	StaticColor       string             `json:"staticColor,omitempty"`       // per-line color override when Static
	StaticAccentColor string             `json:"staticAccentColor,omitempty"` // per-line highlight color override when Static
	Expression        *CaptionExpression `json:"expression,omitempty"`        // non-nil for expressive hotspots; nil = Static baseline
}

// ClipItem represents one candidate, kept, or downloaded clip inside a project.
type ClipItem struct {
	ID               string              `json:"id"`
	VideoID          string              `json:"videoId"`
	Title            string              `json:"title"`
	StartSec         float64             `json:"startSec"`
	EndSec           float64             `json:"endSec"`
	Order            int                 `json:"order"`
	Tags             []string            `json:"tags,omitempty"`
	Reason           string              `json:"reason,omitempty"`
	Source           string              `json:"source"` // "ai" | "manual"
	Status           ClipStatus          `json:"status"`
	CaptionStatus    CaptionStatus       `json:"captionStatus"`
	Verification     VerificationVerdict `json:"verification"`
	VerificationNote string              `json:"verificationNote,omitempty"`
	CommentRefs      []string            `json:"commentRefs,omitempty"`
	VideoFileName    string              `json:"videoFileName,omitempty"`
	VideoPreviewURL  string              `json:"videoPreviewUrl,omitempty"`
	SRTFileName      string              `json:"srtFileName,omitempty"`
	CaptionFileName  string              `json:"captionFileName,omitempty"`
	SpeakerAliases   map[string]string   `json:"speakerAliases,omitempty"`
	Lines            []CaptionLine       `json:"lines,omitempty"`
	CreatedAt        string              `json:"createdAt"`
	UpdatedAt        string              `json:"updatedAt"`
}

// ChatMessage persists one conversational turn inside session.json so reopening a project restores context anywhere.
type ChatMessage struct {
	ID        string `json:"id"`
	Role      string `json:"role"` // "user" | "assistant" | "system"
	Text      string `json:"text"`
	Timestamp string `json:"timestamp"`
	EventTag  string `json:"eventTag,omitempty"` // e.g. "new_video_added" | "clips_updated" | "captions_generated"
}

// ScoutPulse displays concise live reasoning telemetry inside the Clips Studio Convo pane.
type ScoutPulse struct {
	Understanding string `json:"understanding,omitempty"`
	Doing         string `json:"doing,omitempty"`
	Next          string `json:"next,omitempty"`
}

// ScoutOption is one clickable choice in an interactive Clip Scout question card.
type ScoutOption struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Hint        string `json:"hint,omitempty"`
	Recommended bool   `json:"recommended,omitempty"`
}

// ScoutQuestion renders one interactive clarifying question directly inside the Convo pane.
type ScoutQuestion struct {
	ID          string        `json:"id"`
	Prompt      string        `json:"prompt"`
	MultiSelect bool          `json:"multiSelect,omitempty"`
	Options     []ScoutOption `json:"options,omitempty"`
}

// Project persists one complete Clips Studio session/project inside <LocalDir>/<FolderName>/session.json.
type Project struct {
	ID                 string            `json:"id"`
	FolderName         string            `json:"folderName"`
	LocalDir           string            `json:"localDir,omitempty"`
	Title              string            `json:"title"`
	Goal               string            `json:"goal,omitempty"`
	CreatedAt          string            `json:"createdAt"`
	UpdatedAt          string            `json:"updatedAt"`
	DriveFolderID      string            `json:"driveFolderId,omitempty"`
	DriveURL           string            `json:"driveUrl,omitempty"`
	SyncStatus         SyncStatus        `json:"syncStatus"`
	HasLocal           bool              `json:"hasLocal"`
	HasDrive           bool              `json:"hasDrive"`
	HeadConversationID string            `json:"headConversationId,omitempty"`
	PendingEvents      []string          `json:"pendingEvents,omitempty"`
	Pulse              ScoutPulse        `json:"pulse,omitempty"`
	PendingQuestions   []ScoutQuestion   `json:"pendingQuestions,omitempty"`
	ChatLog            []ChatMessage     `json:"chatLog,omitempty"`
	Videos             []VideoSource     `json:"videos,omitempty"`
	Clips              []ClipItem        `json:"clips,omitempty"`
	SpeakerAliases     map[string]string `json:"speakerAliases,omitempty"`
	ContentIdeas       []string          `json:"contentIdeas,omitempty"`
}

// ProjectSummary is a lightweight card row for the Project Switcher and Clip Captions rail.
type ProjectSummary struct {
	ID             string     `json:"id"`
	FolderName     string     `json:"folderName"`
	LocalDir       string     `json:"localDir,omitempty"`
	Title          string     `json:"title"`
	Goal           string     `json:"goal,omitempty"`
	CreatedAt      string     `json:"createdAt"`
	UpdatedAt      string     `json:"updatedAt"`
	VideoCount     int        `json:"videoCount"`
	ClipCount      int        `json:"clipCount"`
	DownloadedCnt  int        `json:"downloadedCount"`
	ReadyCapCount  int        `json:"readyCaptionCount"`
	UsedCapCount   int        `json:"usedCaptionCount"`
	DriveFolderID  string     `json:"driveFolderId,omitempty"`
	DriveURL       string     `json:"driveUrl,omitempty"`
	SyncStatus     SyncStatus `json:"syncStatus"`
	HasLocal       bool       `json:"hasLocal"`
	HasDrive       bool       `json:"hasDrive"`
	Clips          []ClipRef  `json:"clips,omitempty"`
}

// ClipRef is a compact clip entry shown inside the collapsed/expanded Clip Captions rail.
type ClipRef struct {
	ID            string        `json:"id"`
	VideoID       string        `json:"videoId"`
	Title         string        `json:"title"`
	StartSec      float64       `json:"startSec"`
	EndSec        float64       `json:"endSec"`
	Status        ClipStatus    `json:"status"`
	CaptionStatus CaptionStatus `json:"captionStatus"`
	LineCount     int           `json:"lineCount"`
}

// ScanState is the merged Local + Google Drive view of all Clips Studio projects.
type ScanState struct {
	LocalDir        string           `json:"localDir"`
	DriveFolderID   string           `json:"driveFolderId"`
	DriveFolderName string           `json:"driveFolderName"`
	DriveConnected  bool             `json:"driveConnected"`
	LastSyncedAt    string           `json:"lastSyncedAt,omitempty"`
	TotalProjects   int              `json:"totalProjects"`
	OutOfSyncCount  int              `json:"outOfSyncCount"`
	Error           string           `json:"error,omitempty"`
	Projects        []ProjectSummary `json:"projects"`
}

// LedgerEntry records the synced baseline of one file inside a project folder (excluding cache/).
type LedgerEntry struct {
	LocalSizeBytes int64  `json:"localSizeBytes"`
	DriveSizeBytes int64  `json:"driveSizeBytes"`
	DriveFileID    string `json:"driveFileId"`
	ModifiedTime   string `json:"modifiedTime,omitempty"`
	SyncedAt       string `json:"syncedAt"`
}

// ActionResult reports the outcome of a project sync or delete action.
type ActionResult struct {
	Action    string    `json:"action"`
	Succeeded int       `json:"succeeded"`
	Skipped   int       `json:"skipped"`
	Failed    int       `json:"failed"`
	Message   string    `json:"message"`
	Details   []string  `json:"details,omitempty"`
	State     ScanState `json:"state"`
}
