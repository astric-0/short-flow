package store

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"short-flow/skills"
	"strings"
	"sync"
)

// LearningEntry records one human review/edit/regeneration delta in learnings.jsonl.
type LearningEntry struct {
	Timestamp            string   `json:"timestamp"`
	ShortID              string   `json:"shortId"`
	AgentID              string   `json:"agentId,omitempty"`
	PresetID             string   `json:"presetId,omitempty"`
	AISuggestedTitles    []string `json:"aiSuggestedTitles,omitempty"`
	FinalTitle           string   `json:"finalTitle"`
	ChosenIndex          int      `json:"chosenIndex"`
	ClientEdited         bool     `json:"clientEdited"`
	ReasonTags           []string `json:"reasonTags,omitempty"`
	RegenerationFeedback []string `json:"regenerationFeedback,omitempty"`
	FinalTags            []string `json:"finalTags,omitempty"`
	Action               string   `json:"action"` // "ready" | "edited" | "regenerate" | "uploaded"
}

// BrandProfile holds the 4 compact auto-filled (and user-editable) Channel DNA fields
// compiled into channel-profile.md. Legacy sub-fields are preserved gracefully if present.
type BrandProfile struct {
	NicheAndAudience    string   `json:"nicheAndAudience"`
	VoiceAndTone        string   `json:"voiceAndTone,omitempty"`
	TitleTargetChars    int      `json:"titleTargetChars"`
	HookStyles          []string `json:"hookStyles,omitempty"`
	IncludeShortsTag    bool     `json:"includeShortsTag"`
	DescriptionTemplate string   `json:"descriptionTemplate,omitempty"`
	BannedPhrases       []string `json:"bannedPhrases,omitempty"`
	WinningExamples     []string `json:"winningExamples"`
	AvoidExamples       []string `json:"avoidExamples,omitempty"`
	AvoidAndCTA         string   `json:"avoidAndCta"`
	AnalyticsNotes      string   `json:"analyticsNotes"`
}

// StylePreset describes a reusable packaging format/angle preset (e.g. Tutorial, Story).
type StylePreset struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	HookStyles   []string `json:"hookStyles"`
	Instructions string   `json:"instructions"`
}

// SkillStatus reports the state of ShortFlow's two-layer Skill files.
type SkillStatus struct {
	CoreSkillPath       string `json:"coreSkillPath"`
	AuditSkillPath      string `json:"auditSkillPath"`
	MaintainerSkillPath string `json:"maintainerSkillPath"`
	AgentSkillPath      string `json:"agentSkillPath"`
	AgentSkillInstalled bool   `json:"agentSkillInstalled"`
	ChannelProfilePath  string `json:"channelProfilePath"`
	LearningsPath       string `json:"learningsPath"`
	LearningsCount      int    `json:"learningsCount"`
}

// CustomWorkflowPhase defines one starter phase declared by a Skill Studio workflow.
type CustomWorkflowPhase struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// CustomWorkflowOption defines one starter quick-pick option for a custom Skill Studio workflow.
type CustomWorkflowOption struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Hint        string `json:"hint,omitempty"`
	Recommended bool   `json:"recommended,omitempty"`
}

// CustomWorkflowSpec links a custom Skill Studio SKILL.md to a ShortFlow AI layout (e.g. "studio-3pane").
type CustomWorkflowSpec struct {
	ID                 string                 `json:"id"`
	Slug               string                 `json:"slug"`
	Name               string                 `json:"name"`
	Description        string                 `json:"description"`
	Badge              string                 `json:"badge,omitempty"`
	LayoutID           string                 `json:"layoutId"` // "studio-3pane" | "none"
	StarterPrompt      string                 `json:"starterPrompt,omitempty"`
	StarterPlaceholder string                 `json:"starterPlaceholder,omitempty"`
	StarterOptions     []CustomWorkflowOption `json:"starterOptions,omitempty"`
	Phases             []CustomWorkflowPhase  `json:"phases,omitempty"`
	CreatedAt          string                 `json:"createdAt,omitempty"`
	UpdatedAt          string                 `json:"updatedAt,omitempty"`
}

// BuiltinSkillSpec describes one embedded ShortFlow skill and where it lives on disk.
type BuiltinSkillSpec struct {
	Key            string
	AgentDirName   string
	DisplayName    string
	Description    string
	LayoutID       string
	DefaultPath    string
	DefaultContent string
}

// SkillStore manages the updatable embedded SKILL.md alongside preserved client memory files and user overrides.
type SkillStore struct {
	mu            sync.Mutex
	baseDir       string
	agentSkillDir string
}

