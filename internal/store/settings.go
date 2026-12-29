package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// SkillSourceConfig configures one local skill directory synced to Google Drive under <DriveSkillsRoot>/<ID>/.
type SkillSourceConfig struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	AgentType string `json:"agentType"` // "agy" | "claude" | "gemini" | "copilot" | "agents" | "brand" | "custom"
	LocalDir  string `json:"localDir"`
	Enabled   bool   `json:"enabled"`
	BuiltIn   bool   `json:"builtIn"`
}

// Settings holds persisted ShortFlow preferences and workspace bindings.
type Settings struct {
	Theme               string            `json:"theme"`
	DriveRootFolderID   string            `json:"driveRootFolderId"`
	DriveRootFolderName string            `json:"driveRootFolderName"`
	InitialEditor       string            `json:"initialEditor"`
	CacheDir            string            `json:"cacheDir"`
	MaxCacheGB          int               `json:"maxCacheGb"`
	ActiveAgentID       string            `json:"activeAgentId"`
	AgentEffort         string            `json:"agentEffort"`
	AgentModels         map[string]string `json:"agentModels"`
	ExtraContextDirs    []string          `json:"extraContextDirs"`
	OBSLocalDir           string              `json:"obsLocalDir"`
	OBSDriveFolderID      string              `json:"obsDriveFolderId"`
	OBSDriveFolderName    string              `json:"obsDriveFolderName"`
	OBSOrganizeLocal      bool                `json:"obsOrganizeLocal"`
	AssetsLocalDir        string              `json:"assetsLocalDir"`
	AssetsDriveFolderID   string              `json:"assetsDriveFolderId"`
	AssetsDriveFolderName string              `json:"assetsDriveFolderName"`
	NotesLocalDir         string              `json:"notesLocalDir"`
	NotesDriveFolderID    string              `json:"notesDriveFolderId"`
	NotesDriveFolderName  string              `json:"notesDriveFolderName"`
	ClipsLocalDir         string              `json:"clipsLocalDir"`
	ClipsDriveFolderID    string              `json:"clipsDriveFolderId"`
	ClipsDriveFolderName  string              `json:"clipsDriveFolderName"`
	WhisperBinaryPath     string              `json:"whisperBinaryPath"`
	DriftBinaryPath       string              `json:"driftBinaryPath"`
	WhisperModelName      string              `json:"whisperModelName"`
	WhisperCaptionMode    string              `json:"whisperCaptionMode"`
	YtDlpCookiesBrowser   string              `json:"ytDlpCookiesBrowser"`
	YtDlpCookiesFile      string              `json:"ytDlpCookiesFile"`
	SkillsDriveFolderID   string              `json:"skillsDriveFolderId"`
	SkillsDriveFolderName string              `json:"skillsDriveFolderName"`
	SkillsIncludeEnv      bool                `json:"skillsIncludeEnv"`
	SkillsAutoManifest    bool                `json:"skillsAutoManifest"`
	SkillsSources         []SkillSourceConfig `json:"skillsSources"`
	AutoCheckUpdates      bool                `json:"autoCheckUpdates"`
	SidebarCollapsed      bool                `json:"sidebarCollapsed"`
}

// DefaultSkillSources returns built-in local skill roots for supported AI agents and ShortFlow Brand Brain.
func DefaultSkillSources(baseDir string) []SkillSourceConfig {
	home, _ := os.UserHomeDir()
	joinHome := func(parts ...string) string {
		if strings.TrimSpace(home) == "" {
			return ""
		}
		all := append([]string{home}, parts...)
		return filepath.Join(all...)
	}
	agyDir := joinHome(".gemini", "config", "skills")
	claudeDir := joinHome(".claude", "skills")
	geminiDir := joinHome(".gemini", "skills")
	copilotDir := joinHome(".copilot", "skills")
	agentsDir := joinHome(".agents", "skills")
	brandDir := filepath.Join(baseDir, "skill")

	return []SkillSourceConfig{
		{ID: "agy", Label: "Antigravity (agy)", AgentType: "agy", LocalDir: agyDir, Enabled: true, BuiltIn: true},
		{ID: "claude", Label: "Claude Code", AgentType: "claude", LocalDir: claudeDir, Enabled: true, BuiltIn: true},
		{ID: "gemini", Label: "Gemini CLI", AgentType: "gemini", LocalDir: geminiDir, Enabled: true, BuiltIn: true},
		{ID: "copilot", Label: "GitHub Copilot", AgentType: "copilot", LocalDir: copilotDir, Enabled: true, BuiltIn: true},
		{ID: "agents", Label: "Shared Agents (.agents)", AgentType: "agents", LocalDir: agentsDir, Enabled: true, BuiltIn: true},
		{ID: "shortflow-brand", Label: "ShortFlow Brand Brain", AgentType: "brand", LocalDir: brandDir, Enabled: true, BuiltIn: true},
	}
}

