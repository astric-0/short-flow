package skillstudio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/logs"
	"short-flow/internal/store"
	"short-flow/internal/studio"
	"short-flow/internal/sync2way"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Manager orchestrates Skill Studio listings, update-safe overrides, custom AI Studio skills, and AI authoring.
type Manager struct {
	mu         sync.Mutex
	baseDir    string
	draftDir   string
	threadsDir string
	skills     *store.SkillStore
	runner     ai.Runner
	logger     *logs.Logger
	sessionsFn func() []studio.Session
	now        func() time.Time
	trashFn    func(string) error
}

// NewManager initializes the Skill Studio manager under baseDir/skill-studio.
func NewManager(baseDir string, skillStore *store.SkillStore, runner ai.Runner, logger *logs.Logger) (*Manager, error) {
	if strings.TrimSpace(baseDir) == "" {
		return nil, errors.New("skillstudio baseDir cannot be empty")
	}
	draftDir := filepath.Join(baseDir, "skill-studio", "drafts")
	threadsDir := filepath.Join(baseDir, "skill-studio", "threads")
	if err := os.MkdirAll(draftDir, 0o755); err != nil {
		return nil, fmt.Errorf("create skill-studio draft dir: %w", err)
	}
	if err := os.MkdirAll(threadsDir, 0o755); err != nil {
		return nil, fmt.Errorf("create skill-studio threads dir: %w", err)
	}
	return &Manager{
		baseDir:    baseDir,
		draftDir:   draftDir,
		threadsDir: threadsDir,
		skills:     skillStore,
		runner:     runner,
		logger:     logger,
		now:        time.Now,
		trashFn:    sync2way.MoveToRecycleBin,
	}, nil
}

// SetSessionsFunc connects AI Studio session listings for opt-in Skill Studio audits.
func (m *Manager) SetSessionsFunc(fn func() []studio.Session) {
	m.sessionsFn = fn
}

