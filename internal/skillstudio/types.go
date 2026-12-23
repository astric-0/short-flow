package skillstudio

import (
	"short-flow/internal/store"
	"short-flow/internal/studio"
)

// SkillKind classifies where a skill lives and how updates treat it.
type SkillKind string

const (
	KindBuiltin  SkillKind = "builtin"
	KindCustom   SkillKind = "custom"
	KindExternal SkillKind = "external"
)

// SkillRecord represents one inspectable/editable skill inside Skill Studio.
type SkillRecord struct {
	Key                    string                    `json:"key"`
	Kind                   SkillKind                 `json:"kind"`
	Slug                   string                    `json:"slug"`
	Name                   string                    `json:"name"`
	Description            string                    `json:"description"`
	FilePath               string                    `json:"filePath"`
	AgentDirName           string                    `json:"agentDirName,omitempty"`
	AgentInstalledPath     string                    `json:"agentInstalledPath,omitempty"`
	AgentSynced            bool                      `json:"agentSynced"`
	IsCustomized           bool                      `json:"isCustomized"`
	Markdown               string                    `json:"markdown"`
	BuiltinDefaultMarkdown string                    `json:"builtinDefaultMarkdown,omitempty"`
	SessionCount           int                       `json:"sessionCount"`
	Workflow               *store.CustomWorkflowSpec `json:"workflow,omitempty"`
}

// SkillRecommendation is an actionable suggestion returned by the AI Skill Architect.
type SkillRecommendation struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	Rationale       string `json:"rationale"`
	SuggestedAction string `json:"suggestedAction"` // "update_skill" | "create_skill" | "extend_existing"
	TargetSkillKey  string `json:"targetSkillKey,omitempty"`
	DraftPrompt     string `json:"draftPrompt"`
}

// SessionFinding captures one observed frustration, flow-change, stop, or removal signal from past Studio sessions.
type SessionFinding struct {
	SessionID      string `json:"sessionId"`
	SessionTitle   string `json:"sessionTitle"`
	SignalType     string `json:"signalType"` // "frustration" | "flow_change" | "removal" | "stop" | "error" | "repeat_pattern"
	Evidence       string `json:"evidence"`
	Recommendation string `json:"recommendation"`
}

// ConvoMessage stores one conversational turn inside Skill Studio's Center Pane.
type ConvoMessage struct {
	ID              string                `json:"id"`
	Role            string                `json:"role"` // "user" | "assistant"
	Mode            string                `json:"mode"` // "chat" | "draft" | "session_audit" | "discover_sessions"
	Text            string                `json:"text"`
	Timestamp       string                `json:"timestamp"`
	Recommendations []SkillRecommendation `json:"recommendations,omitempty"`
	SessionFindings []SessionFinding      `json:"sessionFindings,omitempty"`
	Draft           *AuthorDraft          `json:"draft,omitempty"`
	DraftApplied    bool                  `json:"draftApplied,omitempty"`
}

// ConvoThread persists one ongoing conversation bound to a skill key (or "new").
type ConvoThread struct {
	ThreadKey          string         `json:"threadKey"`
	SkillKey           string         `json:"skillKey,omitempty"`
	HeadConversationID string         `json:"headConversationId,omitempty"`
	Messages           []ConvoMessage `json:"messages"`
	UpdatedAt          string         `json:"updatedAt,omitempty"`
}

// StudioState returns the complete Skill Studio view state.
type StudioState struct {
	Layouts             []studio.AILayoutSpec  `json:"layouts"`
	Skills              []SkillRecord          `json:"skills"`
	Threads             map[string]ConvoThread `json:"threads,omitempty"`
	TotalStudioSessions int                    `json:"totalStudioSessions"`
	AgentSkillsRoot     string                 `json:"agentSkillsRoot,omitempty"`
}

// SaveSkillRequest creates or updates a built-in override, custom Studio skill, or external skill.
type SaveSkillRequest struct {
	Key                string                       `json:"key,omitempty"`
	Kind               SkillKind                    `json:"kind"`
	Slug               string                       `json:"slug"`
	Name               string                       `json:"name"`
	Description        string                       `json:"description"`
	Badge              string                       `json:"badge,omitempty"`
	LayoutID           string                       `json:"layoutId"`
	StarterPrompt      string                       `json:"starterPrompt,omitempty"`
	StarterPlaceholder string                       `json:"starterPlaceholder,omitempty"`
	StarterOptions     []store.CustomWorkflowOption `json:"starterOptions,omitempty"`
	Phases             []store.CustomWorkflowPhase  `json:"phases,omitempty"`
	Markdown           string                       `json:"markdown"`
	SyncToAgent        bool                         `json:"syncToAgent"`
}

