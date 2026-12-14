package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"short-flow/internal/logs"
	"short-flow/internal/tasks"
	"strings"
	"sync/atomic"
	"testing"
	"time"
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
	wantUpdatesDir := filepath.Join(tmp, "updates")
	if info.ExePath != fakeCurrentExe || info.UpdatesDir != wantUpdatesDir {
		t.Fatalf("expected ExePath=%q UpdatesDir=%q, got ExePath=%q UpdatesDir=%q", fakeCurrentExe, wantUpdatesDir, info.ExePath, info.UpdatesDir)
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
	if spawnedScript == "" || len(spawnedArgs) < 8 {
		t.Fatalf("expected detached PowerShell updater invocation with LogPath, script=%q args=%v", spawnedScript, spawnedArgs)
	}
	_ = quitCalled.Load()
}

func TestWindowsDetachedSwapAndRelaunchEndToEnd(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows self-update helper test")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not available")
	}

	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	updatesDir := filepath.Join(tmp, "updates")
	srcDir := filepath.Join(tmp, "src")
	for _, d := range []string{binDir, updatesDir, srcDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	currentExe := filepath.Join(binDir, "short-flow.exe")
	stagedExe := filepath.Join(updatesDir, "short-flow.exe.new")
	scriptPath := filepath.Join(updatesDir, "apply-update.ps1")
	logPath := filepath.Join(updatesDir, "apply-update.log")
	markerPath := filepath.Join(binDir, "relaunched-v2.txt")

	if err := os.WriteFile(scriptPath, []byte(applyUpdatePowerShellScript), 0o700); err != nil {
		t.Fatal(err)
	}

	// Build v2 helper GUI binary (creates marker on launch).
	v2Src := filepath.Join(srcDir, "v2.go")
	v2Code := `package main
import (
	"os"
	"path/filepath"
)
func main() {
	exe, _ := os.Executable()
	_ = os.WriteFile(filepath.Join(filepath.Dir(exe), "relaunched-v2.txt"), []byte("ok"), 0o644)
}
`
	if err := os.WriteFile(v2Src, []byte(v2Code), 0o644); err != nil {
		t.Fatal(err)
	}
	buildV2 := exec.Command("go", "build", "-ldflags=-H windowsgui", "-o", stagedExe, v2Src)
	if out, err := buildV2.CombinedOutput(); err != nil {
		t.Fatalf("build v2 stub failed: %v\n%s", err, string(out))
	}

	// Build v1 helper GUI binary that invokes the exact production script via NewManager's spawn helper flags.
	v1Src := filepath.Join(srcDir, "v1.go")
	v1Code := `package main
import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)
func main() {
	script := os.Getenv("UPD_SCRIPT")
	staged := os.Getenv("UPD_STAGED")
	logPath := os.Getenv("UPD_LOG")
	exe, _ := os.Executable()
	ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.Command(ps,
		"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-WindowStyle", "Hidden",
		"-File", script,
		"-WaitPid", strconv.Itoa(os.Getpid()),
		"-CurrentExe", exe,
		"-StagedExe", staged,
		"-LogPath", logPath,
	)
	cmd.Dir = filepath.Dir(script)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000 | 0x00000200,
	}
	if err := cmd.Start(); err != nil {
		os.Exit(2)
	}
	time.Sleep(150 * time.Millisecond)
}
`
	if err := os.WriteFile(v1Src, []byte(v1Code), 0o644); err != nil {
		t.Fatal(err)
	}
	buildV1 := exec.Command("go", "build", "-ldflags=-H windowsgui", "-o", currentExe, v1Src)
	if out, err := buildV1.CombinedOutput(); err != nil {
		t.Fatalf("build v1 stub failed: %v\n%s", err, string(out))
	}

	runV1 := exec.Command(currentExe)
	runV1.Env = append(os.Environ(),
		"UPD_SCRIPT="+scriptPath,
		"UPD_STAGED="+stagedExe,
		"UPD_LOG="+logPath,
	)
	if err := runV1.Run(); err != nil {
		t.Fatalf("v1 stub failed: %v", err)
	}

	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(markerPath); err == nil {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}

	logBytes, _ := os.ReadFile(logPath)
	if _, err := os.Stat(markerPath); err != nil {
		t.Fatalf("expected relaunched v2 marker %s, err=%v\napply-update.log:\n%s", markerPath, err, string(logBytes))
	}
	if _, err := os.Stat(currentExe + ".prev"); err != nil {
		t.Fatalf("expected .prev backup executable beside %s, err=%v", currentExe, err)
	}
	if !strings.Contains(string(logBytes), "Relaunch triggered successfully") {
		t.Fatalf("expected relaunch log confirmation, got:\n%s", string(logBytes))
	}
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