// ListState builds the complete Skill Studio listing (built-ins, custom Studio skills, external agent skills, and AI layouts).
func (m *Manager) ListState() StudioState {
	layouts := studio.ListAILayouts()
	if m.skills == nil {
		return StudioState{Layouts: layouts, Skills: []SkillRecord{}}
	}

	agentRoot := m.skills.AgentSkillsRoot()
	seenDirs := map[string]bool{}
	records := make([]SkillRecord, 0, 24)

	// 1. Built-in ShortFlow skills (with effective override status & default diff content).
	for _, b := range m.skills.BuiltinSkillSpecs() {
		effPath, isCustom := m.skills.EffectiveSkillPath(b.Key)
		effContent, _ := m.skills.EffectiveSkillContent(b.Key)
		agentPath := ""
		agentSynced := false
		if agentRoot != "" && b.AgentDirName != "" {
			seenDirs[strings.ToLower(b.AgentDirName)] = true
			cand := filepath.Join(agentRoot, b.AgentDirName, "SKILL.md")
			if raw, err := os.ReadFile(cand); err == nil {
				agentPath = cand
				agentSynced = normalizeLF(string(raw)) == normalizeLF(effContent)
			}
		}
		records = append(records, SkillRecord{
			Key:                    b.Key,
			Kind:                   KindBuiltin,
			Slug:                   b.Key,
			Name:                   b.DisplayName,
			Description:            b.Description,
			FilePath:               effPath,
			AgentDirName:           b.AgentDirName,
			AgentInstalledPath:     agentPath,
			AgentSynced:            agentSynced,
			IsCustomized:           isCustom,
			Markdown:               effContent,
			BuiltinDefaultMarkdown: b.DefaultContent,
			Workflow: &store.CustomWorkflowSpec{
				ID:          b.Key,
				Slug:        b.Key,
				Name:        b.DisplayName,
				Description: b.Description,
				LayoutID:    b.LayoutID,
			},
		})
	}

	// 2. Custom Skill Studio skills (linked to studio-3pane or standalone agent skills).
	customs := m.skills.ListCustomWorkflows()
	sort.Slice(customs, func(i, j int) bool {
		return strings.ToLower(customs[i].Name) < strings.ToLower(customs[j].Name)
	})
	for i := range customs {
		cwf := customs[i]
		mdPath := filepath.Join(m.skills.CustomSkillDir(cwf.Slug), "SKILL.md")
		rawMD, _ := os.ReadFile(mdPath)
		content := string(rawMD)
		agentPath := ""
		agentSynced := false
		if agentRoot != "" {
			seenDirs[strings.ToLower(cwf.Slug)] = true
			cand := filepath.Join(agentRoot, cwf.Slug, "SKILL.md")
			if aRaw, err := os.ReadFile(cand); err == nil {
				agentPath = cand
				agentSynced = normalizeLF(string(aRaw)) == normalizeLF(content)
			}
		}
		records = append(records, SkillRecord{
			Key:                cwf.ID,
			Kind:               KindCustom,
			Slug:               cwf.Slug,
			Name:               cwf.Name,
			Description:        cwf.Description,
			FilePath:           mdPath,
			AgentDirName:       cwf.Slug,
			AgentInstalledPath: agentPath,
			AgentSynced:        agentSynced,
			IsCustomized:       true,
			Markdown:           content,
			Workflow:           &cwf,
		})
	}

	// 3. External agent skills inside ~/.gemini/config/skills (not duplicated above).
	if agentRoot != "" {
		if entries, err := os.ReadDir(agentRoot); err == nil {
			var extRecords []SkillRecord
			for _, ent := range entries {
				if !ent.IsDir() || strings.HasPrefix(ent.Name(), ".") {
					continue
				}
				if seenDirs[strings.ToLower(ent.Name())] {
					continue
				}
				mdPath := filepath.Join(agentRoot, ent.Name(), "SKILL.md")
				raw, err := os.ReadFile(mdPath)
				if err != nil {
					continue
				}
				name, desc := parseFrontmatterSummary(string(raw), ent.Name())
				extRecords = append(extRecords, SkillRecord{
					Key:                "ext:" + ent.Name(),
					Kind:               KindExternal,
					Slug:               ent.Name(),
					Name:               name,
					Description:        desc,
					FilePath:           mdPath,
					AgentDirName:       ent.Name(),
					AgentInstalledPath: mdPath,
					AgentSynced:        true,
					Markdown:           string(raw),
					Workflow: &store.CustomWorkflowSpec{
						Slug:     ent.Name(),
						Name:     name,
						LayoutID: "none",
					},
				})
			}
			sort.Slice(extRecords, func(i, j int) bool {
				return strings.ToLower(extRecords[i].Name) < strings.ToLower(extRecords[j].Name)
			})
			records = append(records, extRecords...)
		}
	}

	var allSessions []studio.Session
	if m.sessionsFn != nil {
		allSessions = m.sessionsFn()
	}
	for i := range records {
		records[i].SessionCount = countMatchingSessions(records[i], allSessions)
	}

	return StudioState{
		Layouts:             layouts,
		Skills:              records,
		Threads:             m.loadAllThreads(),
		TotalStudioSessions: len(allSessions),
		AgentSkillsRoot:     agentRoot,
	}
}

