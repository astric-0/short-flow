package editor

import (
	"path/filepath"
	"strings"
)

// SidecarPath returns a project-scoped sidecar file path (e.g. "chat.json", "bgm.json", "director_state.json").
func (s *Service) SidecarPath(projectID, relPath string) string {
	return filepath.Join(s.ProjectDir(strings.TrimSpace(projectID)), relPath)
}

// ReadSidecarJSON loads a JSON sidecar file from the project directory into dst.
func (s *Service) ReadSidecarJSON(projectID, relPath string, dst any) error {
	return readJSON(s.SidecarPath(projectID, relPath), dst)
}

// WriteSidecarJSON atomically writes a JSON sidecar file inside the project directory.
func (s *Service) WriteSidecarJSON(projectID, relPath string, v any) error {
	return writeJSONAtomic(s.SidecarPath(projectID, relPath), v)
}