// DefaultSettings returns baseline settings rooted under baseDir.
func DefaultSettings(baseDir string) Settings {
	return Settings{
		Theme:               "dark",
		DriveRootFolderName: "ShortFlow",
		InitialEditor:       "editor-1",
		CacheDir:            filepath.Join(baseDir, "cache"),
		MaxCacheGB:          10,
		ActiveAgentID:        "agy",
		AgentEffort:          "",
		AgentModels:          map[string]string{},
		ExtraContextDirs:     []string{},
		OBSOrganizeLocal:     true,
		NotesLocalDir:        filepath.Join(baseDir, "notes"),
		NotesDriveFolderName: "notes",
		ClipsLocalDir:        filepath.Join(baseDir, "clips-projects"),
		ClipsDriveFolderName: "clips-projects",
		WhisperModelName:     "base.en",
		WhisperCaptionMode:   "whisper_ai",
		SkillsAutoManifest:   true,
		SkillsSources:       DefaultSkillSources(baseDir),
		AutoCheckUpdates:    true,
	}
}

// SettingsStore atomically reads and persists Settings under baseDir/settings.json.
type SettingsStore struct {
	mu       sync.Mutex
	path     string
	baseDir  string
	settings Settings
}

// NewSettingsStore loads baseDir/settings.json or seeds defaults when missing.
func NewSettingsStore(baseDir string) (*SettingsStore, error) {
	path := filepath.Join(baseDir, "settings.json")
	st := &SettingsStore{
		path:     path,
		baseDir:  baseDir,
		settings: DefaultSettings(baseDir),
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := st.saveLocked(); err != nil {
			return nil, fmt.Errorf("seed settings: %w", err)
		}
		return st, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	var loaded Settings
	if err := json.Unmarshal(data, &loaded); err != nil {
		return nil, fmt.Errorf("parse settings %s: %w", path, err)
	}
	var rawKeys map[string]json.RawMessage
	if json.Unmarshal(data, &rawKeys) == nil {
		if _, ok := rawKeys["obsOrganizeLocal"]; !ok {
			loaded.OBSOrganizeLocal = true
		}
		if _, ok := rawKeys["skillsAutoManifest"]; !ok {
			loaded.SkillsAutoManifest = true
		}
	}
	st.settings = normalizeSettings(loaded, baseDir)
	return st, nil
}

// Get returns a copy of the current settings.
func (s *SettingsStore) Get() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.settings
	out.AgentModels = copyMap(s.settings.AgentModels)
	out.ExtraContextDirs = append([]string{}, s.settings.ExtraContextDirs...)
	out.SkillsSources = append([]SkillSourceConfig{}, s.settings.SkillsSources...)
	return out
}

// Save normalizes and atomically persists updated settings, preserving CacheDir unless changed via SetCacheDir.
func (s *SettingsStore) Save(next Settings) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next.CacheDir = s.settings.CacheDir
	s.settings = normalizeSettings(next, s.baseDir)
	if err := s.saveLocked(); err != nil {
		return Settings{}, err
	}
	out := s.settings
	out.AgentModels = copyMap(s.settings.AgentModels)
	out.ExtraContextDirs = append([]string{}, s.settings.ExtraContextDirs...)
	out.SkillsSources = append([]SkillSourceConfig{}, s.settings.SkillsSources...)
	return out, nil
}

