package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
)

// AgentConfig describes a configurable local AI CLI/ACP runner.
type AgentConfig struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Description   string            `json:"description"`
	Protocol      string            `json:"protocol"` // "acp" or "cli"
	Command       string            `json:"command"`
	Aliases       []string          `json:"aliases,omitempty"`
	Args          []string          `json:"args"`
	RunCommand    string            `json:"runCommand,omitempty"`
	RunArgs       []string          `json:"runArgs,omitempty"`
	PromptVia     string            `json:"promptVia,omitempty"` // "stdin" (default) or "arg"
	OutputFormat  string            `json:"outputFormat,omitempty"`
	Env           map[string]string `json:"env,omitempty"`
	ModelsCommand string            `json:"modelsCommand,omitempty"`
	ModelsArgs    []string          `json:"modelsArgs,omitempty"`
}

// AgentStatus pairs an AgentConfig with live local PATH availability.
type AgentStatus struct {
	AgentConfig
	Available       bool   `json:"available"`
	ResolvedCommand string `json:"resolvedCommand,omitempty"`
}

// DefaultAgents returns built-in local agent presets (Antigravity first, swappable anytime).
func DefaultAgents() []AgentConfig {
	return []AgentConfig{
		{
			ID:            "agy",
			Name:          "Antigravity (agy)",
			Description:   "Default local agent with native video reading and YT Analytics skill/MCP support",
			Protocol:      "cli",
			Command:       "agy",
			Args:          []string{"acp"},
			RunCommand:    "agy",
			RunArgs:       []string{"--output-format", "stream-json", "--mode", "auto", "--add-dir", "{bundle_dir}", "--add-dir", "{skill_dir}"},
			PromptVia:     "stdin",
			OutputFormat:  "agy-stream",
			ModelsCommand: "agy",
			ModelsArgs:    []string{"models"},
		},
		{
			ID:           "claude",
			Name:         "Claude Code",
			Description:  "Anthropic Claude Code CLI or ACP",
			Protocol:     "cli",
			Command:      "claude-agent-acp",
			Aliases:      []string{"claude-code-acp", "claude"},
			Args:         []string{},
			RunCommand:   "claude",
			RunArgs:      []string{"-p", "--output-format", "text"},
			PromptVia:    "stdin",
			OutputFormat: "text",
		},
		{
			ID:           "gemini",
			Name:         "Gemini CLI",
			Description:  "Google Gemini CLI",
			Protocol:     "cli",
			Command:      "gemini",
			Args:         []string{"--acp"},
			RunCommand:   "gemini",
			RunArgs:      []string{"-p", "{prompt}"},
			PromptVia:    "arg",
			OutputFormat: "text",
		},
	}
}

// AgentStore manages baseDir/agents.json cleanly without clobbering custom user entries.
type AgentStore struct {
	mu     sync.Mutex
	path   string
	agents []AgentConfig
}

// NewAgentStore loads agents.json or seeds DefaultAgents() if missing.
func NewAgentStore(baseDir string) (*AgentStore, error) {
	path := filepath.Join(baseDir, "agents.json")
	s := &AgentStore{path: path}
	if err := s.Reload(); err != nil {
		return nil, err
	}
	return s, nil
}

// Path returns the path to agents.json.
func (s *AgentStore) Path() string {
	return s.path
}

// Reload re-reads agents.json from disk (seeding defaults on first launch).
func (s *AgentStore) Reload() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.agents = DefaultAgents()
		raw, mErr := json.MarshalIndent(s.agents, "", "  ")
		if mErr != nil {
			return mErr
		}
		return WriteAtomic(s.path, append(raw, '\n'))
	}
	if err != nil {
		return fmt.Errorf("read agents: %w", err)
	}
	var parsed []AgentConfig
	if err := json.Unmarshal(data, &parsed); err != nil {
		return fmt.Errorf("parse agents %s: %w", s.path, err)
	}
	if len(parsed) == 0 {
		return fmt.Errorf("agents config %s is empty", s.path)
	}
	defaultsByID := make(map[string]AgentConfig)
	for _, d := range DefaultAgents() {
		defaultsByID[d.ID] = d
	}
	backfilled := false
	for i := range parsed {
		if def, ok := defaultsByID[parsed[i].ID]; ok {
			if len(parsed[i].RunArgs) == 0 && len(def.RunArgs) > 0 {
				parsed[i].RunArgs = append([]string(nil), def.RunArgs...)
				backfilled = true
			}
			if parsed[i].RunCommand == "" && def.RunCommand != "" {
				parsed[i].RunCommand = def.RunCommand
				backfilled = true
			}
			if parsed[i].PromptVia == "" && def.PromptVia != "" {
				parsed[i].PromptVia = def.PromptVia
				backfilled = true
			}
			if parsed[i].OutputFormat == "" && def.OutputFormat != "" {
				parsed[i].OutputFormat = def.OutputFormat
				backfilled = true
			}
			// Smoothly upgrade SHOW-4 default agy batch config to live stream-json.
			if parsed[i].ID == "agy" && parsed[i].OutputFormat == "agy-json" {
				parsed[i].OutputFormat = "agy-stream"
				for j := 0; j+1 < len(parsed[i].RunArgs); j++ {
					if parsed[i].RunArgs[j] == "--output-format" && parsed[i].RunArgs[j+1] == "json" {
						parsed[i].RunArgs[j+1] = "stream-json"
					}
				}
				backfilled = true
			}
		}
	}
	s.agents = parsed
	if backfilled {
		if raw, mErr := json.MarshalIndent(s.agents, "", "  "); mErr == nil {
			_ = WriteAtomic(s.path, append(raw, '\n'))
		}
	}
	return nil
}

// Find returns the configured AgentConfig matching id (or first agent if id is empty).
func (s *AgentStore) Find(id string) (AgentConfig, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ag := range s.agents {
		if ag.ID == id {
			return ag, true
		}
	}
	return AgentConfig{}, false
}

// ListStatuses checks command availability using lookPath (defaulting to exec.LookPath).
func (s *AgentStore) ListStatuses(lookPath func(string) (string, error)) []AgentStatus {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	s.mu.Lock()
	agents := make([]AgentConfig, len(s.agents))
	copy(agents, s.agents)
	s.mu.Unlock()

	out := make([]AgentStatus, 0, len(agents))
	for _, ag := range agents {
		resolved, ok := resolveCommand(ag, lookPath)
		out = append(out, AgentStatus{
			AgentConfig:     ag,
			Available:       ok,
			ResolvedCommand: resolved,
		})
	}
	return out
}

func resolveCommand(ag AgentConfig, lookPath func(string) (string, error)) (string, bool) {
	var candidates []string
	if ag.RunCommand != "" {
		candidates = append(candidates, ag.RunCommand)
	}
	if ag.Command != "" && ag.Command != ag.RunCommand {
		candidates = append(candidates, ag.Command)
	}
	candidates = append(candidates, ag.Aliases...)
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if path, err := lookPath(c); err == nil && path != "" {
			return path, true
		}
	}
	return "", false
}
