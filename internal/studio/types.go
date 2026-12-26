package studio

import (
	"context"
	"short-flow/internal/notes"
	"short-flow/internal/store"
)

// SessionStatus tracks the lifecycle of one interactive Studio session.
type SessionStatus string

const (
	StatusIdle         SessionStatus = "idle"
	StatusRunning      SessionStatus = "running"
	StatusWaitingInput SessionStatus = "waiting_input"
	StatusCompleted    SessionStatus = "completed"
	StatusStopped      SessionStatus = "stopped"
	StatusError        SessionStatus = "error"
)

// WorkflowPreset describes a launchable starter workflow in AI Studio.
type WorkflowPreset struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	DefaultSkill string `json:"defaultSkill,omitempty"`
	Badge        string `json:"badge,omitempty"`
}

// PhaseNode represents a dynamic runtime phase declared/updated by the agent.
type PhaseNode struct {
	ID        string         `json:"id"`
	Title     string         `json:"title"`
	Status    string         `json:"status"` // "pending" | "active" | "completed" | "skipped"
	Summary   string         `json:"summary,omitempty"`
	SubPhases []SubPhaseNode `json:"subPhases,omitempty"`
}

// SubPhaseNode represents a dynamic sub-step inside a runtime phase.
type SubPhaseNode struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"` // "pending" | "active" | "completed" | "skipped"
	Note   string `json:"note,omitempty"`
}

// PulseEvent captures one compact real-time telemetry event for Left Bottom Agent Pulse.
type PulseEvent struct {
	Kind      string `json:"kind"` // "thought" | "tool" | "update" | "info" | "warn"
	Detail    string `json:"detail"`
	ToolName  string `json:"toolName,omitempty"`
	Timestamp string `json:"timestamp"`
}

// PermissionRequest records an unapproved MCP/tool rule caught mid-turn for user decision in Pulse.
type PermissionRequest struct {
	Rule        string `json:"rule"` // e.g. "mcp(photopea/*)"
	ToolName    string `json:"toolName,omitempty"`
	ServerName  string `json:"serverName,omitempty"`
	MCPToolName string `json:"mcpToolName,omitempty"`
	Reason      string `json:"reason"`
	Status      string `json:"status"` // "pending" | "allowed_session" | "allowed_always" | "denied"
	RequestedAt string `json:"requestedAt"`
}

// PulseState powers the Left Bottom Agent Pulse panel with concise understanding/action status.
type PulseState struct {
	Understanding string       `json:"understanding"`
	Doing         string       `json:"doing"`
	Next          string       `json:"next"`
	CurrentTool   string       `json:"currentTool,omitempty"`
	UpdatedAt     string       `json:"updatedAt,omitempty"`
	RecentEvents  []PulseEvent `json:"recentEvents,omitempty"`
}

// QuestionOption is one clickable choice in a focused question card.
type QuestionOption struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Hint        string `json:"hint,omitempty"`
	Recommended bool   `json:"recommended,omitempty"`
}

// QuestionItem represents one focused question shown individually in the Center Pane.
type QuestionItem struct {
	ID          string           `json:"id"`
	Prompt      string           `json:"prompt"`
	Detail      string           `json:"detail,omitempty"`
	Kind        string           `json:"kind"` // "single" | "multi" | "text"
	MultiSelect bool             `json:"multiSelect,omitempty"`
	AllowWriteIn bool            `json:"allowWriteIn"`
	Placeholder string           `json:"placeholder,omitempty"`
	Options     []QuestionOption `json:"options,omitempty"`
}

// SelectedAssetItem displays a chosen asset on the Right Pane alongside its role and educational rationale.
type SelectedAssetItem struct {
	ID          string `json:"id"`
	PhaseID     string `json:"phaseId,omitempty"`
	Name        string `json:"name"`
	Key         string `json:"key,omitempty"`
	LocalPath   string `json:"localPath"`
	DriveFileID string `json:"driveFileId,omitempty"`
	Role        string `json:"role"`    // "background" | "hero" | "font_style" | "badge" | "signature" | "reference" | "*_reference" | "layout_reference" | "other"
	Purpose     string `json:"purpose"` // Clear explanation of why/how this asset is used
	PreviewURL  string `json:"previewUrl,omitempty"`
	Source      string `json:"source,omitempty"` // "local" | "drive" | "synced"
	Locked      bool   `json:"locked,omitempty"`
}