// SaveSkill persists a customized built-in override, custom Studio skill, or external agent skill.
func (m *Manager) SaveSkill(req SaveSkillRequest) (StudioState, SkillRecord, error) {
	if m.skills == nil {
		return StudioState{}, SkillRecord{}, errors.New("SkillStore unavailable")
	}
	if strings.TrimSpace(req.Markdown) == "" {
		return StudioState{}, SkillRecord{}, errors.New("skill markdown cannot be empty")
	}
	nowISO := m.now().UTC().Format(time.RFC3339)

	switch req.Kind {
	case KindBuiltin:
		key := strings.TrimSpace(req.Key)
		if key == "" {
			key = strings.TrimSpace(req.Slug)
		}
		if _, err := m.skills.SaveBuiltinOverride(key, req.Markdown); err != nil {
			return StudioState{}, SkillRecord{}, err
		}
		if req.SyncToAgent {
			dirName := key
			for _, b := range m.skills.BuiltinSkillSpecs() {
				if b.Key == key && b.AgentDirName != "" {
					dirName = b.AgentDirName
					break
				}
			}
			if _, err := m.skills.InstallSkillToAgentDir(dirName, req.Markdown); err != nil {
				return StudioState{}, SkillRecord{}, err
			}
		}
		st := m.ListState()
		return st, findRecordByKey(st.Skills, key), nil

	case KindExternal:
		dirName := sanitizeSlug(strings.TrimPrefix(strings.TrimSpace(req.Slug), "ext:"))
		if dirName == "" {
			return StudioState{}, SkillRecord{}, errors.New("invalid external skill folder name")
		}
		if _, err := m.skills.InstallSkillToAgentDir(dirName, req.Markdown); err != nil {
			return StudioState{}, SkillRecord{}, err
		}
		st := m.ListState()
		return st, findRecordByKey(st.Skills, "ext:"+dirName), nil

	default:
		slug := sanitizeSlug(strings.TrimPrefix(strings.TrimSpace(req.Slug), "custom:"))
		if slug == "" {
			slug = sanitizeSlug(req.Name)
		}
		if slug == "" {
			return StudioState{}, SkillRecord{}, errors.New("custom skill needs a valid slug or name")
		}
		for _, b := range m.skills.BuiltinSkillSpecs() {
			if strings.EqualFold(slug, b.Key) || strings.EqualFold(slug, b.AgentDirName) {
				return StudioState{}, SkillRecord{}, fmt.Errorf("slug %q is reserved by a built-in skill; choose another slug or customize the built-in override", slug)
			}
		}
		layoutID := strings.TrimSpace(req.LayoutID)
		if !isValidLayoutID(layoutID) {
			layoutID = "studio-3pane"
		}
		createdAt := nowISO
		if prev, _, ok := m.skills.GetCustomWorkflow(slug); ok && prev.CreatedAt != "" {
			createdAt = prev.CreatedAt
		}
		spec := store.CustomWorkflowSpec{
			ID:                 "custom:" + slug,
			Slug:               slug,
			Name:               nonEmpty(strings.TrimSpace(req.Name), slug),
			Description:        strings.TrimSpace(req.Description),
			Badge:              nonEmpty(strings.TrimSpace(req.Badge), "Custom"),
			LayoutID:           layoutID,
			StarterPrompt:      strings.TrimSpace(req.StarterPrompt),
			StarterPlaceholder: strings.TrimSpace(req.StarterPlaceholder),
			StarterOptions:     cleanOptions(req.StarterOptions),
			Phases:             cleanPhases(req.Phases),
			CreatedAt:          createdAt,
			UpdatedAt:          nowISO,
		}
		savedSpec, _, err := m.skills.SaveCustomSkill(spec, req.Markdown)
		if err != nil {
			return StudioState{}, SkillRecord{}, err
		}
		if req.SyncToAgent {
			if _, err := m.skills.InstallSkillToAgentDir(savedSpec.Slug, req.Markdown); err != nil {
				return StudioState{}, SkillRecord{}, err
			}
		}
		st := m.ListState()
		return st, findRecordByKey(st.Skills, savedSpec.ID), nil
	}
}

// ResetBuiltinSkill moves a user override to Windows Recycle Bin, restoring the embedded built-in SKILL.md.
func (m *Manager) ResetBuiltinSkill(key string, syncToAgent bool) (StudioState, error) {
	if m.skills == nil {
		return StudioState{}, errors.New("SkillStore unavailable")
	}
	ovPath := m.skills.OverrideSkillPath(key)
	if ovPath == "" {
		return StudioState{}, fmt.Errorf("unknown built-in skill %q", key)
	}
	if _, err := os.Stat(ovPath); err == nil {
		trash := m.trashFn
		if trash == nil {
			trash = sync2way.MoveToRecycleBin
		}
		if err := trash(ovPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return StudioState{}, fmt.Errorf("reset override %s: %w", key, err)
		}
	}
	if syncToAgent {
		for _, b := range m.skills.BuiltinSkillSpecs() {
			if b.Key == key {
				_, _ = m.skills.InstallSkillToAgentDir(b.AgentDirName, b.DefaultContent)
				break
			}
		}
	}
	return m.ListState(), nil
}

// DeleteCustomSkill moves a custom Skill Studio folder to Windows Recycle Bin.
func (m *Manager) DeleteCustomSkill(slugOrKey string) (StudioState, error) {
	if m.skills == nil {
		return StudioState{}, errors.New("SkillStore unavailable")
	}
	slug := strings.TrimPrefix(strings.TrimSpace(strings.ToLower(slugOrKey)), "custom:")
	dir := m.skills.CustomSkillDir(slug)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return m.ListState(), fmt.Errorf("custom skill %q not found", slug)
	}
	trash := m.trashFn
	if trash == nil {
		trash = sync2way.MoveToRecycleBin
	}
	if err := trash(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
		return StudioState{}, err
	}
	return m.ListState(), nil
}