// NewSkillStore builds a SkillStore for baseDir/skill and optional external agentSkillDir.
func NewSkillStore(baseDir, agentSkillDir string) *SkillStore {
	return &SkillStore{
		baseDir:       filepath.Join(baseDir, "skill"),
		agentSkillDir: agentSkillDir,
	}
}

// BaseDir returns the root ShortFlow skill directory (%LOCALAPPDATA%/short-flow/skill).
func (s *SkillStore) BaseDir() string {
	return s.baseDir
}

// AgentSkillsRoot returns the parent directory containing agent skill folders (e.g. ~/.gemini/config/skills).
func (s *SkillStore) AgentSkillsRoot() string {
	if strings.TrimSpace(s.agentSkillDir) == "" {
		return ""
	}
	return filepath.Dir(s.agentSkillDir)
}

// BuiltinSkillSpecs returns ShortFlow's embedded skills ordered cleanly for Skill Studio.
func (s *SkillStore) BuiltinSkillSpecs() []BuiltinSkillSpec {
	return []BuiltinSkillSpec{
		{
			Key:            "shortflow-go-live-prep",
			AgentDirName:   "shortflow-go-live-prep",
			DisplayName:    "Go-Live Prep",
			Description:    "3-phase livestream prep: Packaging copy + Photopea/AI Thumbnail Studio + Promo & Notes save.",
			LayoutID:       "studio-3pane",
			DefaultPath:    filepath.Join(s.baseDir, "go-live-prep", "SKILL.md"),
			DefaultContent: skills.GoLivePrepSkill,
		},
		{
			Key:            "shortflow-thumbnail-only",
			AgentDirName:   "shortflow-thumbnail-only",
			DisplayName:    "Thumbnail Only",
			Description:    "Focused 2-phase thumbnail creation via Photopea MCP or AI Full-Blend.",
			LayoutID:       "studio-3pane",
			DefaultPath:    filepath.Join(s.baseDir, "thumbnail-only", "SKILL.md"),
			DefaultContent: skills.ThumbnailOnlySkill,
		},
		{
			Key:            "shortflow-packaging-only",
			AgentDirName:   "shortflow-packaging-only",
			DisplayName:    "Title & Copy",
			Description:    "Title, Thumbnail Concept, Description, Tags, Pinned Chat, Promo & Notes export.",
			LayoutID:       "studio-3pane",
			DefaultPath:    filepath.Join(s.baseDir, "packaging-only", "SKILL.md"),
			DefaultContent: skills.PackagingOnlySkill,
		},
		{
			Key:            "shortflow-studio",
			AgentDirName:   "shortflow-studio",
			DisplayName:    "AI Studio Protocol",
			Description:    "Core 3-pane interactive UI protocol, live.jsonl streaming, and output.json guardrails.",
			LayoutID:       "none",
			DefaultPath:    filepath.Join(s.baseDir, "studio", "SKILL.md"),
			DefaultContent: skills.StudioSkill,
		},
		{
			Key:            "short-flow",
			AgentDirName:   "short-flow",
			DisplayName:    "Shorts Packaging Core",
			Description:    "Packaging skill used by To Be Uploaded Shorts AI metadata runs.",
			LayoutID:       "none",
			DefaultPath:    filepath.Join(s.baseDir, "SKILL.md"),
			DefaultContent: skills.CoreSkill,
		},
		{
			Key:            "short-flow-channel-audit",
			AgentDirName:   "short-flow-channel-audit",
			DisplayName:    "Channel Audit",
			Description:    "Audits live YouTube Analytics + learnings to fill the 4-field Channel Profile.",
			LayoutID:       "none",
			DefaultPath:    filepath.Join(s.baseDir, "channel-audit", "SKILL.md"),
			DefaultContent: skills.ChannelAuditSkill,
		},
		{
			Key:            "short-flow-skill-maintainer",
			AgentDirName:   "short-flow-skill-maintainer",
			DisplayName:    "Skill Maintainer",
			Description:    "Inspects dependencies & ports skills across agy, Claude, Gemini, and Copilot.",
			LayoutID:       "none",
			DefaultPath:    filepath.Join(s.baseDir, "skill-maintainer", "SKILL.md"),
			DefaultContent: skills.SkillMaintainerSkill,
		},
		{
			Key:            "short-flow-asset-organizer",
			AgentDirName:   "short-flow-asset-organizer",
			DisplayName:    "Draft Asset Organizer",
			Description:    "Visual triage, SHA-256 duplicate check, folder routing/creation, and snake_case renaming for Drafts.",
			LayoutID:       "none",
			DefaultPath:    filepath.Join(s.baseDir, "asset-organizer", "SKILL.md"),
			DefaultContent: skills.AssetOrganizerSkill,
		},
		{
			Key:            "shortflow-ai-editor",
			AgentDirName:   "shortflow-ai-editor",
			DisplayName:    "AI Editor & Style Grammar",
			Description:    "Extracts creator editing grammar into Style Profiles and directs CutWire Drift GPU MCP for Shorts & Long-Form edits.",
			LayoutID:       "none",
			DefaultPath:    filepath.Join(s.baseDir, "ai-editor", "SKILL.md"),
			DefaultContent: skills.AIEditorSkill,
		},
	}
}

