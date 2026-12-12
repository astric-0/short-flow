package media

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoopbackServerSupportsHTTPRange206AndRejectsUnregistered(t *testing.T) {
	srv, err := Start()
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer srv.Close()

	dir := t.TempDir()
	videoPath := filepath.Join(dir, "sample.mp4")
	content := "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	if err := os.WriteFile(videoPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	url := srv.Register("drafts/morning-hook/v1.mp4", videoPath)

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Range", "bytes=10-19")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET range failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusPartialContent {
		t.Fatalf("expected 206 Partial Content, got %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Range"); got != "bytes 10-19/36" {
		t.Fatalf("unexpected Content-Range: %q", got)
	}
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "ABCDEFGHIJ" {
		t.Fatalf("unexpected ranged body: %q", string(body))
	}

	// Reject arbitrary/wrong token path traversal attempts.
	badURL := strings.Replace(url, "/drafts/", "/../../etc/", 1)
	badResp, err := http.Get(badURL)
	if err != nil {
		t.Fatal(err)
	}
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unregistered path, got %d", badResp.StatusCode)
	}
}
