package skillsync

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"short-flow/internal/logs"
	"short-flow/internal/store"
	"short-flow/internal/sync2way"
	"short-flow/internal/tasks"
	"strings"
	"sync"
	"time"
)

const (
	googleShortcutMime = "application/vnd.google-apps.shortcut"
	googleAppsPrefix   = "application/vnd.google-apps."
	customDepsDirName  = "_custom-deps"
	manifestFileName   = "skills-manifest.json"
	catalogAgentsMD    = "AGENTS.md"
	brandSkillName     = "brand-brain"
)

// LedgerEntry caches last verified Local <-> Drive sync state per file.
type LedgerEntry struct {
	Key            string `json:"key"`
	DriveFolderID  string `json:"driveFolderId,omitempty"`
	DriveFileID    string `json:"driveFileId,omitempty"`
	LocalSizeBytes int64  `json:"localSizeBytes"`
	DriveSizeBytes int64  `json:"driveSizeBytes"`
	LocalModUnix   int64  `json:"localModUnix"`
	DriveModUnix   int64  `json:"driveModUnix"`
	SyncedAt       string `json:"syncedAt"`
}

type ledgerDoc struct {
	LastSyncedAt string                 `json:"lastSyncedAt,omitempty"`
	Entries      map[string]LedgerEntry `json:"entries"`
	SkillPins    map[string]FolderPin   `json:"skillPins,omitempty"`
}

// SkillManifestRecord stores persisted metadata, summary, and discovered dependencies per skill.
type SkillManifestRecord struct {
	SkillKey     string          `json:"skillKey"`
	SourceID     string          `json:"sourceId"`
	AgentType    string          `json:"agentType"`
	SkillName    string          `json:"skillName"`
	Description  string          `json:"description,omitempty"`
	Summary      string          `json:"summary,omitempty"`
	CLIDeps      []CLIDependency `json:"cliDeps,omitempty"`
	CustomDepIDs []string        `json:"customDepIds,omitempty"`
	Warnings     []string        `json:"warnings,omitempty"`
	AnalyzedAt   string          `json:"analyzedAt,omitempty"`
}

// CustomDepRecord persists user/AI mapped custom dependencies across restarts.
type CustomDepRecord struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	LocalPath     string   `json:"localPath"`
	Kind          string   `json:"kind"` // "file" | "dir"
	RestoreTarget string   `json:"restoreTarget,omitempty"`
	Notes         string   `json:"notes,omitempty"`
	SkillKeys     []string `json:"skillKeys,omitempty"`
}

type manifestDoc struct {
	Version    int                            `json:"version"`
	UpdatedAt  string                         `json:"updatedAt,omitempty"`
	Skills     map[string]SkillManifestRecord `json:"skills"`
	CustomDeps map[string]CustomDepRecord     `json:"customDeps"`
}

// Manager coordinates multi-agent skill syncing, custom dependency backup,
// portable pack exports, and AI Maintainer dependency/porting workflows.
type Manager struct {
	mu                sync.Mutex
	baseDir           string
	ledgerPath        string
	manifestPath      string
	ledger            ledgerDoc
	manifest          manifestDoc
	plans             map[string]*InstallPlan
	lastScan          ScanState
	hasLastScan       bool
	remoteManifestMod string
	rootWarnKey       string
	cachedRootWarning string
	tracker           *tasks.Tracker
	logger            *logs.Logger
	now               func() time.Time
	lookPath          func(string) (string, error)
	checkBusy         func(string) bool
	trashLocal        func(string) error
}