// OverrideSkillPath returns the user-owned override SKILL.md path for a built-in skill key.
func (s *SkillStore) OverrideSkillPath(key string) string {
	clean := strings.TrimSpace(strings.ToLower(key))
	if clean == "" {
		return ""
	}
	return filepath.Join(s.baseDir, "overrides", clean, "SKILL.md")
}

// EffectiveSkillPath returns the user override path if customized, otherwise the built-in default path.
func (s *SkillStore) EffectiveSkillPath(key string) (string, bool) {
	for _, spec := range s.BuiltinSkillSpecs() {
		if spec.Key == key {
			ovPath := s.OverrideSkillPath(key)
			if ovPath != "" {
				if st, err := os.Stat(ovPath); err == nil && !st.IsDir() && st.Size() > 0 {
					return ovPath, true
				}
			}
			return spec.DefaultPath, false
		}
	}
	return "", false
}

// EffectiveSkillContent reads customized override markdown when present, falling back to the embedded default.
func (s *SkillStore) EffectiveSkillContent(key string) (string, bool) {
	for _, spec := range s.BuiltinSkillSpecs() {
		if spec.Key == key {
			ovPath := s.OverrideSkillPath(key)
			if ovPath != "" {
				if raw, err := os.ReadFile(ovPath); err == nil && len(strings.TrimSpace(string(raw))) > 0 {
					return string(raw), true
				}
			}
			return spec.DefaultContent, false
		}
	}
	return "", false
}

// SaveBuiltinOverride persists a user-owned customization for a built-in skill without touching embedded defaults.
func (s *SkillStore) SaveBuiltinOverride(key, markdown string) (string, error) {
	ovPath := s.OverrideSkillPath(key)
	if ovPath == "" {
		return "", fmt.Errorf("unknown built-in skill %q", key)
	}
	if strings.TrimSpace(markdown) == "" {
		return "", errors.New("skill markdown cannot be empty")
	}
	if err := os.MkdirAll(filepath.Dir(ovPath), 0o755); err != nil {
		return "", err
	}
	norm := strings.ReplaceAll(markdown, "\r\n", "\n")
	if !strings.HasSuffix(norm, "\n") {
		norm += "\n"
	}
	return ovPath, WriteAtomic(ovPath, []byte(norm))
}

// CustomSkillDir returns the directory for one Skill Studio custom skill slug.
func (s *SkillStore) CustomSkillDir(slug string) string {
	return filepath.Join(s.baseDir, "custom", strings.TrimSpace(strings.ToLower(slug)))
}

// ListCustomWorkflows returns all user-created Skill Studio skills and workflow bindings.
func (s *SkillStore) ListCustomWorkflows() []CustomWorkflowSpec {
	root := filepath.Join(s.baseDir, "custom")
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	out := make([]CustomWorkflowSpec, 0, len(entries))
	for _, ent := range entries {
		if !ent.IsDir() || strings.HasPrefix(ent.Name(), ".") {
			continue
		}
		slug := ent.Name()
		dir := filepath.Join(root, slug)
		if st, err := os.Stat(filepath.Join(dir, "SKILL.md")); err != nil || st.IsDir() {
			continue
		}
		spec := CustomWorkflowSpec{
			ID:       "custom:" + slug,
			Slug:     slug,
			Name:     slug,
			LayoutID: "studio-3pane",
			Badge:    "Custom",
		}
		if raw, rErr := os.ReadFile(filepath.Join(dir, "studio-workflow.json")); rErr == nil {
			var parsed CustomWorkflowSpec
			if json.Unmarshal(raw, &parsed) == nil {
				if parsed.ID != "" {
					spec.ID = parsed.ID
				}
				if parsed.Slug != "" {
					spec.Slug = parsed.Slug
				}
				if parsed.Name != "" {
					spec.Name = parsed.Name
				}
				spec.Description = parsed.Description
				if parsed.Badge != "" {
					spec.Badge = parsed.Badge
				}
				if parsed.LayoutID != "" {
					spec.LayoutID = parsed.LayoutID
				}
				spec.StarterPrompt = parsed.StarterPrompt
				spec.StarterPlaceholder = parsed.StarterPlaceholder
				spec.StarterOptions = parsed.StarterOptions
				spec.Phases = parsed.Phases
				spec.CreatedAt = parsed.CreatedAt
				spec.UpdatedAt = parsed.UpdatedAt
			}
		}
		out = append(out, spec)
	}
	return out
}