// BlueprintLayer describes one visual composition layer in bottom-to-top order.
type BlueprintLayer struct {
	Order      int    `json:"order"`
	PhaseID    string `json:"phaseId,omitempty"`
	Name       string `json:"name"`
	Role       string `json:"role"`
	Text       string `json:"text,omitempty"`
	SourcePath string `json:"sourcePath,omitempty"`
	PreviewURL string `json:"previewUrl,omitempty"`
	FontSpec   string `json:"fontSpec,omitempty"`
	Treatment  string `json:"treatment,omitempty"`
	Locked     bool   `json:"locked,omitempty"`
}

// OutputItem renders an agent output card in the Right Pane (copy blocks, markdown, image previews, links).
type OutputItem struct {
	ID         string `json:"id"`
	PhaseID    string `json:"phaseId,omitempty"`
	Kind       string `json:"kind"` // "copy" | "markdown" | "image" | "file"
	Title      string `json:"title"`
	Subtitle   string `json:"subtitle,omitempty"`
	Content    string `json:"content,omitempty"`
	LocalPath  string `json:"localPath,omitempty"`
	PreviewURL string `json:"previewUrl,omitempty"`
	Badge      string `json:"badge,omitempty"`
	Locked     bool   `json:"locked,omitempty"`
}

// UIAction declares an allowlisted safe UI trigger surfaced on the Right Pane.
type UIAction struct {
	ID          string `json:"id"`
	PhaseID     string `json:"phaseId,omitempty"`
	Label       string `json:"label"`
	Kind        string `json:"kind"` // "open_photopea" | "open_path" | "open_url" | "approve_gate" | "restart_phase" | "custom"
	Target      string `json:"target,omitempty"`
	Description string `json:"description,omitempty"`
}

// RightPaneState holds the guardrailed dynamic canvas rendered in the Right Pane.
type RightPaneState struct {
	Title           string              `json:"title"`
	Subtitle        string              `json:"subtitle,omitempty"`
	LinkedPhaseIDs  []string            `json:"linkedPhaseIds,omitempty"`
	JoinedTabTitle  string              `json:"joinedTabTitle,omitempty"`
	SelectedAssets  []SelectedAssetItem `json:"selectedAssets,omitempty"`
	BlueprintLayers []BlueprintLayer    `json:"blueprintLayers,omitempty"`
	Outputs         []OutputItem        `json:"outputs,omitempty"`
	Actions         []UIAction          `json:"actions,omitempty"`
}

// RightPanePatch allows either full replacement or targeted incremental updates per turn.
type RightPanePatch struct {
	Title            *string               `json:"title,omitempty"`
	Subtitle         *string               `json:"subtitle,omitempty"`
	LinkedPhaseIDs   []string              `json:"linkedPhaseIds,omitempty"`
	JoinedTabTitle   *string               `json:"joinedTabTitle,omitempty"`
	SelectedAssets   []SelectedAssetItem   `json:"selectedAssets,omitempty"`
	BlueprintLayers  []BlueprintLayer      `json:"blueprintLayers,omitempty"`
	BlueprintResults []BlueprintItemResult `json:"blueprintResults,omitempty"`
	Outputs          []OutputItem          `json:"outputs,omitempty"`
	Actions          []UIAction            `json:"actions,omitempty"`
	ReplaceAssets    bool                  `json:"replaceAssets,omitempty"`
	ReplaceLayers    bool                  `json:"replaceLayers,omitempty"`
	ReplaceOutputs   bool                  `json:"replaceOutputs,omitempty"`
	ReplaceActions   bool                  `json:"replaceActions,omitempty"`
}

// TurnOutputEnvelope is the strict validated JSON contract returned by an agent turn.
type TurnOutputEnvelope struct {
	SessionTitle     string          `json:"sessionTitle,omitempty"`
	Status           string          `json:"status,omitempty"` // "waiting_input" | "completed"
	TurnSummary      string          `json:"turnSummary"`
	Pulse            *PulseState     `json:"pulse,omitempty"`
	Phases           []PhaseNode     `json:"phases,omitempty"`
	ActivePhaseID    string          `json:"activePhaseId,omitempty"`
	ActiveSubPhaseID string          `json:"activeSubPhaseId,omitempty"`
	Questions        []QuestionItem  `json:"questions,omitempty"`
	RightPane        *RightPanePatch `json:"rightPane,omitempty"`
	ContextPatch     map[string]any  `json:"contextPatch,omitempty"`
}

