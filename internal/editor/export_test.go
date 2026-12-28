package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveExportDims(t *testing.T) {
	cases := []struct {
		aspect string
		preset ExportPreset
		w, h   int
		fps    int
	}{
		{"9:16", Preset1080p30, 1080, 1920, 30},
		{"9:16", Preset1080p60, 1080, 1920, 60},
		{"9:16", Preset1440p60, 1440, 2560, 60},
		{"16:9", Preset1080p30, 1920, 1080, 30},
		{"16:9", Preset1080p60, 1920, 1080, 60},
		{"16:9", Preset1440p60, 2560, 1440, 60},
	}
	for _, tc := range cases {
		w, h, fps := ResolveExportDims(tc.aspect, tc.preset)
		if w != tc.w || h != tc.h || fps != tc.fps {
			t.Fatalf("ResolveExportDims(%q, %q) = (%d, %d, %d), want (%d, %d, %d)",
				tc.aspect, tc.preset, w, h, fps, tc.w, tc.h, tc.fps)
		}
	}
}

func TestDefaultExportPath(t *testing.T) {
	dir := filepath.Join("C:", "videos", "proj-1")
	p := &Project{Title: "My Cool Short!", Slug: "my-cool-short"}
	got := DefaultExportPath(dir, p, 2)
	want := filepath.Join(dir, "exports", "my-cool-short_v2.mp4")
	if !strings.EqualFold(got, want) {
		t.Fatalf("DefaultExportPath = %q, want %q", got, want)
	}
}

func TestBuildProjectSRT(t *testing.T) {
	t.Run("multi-clip sequential offset with trims", func(t *testing.T) {
		dir := t.TempDir()
		capDir := filepath.Join(dir, "captions")
		if err := os.MkdirAll(capDir, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(capDir, "c1.json"), []byte(`[{"id":"1","startSec":0.5,"endSec":2.0,"text":"First clip"}]`), 0o644)
		_ = os.WriteFile(filepath.Join(capDir, "c2.json"), []byte(`[{"id":"1","startSec":1.0,"endSec":2.5,"text":"Second clip"}]`), 0o644)

		proj := &Project{
			Scenes: []Scene{{
				ID: "s1",
				Clips: []ClipItem{
					{ID: "c1", DurationSec: 20, TrimStartSec: 2, TrimEndSec: 12}, // trimmed = 10s
					{ID: "c2", DurationSec: 8},
				},
			}},
		}
		srt, cnt, err := BuildProjectSRT(dir, proj, 1)
		if err != nil {
			t.Fatalf("BuildProjectSRT: %v", err)
		}
		if cnt != 2 {
			t.Fatalf("expected 2 SRT lines, got %d", cnt)
		}
		// Second clip caption should be offset by 10s -> 00:00:11,000 --> 00:00:12,500
		if !strings.Contains(srt, "00:00:11,000 --> 00:00:12,500") {
			t.Fatalf("expected offset timestamp 00:00:11,000 in SRT:\n%s", srt)
		}
	})

	t.Run("empty captions returns 0", func(t *testing.T) {
		dir := t.TempDir()
		srt, cnt, err := BuildProjectSRT(dir, &Project{}, 1)
		if err != nil || cnt != 0 || srt != "" {
			t.Fatalf("expected empty SRT, got cnt=%d err=%v", cnt, err)
		}
	})

	t.Run("ass workflow captions take priority", func(t *testing.T) {
		dir := t.TempDir()
		versDir := filepath.Join(dir, "versions")
		srcDir := filepath.Join(versDir, "sources")
		_ = os.MkdirAll(srcDir, 0o755)
		_ = os.WriteFile(filepath.Join(srcDir, "v1.ass"), []byte("[Events]\nDialogue: 0,0:00:01.00,0:00:03.00,Default,,0,0,0,,ASS line\n"), 0o644)
		_ = os.WriteFile(filepath.Join(versDir, "v1.workflow.json"), []byte(`{"sources":{"cap":{"path":"sources/v1.ass"}}}`), 0o644)

		srt, cnt, err := BuildProjectSRT(dir, &Project{}, 1)
		if err != nil || cnt != 1 || !strings.Contains(srt, "ASS line") {
			t.Fatalf("expected ASS line in SRT, got cnt=%d err=%v srt=%q", cnt, err, srt)
		}
	})
}

func TestCopyFileAtomic(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.mp4")
	dst := filepath.Join(dir, "exports", "out.mp4")
	if err := os.WriteFile(src, []byte("mp4-payload"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := CopyFileAtomic(src, dst); err != nil {
		t.Fatalf("CopyFileAtomic: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != "mp4-payload" {
		t.Fatalf("unexpected dst contents: %q (err=%v)", string(got), err)
	}
	if _, err := os.Stat(dst + ".part.mp4"); !os.IsNotExist(err) {
		t.Fatalf("expected temp part file to be cleaned up")
	}

	// Rejects identical src/dst
	if err := CopyFileAtomic(src, src); err == nil {
		t.Fatalf("expected error when src and dst are identical")
	}
}