// GetCustomWorkflow looks up one custom skill by workflow ID ("custom:<slug>") or raw slug.
func (s *SkillStore) GetCustomWorkflow(idOrSlug string) (CustomWorkflowSpec, string, bool) {
	clean := strings.TrimSpace(strings.ToLower(idOrSlug))
	clean = strings.TrimPrefix(clean, "custom:")
	for _, wf := range s.ListCustomWorkflows() {
		if strings.EqualFold(wf.Slug, clean) || strings.EqualFold(wf.ID, idOrSlug) {
			return wf, filepath.Join(s.CustomSkillDir(wf.Slug), "SKILL.md"), true
		}
	}
	return CustomWorkflowSpec{}, "", false
}

// SaveCustomSkill writes or updates a Skill Studio custom skill and its workflow binding atomically.
func (s *SkillStore) SaveCustomSkill(spec CustomWorkflowSpec, markdown string) (CustomWorkflowSpec, string, error) {
	slug := strings.TrimSpace(strings.ToLower(spec.Slug))
	slug = strings.TrimPrefix(slug, "custom:")
	if slug == "" {
		return CustomWorkflowSpec{}, "", errors.New("custom skill slug cannot be empty")
	}
	if strings.TrimSpace(markdown) == "" {
		return CustomWorkflowSpec{}, "", errors.New("skill markdown cannot be empty")
	}
	spec.Slug = slug
	if strings.TrimSpace(spec.ID) == "" {
		spec.ID = "custom:" + slug
	}
	if strings.TrimSpace(spec.Name) == "" {
		spec.Name = slug
	}
	if strings.TrimSpace(spec.LayoutID) == "" {
		spec.LayoutID = "studio-3pane"
	}
	if strings.TrimSpace(spec.Badge) == "" {
		spec.Badge = "Custom"
	}
	dir := s.CustomSkillDir(slug)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return CustomWorkflowSpec{}, "", err
	}
	norm := strings.ReplaceAll(markdown, "\r\n", "\n")
	if !strings.HasSuffix(norm, "\n") {
		norm += "\n"
	}
	mdPath := filepath.Join(dir, "SKILL.md")
	if err := WriteAtomic(mdPath, []byte(norm)); err != nil {
		return CustomWorkflowSpec{}, "", err
	}
	rawCfg, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return CustomWorkflowSpec{}, "", err
	}
	if err := WriteAtomic(filepath.Join(dir, "studio-workflow.json"), append(rawCfg, '\n')); err != nil {
		return CustomWorkflowSpec{}, "", err
	}
	return spec, mdPath, nil
}