// SaveSkillResult returns refreshed state alongside the canonical saved record key.
type SaveSkillResult struct {
	State    StudioState `json:"state"`
	SavedKey string      `json:"savedKey"`
}

// ConvoRequest sends a user message or opt-in session-analysis command to Skill Studio's Architect.
type ConvoRequest struct {
	ThreadKey         string `json:"threadKey"`
	SkillKey          string `json:"skillKey,omitempty"`
	Mode              string `json:"mode"` // "chat" | "draft" | "session_audit" | "discover_sessions"
	Message           string `json:"message"`
	CurrentMarkdown   string `json:"currentMarkdown,omitempty"`
	PreferredLayoutID string `json:"preferredLayoutId,omitempty"`
}

// AuthorRequest asks the active AI agent to design or modify a skill and recommend the best AI Layout.
type AuthorRequest struct {
	SkillKey          string `json:"skillKey,omitempty"`
	GoalPrompt        string `json:"goalPrompt"`
	CurrentMarkdown   string `json:"currentMarkdown,omitempty"`
	PreferredLayoutID string `json:"preferredLayoutId,omitempty"`
}

// AuthorDraft holds the AI-proposed skill definition, recommended layout, rationale, and SKILL.md body.
type AuthorDraft struct {
	Slug                string                       `json:"slug"`
	Name                string                       `json:"name"`
	Description         string                       `json:"description"`
	RecommendedLayoutID string                       `json:"recommendedLayoutId"`
	LayoutRationale     string                       `json:"layoutRationale"`
	Badge               string                       `json:"badge,omitempty"`
	StarterPrompt       string                       `json:"starterPrompt,omitempty"`
	StarterPlaceholder  string                       `json:"starterPlaceholder,omitempty"`
	StarterOptions      []store.CustomWorkflowOption `json:"starterOptions,omitempty"`
	Phases              []store.CustomWorkflowPhase  `json:"phases,omitempty"`
	Markdown            string                       `json:"markdown"`
	Summary             string                       `json:"summary"`
}

// ArchitectTurnResponse is the structured output produced by the AI Skill Architect on each convo turn.
type ArchitectTurnResponse struct {
	Reply           string                `json:"reply"`
	Recommendations []SkillRecommendation `json:"recommendations,omitempty"`
	SessionFindings []SessionFinding      `json:"sessionFindings,omitempty"`
	ProposedDraft   *AuthorDraft          `json:"proposedDraft,omitempty"`
}

// SessionTurnTrace captures condensed user signals from one Studio checkpoint without bloating prompt size.
type SessionTurnTrace struct {
	Index            int      `json:"index"`
	BranchID         string   `json:"branchId"`
	PhaseID          string   `json:"phaseId,omitempty"`
	UserWriteIn      string   `json:"userWriteIn,omitempty"`
	SelectedAnswers  []string `json:"selectedAnswers,omitempty"`
	AgentTurnSummary string   `json:"agentTurnSummary,omitempty"`
}

// SessionDigest summarizes one past Studio session for opt-in Skill Authoring / Frustration audits.
type SessionDigest struct {
	SessionID          string             `json:"sessionId"`
	Title              string             `json:"title"`
	WorkflowID         string             `json:"workflowId"`
	Status             string             `json:"status"`
	UpdatedAt          string             `json:"updatedAt"`
	TurnCount          int                `json:"turnCount"`
	BranchCount        int                `json:"branchCount"`
	RewindOrRestart    bool               `json:"rewindOrRestart"`
	LastError          string             `json:"lastError,omitempty"`
	DeniedPermissions  []string           `json:"deniedPermissions,omitempty"`
	UserRemovals       []string           `json:"userRemovals,omitempty"`
	FrustrationSignals []string           `json:"frustrationSignals,omitempty"`
	Turns              []SessionTurnTrace `json:"turns,omitempty"`
}
