package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"short-flow/internal/logs"
	"short-flow/internal/tasks"
	"sync/atomic"
	"testing"
)

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		cur, lat string
		want     int
	}{
		{"0.3.0-dev", "0.3.0", 1},
		{"0.4.0", "v0.4.1", 1},
		{"v0.4.1", "v0.4.1", 0},
		{"0.5.0", "0.4.9", -1},
		{"0.4.0", "0.4.0-rc1", -1},
	}
	for _, tc := range cases {
		if got := CompareSemver(tc.cur, tc.lat); got != tc.want {
			t.Fatalf("CompareSemver(%q, %q) = %d, want %d", tc.cur, tc.lat, got, tc.want)
		}
	}
}

func TestUpdaterCheckAndDownloadApplyWithSha256(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows PE updater test")
	}

	fakeExeBytes := append([]byte{'M', 'Z', 0x90, 0x00}, make([]byte, 4096)...)
	sum := sha256.Sum256(fakeExeBytes)
	hexSum := hex.EncodeToString(sum[:])

	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/astric-0/short-flow/releases/latest":
			_ = json.NewEncoder(w).Encode(githubRelease{
				TagName:     "v0.5.0",
				Name:        "ShortFlow v0.5.0",
				Body:        "- Added Assets Sync\n- Added Self-Updater",
				HTMLURL:     "https://github.com/astric-0/short-flow/releases/tag/v0.5.0",
				PublishedAt: "2026-12-14T00:00:00Z",
				Assets: []githubAsset{
					{
						Name:               "short-flow.exe",
						Size:               int64(len(fakeExeBytes)),
						BrowserDownloadURL: srvURL + "/download/short-flow.exe",
					},
					{
						Name:               "short-flow.exe.sha256",
						Size:               int64(len(hexSum) + 16),
						BrowserDownloadURL: srvURL + "/download/short-flow.exe.sha256",
					},
				},
			})
		case "/download/short-flow.exe":
			_, _ = w.Write(fakeExeBytes)
		case "/download/short-flow.exe.sha256":
			_, _ = w.Write([]byte(hexSum + "  short-flow.exe\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	tmp := t.TempDir()
	fakeCurrentExe := filepath.Join(tmp, "bin", "short-flow.exe")
	if err := os.MkdirAll(filepath.Dir(fakeCurrentExe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fakeCurrentExe, []byte("MZold"), 0o755); err != nil {
		t.Fatal(err)
	}

	var spawnedScript string
	var spawnedArgs []string
	var quitCalled atomic.Bool

	tracker := tasks.NewTracker(nil)
	mgr := NewManager(ManagerConfig{
		BaseDir:        tmp,
		CurrentVersion: "0.4.0",
		APIBaseURL:     srv.URL,
		Tracker:        tracker,
		Logger:         logs.New(filepath.Join(tmp, "logs")),
		ExePathFn:      func() (string, error) { return fakeCurrentExe, nil },
		SpawnScriptFn: func(scriptPath string, args ...string) error {
			spawnedScript = scriptPath
			spawnedArgs = args
			return nil
		},
		QuitAppFn: func() {
			quitCalled.Store(true)
		},
	})

	info, err := mgr.Check(context.Background())
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if !info.UpdateAvailable || info.LatestVersion != "0.5.0" || !info.CanSelfUpdate || info.Sha256URL == "" {
		t.Fatalf("unexpected UpdateInfo: %+v", info)
	}

	applied, err := mgr.DownloadAndApply(context.Background())
	if err != nil {
		t.Fatalf("DownloadAndApply failed: %v", err)
	}
	if applied.TagName != "v0.5.0" {
		t.Fatalf("unexpected applied info: %+v", applied)
	}
	staged := filepath.Join(tmp, "updates", "short-flow.exe.new")
	gotBytes, err := os.ReadFile(staged)
	if err != nil || len(gotBytes) != len(fakeExeBytes) {
		t.Fatalf("expected staged executable at %s, err=%v len=%d", staged, err, len(gotBytes))
	}
	if spawnedScript == "" || len(spawnedArgs) < 6 {
		t.Fatalf("expected detached PowerShell updater invocation, script=%q args=%v", spawnedScript, spawnedArgs)
	}
	_ = quitCalled
}

func TestUpdater404NoReleaseGraceful(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()

	mgr := NewManager(ManagerConfig{
		BaseDir:        t.TempDir(),
		CurrentVersion: "0.4.0",
		APIBaseURL:     srv.URL,
	})
	info, err := mgr.Check(context.Background())
	if err != nil {
		t.Fatalf("expected graceful nil error on 404 (no release yet), got %v", err)
	}
	if info.UpdateAvailable {
		t.Fatalf("expected UpdateAvailable=false on 404")
	}
}