// SetCacheDir updates CacheDir explicitly (intended for native directory picker flows).
func (s *SettingsStore) SetCacheDir(dir string) (Settings, error) {
	clean := filepath.Clean(dir)
	if clean == "" || clean == "." {
		return Settings{}, errors.New("cache directory cannot be empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings.CacheDir = clean
	if err := s.saveLocked(); err != nil {
		return Settings{}, err
	}
	out := s.settings
	out.AgentModels = copyMap(s.settings.AgentModels)
	out.ExtraContextDirs = append([]string{}, s.settings.ExtraContextDirs...)
	out.SkillsSources = append([]SkillSourceConfig{}, s.settings.SkillsSources...)
	return out, nil
}

func (s *SettingsStore) saveLocked() error {
	raw, err := json.MarshalIndent(s.settings, "", "  ")
	if err != nil {
		return err
	}
	return WriteAtomic(s.path, append(raw, '\n'))
}

func normalizeSettings(in Settings, baseDir string) Settings {
	def := DefaultSettings(baseDir)
	switch in.Theme {
	case "light", "dark", "black", "purple":
	default:
		in.Theme = def.Theme
	}
	if in.DriveRootFolderName == "" {
		in.DriveRootFolderName = def.DriveRootFolderName
	}
	if in.InitialEditor == "" {
		in.InitialEditor = def.InitialEditor
	}
	if in.CacheDir == "" {
		in.CacheDir = def.CacheDir
	} else {
		in.CacheDir = filepath.Clean(in.CacheDir)
	}
	if in.MaxCacheGB < 1 {
		in.MaxCacheGB = def.MaxCacheGB
	} else if in.MaxCacheGB > 200 {
		in.MaxCacheGB = 200
	}
	if in.ActiveAgentID == "" {
		in.ActiveAgentID = def.ActiveAgentID
	}
	switch strings.ToLower(strings.TrimSpace(in.AgentEffort)) {
	case "low", "medium", "high", "xhigh":
		in.AgentEffort = strings.ToLower(strings.TrimSpace(in.AgentEffort))
	default:
		in.AgentEffort = ""
	}
	if in.AgentModels == nil {
		in.AgentModels = map[string]string{}
	} else {
		in.AgentModels = copyMap(in.AgentModels)
	}
	if in.OBSLocalDir != "" {
		in.OBSLocalDir = filepath.Clean(in.OBSLocalDir)
	}
	if in.AssetsLocalDir != "" {
		in.AssetsLocalDir = filepath.Clean(in.AssetsLocalDir)
	}
	if strings.TrimSpace(in.NotesLocalDir) == "" {
		in.NotesLocalDir = def.NotesLocalDir
	} else {
		in.NotesLocalDir = filepath.Clean(in.NotesLocalDir)
	}
	if strings.TrimSpace(in.NotesDriveFolderName) == "" {
		in.NotesDriveFolderName = def.NotesDriveFolderName
	}
	if strings.TrimSpace(in.ClipsLocalDir) == "" {
		in.ClipsLocalDir = def.ClipsLocalDir
	} else {
		in.ClipsLocalDir = filepath.Clean(in.ClipsLocalDir)
	}
	if strings.TrimSpace(in.ClipsDriveFolderName) == "" {
		in.ClipsDriveFolderName = def.ClipsDriveFolderName
	}
	if strings.TrimSpace(in.WhisperModelName) == "" {
		in.WhisperModelName = def.WhisperModelName
	}
	switch strings.TrimSpace(in.WhisperCaptionMode) {
	case "whisper_ai", "whisper_only", "ai_only":
	default:
		in.WhisperCaptionMode = def.WhisperCaptionMode
	}
	in.ExtraContextDirs = cleanUniqueDirs(in.ExtraContextDirs)
	in.SkillsSources = normalizeSkillSources(in.SkillsSources, baseDir)
	return in
}

func normalizeSkillSources(in []SkillSourceConfig, baseDir string) []SkillSourceConfig {
	defaults := DefaultSkillSources(baseDir)
	byID := map[string]SkillSourceConfig{}
	order := []string{}
	if len(in) == 0 {
		return defaults
	}
	for _, s := range in {
		id := strings.ToLower(strings.TrimSpace(s.ID))
		if id == "" {
			continue
		}
		cleanDir := strings.TrimSpace(s.LocalDir)
		if cleanDir != "" {
			cleanDir = filepath.Clean(cleanDir)
		}
		if _, exists := byID[id]; !exists {
			order = append(order, id)
		}
		byID[id] = SkillSourceConfig{
			ID:        id,
			Label:     strings.TrimSpace(s.Label),
			AgentType: strings.ToLower(strings.TrimSpace(s.AgentType)),
			LocalDir:  cleanDir,
			Enabled:   s.Enabled,
			BuiltIn:   s.BuiltIn,
		}
	}
	for _, d := range defaults {
		cur, ok := byID[d.ID]
		if !ok {
			order = append(order, d.ID)
			byID[d.ID] = d
			continue
		}
		if cur.Label == "" {
			cur.Label = d.Label
		}
		if cur.AgentType == "" {
			cur.AgentType = d.AgentType
		}
		if cur.LocalDir == "" {
			cur.LocalDir = d.LocalDir
		}
		cur.BuiltIn = d.BuiltIn
		byID[d.ID] = cur
	}
	out := make([]SkillSourceConfig, 0, len(order))
	for _, id := range order {
		if s, ok := byID[id]; ok {
			if s.Label == "" {
				s.Label = s.ID
			}
			if s.AgentType == "" {
				s.AgentType = "custom"
			}
			out = append(out, s)
		}
	}
	return out
}

func cleanUniqueDirs(dirs []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, d := range dirs {
		trimmed := strings.TrimSpace(d)
		if trimmed == "" {
			continue
		}
		clean := filepath.Clean(trimmed)
		key := strings.ToLower(clean)
		if !seen[key] {
			seen[key] = true
			out = append(out, clean)
		}
	}
	return out
}

func copyMap(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
