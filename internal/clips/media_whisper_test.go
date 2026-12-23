package clips

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommentTimestampClusteringAndIdeas(t *testing.T) {
	comments := []RawComment{
		{ID: "1", Text: "14:22 made me cry laughing!!", LikeCount: 120},
		{ID: "2", Text: "bro at 14:28 that flick was unreal", LikeCount: 80},
		{ID: "3", Text: "1:05:10 classic throw", LikeCount: 40},
		{ID: "4", Text: "Please do a ranked guide with Kai next!", LikeCount: 95},
		{ID: "5", Text: "99:99 fake past duration", LikeCount: 500},
	}
	clusters := ClusterCommentsByTimestamp(comments, 4200, 15, 10)
	if len(clusters) != 2 {
		t.Fatalf("expected 2 clusters (99:99 ignored), got %d: %+v", len(clusters), clusters)
	}
	if clusters[0].CommentCount != 2 || clusters[0].TotalLikes != 200 {
		t.Fatalf("expected 14:22/14:28 merged cluster first, got %+v", clusters[0])
	}
	ideas := ExtractGeneralIdeas(comments, 5)
	if len(ideas) != 1 || !strings.Contains(ideas[0], "ranked guide") {
		t.Fatalf("expected 1 general idea, got %+v", ideas)
	}
}

func TestParseVTTTranscriptAndSlice(t *testing.T) {
	raw := `WEBVTT
Kind: captions
Language: en

00:00:10.000 --> 00:00:12.000
<c>No way he peeks</c>

00:00:12.000 --> 00:00:14.000
No way he peeks that right now

00:00:14.000 --> 00:00:16.000
[music]
`
	lines := ParseVTTTranscript(raw)
	if len(lines) != 3 {
		t.Fatalf("expected 3 VTT lines, got %d: %+v", len(lines), lines)
	}
	if lines[1].Text != "that right now" {
		t.Fatalf("expected rolling duplicate stripped to 'that right now', got %q", lines[1].Text)
	}
	if !lines[2].Unclear {
		t.Fatalf("expected [music] flagged unclear, got %+v", lines[2])
	}
	sliced := SliceTranscriptLines(lines, 11, 15, true)
	if len(sliced) != 3 || sliced[0].StartSec != 0 {
		t.Fatalf("unexpected sliced lines: %+v", sliced)
	}
}

func TestParseWhisperJSONAndDetect(t *testing.T) {
	raw := []byte(`{
	  "transcription": [
	    {"offsets": {"from": 0, "to": 1800}, "text": "[BLANK_AUDIO]", "tokens": [{"text": "[_BEG_]", "p": 0.9}]},
	    {"offsets": {"from": 2000, "to": 4500}, "text": " Watch mid right now! 🔥", "tokens": [{"text": " Watch", "p": 0.92}, {"text": " mid", "p": 0.88}]},
	    {"offsets": {"from": 4600, "to": 6100}, "text": "muffled callout", "tokens": [{"text": "muffled", "p": 0.25}, {"text": "callout", "p": 0.30}]}
	  ]
	}`)
	lines, err := ParseWhisperJSON(raw)
	if err != nil {
		t.Fatalf("ParseWhisperJSON: %v", err)
	}
	if len(lines) != 2 {
		t.Fatalf("expected 2 spoken lines (blank filtered), got %d: %+v", len(lines), lines)
	}
	if strings.Contains(lines[0].Text, "🔥") || lines[0].Unclear {
		t.Fatalf("unexpected line 0: %+v", lines[0])
	}
	if !lines[1].Unclear {
		t.Fatalf("expected low-confidence segment marked unclear, got %+v", lines[1])
	}

	base := t.TempDir()
	binDir := ManagedWhisperDir(base)
	modelsDir := ManagedWhisperModelsDir(base)
	_ = os.MkdirAll(modelsDir, 0o755)
	exePath := filepath.Join(binDir, "whisper-cli.exe")
	_ = os.WriteFile(exePath, []byte("stub"), 0o755)
	modelPath := filepath.Join(modelsDir, "ggml-base.en.bin")
	_ = os.WriteFile(modelPath, make([]byte, 1024*1024+16), 0o644)

	st := DetectWhisper(base, "", "base.en", "whisper_ai", func(string) (string, error) { return "", os.ErrNotExist })
	if !st.Installed || st.Source != "managed" || len(st.InstalledModels) != 1 || st.InstalledModels[0] != "base.en" {
		t.Fatalf("unexpected DetectWhisper status: %+v", st)
	}
}

func TestPickWhisperReleaseAssetSkipsEmptyReleases(t *testing.T) {
	releases := []ghRelease{
		{TagName: "v1.9.6"},
		{
			TagName: "b5907-draft",
			Draft:   true,
			Assets: []struct {
				Name               string `json:"name"`
				BrowserDownloadURL string `json:"browser_download_url"`
			}{{Name: "whisper-bin-x64.zip", BrowserDownloadURL: "https://example/draft.zip"}},
		},
		{
			TagName: "b5907",
			Assets: []struct {
				Name               string `json:"name"`
				BrowserDownloadURL string `json:"browser_download_url"`
			}{
				{Name: "whisper-bin-ubuntu-x64.tar.gz", BrowserDownloadURL: "https://example/linux.tar.gz"},
				{Name: "whisper-bin-x64.zip", BrowserDownloadURL: "https://example/win.zip"},
			},
		},
	}
	tag, name, dl := pickWhisperReleaseAsset(releases)
	if tag != "b5907" || name != "whisper-bin-x64.zip" || dl != "https://example/win.zip" {
		t.Fatalf("unexpected pick: tag=%q name=%q dl=%q", tag, name, dl)
	}
}
