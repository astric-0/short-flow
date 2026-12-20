package skillsync

import (
	"os"
	"path/filepath"
	"short-flow/internal/sync2way"
	"strings"
)

var alwaysExcludedDirs = map[string]bool{
	".venv":        true,
	"venv":         true,
	"env":          true,
	"node_modules": true,
	"__pycache__":  true,
	".git":         true,
	".hg":          true,
	".svn":         true,
	".pytest_cache": true,
	".mypy_cache":  true,
}

var alwaysExcludedExts = map[string]bool{
	".pyc":    true,
	".pyo":    true,
	".tmp":    true,
	".bak":    true,
	".orig":   true,
	".swp":    true,
	".log":    true,
	".db-wal": true,
	".db-shm": true,
}

var alwaysExcludedFiles = map[string]bool{
	".ds_store": true,
	"thumbs.db": true,
}

var sensitiveEnvExts = map[string]bool{
	".key":   true,
	".pem":   true,
	".pfx":   true,
	".token": true,
}

var embeddedCoreSkillNames = map[string]bool{
	"short-flow":                  true,
	"short-flow-channel-audit":    true,
	"short-flow-skill-maintainer": true,
	"shortflow-studio":            true,
	"shortflow-go-live-prep":      true,
	"shortflow-thumbnail-only":    true,
	"shortflow-packaging-only":    true,
}

var allowedBrandFiles = map[string]bool{
	"brand-brain.json":   true,
	"channel-profile.md": true,
	"presets.json":       true,
	"learnings.jsonl":    true,
}

// IsEmbeddedCoreSkill reports whether a skill folder name inside an agent directory
// is auto-managed by ShortFlow's embedded assets (skipped from user skill sync).
func IsEmbeddedCoreSkill(name string) bool {
	return embeddedCoreSkillNames[strings.ToLower(strings.TrimSpace(name))]
}

// IsAllowedBrandFile reports whether a filename inside ShortFlow's skill directory is user-owned Brand Brain state.
func IsAllowedBrandFile(relPath string) bool {
	norm := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(relPath, `\`, `/`)))
	return allowedBrandFiles[norm]
}

// ShouldExclude evaluates exclusion rules (runtime bloat, junk, symlinks/junctions, and optional .env/local.md).
func ShouldExclude(relPath string, isDir bool, agentType string, includeEnv bool) bool {
	norm := strings.ReplaceAll(strings.TrimSpace(relPath), `\`, `/`)
	norm = strings.Trim(norm, "/")
	if norm == "" {
		return false
	}
	parts := strings.Split(norm, "/")
	base := strings.ToLower(parts[len(parts)-1])

	if strings.HasPrefix(base, ".shortflow-") || strings.HasPrefix(base, "shortflow-backup-") {
		return true
	}

	// Brand Brain bucket only tracks user-owned Brand Brain files at top level.
	if strings.EqualFold(agentType, "brand") {
		if isDir {
			return true
		}
		return !allowedBrandFiles[strings.ToLower(norm)]
	}

	for i, seg := range parts {
		lowerSeg := strings.ToLower(seg)
		if (isDir || i < len(parts)-1) && alwaysExcludedDirs[lowerSeg] {
			return true
		}
	}
	if isDir {
		return false
	}

	if alwaysExcludedFiles[base] {
		return true
	}
	ext := strings.ToLower(filepath.Ext(base))
	if alwaysExcludedExts[ext] {
		return true
	}

	if !includeEnv {
		if base == ".env" || strings.HasPrefix(base, ".env.") || base == "local.md" || strings.Contains(base, ".local.") {
			return true
		}
		if sensitiveEnvExts[ext] {
			return true
		}
	}
	return false
}

// IsSymlinkOrJunction checks os.Lstat cleanly so built-in/system symlinks are not uploaded.
func IsSymlinkOrJunction(path string) bool {
	st, err := os.Lstat(path)
	if err != nil {
		return false
	}
	return st.Mode()&os.ModeSymlink != 0
}

// ParseSkillFrontmatter extracts name & description from a SKILL.md YAML frontmatter block cleanly.
func ParseSkillFrontmatter(md string) (name string, description string) {
	norm := strings.ReplaceAll(md, "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return "", ""
	}
	rest := norm[4:]
	endIdx := strings.Index(rest, "\n---")
	if endIdx < 0 {
		return "", ""
	}
	fm := rest[:endIdx]
	lines := strings.Split(fm, "\n")
	var multiKey string
	var multiLines []string
	flushMulti := func() {
		if multiKey == "" {
			return
		}
		joined := strings.TrimSpace(strings.Join(multiLines, " "))
		if multiKey == "description" && description == "" {
			description = joined
		} else if multiKey == "name" && name == "" {
			name = joined
		}
		multiKey = ""
		multiLines = nil
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if multiKey != "" {
			if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
				if trimmed != "" {
					multiLines = append(multiLines, trimmed)
				}
				continue
			}
			flushMulti()
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(key))
		v := strings.TrimSpace(val)
		if v == ">" || v == ">-" || v == "|" || v == "|-" {
			if k == "name" || k == "description" {
				multiKey = k
			}
			continue
		}
		v = strings.Trim(v, `"'`)
		if k == "name" {
			name = v
		} else if k == "description" {
			description = v
		}
	}
	flushMulti()
	return strings.TrimSpace(name), strings.TrimSpace(description)
}

// ResolveCLIStatuses live-checks each CLI dependency against PATH via lookPath.
func ResolveCLIStatuses(deps []CLIDependency, lookPath func(string) (string, error)) []CLIDependency {
	if len(deps) == 0 {
		return []CLIDependency{}
	}
	out := make([]CLIDependency, 0, len(deps))
	for _, d := range deps {
		cmd := strings.TrimSpace(d.Command)
		if cmd == "" {
			continue
		}
		item := d
		item.Command = cmd
		if lookPath != nil {
			if resolved, err := lookPath(cmd); err == nil && strings.TrimSpace(resolved) != "" {
				item.Installed = true
				item.ResolvedPath = resolved
			} else {
				item.Installed = false
				item.ResolvedPath = ""
			}
		}
		out = append(out, item)
	}
	return out
}

// SanitizeSlug converts an arbitrary label into a safe lowercase filename/ID slug.
func SanitizeSlug(raw string) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	prevDash := false
	for _, r := range lower {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "dep"
	}
	return out
}

// PreviewKindForPath maps a skill file extension cleanly via sync2way MIME detection.
func PreviewKindForPath(name string) (kind string, mimeType string) {
	mimeType = sync2way.DetectMimeType(name)
	ext := strings.ToLower(filepath.Ext(name))
	switch {
	case ext == ".md" || ext == ".txt" || ext == ".json" || ext == ".yaml" || ext == ".yml" ||
		ext == ".ps1" || ext == ".cmd" || ext == ".bat" || ext == ".sh" || ext == ".py" ||
		ext == ".js" || ext == ".ts" || ext == ".jsonl" || ext == ".toml" || ext == ".ini":
		return "text", mimeType
	case strings.HasPrefix(mimeType, "image/"):
		return "image", mimeType
	case ext == ".zip":
		return "zip", mimeType
	default:
		return "binary", mimeType
	}
}