// SyncSkillToAgent installs or refreshes the selected skill in ~/.gemini/config/skills/<dirName>/SKILL.md.
func (m *Manager) SyncSkillToAgent(key string) (StudioState, string, error) {
	st := m.ListState()
	rec := findRecordByKey(st.Skills, key)
	if rec.Key == "" {
		return st, "", fmt.Errorf("skill %q not found", key)
	}
	dirName := nonEmpty(rec.AgentDirName, rec.Slug)
	outPath, err := m.skills.InstallSkillToAgentDir(dirName, rec.Markdown)
	if err != nil {
		return st, "", err
	}
	return m.ListState(), outPath, nil
}

// DraftWithAI asks the active AI agent to design or refine a skill and recommend the best AI Layout.
func (m *Manager) DraftWithAI(
	ctx context.Context,
	req AuthorRequest,
	ag store.AgentConfig,
	model, effort, notesRootDir, assetsRootDir string,
) (AuthorDraft, error) {
	if m.runner == nil {
		return AuthorDraft{}, errors.New("AI runner unavailable")
	}
	goal := strings.TrimSpace(req.GoalPrompt)
	if goal == "" {
		return AuthorDraft{}, errors.New("describe what you want the skill to do or change")
	}

	turnDir := filepath.Join(m.draftDir, fmt.Sprintf("draft-%d", m.now().UnixMilli()))
	if err := os.MkdirAll(turnDir, 0o755); err != nil {
		return AuthorDraft{}, err
	}
	inputPath := filepath.Join(turnDir, "input.json")
	outputPath := filepath.Join(turnDir, "output.json")

	layouts := studio.ListAILayouts()
	studioProtocolPath, _ := m.skills.EffectiveSkillPath("shortflow-studio")
	envelope := map[string]any{
		"goalPrompt":        goal,
		"skillKey":          strings.TrimSpace(req.SkillKey),
		"preferredLayoutId": strings.TrimSpace(req.PreferredLayoutID),
		"currentMarkdown":   req.CurrentMarkdown,
		"availableLayouts":  layouts,
		"studioProtocolPath":   studioProtocolPath,
		"shortflowConstraints": shortflowProjectConstraints(),
		"notesRootDir":         notesRootDir,
		"assetsRootDir":     assetsRootDir,
		"outputPath":        outputPath,
	}
	rawIn, _ := json.MarshalIndent(envelope, "", "  ")
	if err := store.WriteAtomic(inputPath, append(rawIn, '\n')); err != nil {
		return AuthorDraft{}, err
	}

	prompt := fmt.Sprintf(`You are ShortFlow's Skill Architect inside Skill Studio.
1. Read the user's goal, optional existing skill markdown, and all available ShortFlow AI layouts at: %s
2. Optionally read ShortFlow's 3-Pane AI Studio protocol at: %s
3. Evaluate every entry in availableLayouts[] and choose the MOST suitable layout ("recommendedLayoutId") with a concise "layoutRationale" explaining why it fits (or recommending "studio-3pane" when interactive Q&A, Asset Explorer, Live Pulse, or Right Blueprint/Outputs fit best).
4. If recommendedLayoutId is "studio-3pane", author the SKILL.md so it follows shortflow-studio rules natively (use questions[] without adding "Other", update live.jsonl, populate rightPane outputs/layers, never call terminal ask_question). Never write instructions that violate "shortflowConstraints[]" in input.json (no Notion references, no raw HTML/JS, no direct Move-Item/Remove-Item in synced Assets/Notes folders, keep suggested Assets categories shallow, never close Photopea before approval, and whenever saving to Notes use dedicated "## Heading" sections—separate per promo channel—with triple-backtick fenced text blocks around copyable copy).
5. Write ONLY one valid JSON object to %q matching this schema:
{
  "slug": "lowercase-kebab-slug",
  "name": "Human Workflow Name",
  "description": "Concise 1-sentence description",
  "recommendedLayoutId": "studio-3pane",
  "layoutRationale": "Why this layout is the best fit",
  "badge": "3-6 char badge",
  "starterPrompt": "Opening question for AI Studio when started",
  "starterPlaceholder": "Helpful placeholder hint for custom input",
  "starterOptions": [{"id": "opt-1", "label": "Quick pick", "hint": "Short explanation", "recommended": true}],
  "phases": [{"id": "phase-1", "title": "Discovery"}, {"id": "phase-2", "title": "Execution"}],
  "markdown": "---\nname: lowercase-kebab-slug\ndescription: >-\n  ...\n---\n\n# ...\n",
  "summary": "Brief summary of what was created or customized"
}`, inputPath, studioProtocolPath, outputPath)

	extraDirs := []string{}
	if m.skills != nil {
		extraDirs = append(extraDirs, m.skills.BaseDir())
		if r := m.skills.AgentSkillsRoot(); r != "" {
			extraDirs = append(extraDirs, r)
		}
	}

	rawRes, err := m.runner.RunJSON(ctx, ai.RunRequest{
		Agent:       ag,
		Model:       model,
		Effort:      effort,
		BundleDir:   turnDir,
		SkillDir:    filepath.Dir(studioProtocolPath),
		ExtraDirs:   extraDirs,
		ContextPath: inputPath,
		OutputPath:  outputPath,
		ShortID:     "skill-studio-draft",
		Prompt:      prompt,
	})
	if err != nil {
		return AuthorDraft{}, err
	}

	var draft AuthorDraft
	if err := json.Unmarshal(rawRes.JSON, &draft); err != nil {
		return AuthorDraft{}, fmt.Errorf("parse AI skill draft JSON: %w", err)
	}
	draft.Slug = sanitizeSlug(nonEmpty(draft.Slug, draft.Name))
	if draft.Slug == "" {
		draft.Slug = "custom-skill"
	}
	draft.Name = nonEmpty(strings.TrimSpace(draft.Name), draft.Slug)
	draft.Badge = nonEmpty(strings.TrimSpace(draft.Badge), "Custom")
	if !isValidLayoutID(draft.RecommendedLayoutID) {
		draft.RecommendedLayoutID = "studio-3pane"
	}
	draft.StarterOptions = cleanOptions(draft.StarterOptions)
	draft.Phases = cleanPhases(draft.Phases)
	if strings.TrimSpace(draft.Markdown) == "" {
		return AuthorDraft{}, errors.New("AI draft returned empty SKILL.md markdown")
	}
	return draft, nil
}