// LivePatchEvent is one NDJSON line optionally emitted mid-turn by the agent into live.jsonl.
type LivePatchEvent struct {
	Type            string               `json:"type"` // "pulse" | "phases" | "select_asset" | "blueprint_layer" | "blueprint_result" | "output" | "summary"
	Understanding   string               `json:"understanding,omitempty"`
	Doing           string               `json:"doing,omitempty"`
	Next            string               `json:"next,omitempty"`
	Summary         string               `json:"summary,omitempty"`
	Phases          []PhaseNode          `json:"phases,omitempty"`
	ActivePhaseID   string               `json:"activePhaseId,omitempty"`
	ActiveSubID     string               `json:"activeSubPhaseId,omitempty"`
	Asset           *SelectedAssetItem   `json:"asset,omitempty"`
	Layer           *BlueprintLayer      `json:"layer,omitempty"`
	BlueprintResult *BlueprintItemResult `json:"result,omitempty"`
	Output          *OutputItem          `json:"output,omitempty"`
}

// TurnAttachment represents a local or hydrated-Drive file dropped into the active turn.
type TurnAttachment struct {
	Key         string `json:"key,omitempty"`
	Name        string `json:"name"`
	LocalPath   string `json:"localPath"`
	RelDir      string `json:"relDir,omitempty"`
	Source      string `json:"source"` // "local" | "drive" | "synced" | "external"
	Role        string `json:"role,omitempty"`
	Category    string `json:"category,omitempty"`
	PreviewKind string `json:"previewKind,omitempty"`
	PreviewURL  string `json:"previewUrl,omitempty"`
}

// AnswerSubmission holds the user's answer to one focused question plus optional write-in text.
type AnswerSubmission struct {
	QuestionID  string   `json:"questionId"`
	Prompt      string   `json:"prompt,omitempty"`
	OptionIDs   []string `json:"optionIds,omitempty"`
	OptionTexts []string `json:"optionTexts,omitempty"`
	WriteIn     string   `json:"writeIn,omitempty"`
}

// SubmitTurnRequest is passed from the UI to advance an interactive Studio session.
type SubmitTurnRequest struct {
	SessionID   string             `json:"sessionId"`
	WriteIn     string             `json:"writeIn"`
	Answers     []AnswerSubmission `json:"answers,omitempty"`
	Attachments []TurnAttachment   `json:"attachments,omitempty"`
	Blueprint   *BlueprintInput    `json:"blueprint,omitempty"`
	Brief       *CreativeBrief     `json:"brief,omitempty"`
}

// BlueprintItemResult tracks the AI's produced output/status against a user BlueprintItem,
// or introduces a genuinely new AI-created asset when Origin == "ai".
type BlueprintItemResult struct {
	ItemID           string `json:"itemId"`
	Status           string `json:"status"` // "pending" | "adapted" | "generated" | "used_as_is" | "flagged"
	ResultPath       string `json:"resultPath,omitempty"`
	ResultPreviewURL string `json:"resultPreviewUrl,omitempty"`
	Summary          string `json:"summary,omitempty"`
	Origin           string `json:"origin,omitempty"`       // optional: "ai" when adding a new standalone asset
	SourcePath       string `json:"sourcePath,omitempty"`   // optional: file path for new origin:"ai" item
	SourceName       string `json:"sourceName,omitempty"`   // optional display name for new origin:"ai" item
	Role             string `json:"role,omitempty"`         // optional canonical role for new or auto-classified items
	Mode             string `json:"mode,omitempty"`         // optional mode for new origin:"ai" item
	Purpose          string `json:"purpose,omitempty"`      // optional AI rationale
	ParentItemID     string `json:"parentItemId,omitempty"` // optional parent link
}

