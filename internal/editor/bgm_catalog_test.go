package editor

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestValidateFreeArchiveURL(t *testing.T) {
	valid := []string{
		"https://incompetech.com/music/royalty-free/mp3-royaltyfree/The%20Britons.mp3",
		"https://incompetech.com/music/royalty-free/mp3-royaltyfree/Sneaky%20Snitch.mp3",
	}
	for _, u := range valid {
		if err := ValidateFreeArchiveURL(u); err != nil {
			t.Fatalf("expected valid URL %q, got error: %v", u, err)
		}
	}

	invalid := []string{
		"",
		"http://incompetech.com/music/royalty-free/mp3-royaltyfree/Sneaky%20Snitch.mp3",
		"https://evil.example.com/music/royalty-free/mp3-royaltyfree/Sneaky%20Snitch.mp3",
		"https://incompetech.com/music/royalty-free/mp3-royaltyfree/../secret.mp3",
		"https://incompetech.com/music/royalty-free/mp3-royaltyfree/sub/track.mp3",
		"https://incompetech.com/music/royalty-free/mp3-royaltyfree/track.mp3?foo=bar",
		"https://incompetech.com/music/royalty-free/mp3-royaltyfree/",
	}
	for _, u := range invalid {
		if err := ValidateFreeArchiveURL(u); err == nil {
			t.Fatalf("expected invalid URL %q to fail validation", u)
		}
	}
}

func TestParseIncompetechPiecesJSONAndMatch(t *testing.T) {
	raw := []byte(`[
		{
			"title": "Sneaky Snitch",
			"filename": "Sneaky Snitch.mp3",
			"length": "00:02:16",
			"instruments": "Pizzicato Strings, Woodwinds",
			"genre": "12",
			"bpm": "116",
			"description": "Playful stealthy comedy cue",
			"feel": "Humorous, Quirky",
			"url": "https://incompetech.com/music/royalty-free/mp3-royaltyfree/Sneaky%20Snitch.mp3",
			"license": "CC BY 4.0",
			"credit": "\"Sneaky Snitch\" Kevin MacLeod (incompetech.com)\nLicensed under Creative Commons: By Attribution 4.0 License"
		},
		{
			"title": "The Britons",
			"filename": "The Britons.mp3",
			"length": "00:05:06",
			"instruments": "Orchestra",
			"genre": "1",
			"bpm": "90",
			"description": "Epic cinematic score",
			"feel": "Epic, Driving",
			"url": "https://incompetech.com/music/royalty-free/mp3-royaltyfree/The%20Britons.mp3",
			"license": "CC BY 4.0",
			"credit": ""
		}
	]`)

	tracks, err := ParseIncompetechPiecesJSON(raw)
	if err != nil {
		t.Fatalf("ParseIncompetechPiecesJSON: %v", err)
	}
	if len(tracks) != 2 {
		t.Fatalf("expected 2 tracks, got %d", len(tracks))
	}
	if tracks[0].DurationSec != 136 {
		t.Fatalf("expected duration 136s, got %v", tracks[0].DurationSec)
	}
	if tracks[0].BPM != 116 || tracks[0].Artist != "Kevin MacLeod" {
		t.Fatalf("unexpected track metadata: %+v", tracks[0])
	}
	if !strings.Contains(tracks[1].AttributionText, "Kevin MacLeod") {
		t.Fatalf("expected fallback attribution text, got %q", tracks[1].AttributionText)
	}

	m, ok := MatchFreeArchiveTrack(tracks, "sneaky snitch", "")
	if !ok || m.Title != "Sneaky Snitch" {
		t.Fatalf("expected exact case-insensitive match, got ok=%v track=%+v", ok, m)
	}

	hits := SearchFreeArchiveBGM(tracks, "stealthy", "quirky", 5)
	if len(hits) != 1 || hits[0].Title != "Sneaky Snitch" {
		t.Fatalf("expected SearchFreeArchiveBGM to find Sneaky Snitch, got %+v", hits)
	}
}

func TestDownloadFreeArchiveMP3(t *testing.T) {
	assetsDir := t.TempDir()
	fakeMP3 := bytes.Repeat([]byte("ID3MP3DATA"), 200) // > 1024 bytes
	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewReader(fakeMP3)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	trackURL := "https://incompetech.com/music/royalty-free/mp3-royaltyfree/Sneaky%20Snitch.mp3"
	dest, err := DownloadFreeArchiveMP3(context.Background(), client, trackURL, assetsDir, "Sneaky Snitch")
	if err != nil {
		t.Fatalf("DownloadFreeArchiveMP3: %v", err)
	}
	wantSuffix := filepath.Join("BGM", "sneaky-snitch.mp3")
	if !strings.HasSuffix(dest, wantSuffix) {
		t.Fatalf("expected destination ending in %q, got %q", wantSuffix, dest)
	}
	gotBytes, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", dest, err)
	}
	if !bytes.Equal(gotBytes, fakeMP3) {
		t.Fatalf("downloaded bytes mismatch")
	}

	// Reject disallowed URL
	if _, err := DownloadFreeArchiveMP3(context.Background(), client, "https://example.com/bad.mp3", assetsDir, "Bad"); err == nil {
		t.Fatalf("expected disallowed URL to fail")
	}
}