// InstallSkillToAgentDir writes markdown into ~/.gemini/config/skills/<dirName>/SKILL.md cleanly.
func (s *SkillStore) InstallSkillToAgentDir(dirName, markdown string) (string, error) {
	root := s.AgentSkillsRoot()
	if root == "" {
		return "", errors.New("agent skill directory is not configured")
	}
	cleanDir := strings.TrimSpace(dirName)
	if cleanDir == "" {
		return "", errors.New("target skill directory name cannot be empty")
	}
	target := filepath.Join(root, cleanDir, "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}
	norm := strings.ReplaceAll(markdown, "\r\n", "\n")
	if !strings.HasSuffix(norm, "\n") {
		norm += "\n"
	}
	return target, WriteAtomic(target, []byte(norm))
}

// EnsureFiles updates the bundled core SKILL.md + channel-audit SKILL.md while seeding client-owned files ONLY when missing.
func (s *SkillStore) EnsureFiles() (SkillStatus, error) {
	if err := os.MkdirAll(s.baseDir, 0o755); err != nil {
		return SkillStatus{}, fmt.Errorf("create skill dir: %w", err)
	}
	corePath := filepath.Join(s.baseDir, "SKILL.md")
	if err := WriteAtomic(corePath, []byte(skills.CoreSkill)); err != nil {
		return SkillStatus{}, fmt.Errorf("sync core SKILL.md: %w", err)
	}
	auditPath := filepath.Join(s.baseDir, "channel-audit", "SKILL.md")
	if err := WriteAtomic(auditPath, []byte(skills.ChannelAuditSkill)); err != nil {
		return SkillStatus{}, fmt.Errorf("sync channel-audit SKILL.md: %w", err)
	}
	maintainerPath := filepath.Join(s.baseDir, "skill-maintainer", "SKILL.md")
	if err := WriteAtomic(maintainerPath, []byte(skills.SkillMaintainerSkill)); err != nil {
		return SkillStatus{}, fmt.Errorf("sync skill-maintainer SKILL.md: %w", err)
	}
	studioPath := filepath.Join(s.baseDir, "studio", "SKILL.md")
	if err := WriteAtomic(studioPath, []byte(skills.StudioSkill)); err != nil {
		return SkillStatus{}, fmt.Errorf("sync studio SKILL.md: %w", err)
	}
	goLivePath := filepath.Join(s.baseDir, "go-live-prep", "SKILL.md")
	if err := WriteAtomic(goLivePath, []byte(skills.GoLivePrepSkill)); err != nil {
		return SkillStatus{}, fmt.Errorf("sync go-live-prep SKILL.md: %w", err)
	}
	thumbOnlyPath := filepath.Join(s.baseDir, "thumbnail-only", "SKILL.md")
	if err := WriteAtomic(thumbOnlyPath, []byte(skills.ThumbnailOnlySkill)); err != nil {
		return SkillStatus{}, fmt.Errorf("sync thumbnail-only SKILL.md: %w", err)
	}
	packOnlyPath := filepath.Join(s.baseDir, "packaging-only", "SKILL.md")
	if err := WriteAtomic(packOnlyPath, []byte(skills.PackagingOnlySkill)); err != nil {
		return SkillStatus{}, fmt.Errorf("sync packaging-only SKILL.md: %w", err)
	}
	assetOrgPath := filepath.Join(s.baseDir, "asset-organizer", "SKILL.md")
	if err := WriteAtomic(assetOrgPath, []byte(skills.AssetOrganizerSkill)); err != nil {
		return SkillStatus{}, fmt.Errorf("sync asset-organizer SKILL.md: %w", err)
	}
	aiEditorPath := filepath.Join(s.baseDir, "ai-editor", "SKILL.md")
	if err := WriteAtomic(aiEditorPath, []byte(skills.AIEditorSkill)); err != nil {
		return SkillStatus{}, fmt.Errorf("sync ai-editor SKILL.md: %w", err)
	}

	profilePath := filepath.Join(s.baseDir, "channel-profile.md")
	if _, err := os.Stat(profilePath); errors.Is(err, os.ErrNotExist) {
		if err := WriteAtomic(profilePath, []byte(skills.DefaultChannelProfile)); err != nil {
			return SkillStatus{}, fmt.Errorf("seed channel-profile.md: %w", err)
		}
	} else if err != nil {
		return SkillStatus{}, fmt.Errorf("stat channel-profile.md: %w", err)
	}

	learningsPath := filepath.Join(s.baseDir, "learnings.jsonl")
	if _, err := os.Stat(learningsPath); errors.Is(err, os.ErrNotExist) {
		if err := WriteAtomic(learningsPath, []byte{}); err != nil {
			return SkillStatus{}, fmt.Errorf("seed learnings.jsonl: %w", err)
		}
	} else if err != nil {
		return SkillStatus{}, fmt.Errorf("stat learnings.jsonl: %w", err)
	}

	presetsPath := filepath.Join(s.baseDir, "presets.json")
	if _, err := os.Stat(presetsPath); errors.Is(err, os.ErrNotExist) {
		if rawPresets, mErr := json.MarshalIndent(DefaultStylePresets(), "", "  "); mErr == nil {
			_ = WriteAtomic(presetsPath, append(rawPresets, '\n'))
		}
	}

	return s.Status(), nil
}

// InstallCoreToAgentDir writes/refreshes ShortFlow skills in the client's agent skills folder,
// preserving any user customizations saved via Skill Studio overrides.
func (s *SkillStore) InstallCoreToAgentDir() (SkillStatus, error) {
	if s.agentSkillDir == "" {
		return SkillStatus{}, errors.New("agent skill directory is not configured")
	}
	if _, err := s.EnsureFiles(); err != nil {
		return SkillStatus{}, err
	}
	root := filepath.Dir(s.agentSkillDir)
	for _, spec := range s.BuiltinSkillSpecs() {
		content, _ := s.EffectiveSkillContent(spec.Key)
		target := filepath.Join(root, spec.AgentDirName, "SKILL.md")
		if err := WriteAtomic(target, []byte(content)); err != nil {
			return SkillStatus{}, fmt.Errorf("install %s SKILL.md to %s: %w", spec.AgentDirName, target, err)
		}
	}
	return s.Status(), nil
}

// ReadChannelProfile reads the client-owned channel-profile.md content.
func (s *SkillStore) ReadChannelProfile() (string, error) {
	if _, err := s.EnsureFiles(); err != nil {
		return "", err
	}
	data, err := os.ReadFile(filepath.Join(s.baseDir, "channel-profile.md"))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// SaveChannelProfile atomically saves edits to the client-owned channel-profile.md.
func (s *SkillStore) SaveChannelProfile(content string) error {
	if err := os.MkdirAll(s.baseDir, 0o755); err != nil {
		return err
	}
	return WriteAtomic(filepath.Join(s.baseDir, "channel-profile.md"), []byte(content))
}

// DefaultBrandProfile returns starter 4-field Shorts profile settings.
func DefaultBrandProfile() BrandProfile {
	return BrandProfile{
		TitleTargetChars: 60,
		IncludeShortsTag: true,
		WinningExamples:  []string{},
	}
}

// DefaultStylePresets returns starter packaging format presets for ToBeUploaded Shorts.
func DefaultStylePresets() []StylePreset {
	return []StylePreset{
		{
			ID:           "default",
			Name:         "Channel Default",
			Description:  "Uses the Channel Brand Brain with no format override.",
			HookStyles:   []string{"Curiosity Gap", "Direct Value", "Contrarian Hook"},
			Instructions: "Follow channel-profile.md balanced across all three title angles.",
		},
		{
			ID:           "tutorial",
			Name:         "Tutorial / How-To",
			Description:  "Searchable clarity, outcome-first phrasing, clear resource CTA.",
			HookStyles:   []string{"Direct How-To", "Outcome-First", "Mistake-to-Fix"},
			Instructions: "Lead with the concrete skill/fix shown in the video. Include searchable keywords early and keep description actionable.",
		},
		{
			ID:           "story",
			Name:         "Story / Narrative",
			Description:  "Tension-driven hooks without spoiling the final payoff.",
			HookStyles:   []string{"Curiosity Gap", "Turning Point", "Open Loop"},
			Instructions: "Set up the central tension or surprise from the clip in the title without giving away the punchline. Ask viewers a story reaction question in the pinned comment.",
		},
		{
			ID:           "hot-take",
			Name:         "Hot Take / Opinion",
			Description:  "Contrarian perspective built to spark thoughtful comments.",
			HookStyles:   []string{"Contrarian", "Myth-Buster", "Direct Challenge"},
			Instructions: "Frame the core claim boldly while staying truthful to the clip. Make the pinned comment a direct Agree/Disagree prompt.",
		},
		{
			ID:           "ambient",
			Name:         "Visual / Ambient / Showcase",
			Description:  "Minimal, sensory, utility/timer framing without hype.",
			HookStyles:   []string{"Sensory Hook", "Challenge / Timer", "Minimalist"},
			Instructions: "Avoid hype and clickbait. Highlight the visual atmosphere, exact duration/use-case, and sensory calm.",
		},
	}
}

// ReadBrandProfile returns the structured BrandProfile (seeding brand-brain.json on first read).
func (s *SkillStore) ReadBrandProfile() (BrandProfile, error) {
	if _, err := s.EnsureFiles(); err != nil {
		return DefaultBrandProfile(), err
	}
	path := filepath.Join(s.baseDir, "brand-brain.json")
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		def := DefaultBrandProfile()
		if encoded, mErr := json.MarshalIndent(def, "", "  "); mErr == nil {
			_ = WriteAtomic(path, append(encoded, '\n'))
		}
		return def, nil
	}
	if err != nil {
		return DefaultBrandProfile(), err
	}
	var loaded BrandProfile
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return DefaultBrandProfile(), fmt.Errorf("parse brand-brain.json: %w", err)
	}
	return normalizeBrandProfile(loaded), nil
}