func findRecordByKey(list []SkillRecord, key string) SkillRecord {
	for _, r := range list {
		if strings.EqualFold(r.Key, key) {
			return r
		}
	}
	return SkillRecord{}
}

func isValidLayoutID(id string) bool {
	trimmed := strings.TrimSpace(id)
	for _, l := range studio.ListAILayouts() {
		if l.ID == trimmed {
			return true
		}
	}
	return false
}

func sanitizeSlug(raw string) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	prevDash := false
	for _, r := range lower {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevDash = false
		case r == '-' || r == '_' || unicode.IsSpace(r):
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 48 {
		out = strings.TrimRight(out[:48], "-")
	}
	return out
}

func cleanPhases(in []store.CustomWorkflowPhase) []store.CustomWorkflowPhase {
	out := make([]store.CustomWorkflowPhase, 0, len(in))
	for i, ph := range in {
		t := strings.TrimSpace(ph.Title)
		if t == "" {
			continue
		}
		id := sanitizeSlug(nonEmpty(ph.ID, fmt.Sprintf("phase-%d", i+1)))
		out = append(out, store.CustomWorkflowPhase{ID: id, Title: t})
	}
	return out
}

func cleanOptions(in []store.CustomWorkflowOption) []store.CustomWorkflowOption {
	out := make([]store.CustomWorkflowOption, 0, len(in))
	for i, o := range in {
		lbl := strings.TrimSpace(o.Label)
		if lbl == "" || strings.EqualFold(lbl, "other") {
			continue
		}
		id := sanitizeSlug(nonEmpty(o.ID, fmt.Sprintf("opt-%d", i+1)))
		out = append(out, store.CustomWorkflowOption{
			ID:          id,
			Label:       lbl,
			Hint:        strings.TrimSpace(o.Hint),
			Recommended: o.Recommended,
		})
		if len(out) >= 8 {
			break
		}
	}
	return out
}

func parseFrontmatterSummary(raw, fallbackSlug string) (name, desc string) {
	name = fallbackSlug
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return name, ""
	}
	end := strings.Index(norm[4:], "\n---")
	if end < 0 {
		return name, ""
	}
	hdr := norm[4 : 4+end]
	for _, line := range strings.Split(hdr, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(t), "name:") {
			v := strings.Trim(strings.TrimSpace(t[5:]), `"'`)
			if v != "" {
				name = v
			}
		} else if strings.HasPrefix(strings.ToLower(t), "description:") {
			v := strings.Trim(strings.TrimSpace(t[12:]), `"'`)
			if v != "" && v != ">-" && v != "|" {
				desc = v
			}
		}
	}
	return name, desc
}

func normalizeLF(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
}

func nonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
