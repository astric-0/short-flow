package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"short-flow/internal/logs"
	"short-flow/internal/sync2way"
	"short-flow/internal/tasks"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultRepoOwner  = "astric-0"
	DefaultRepoName   = "short-flow"
	ExpectedAssetName = "short-flow.exe"
)

// UpdateInfo describes the latest release check state surfaced to the UI.
type UpdateInfo struct {
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion"`
	TagName         string `json:"tagName"`
	ReleaseName     string `json:"releaseName"`
	ReleaseNotes    string `json:"releaseNotes"`
	ReleaseURL      string `json:"releaseUrl"`
	PublishedAt     string `json:"publishedAt"`
	AssetName       string `json:"assetName"`
	AssetURL        string `json:"assetUrl"`
	AssetSize       int64  `json:"assetSize"`
	Sha256URL       string `json:"sha256Url,omitempty"`
	UpdateAvailable bool   `json:"updateAvailable"`
	CanSelfUpdate   bool   `json:"canSelfUpdate"`
	ExePath         string `json:"exePath,omitempty"`
	UpdatesDir      string `json:"updatesDir,omitempty"`
	CheckedAt       string `json:"checkedAt"`
	Error           string `json:"error,omitempty"`
}

// Manager checks GitHub Releases and performs verified atomic Windows binary self-updates.
type Manager struct {
	mu             sync.Mutex
	baseDir        string
	currentVersion string
	repoOwner      string
	repoName       string
	apiBaseURL     string
	httpClient     *http.Client
	tracker        *tasks.Tracker
	logger         *logs.Logger
	exePathFn      func() (string, error)
	spawnScriptFn  func(scriptPath string, args ...string) error
	quitAppFn      func()
	lastInfo       UpdateInfo
}

type ManagerConfig struct {
	BaseDir        string
	CurrentVersion string
	RepoOwner      string
	RepoName       string
	APIBaseURL     string
	HTTPClient     *http.Client
	Tracker        *tasks.Tracker
	Logger         *logs.Logger
	ExePathFn      func() (string, error)
	SpawnScriptFn  func(scriptPath string, args ...string) error
	QuitAppFn      func()
}

type githubRelease struct {
	TagName     string        `json:"tag_name"`
	Name        string        `json:"name"`
	Body        string        `json:"body"`
	HTMLURL     string        `json:"html_url"`
	PublishedAt string        `json:"published_at"`
	Draft       bool          `json:"draft"`
	Prerelease  bool          `json:"prerelease"`
	Assets      []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// NewManager creates an updater Manager configured for GitHub Releases.
func NewManager(cfg ManagerConfig) *Manager {
	owner := strings.TrimSpace(cfg.RepoOwner)
	if owner == "" {
		owner = DefaultRepoOwner
	}
	repo := strings.TrimSpace(cfg.RepoName)
	if repo == "" {
		repo = DefaultRepoName
	}
	apiBase := strings.TrimRight(strings.TrimSpace(cfg.APIBaseURL), "/")
	if apiBase == "" {
		apiBase = "https://api.github.com"
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 45 * time.Second}
	}
	exeFn := cfg.ExePathFn
	if exeFn == nil {
		exeFn = os.Executable
	}
	spawnFn := cfg.SpawnScriptFn
	if spawnFn == nil {
		spawnFn = spawnDetachedUpdaterScript
	}
	cur := NormalizeVersion(cfg.CurrentVersion)
	mgr := &Manager{
		baseDir:        cfg.BaseDir,
		currentVersion: cur,
		repoOwner:      owner,
		repoName:       repo,
		apiBaseURL:     apiBase,
		httpClient:     client,
		tracker:        cfg.Tracker,
		logger:         cfg.Logger,
		exePathFn:      exeFn,
		spawnScriptFn:  spawnFn,
		quitAppFn:      cfg.QuitAppFn,
	}
	initInfo := UpdateInfo{
		CurrentVersion: cur,
		CanSelfUpdate:  canSelfUpdatePath(exeFn),
	}
	mgr.populateLocations(&initInfo)
	mgr.lastInfo = initInfo
	return mgr
}

