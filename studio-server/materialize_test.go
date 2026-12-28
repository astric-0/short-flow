package studioserver

import (
	"os"
	"path/filepath"
	"strings"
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
	// Second run is an idempotent no-op.
	if _, err := EnsureExtracted(base); err != nil {
		t.Fatalf("second EnsureExtracted: %v", err)
	}

	if DepsInstalled(dir) {
		t.Fatalf("expected DepsInstalled=false before node_modules exists")
	}
	for _, rel := range [][]string{
		{"node_modules", "@hyperframes", "studio-server", "package.json"},
		{"node_modules", "@hyperframes", "core", "package.json"},
		{"node_modules", "@hono", "node-server", "package.json"},
		{"node_modules", "hono", "package.json"},
	} {
		p := filepath.Join(append([]string{dir}, rel...)...)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(`{"name":"stub"}`), 0o644)
	}
	if !DepsInstalled(dir) {
		t.Fatalf("expected DepsInstalled=true once required package.json files exist")
	}

	// Outdated marker hash invalidates DepsInstalled cleanly.
	marker := filepath.Join(dir, "node_modules", ".sf-lock.sha256")
	_ = os.WriteFile(marker, []byte("stalehash\n"), 0o644)
	if DepsInstalled(dir) {
		t.Fatalf("expected DepsInstalled=false when .sf-lock.sha256 mismatches package-lock.json")
	}
	_ = os.WriteFile(marker, []byte(packageLockSHA256(dir)+"\n"), 0o644)
	if !DepsInstalled(dir) {
		t.Fatalf("expected DepsInstalled=true when .sf-lock.sha256 matches")
	}

	// Verify bundled server.mjs contains expected runtime route.
	srv, _ := os.ReadFile(filepath.Join(dir, "server.mjs"))
	if !strings.Contains(string(srv), "/api/runtime.js") {
		t.Fatalf("expected extracted server.mjs to serve /api/runtime.js")
	}
}
