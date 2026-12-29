package studioserver

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureExtractedAndDepsCheck(t *testing.T) {
	base := t.TempDir()
	dir, err := EnsureExtracted(base)
	if err != nil {
		t.Fatalf("EnsureExtracted: %v", err)
	}
	for _, name := range bundledFiles {
		raw, rErr := os.ReadFile(filepath.Join(dir, name))
		if rErr != nil || len(raw) == 0 {
			t.Fatalf("expected non-empty extracted %s (err=%v)", name, rErr)
		}
	}
	if _, err := EnsureExtracted(base); err != nil {
		t.Fatalf("second EnsureExtracted: %v", err)
	}
	if !DepsInstalled(dir) {
		t.Fatalf("expected DepsInstalled=true once bundled Photopea scripts exist")
	}
}
