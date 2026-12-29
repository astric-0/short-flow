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

	t.Run("keepRanges cuts shift SRT timestamps", func(t *testing.T) {
		dir := t.TempDir()
		_ = os.MkdirAll(filepath.Join(dir, "captions"), 0o755)
		_ = os.WriteFile(filepath.Join(dir, "captions", "c1.json"), []byte(`[
			{"id":"1","startSec":0.2,"endSec":1.2,"text":"Cut intro"},
			{"id":"2","startSec":5.0,"endSec":7.0,"text":"Kept line"}
		]`), 0o644)
		proj := &Project{
			KeepRanges: []TimeRange{{StartSec: 2.0, EndSec: 12.0}},
			Scenes:     []Scene{{ID: "s1", Clips: []ClipItem{{ID: "c1", DurationSec: 12}}}},
		}
		srt, cnt, err := BuildProjectSRT(dir, proj, 1)
		if err != nil || cnt != 1 || !strings.Contains(srt, "Kept line") || strings.Contains(srt, "Cut intro") {
			t.Fatalf("expected only Kept line in SRT, got cnt=%d err=%v srt=%q", cnt, err, srt)
		}
		if !strings.Contains(srt, "00:00:03,000 --> 00:00:05,000") {
			t.Fatalf("expected shifted timestamp 00:00:03,000 in SRT:\n%s", srt)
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

func TestResolveDriftCanvasDimsSourceClamp(t *testing.T) {
	w, h, fps := ResolveDriftCanvasDims("9:16", PresetSource, []ClipItem{{Width: 1081, Height: 1919, FPS: 59.94}})
	if w != 1082 || h != 1920 || fps != 60 {
		t.Fatalf("expected even rounded 1082x1920@60, got %dx%d@%d", w, h, fps)
	}
}

func TestBuildFFmpegTranscodeArgs(t *testing.T) {
	nvArgs := strings.Join(buildFFmpegTranscodeArgs("in.mp4", "out.part.mp4", 1920, 1080, 60, QualityFast, "h264_nvenc"), " ")
	if !strings.Contains(nvArgs, "-c:v h264_nvenc -preset p2 -cq 24") {
		t.Fatalf("unexpected nvenc args: %s", nvArgs)
	}
	cpuArgs := strings.Join(buildFFmpegTranscodeArgs("in.mp4", "out.part.mp4", 1080, 1920, 30, QualityBalanced, ""), " ")
	if !strings.Contains(cpuArgs, "-c:v libx264 -crf 20 -preset medium") {
		t.Fatalf("unexpected libx264 args: %s", cpuArgs)
	}
}