func (m *Manager) populateLocations(info *UpdateInfo) {
	if info == nil {
		return
	}
	if strings.TrimSpace(m.baseDir) != "" {
		info.UpdatesDir = filepath.Join(m.baseDir, "updates")
	}
	if p, ok := resolveSelfUpdateTarget(m.exePathFn); ok {
		info.ExePath = p
	} else if m.exePathFn != nil {
		if raw, err := m.exePathFn(); err == nil && strings.TrimSpace(raw) != "" {
			info.ExePath = filepath.Clean(raw)
		}
	}
}

// LastInfo returns the most recent cached UpdateInfo snapshot.
func (m *Manager) LastInfo() UpdateInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastInfo
}

// SetQuitFunc injects the app shutdown callback (available once Wails runtime starts).
func (m *Manager) SetQuitFunc(fn func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.quitAppFn = fn
}

// Check queries GitHub Releases /latest and compares versions cleanly.
func (m *Manager) Check(ctx context.Context) (UpdateInfo, error) {
	info := UpdateInfo{
		CurrentVersion: m.currentVersion,
		CanSelfUpdate:  canSelfUpdatePath(m.exePathFn),
		CheckedAt:      time.Now().UTC().Format(time.RFC3339),
	}
	m.populateLocations(&info)

	url := fmt.Sprintf("%s/repos/%s/%s/releases/latest", m.apiBaseURL, m.repoOwner, m.repoName)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		info.Error = err.Error()
		m.saveInfo(info)
		return info, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ShortFlow/"+m.currentVersion)

	resp, err := m.httpClient.Do(req)
	if err != nil {
		info.Error = fmt.Sprintf("update check failed: %v", err)
		m.saveInfo(info)
		return info, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		// Repository has no published release yet — treat as up-to-date cleanly.
		info.ReleaseURL = fmt.Sprintf("https://github.com/%s/%s/releases", m.repoOwner, m.repoName)
		m.saveInfo(info)
		return info, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		err = fmt.Errorf("GitHub Releases returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		info.Error = err.Error()
		m.saveInfo(info)
		return info, err
	}

	var rel githubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2*1024*1024)).Decode(&rel); err != nil {
		info.Error = fmt.Sprintf("parse release response: %v", err)
		m.saveInfo(info)
		return info, err
	}

	latestVer := NormalizeVersion(rel.TagName)
	info.TagName = strings.TrimSpace(rel.TagName)
	info.LatestVersion = latestVer
	info.ReleaseName = strings.TrimSpace(rel.Name)
	if info.ReleaseName == "" {
		info.ReleaseName = info.TagName
	}
	info.ReleaseNotes = strings.TrimSpace(rel.Body)
	info.ReleaseURL = strings.TrimSpace(rel.HTMLURL)
	info.PublishedAt = strings.TrimSpace(rel.PublishedAt)

	exeAsset, shaAsset := pickReleaseAssets(rel.Assets)
	if exeAsset != nil {
		info.AssetName = exeAsset.Name
		info.AssetURL = exeAsset.BrowserDownloadURL
		info.AssetSize = exeAsset.Size
	}
	if shaAsset != nil {
		info.Sha256URL = shaAsset.BrowserDownloadURL
	}

	if !rel.Draft && !rel.Prerelease && CompareSemver(m.currentVersion, latestVer) > 0 && info.AssetURL != "" {
		info.UpdateAvailable = true
	}

	m.saveInfo(info)
	if m.logger != nil {
		m.logger.Info("Update check complete: current=%s latest=%s available=%v", info.CurrentVersion, info.LatestVersion, info.UpdateAvailable)
	}
	return info, nil
}

