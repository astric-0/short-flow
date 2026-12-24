package editor

import (
	"fmt"
	"path/filepath"
	"strings"
)

// ProjectsIndexPath returns the path to the custom project locations index file.
func ProjectsIndexPath(baseDir string) string {
	return filepath.Join(baseDir, "editor_projects_index.json")
}

// LoadProjectsIndex reads the projectID -> parentDir mapping from baseDir.
func LoadProjectsIndex(baseDir string) map[string]string {
	idx := make(map[string]string)
	if baseDir == "" {
		return idx
	}
	_ = readJSON(ProjectsIndexPath(baseDir), &idx)
	return idx
}

// SaveProjectsIndex atomically writes the projectID -> parentDir mapping.
func SaveProjectsIndex(baseDir string, idx map[string]string) error {
	return writeJSONAtomic(ProjectsIndexPath(baseDir), idx)
}

// IsValidAspectRatio reports whether raw is a positive W:H or WxH aspect ratio.
func IsValidAspectRatio(raw string) bool {
	s := strings.TrimSpace(strings.ToLower(raw))
	s = strings.ReplaceAll(s, "x", ":")
	parts := strings.Split(s, ":")
	if len(parts) != 2 {
		return false
	}
	var w, h float64
	if _, err := fmt.Sscanf(strings.TrimSpace(parts[0]), "%f", &w); err != nil || w <= 0 {
		return false
	}
	if _, err := fmt.Sscanf(strings.TrimSpace(parts[1]), "%f", &h); err != nil || h <= 0 {
		return false
	}
	return true
}

// NormalizeAspectRatio normalizes "16x9" or " 4 : 5 " to "16:9" / "4:5".
func NormalizeAspectRatio(raw string) string {
	s := strings.TrimSpace(strings.ToLower(raw))
	s = strings.ReplaceAll(s, "x", ":")
	parts := strings.Split(s, ":")
	if len(parts) != 2 {
		return strings.TrimSpace(raw)
	}
	return strings.TrimSpace(parts[0]) + ":" + strings.TrimSpace(parts[1])
}