// BlueprintItem describes one user-supplied or AI-created asset or reference on the unified Blueprint Board.
type BlueprintItem struct {
	ID               string               `json:"id"`
	SourcePath       string               `json:"sourcePath"`
	SourceName       string               `json:"sourceName"`
	SourcePreviewURL string               `json:"sourcePreviewUrl,omitempty"`
	Role             string               `json:"role"` // "auto" | "hero" | "background" | "logo" | "text_plate" | "font_style" | "badge" | "signature" | "scrim" | "overlay" | "layout_reference" | "mood_reference"
	Mode             string               `json:"mode"` // adapt|exact|inspo | ai_render_style|photopea_editable | strict|explore
	Tweaks           []string             `json:"tweaks,omitempty"`
	CustomText       string               `json:"customText,omitempty"`
	Placement        string               `json:"placement,omitempty"`
	Note             string               `json:"note,omitempty"`
	Purpose          string               `json:"purpose,omitempty"`
	Origin           string               `json:"origin,omitempty"` // "user" (default) | "ai"
	CreatedByTurn    int                  `json:"createdByTurn,omitempty"`
	ParentItemID     string               `json:"parentItemId,omitempty"`
	Locked           bool                 `json:"locked,omitempty"`
	Result           *BlueprintItemResult `json:"result,omitempty"`
}

// BlueprintInput stores the user's optional Role-Aware Multi-Item Thumbnail Board.
type BlueprintInput struct {
	CompositionStyle string          `json:"compositionStyle,omitempty"` // "auto" | "big-face-hook" | "split-before-after" | "object-spotlight" | "vs-tier" | "clean-irl"
	Items            []BlueprintItem `json:"items,omitempty"`
}

// CreativeBrief stores lightweight optional intent pills riding alongside a Studio session.
type CreativeBrief struct {
	Energy    string `json:"energy,omitempty"`    // "" | "clean" | "bold" | "high-click"
	ThumbText string `json:"thumbText,omitempty"` // "" | "short" | "none"
}

// DecisionLogEntry captures one compact prior turn summary for stateless turn continuity.
type DecisionLogEntry struct {
	Index   int    `json:"index"`
	PhaseID string `json:"phaseId,omitempty"`
	User    string `json:"user,omitempty"`
	Summary string `json:"summary"`
}

// TurnInputEnvelope is written to disk so `agy` receives bounded context, UI contract limits, and user input cleanly.
type TurnInputEnvelope struct {
	SchemaVersion      int                 `json:"schemaVersion"`
	SessionID          string              `json:"sessionId"`
	WorkflowID         string              `json:"workflowId"`
	TurnNumber         int                 `json:"turnNumber"`
	AssetsRootDir      string              `json:"assetsRootDir,omitempty"`
	NotesRootDir       string              `json:"notesRootDir,omitempty"`
	RecentNotes        []notes.NoteSummary `json:"recentNotes,omitempty"`
	ChannelProfilePath string              `json:"channelProfilePath,omitempty"`
	StudioSkillPath    string              `json:"studioSkillPath,omitempty"`
	WorkflowSkillPath  string              `json:"workflowSkillPath,omitempty"`
	LiveEventsPath     string              `json:"liveEventsPath"`
	OutputPath         string              `json:"outputPath"`
	UserMessage        string              `json:"userMessage,omitempty"`
	Answers            []AnswerSubmission  `json:"answers,omitempty"`
	Attachments        []TurnAttachment    `json:"attachments,omitempty"`
	DecisionLog        []DecisionLogEntry  `json:"decisionLog,omitempty"`
	CurrentPhases      []PhaseNode         `json:"currentPhases,omitempty"`
	ActivePhaseID      string              `json:"activePhaseId,omitempty"`
	ActiveSubPhaseID   string              `json:"activeSubPhaseId,omitempty"`
	CurrentRightPane   RightPaneState      `json:"currentRightPane"`
	LockedContext      map[string]any      `json:"lockedContext,omitempty"`
	UserLockedItems    []string            `json:"userLockedItems,omitempty"`
	UserRemovals       []string            `json:"userRemovals,omitempty"`
	BlueprintInput     *BlueprintInput     `json:"blueprintInput,omitempty"`
	CreativeBrief      *CreativeBrief      `json:"creativeBrief,omitempty"`
	PhotopeaStatus     *PhotopeaStatus     `json:"photopeaStatus,omitempty"`
	QAGridEndpoint     string              `json:"qaGridEndpoint,omitempty"`
	UICapabilities     map[string]any      `json:"uiCapabilities"`
}