// SaveBrandProfile saves brand-brain.json and compiles (or applies rawOverride to) channel-profile.md.
func (s *SkillStore) SaveBrandProfile(profile BrandProfile, rawOverride string) (BrandProfile, string, error) {
	if err := os.MkdirAll(s.baseDir, 0o755); err != nil {
		return BrandProfile{}, "", err
	}
	norm := normalizeBrandProfile(profile)
	encoded, err := json.MarshalIndent(norm, "", "  ")
	if err != nil {
		return BrandProfile{}, "", err
	}
	if err := WriteAtomic(filepath.Join(s.baseDir, "brand-brain.json"), append(encoded, '\n')); err != nil {
		return BrandProfile{}, "", err
	}
	md := strings.TrimSpace(rawOverride)
	if md == "" {
		md = CompileBrandMarkdown(norm)
	} else {
		md += "\n"
	}
	if err := WriteAtomic(filepath.Join(s.baseDir, "channel-profile.md"), []byte(md)); err != nil {
		return BrandProfile{}, "", err
	}
	return norm, md, nil
}

// CompileBrandMarkdown renders the 4 compact Channel DNA fields into clean channel-profile.md guidance.
func CompileBrandMarkdown(p BrandProfile) string {
	p = normalizeBrandProfile(p)
	var b strings.Builder
	b.WriteString("# Channel Profile (Client-Owned)\n\n")
	b.WriteString("> ShortFlow preserves this file across all app & Skill updates.\n\n")
	b.WriteString("## 1. Niche, Viewer & Voice\n")
	if strings.TrimSpace(p.NicheAndAudience) != "" {
		b.WriteString(strings.TrimSpace(p.NicheAndAudience) + "\n")
	}
	if strings.TrimSpace(p.VoiceAndTone) != "" && !strings.Contains(p.NicheAndAudience, p.VoiceAndTone) {
		b.WriteString("- Tone: " + strings.TrimSpace(p.VoiceAndTone) + "\n")
	}
	b.WriteString("\n## 2. Shorts Formatting Target\n")
	b.WriteString(fmt.Sprintf("- **Title sweet spot:** Front-loaded hook within %d characters for mobile feed visibility (hard limit: 100).\n", p.TitleTargetChars))
	if p.IncludeShortsTag {
		b.WriteString("- **Description `#Shorts` / hashtags:** Yes (keep descriptions concise plain text; external URLs aren't clickable).\n")
	} else {
		b.WriteString("- **Description `#Shorts` tag:** No (keep descriptions 1-2 keyword lines without `#Shorts`).\n")
	}
	if len(p.WinningExamples) > 0 {
		b.WriteString("\n## 3. Winning Title Examples (Emulate This Style)\n")
		for _, ex := range p.WinningExamples {
			b.WriteString("- " + ex + "\n")
		}
	}
	if strings.TrimSpace(p.AvoidAndCTA) != "" {
		b.WriteString("\n## 4. Words to Avoid & Description CTA\n")
		b.WriteString(strings.TrimSpace(p.AvoidAndCTA) + "\n")
	}
	if strings.TrimSpace(p.AnalyticsNotes) != "" {
		b.WriteString("\n## 5. YouTube Analytics Takeaways\n")
		b.WriteString(strings.TrimSpace(p.AnalyticsNotes) + "\n")
	}
	return b.String()
}

