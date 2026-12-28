package editor

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Service struct {
	projectsDir string
	skillDir    string
}

func NewService(projectsDir, skillDir string) *Service {
	return &Service{
		projectsDir: projectsDir,
		skillDir:    skillDir,
	}
}

func (s *Service) ProjectDir(projectID string) string {
	return filepath.Join(s.projectsDir, projectID)
}

func (s *Service) CreateProject(title string, format FormatMode, brief string) (Project, error) {
	if format == "" {
		format = FormatShort
	}
	now := time.Now().UTC()
	slug := slugify(title)
	id := fmt.Sprintf("%s-%s", now.Format("2006-01-02"), slug)
	dir := s.ProjectDir(id)

	for _, sub := range []string{"versions", "cache"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return Project{}, err
		}
	}

	p := Project{
		ID:     id,
		Title:  title,
		Slug:   slug,
		Format: format,
		Brief:  brief,
		Scenes: []Scene{{ID: "scene-1", Title: "Main"}},
		StyleMix: StyleMix{
			Base: "channel-dna",
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.SaveProject(p); err != nil {
		return Project{}, err
	}
	return p, nil
}

func (s *Service) SaveProject(p Project) error {
	p.UpdatedAt = time.Now().UTC()
	return writeJSONAtomic(filepath.Join(s.ProjectDir(p.ID), "project.json"), p)
}

func (s *Service) LoadProject(projectID string) (Project, error) {
	var p Project
	err := readJSON(filepath.Join(s.ProjectDir(projectID), "project.json"), &p)
	return p, err
}

func (s *Service) ListProjects() ([]Project, error) {
	entries, err := os.ReadDir(s.projectsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Project
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if p, err := s.LoadProject(e.Name()); err == nil {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

func (s *Service) ReorderClips(projectID, sceneID string, orderedClipIDs []string) (Project, error) {
	p, err := s.LoadProject(projectID)
	if err != nil {
		return Project{}, err
	}
	for i := range p.Scenes {
		if p.Scenes[i].ID != sceneID {
			continue
		}
		byID := make(map[string]ClipItem, len(p.Scenes[i].Clips))
		for _, c := range p.Scenes[i].Clips {
			byID[c.ID] = c
		}
		reordered := make([]ClipItem, 0, len(orderedClipIDs))
		for _, id := range orderedClipIDs {
			if c, ok := byID[id]; ok {
				reordered = append(reordered, c)
				delete(byID, id)
			}
		}
		for _, leftover := range byID {
			reordered = append(reordered, leftover)
		}
		p.Scenes[i].Clips = reordered
		break
	}
	return p, s.SaveProject(p)
}

func (s *Service) LoadNotes(projectID string) ([]Note, error) {
	var notes []Note
	err := readJSON(filepath.Join(s.ProjectDir(projectID), "notes.json"), &notes)
	if os.IsNotExist(err) {
		return nil, nil
	}
	return notes, err
}

func (s *Service) SaveNotes(projectID string, notes []Note) error {
	sort.Slice(notes, func(i, j int) bool { return notes[i].TimestampS < notes[j].TimestampS })
	return writeJSONAtomic(filepath.Join(s.ProjectDir(projectID), "notes.json"), notes)
}

func (s *Service) AddNote(projectID string, n Note) ([]Note, error) {
	notes, err := s.LoadNotes(projectID)
	if err != nil {
		return nil, err
	}
	if n.ID == "" {
		n.ID = fmt.Sprintf("note-%d", time.Now().UnixNano())
	}
	if n.CreatedAt.IsZero() {
		n.CreatedAt = time.Now().UTC()
	}
	notes = append(notes, n)
	sort.Slice(notes, func(i, j int) bool { return notes[i].TimestampS < notes[j].TimestampS })
	err = writeJSONAtomic(filepath.Join(s.ProjectDir(projectID), "notes.json"), notes)
	return notes, err
}

func (s *Service) SaveStyleProfile(sp StyleProfile) error {
	sp.UpdatedAt = time.Now().UTC()
	dir := filepath.Join(s.skillDir, "styles")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return writeJSONAtomic(filepath.Join(dir, sp.ID+".json"), sp)
}

func (s *Service) LoadStyleProfile(id string) (StyleProfile, error) {
	var sp StyleProfile
	err := readJSON(filepath.Join(s.skillDir, "styles", id+".json"), &sp)
	if err == nil && sp.ID == "channel-dna" && sp.Constants.Captions.YPositionPct == 62 {
		sp.Constants.Captions.YPositionPct = 76
		_ = s.SaveStyleProfile(sp)
	}
	return sp, err
}

func (s *Service) RenderVersion(ctx context.Context, projectID string, version int, resume bool) (string, error) {
	dir := s.ProjectDir(projectID)
	spec := filepath.Join(dir, "versions", fmt.Sprintf("v%d.workflow.json", version))
	receipt := filepath.Join(dir, "cache", fmt.Sprintf("v%d_receipt.json", version))
	return RunWorkflowRender(ctx, dir, spec, receipt, resume)
}

func writeJSONAtomic(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readJSON(path string, dst any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if r == ' ' || r == '-' || r == '_' {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "untitled"
	}
	return out
}
