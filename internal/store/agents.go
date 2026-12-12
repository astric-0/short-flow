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
			Protocol:      "acp",
			Command:       "agy",
			Args:          []string{"acp"},
			ModelsCommand: "agy",
			ModelsArgs:    []string{"models"},
		},
		{
			ID:          "claude",
			Name:        "Claude Code (ACP)",
			Description: "Anthropic Claude Code over ACP",
			Protocol:    "acp",
			Command:     "claude-agent-acp",
			Aliases:     []string{"claude-code-acp"},
			Args:        []string{},
		},
		{
			ID:          "gemini",
			Name:        "Gemini CLI",
			Description: "Google Gemini CLI over ACP",
			Protocol:    "acp",
			Command:     "gemini",
			Args:        []string{"--acp"},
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
	s.agents = parsed
	return nil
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
	candidates := append([]string{ag.Command}, ag.Aliases...)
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