// ReadStylePresets loads presets.json or seeds starter presets if absent.
func (s *SkillStore) ReadStylePresets() ([]StylePreset, error) {
	if _, err := s.EnsureFiles(); err != nil {
		return DefaultStylePresets(), err
	}
	path := filepath.Join(s.baseDir, "presets.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return DefaultStylePresets(), err
	}
	var list []StylePreset
	if err := json.Unmarshal(raw, &list); err != nil {
		return DefaultStylePresets(), fmt.Errorf("parse presets.json: %w", err)
	}
	return normalizeStylePresets(list), nil
}

// SaveStylePresets validates and persists presets.json atomically.
func (s *SkillStore) SaveStylePresets(list []StylePreset) ([]StylePreset, error) {
	if err := os.MkdirAll(s.baseDir, 0o755); err != nil {
		return nil, err
	}
	norm := normalizeStylePresets(list)
	raw, err := json.MarshalIndent(norm, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := WriteAtomic(filepath.Join(s.baseDir, "presets.json"), append(raw, '\n')); err != nil {
		return nil, err
	}
	return norm, nil
}

// FindStylePreset locates a preset by ID, falling back to false if missing.
func (s *SkillStore) FindStylePreset(id string) (StylePreset, bool) {
	list, err := s.ReadStylePresets()
	if err != nil {
		return StylePreset{}, false
	}
	for _, p := range list {
		if p.ID == id {
			return p, true
		}
	}
	return StylePreset{}, false
}

func normalizeBrandProfile(p BrandProfile) BrandProfile {
	if p.TitleTargetChars < 30 {
		p.TitleTargetChars = 60
	} else if p.TitleTargetChars > 100 {
		p.TitleTargetChars = 100
	}
	if strings.TrimSpace(p.VoiceAndTone) != "" && strings.TrimSpace(p.NicheAndAudience) == "" {
		p.NicheAndAudience = strings.TrimSpace(p.VoiceAndTone)
		p.VoiceAndTone = ""
	}
	if strings.TrimSpace(p.AvoidAndCTA) == "" {
		var parts []string
		if len(p.BannedPhrases) > 0 {
			parts = append(parts, "Avoid: "+strings.Join(p.BannedPhrases, ", "))
		}
		if strings.TrimSpace(p.DescriptionTemplate) != "" {
			parts = append(parts, "CTA: "+strings.TrimSpace(p.DescriptionTemplate))
		}
		if len(p.AvoidExamples) > 0 {
			parts = append(parts, "Skip examples: "+strings.Join(p.AvoidExamples, " | "))
		}
		p.AvoidAndCTA = strings.Join(parts, "\n")
	}
	p.WinningExamples = cleanStringSlice(p.WinningExamples)
	p.HookStyles = cleanStringSlice(p.HookStyles)
	p.BannedPhrases = cleanStringSlice(p.BannedPhrases)
	p.AvoidExamples = cleanStringSlice(p.AvoidExamples)
	return p
}

func normalizeStylePresets(in []StylePreset) []StylePreset {
	out := make([]StylePreset, 0, len(in))
	seen := make(map[string]bool)
	for i, p := range in {
		name := strings.TrimSpace(p.Name)
		id := strings.TrimSpace(p.ID)
		if id == "" && name != "" {
			id = strings.ToLower(strings.ReplaceAll(name, " ", "-"))
		}
		if id == "" {
			id = fmt.Sprintf("preset-%d", i+1)
		}
		if name == "" {
			name = id
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		p.ID = id
		p.Name = name
		p.Description = strings.TrimSpace(p.Description)
		p.Instructions = strings.TrimSpace(p.Instructions)
		p.HookStyles = cleanStringSlice(p.HookStyles)
		out = append(out, p)
	}
	if len(out) == 0 {
		return DefaultStylePresets()
	}
	return out
}

func cleanStringSlice(in []string) []string {
	out := []string{}
	seen := make(map[string]bool)
	for _, s := range in {
		t := strings.TrimSpace(s)
		if t == "" {
			continue
		}
		k := strings.ToLower(t)
		if !seen[k] {
			seen[k] = true
			out = append(out, t)
		}
	}
	return out
}

// AppendLearning appends a single JSON line into the client-owned learnings.jsonl.
func (s *SkillStore) AppendLearning(entry LearningEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.baseDir, 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	path := filepath.Join(s.baseDir, "learnings.jsonl")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(raw, '\n'))
	return err
}

// ReadRecentLearnings returns up to limit most recent entries from learnings.jsonl.
func (s *SkillStore) ReadRecentLearnings(limit int) ([]LearningEntry, error) {
	if limit <= 0 {
		limit = 20
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.baseDir, "learnings.jsonl")
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return []LearningEntry{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var all []LearningEntry
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var item LearningEntry
		if json.Unmarshal([]byte(line), &item) == nil {
			all = append(all, item)
		}
	}
	if len(all) > limit {
		all = all[len(all)-limit:]
	}
	if all == nil {
		all = []LearningEntry{}
	}
	return all, sc.Err()
}

// Status inspects current Skill file locations and learnings entry count.
func (s *SkillStore) Status() SkillStatus {
	agentSkillPath := ""
	agentInstalled := false
	if s.agentSkillDir != "" {
		agentSkillPath = filepath.Join(s.agentSkillDir, "SKILL.md")
		if info, err := os.Stat(agentSkillPath); err == nil && info.Size() > 0 {
			agentInstalled = true
		}
	}
	corePath, _ := s.EffectiveSkillPath("short-flow")
	auditPath, _ := s.EffectiveSkillPath("short-flow-channel-audit")
	maintainerPath, _ := s.EffectiveSkillPath("short-flow-skill-maintainer")
	learningsPath := filepath.Join(s.baseDir, "learnings.jsonl")
	return SkillStatus{
		CoreSkillPath:       corePath,
		AuditSkillPath:      auditPath,
		MaintainerSkillPath: maintainerPath,
		AgentSkillPath:      agentSkillPath,
		AgentSkillInstalled: agentInstalled,
		ChannelProfilePath:  filepath.Join(s.baseDir, "channel-profile.md"),
		LearningsPath:       learningsPath,
		LearningsCount:      countNonEmptyLines(learningsPath),
	}
}

func countNonEmptyLines(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	count := 0
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) != "" {
			count++
		}
	}
	return count
}