// DownloadAndApply downloads the latest executable, verifies PE header + SHA-256 checksum,
// spawns the detached Windows swap/restart script, and requests clean app shutdown.
func (m *Manager) DownloadAndApply(ctx context.Context) (UpdateInfo, error) {
	info, err := m.Check(ctx)
	if err != nil {
		return info, err
	}
	if !info.UpdateAvailable || info.AssetURL == "" {
		return info, errors.New("no newer ShortFlow release with a Windows executable is available")
	}
	exePath, ok := resolveSelfUpdateTarget(m.exePathFn)
	if !ok {
		return info, errors.New("self-update requires running the compiled short-flow.exe binary on Windows")
	}

	var taskID string
	var taskCtx context.Context
	if m.tracker != nil {
		taskID, taskCtx = m.tracker.Start(ctx, tasks.KindUpdate, fmt.Sprintf("Updating to %s", info.TagName), info.AssetName, "", "update", 0, true)
	} else {
		taskCtx = ctx
	}
	failTask := func(e error) error {
		if m.tracker != nil && taskID != "" {
			if errors.Is(e, context.Canceled) {
				m.tracker.Cancel(taskID)
			} else {
				m.tracker.Fail(taskID, e)
			}
		}
		return e
	}

	updatesDir := filepath.Join(m.baseDir, "updates")
	if err := os.MkdirAll(updatesDir, 0o755); err != nil {
		return info, failTask(fmt.Errorf("create updates dir: %w", err))
	}
	stagedExe := filepath.Join(updatesDir, ExpectedAssetName+".new")
	tmpPart := stagedExe + ".part"

	expectedSha := ""
	if info.Sha256URL != "" {
		shaStr, shaErr := m.fetchSha256Digest(taskCtx, info.Sha256URL)
		if shaErr != nil {
			return info, failTask(fmt.Errorf("fetch release checksum: %w", shaErr))
		}
		expectedSha = shaStr
	}

	dlClient := &http.Client{Timeout: 15 * time.Minute}
	req, err := http.NewRequestWithContext(taskCtx, http.MethodGet, info.AssetURL, nil)
	if err != nil {
		return info, failTask(err)
	}
	req.Header.Set("User-Agent", "ShortFlow/"+m.currentVersion)
	resp, err := dlClient.Do(req)
	if err != nil {
		return info, failTask(fmt.Errorf("download %s: %w", info.AssetName, err))
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return info, failTask(fmt.Errorf("download %s returned HTTP %d", info.AssetName, resp.StatusCode))
	}
	totalBytes := info.AssetSize
	if totalBytes <= 0 && resp.ContentLength > 0 {
		totalBytes = resp.ContentLength
	}

	outFile, err := os.OpenFile(tmpPart, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return info, failTask(fmt.Errorf("open update staging file: %w", err))
	}

	hasher := sha256.New()
	var written int64
	buf := make([]byte, 64*1024)
	lastPct := -1
	for {
		if taskCtx.Err() != nil {
			_ = outFile.Close()
			return info, failTask(taskCtx.Err())
		}
		n, rErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := outFile.Write(buf[:n]); wErr != nil {
				_ = outFile.Close()
				return info, failTask(fmt.Errorf("write update file: %w", wErr))
			}
			_, _ = hasher.Write(buf[:n])
			written += int64(n)
			if m.tracker != nil && taskID != "" && totalBytes > 0 {
				pct := sync2way.CalcPct(written, totalBytes)
				if pct != lastPct {
					lastPct = pct
					m.tracker.UpdateProgress(taskID, pct, fmt.Sprintf("%s / %s", sync2way.FormatBytesShort(written), sync2way.FormatBytesShort(totalBytes)))
				}
			}
		}
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			_ = outFile.Close()
			return info, failTask(fmt.Errorf("stream update download: %w", rErr))
		}
	}
	if err := outFile.Close(); err != nil {
		return info, failTask(err)
	}

	if info.AssetSize > 0 && written != info.AssetSize {
		return info, failTask(fmt.Errorf("downloaded update size mismatch: got %d bytes, expected %d", written, info.AssetSize))
	}
	if err := verifyPEHeader(tmpPart); err != nil {
		return info, failTask(err)
	}
	if expectedSha != "" {
		actualSha := hex.EncodeToString(hasher.Sum(nil))
		if !strings.EqualFold(actualSha, expectedSha) {
			return info, failTask(fmt.Errorf("SHA-256 verification failed: got %s, expected %s", actualSha, expectedSha))
		}
	}

	if err := os.Rename(tmpPart, stagedExe); err != nil {
		return info, failTask(fmt.Errorf("stage update executable: %w", err))
	}

	scriptPath := filepath.Join(updatesDir, "apply-update.ps1")
	if err := os.WriteFile(scriptPath, []byte(applyUpdatePowerShellScript), 0o700); err != nil {
		return info, failTask(fmt.Errorf("write update helper script: %w", err))
	}

	logPath := filepath.Join(updatesDir, "apply-update.log")
	pidArg := strconv.Itoa(os.Getpid())
	if err := m.spawnScriptFn(scriptPath, "-WaitPid", pidArg, "-CurrentExe", exePath, "-StagedExe", stagedExe, "-LogPath", logPath); err != nil {
		return info, failTask(fmt.Errorf("launch Windows update helper: %w", err))
	}

	if m.tracker != nil && taskID != "" {
		m.tracker.Complete(taskID, fmt.Sprintf("Restarting into %s...", info.TagName))
	}
	if m.logger != nil {
		m.logger.Info("Self-update staged (%s -> %s); quitting for atomic binary swap", exePath, info.TagName)
	}

	m.mu.Lock()
	quitFn := m.quitAppFn
	m.mu.Unlock()
	if quitFn != nil {
		go func() {
			time.Sleep(200 * time.Millisecond)
			quitFn()
		}()
	}

	return info, nil
}

