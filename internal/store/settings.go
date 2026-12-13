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
	OBSLocalDir           string            `json:"obsLocalDir"`
	OBSDriveFolderID      string            `json:"obsDriveFolderId"`
	OBSDriveFolderName    string            `json:"obsDriveFolderName"`
	OBSOrganizeLocal      bool              `json:"obsOrganizeLocal"`
	AssetsLocalDir        string            `json:"assetsLocalDir"`
	AssetsDriveFolderID   string            `json:"assetsDriveFolderId"`
	AssetsDriveFolderName string            `json:"assetsDriveFolderName"`
	AutoCheckUpdates      bool              `json:"autoCheckUpdates"`
	SidebarCollapsed    bool              `json:"sidebarCollapsed"`
}

// DefaultSettings returns baseline settings rooted under baseDir.
func DefaultSettings(baseDir string) Settings {
	return Settings{
		Theme:               "dark",
		DriveRootFolderName: "ShortFlow",
		InitialEditor:       "editor-1",
		CacheDir:            filepath.Join(baseDir, "cache"),
		MaxCacheGB:          10,
		ActiveAgentID:       "agy",
		AgentEffort:         "",
		AgentModels:         map[string]string{},
		ExtraContextDirs:    []string{},
		OBSOrganizeLocal:    true,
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
	in.ExtraContextDirs = cleanUniqueDirs(in.ExtraContextDirs)
	return in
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
