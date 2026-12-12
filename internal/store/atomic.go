package store

import (
	"os"
	"path/filepath"
	"runtime"
)

// WriteAtomic writes data to a temporary sibling file and atomically renames it into place.
func WriteAtomic(path string, data []byte) error {
	return WriteAtomicPerm(path, data, 0o644)
}

// WriteAtomicPerm behaves like WriteAtomic with an explicit POSIX mode for new files.
func WriteAtomicPerm(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// DefaultBaseDir resolves the per-user ShortFlow application data directory.
func DefaultBaseDir() (string, error) {
	if runtime.GOOS == "windows" {
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			return filepath.Join(local, "short-flow"), nil
		}
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfg, "short-flow"), nil
}

// DefaultAgentSkillDir resolves the standard Antigravity user skill directory for short-flow.
func DefaultAgentSkillDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".gemini", "config", "skills", "short-flow"), nil
}
