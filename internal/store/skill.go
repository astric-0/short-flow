package store

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"short-flow/skills"
	"strings"
)

// SkillStatus reports the state of ShortFlow's two-layer Skill files.
type SkillStatus struct {
	CoreSkillPath       string `json:"coreSkillPath"`
	AgentSkillPath      string `json:"agentSkillPath"`
	AgentSkillInstalled bool   `json:"agentSkillInstalled"`
	ChannelProfilePath  string `json:"channelProfilePath"`
	LearningsPath       string `json:"learningsPath"`
	LearningsCount      int    `json:"learningsCount"`
}

// SkillStore manages the updatable embedded SKILL.md alongside preserved client memory files.
type SkillStore struct {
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

// EnsureFiles updates the bundled core SKILL.md while seeding client-owned files ONLY when missing.
func (s *SkillStore) EnsureFiles() (SkillStatus, error) {
	if err := os.MkdirAll(s.baseDir, 0o755); err != nil {
		return SkillStatus{}, fmt.Errorf("create skill dir: %w", err)
	}
	corePath := filepath.Join(s.baseDir, "SKILL.md")
	if err := WriteAtomic(corePath, []byte(skills.CoreSkill)); err != nil {
		return SkillStatus{}, fmt.Errorf("sync core SKILL.md: %w", err)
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

	return s.Status(), nil
}

// InstallCoreToAgentDir writes/refreshes only SKILL.md inside the client's agent skills folder.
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