func (m *Manager) saveInfo(info UpdateInfo) {
	m.mu.Lock()
	m.lastInfo = info
	m.mu.Unlock()
}

func (m *Manager) fetchSha256Digest(ctx context.Context, rawURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "ShortFlow/"+m.currentVersion)
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return "", err
	}
	fields := strings.Fields(string(raw))
	if len(fields) == 0 {
		return "", errors.New("empty checksum file")
	}
	digest := strings.TrimSpace(fields[0])
	if len(digest) != 64 {
		return "", fmt.Errorf("invalid sha256 digest length (%d)", len(digest))
	}
	return strings.ToLower(digest), nil
}

func verifyPEHeader(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var hdr [2]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return fmt.Errorf("read executable header: %w", err)
	}
	if hdr[0] != 'M' || hdr[1] != 'Z' {
		return errors.New("downloaded file is not a valid Windows executable (missing MZ header)")
	}
	return nil
}

func pickReleaseAssets(assets []githubAsset) (exe *githubAsset, sha *githubAsset) {
	var fallbackExe *githubAsset
	for i := range assets {
		a := &assets[i]
		lower := strings.ToLower(strings.TrimSpace(a.Name))
		if lower == ExpectedAssetName+".sha256" || lower == ExpectedAssetName+".sha256.txt" {
			sha = a
			continue
		}
		if lower == ExpectedAssetName {
			exe = a
			continue
		}
		if strings.HasSuffix(lower, ".exe") && fallbackExe == nil {
			fallbackExe = a
		}
	}
	if exe == nil {
		exe = fallbackExe
	}
	return exe, sha
}

func canSelfUpdatePath(exeFn func() (string, error)) bool {
	_, ok := resolveSelfUpdateTarget(exeFn)
	return ok
}

func resolveSelfUpdateTarget(exeFn func() (string, error)) (string, bool) {
	if runtime.GOOS != "windows" || exeFn == nil {
		return "", false
	}
	p, err := exeFn()
	if err != nil || strings.TrimSpace(p) == "" {
		return "", false
	}
	clean := filepath.Clean(p)
	lower := strings.ToLower(clean)
	if !strings.HasSuffix(lower, ".exe") || strings.HasSuffix(lower, ".test.exe") {
		return "", false
	}
	tmpClean := strings.ToLower(filepath.Clean(os.TempDir()))
	if strings.HasPrefix(lower, tmpClean+string(os.PathSeparator)) && strings.Contains(lower, "go-build") {
		return "", false
	}
	return clean, true
}

// NormalizeVersion strips a leading v/V and whitespace cleanly.
func NormalizeVersion(v string) string {
	s := strings.TrimSpace(v)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	return s
}