// Checkpoint records one complete turn snapshot for non-linear question jump-back and phase restarts.
type Checkpoint struct {
	ID                string             `json:"id"`
	BranchID          string             `json:"branchId"`
	Index             int                `json:"index"`
	CreatedAt         string             `json:"createdAt"`
	PhaseID           string             `json:"phaseId,omitempty"`
	SubPhaseID        string             `json:"subPhaseId,omitempty"`
	TurnSummary       string             `json:"turnSummary"`
	UserWriteIn       string             `json:"userWriteIn,omitempty"`
	SubmittedAnswers  []AnswerSubmission `json:"submittedAnswers,omitempty"`
	Attachments       []TurnAttachment   `json:"attachments,omitempty"`
	PulseSnapshot     PulseState         `json:"pulseSnapshot"`
	PhasesSnapshot    []PhaseNode        `json:"phasesSnapshot,omitempty"`
	QuestionsSnapshot []QuestionItem     `json:"questionsSnapshot,omitempty"`
	RightPaneSnapshot RightPaneState     `json:"rightPaneSnapshot"`
	ContextSnapshot   map[string]any     `json:"contextSnapshot,omitempty"`
}

// Session persists one complete multi-phase, checkpointed AI Studio session on disk.
type Session struct {
	ID                 string              `json:"id"`
	Title              string              `json:"title"`
	WorkflowID         string              `json:"workflowId"`
	CreatedAt          string              `json:"createdAt"`
	UpdatedAt          string              `json:"updatedAt"`
	Status             SessionStatus       `json:"status"`
	ActiveBranchID     string              `json:"activeBranchId"`
	Phases             []PhaseNode         `json:"phases,omitempty"`
	ActivePhaseID      string              `json:"activePhaseId,omitempty"`
	ActiveSubPhaseID   string              `json:"activeSubPhaseId,omitempty"`
	TurnSummary        string              `json:"turnSummary,omitempty"`
	Pulse              PulseState          `json:"pulse"`
	PendingQuestions   []QuestionItem      `json:"pendingQuestions,omitempty"`
	RightPane          RightPaneState      `json:"rightPane"`
	Blueprint          *BlueprintInput     `json:"blueprint,omitempty"`
	Brief              *CreativeBrief      `json:"brief,omitempty"`
	Context            map[string]any      `json:"context,omitempty"`
	UserRemovals       []string            `json:"userRemovals,omitempty"`
	ExcludedAssets     []string            `json:"excludedAssets,omitempty"`
	Checkpoints        []Checkpoint        `json:"checkpoints,omitempty"`
	AllowedPermissions []string            `json:"allowedPermissions,omitempty"`
	PendingPermissions []PermissionRequest `json:"pendingPermissions,omitempty"`
	LastTurnInput      *SubmitTurnRequest  `json:"lastTurnInput,omitempty"`
	LastError          string              `json:"lastError,omitempty"`
}

// LocalFileEntry represents one item returned by Local Folder browsing in the Left Explorer.
type LocalFileEntry struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	IsDir       bool   `json:"isDir"`
	SizeBytes   int64  `json:"sizeBytes"`
	ModifiedAt  string `json:"modifiedAt"`
	PreviewKind string `json:"previewKind"`
	PreviewURL  string `json:"previewUrl,omitempty"`
}

// LocalBrowseResult lists one local directory's contents for the Left Mini Explorer.
type LocalBrowseResult struct {
	Dir        string           `json:"dir"`
	ParentDir  string           `json:"parentDir,omitempty"`
	Entries    []LocalFileEntry `json:"entries"`
	Error      string           `json:"error,omitempty"`
}

// AgentRunParams specifies active runtime agent configuration passed when submitting a Studio turn.
type AgentRunParams struct {
	Agent              store.AgentConfig
	Model              string
	Effort             string
	AssetsRootDir      string
	NotesRootDir       string
	RecentNotes        []notes.NoteSummary
	ChannelProfilePath string
	ExtraDirs          []string
	HydrateAsset       func(ctx context.Context, itemKey string) (TurnAttachment, error)
}