// NewManager initializes the Skill Sync manager, loading ledger and manifest stores.
func NewManager(
	baseDir string,
	tracker *tasks.Tracker,
	logger *logs.Logger,
	lookPath func(string) (string, error),
) (*Manager, error) {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	m := &Manager{
		baseDir:      baseDir,
		ledgerPath:   filepath.Join(baseDir, "skills_sync_ledger.json"),
		manifestPath: filepath.Join(baseDir, "skills_manifest.json"),
		ledger: ledgerDoc{
			Entries:   map[string]LedgerEntry{},
			SkillPins: map[string]FolderPin{},
		},
		manifest: manifestDoc{
			Version:    1,
			Skills:     map[string]SkillManifestRecord{},
			CustomDeps: map[string]CustomDepRecord{},
		},
		plans:      map[string]*InstallPlan{},
		tracker:    tracker,
		logger:     logger,
		now:        time.Now,
		lookPath:   lookPath,
		checkBusy:  sync2way.IsFileWriteLocked,
		trashLocal: sync2way.MoveToRecycleBin,
	}
	if err := m.loadLedger(); err != nil {
		return nil, err
	}
	if err := m.loadManifest(); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Manager) loadLedger() error {
	raw, err := os.ReadFile(m.ledgerPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read skills sync ledger: %w", err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil
	}
	var doc ledgerDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("parse skills sync ledger %s: %w", m.ledgerPath, err)
	}
	if doc.Entries == nil {
		doc.Entries = map[string]LedgerEntry{}
	}
	if doc.SkillPins == nil {
		doc.SkillPins = map[string]FolderPin{}
	}
	m.ledger = doc
	return nil
}

func (m *Manager) saveLedgerLocked() error {
	raw, err := json.MarshalIndent(m.ledger, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteAtomic(m.ledgerPath, append(raw, '\n'))
}

func (m *Manager) loadManifest() error {
	raw, err := os.ReadFile(m.manifestPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read skills manifest: %w", err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil
	}
	var doc manifestDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("parse skills manifest %s: %w", m.manifestPath, err)
	}
	if doc.Version == 0 {
		doc.Version = 1
	}
	if doc.Skills == nil {
		doc.Skills = map[string]SkillManifestRecord{}
	}
	if doc.CustomDeps == nil {
		doc.CustomDeps = map[string]CustomDepRecord{}
	}
	m.manifest = doc
	return nil
}

func (m *Manager) saveManifestLocked() error {
	m.manifest.UpdatedAt = m.now().UTC().Format(time.RFC3339)
	raw, err := json.MarshalIndent(m.manifest, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteAtomic(m.manifestPath, append(raw, '\n'))
}

func pinStorageKey(driveFolderID, skillKey string) string {
	return sync2way.PinKey(driveFolderID, skillKey)
}

func (m *Manager) getSkillPinLocked(driveFolderID, skillKey string) FolderPin {
	norm := strings.ToLower(strings.TrimSpace(skillKey))
	if driveFolderID != "" {
		if p, ok := m.ledger.SkillPins[pinStorageKey(driveFolderID, norm)]; ok && p != "" {
			return p
		}
	}
	if p, ok := m.ledger.SkillPins[norm]; ok && p != "" {
		return p
	}
	return PinTwoWay
}

func (m *Manager) setSkillPinLocked(driveFolderID, skillKey string, pin FolderPin) {
	norm := strings.ToLower(strings.TrimSpace(skillKey))
	if m.ledger.SkillPins == nil {
		m.ledger.SkillPins = map[string]FolderPin{}
	}
	if pin == "" {
		pin = PinTwoWay
	}
	if driveFolderID != "" {
		m.ledger.SkillPins[pinStorageKey(driveFolderID, norm)] = pin
	} else {
		m.ledger.SkillPins[norm] = pin
	}
}

func skillKeyFor(sourceID, skillName string) string {
	return strings.ToLower(strings.TrimSpace(sourceID)) + "/" + strings.ToLower(strings.TrimSpace(skillName))
}

func fileKeyFor(skillKey, relPath string) string {
	norm := strings.ToLower(strings.Trim(strings.ReplaceAll(strings.TrimSpace(relPath), `\`, `/`), "/"))
	return strings.ToLower(strings.TrimSpace(skillKey)) + "/" + norm
}

func customDepLedgerKey(depID, relPath string) string {
	norm := strings.ToLower(strings.Trim(strings.ReplaceAll(strings.TrimSpace(relPath), `\`, `/`), "/"))
	return "dep::" + strings.ToLower(strings.TrimSpace(depID)) + "::" + norm
}