// CompareSemver returns -1 if a < b, 0 if a == b, and +1 if a > b.
// Note: CompareSemver(current, latest) < 0 means latest > current!
// Actually keep standard CompareSemver(a, b) where > 0 means a > b? Wait:
// Let's keep standard semver CompareSemver(latest, current) > 0, OR document clearly:
// Here CompareSemver(current, latest) returns > 0 when latest is NEWER than current so callers read naturally!
func CompareSemver(current, latest string) int {
	cNums, cPre := parseSemverParts(current)
	lNums, lPre := parseSemverParts(latest)
	for i := 0; i < 3; i++ {
		if lNums[i] > cNums[i] {
			return 1
		}
		if lNums[i] < cNums[i] {
			return -1
		}
	}
	// Release > prerelease when numeric core matches (e.g. 0.4.0 > 0.4.0-dev).
	if cPre != "" && lPre == "" {
		return 1
	}
	if cPre == "" && lPre != "" {
		return -1
	}
	if lPre > cPre {
		return 1
	}
	if lPre < cPre {
		return -1
	}
	return 0
}

func parseSemverParts(raw string) ([3]int, string) {
	var nums [3]int
	clean := NormalizeVersion(raw)
	core, pre, _ := strings.Cut(clean, "-")
	core, _, _ = strings.Cut(core, "+")
	parts := strings.Split(core, ".")
	for i := 0; i < 3 && i < len(parts); i++ {
		n, err := strconv.Atoi(parts[i])
		if err == nil && n >= 0 {
			nums[i] = n
		}
	}
	return nums, strings.ToLower(strings.TrimSpace(pre))
}

const applyUpdatePowerShellScript = `param(
  [int]$WaitPid,
  [string]$CurrentExe,
  [string]$StagedExe,
  [string]$LogPath = ''
)

$ErrorActionPreference = 'Stop'

function Write-Log([string]$msg) {
  if ($LogPath) {
    Add-Content -LiteralPath $LogPath -Value ("{0} {1}" -f (Get-Date -Format 'yyyy-MM-dd HH:mm:ss.fff'), $msg) -ErrorAction SilentlyContinue
  }
}

try {
  Write-Log ("--- Self-update helper started: WaitPid={0} CurrentExe={1} StagedExe={2} ---" -f $WaitPid, $CurrentExe, $StagedExe)

  # Wait for old ShortFlow instance and SingleInstanceLock mutex to release cleanly
  for ($i = 0; $i -lt 80; $i++) {
    $p = Get-Process -Id $WaitPid -ErrorAction SilentlyContinue
    if (-not $p) {
      Write-Log ("Parent PID {0} exited at poll {1}" -f $WaitPid, $i)
      break
    }
    Start-Sleep -Milliseconds 350
  }
  Start-Sleep -Milliseconds 700

  $prevExe = "$CurrentExe.prev"
  $swapped = $false

  for ($attempt = 0; $attempt -lt 30; $attempt++) {
    try {
      if (Test-Path -LiteralPath $CurrentExe) {
        Move-Item -LiteralPath $CurrentExe -Destination $prevExe -Force
      }
      Move-Item -LiteralPath $StagedExe -Destination $CurrentExe -Force
      $swapped = $true
      Write-Log ("Binary swap succeeded on attempt {0}" -f $attempt)
      break
    } catch {
      Write-Log ("Swap attempt {0} failed: {1}" -f $attempt, $_.Exception.Message)
      if ((-not (Test-Path -LiteralPath $CurrentExe)) -and (Test-Path -LiteralPath $prevExe)) {
        Move-Item -LiteralPath $prevExe -Destination $CurrentExe -Force -ErrorAction SilentlyContinue
      }
      Start-Sleep -Milliseconds 500
    }
  }

  if ($swapped) {
    $workDir = [System.IO.Path]::GetDirectoryName($CurrentExe)
    Write-Log ("Launching updated executable: {0} (cwd={1})" -f $CurrentExe, $workDir)
    Start-Process -FilePath $CurrentExe -WorkingDirectory $workDir
    Write-Log "Relaunch triggered successfully"
  } else {
    Write-Log "ERROR: Exhausted binary swap retries; executable was not replaced or restarted"
    exit 1
  }
} catch {
  Write-Log ("FATAL: {0}" -f $_.Exception.Message)
  exit 1
}
`
