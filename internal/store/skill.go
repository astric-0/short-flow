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

// SkillStore manages the updatable embedded SKILL.md alongside preserved client memory files.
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

// InstallCoreToAgentDir writes/refreshes only the core SKILL.md files inside the client's agent skills folder.
func (s *SkillStore) InstallCoreToAgentDir() (SkillStatus, error) {
	if s.agentSkillDir == "" {
		return SkillStatus{}, errors.New("agent skill directory is not configured")
	}
	if _, err := s.EnsureFiles(); err != nil {
		return SkillStatus{}, err
	}
	target := filepath.Join(s.agentSkillDir, "SKILL.md")
	if err := WriteAtomic(target, []byte(skills.CoreSkill)); err != nil {
		return SkillStatus{}, fmt.Errorf("install SKILL.md to %s: %w", target, err)
	}
	auditTarget := filepath.Join(filepath.Dir(s.agentSkillDir), "short-flow-channel-audit", "SKILL.md")
	if err := WriteAtomic(auditTarget, []byte(skills.ChannelAuditSkill)); err != nil {
		return SkillStatus{}, fmt.Errorf("install channel-audit SKILL.md to %s: %w", auditTarget, err)
	}
	maintainerTarget := filepath.Join(filepath.Dir(s.agentSkillDir), "short-flow-skill-maintainer", "SKILL.md")
	if err := WriteAtomic(maintainerTarget, []byte(skills.SkillMaintainerSkill)); err != nil {
		return SkillStatus{}, fmt.Errorf("install skill-maintainer SKILL.md to %s: %w", maintainerTarget, err)
	}
	studioTarget := filepath.Join(filepath.Dir(s.agentSkillDir), "shortflow-studio", "SKILL.md")
	if err := WriteAtomic(studioTarget, []byte(skills.StudioSkill)); err != nil {
		return SkillStatus{}, fmt.Errorf("install shortflow-studio SKILL.md to %s: %w", studioTarget, err)
	}
	goLiveTarget := filepath.Join(filepath.Dir(s.agentSkillDir), "shortflow-go-live-prep", "SKILL.md")
	if err := WriteAtomic(goLiveTarget, []byte(skills.GoLivePrepSkill)); err != nil {
		return SkillStatus{}, fmt.Errorf("install shortflow-go-live-prep SKILL.md to %s: %w", goLiveTarget, err)
	}
	thumbTarget := filepath.Join(filepath.Dir(s.agentSkillDir), "shortflow-thumbnail-only", "SKILL.md")
	if err := WriteAtomic(thumbTarget, []byte(skills.ThumbnailOnlySkill)); err != nil {
		return SkillStatus{}, fmt.Errorf("install shortflow-thumbnail-only SKILL.md to %s: %w", thumbTarget, err)
	}
	packTarget := filepath.Join(filepath.Dir(s.agentSkillDir), "shortflow-packaging-only", "SKILL.md")
	if err := WriteAtomic(packTarget, []byte(skills.PackagingOnlySkill)); err != nil {
		return SkillStatus{}, fmt.Errorf("install shortflow-packaging-only SKILL.md to %s: %w", packTarget, err)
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
	learningsPath := filepath.Join(s.baseDir, "learnings.jsonl")
	return SkillStatus{
		CoreSkillPath:       filepath.Join(s.baseDir, "SKILL.md"),
		AuditSkillPath:      filepath.Join(s.baseDir, "channel-audit", "SKILL.md"),
		MaintainerSkillPath: filepath.Join(s.baseDir, "skill-maintainer", "SKILL.md"),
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
