package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/clips"
	"short-flow/internal/editor"
	"short-flow/internal/tasks"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func (a *App) ensureEditorSvc() (*editor.Service, error) {
	if a.editorSvc == nil {
		return nil, errors.New("AI Editor service is not initialized")
	}
	return a.editorSvc, nil
}




func (a *App) editorSvcForProject(projectID string) (*editor.Service, error) {
	defSvc, err := a.ensureEditorSvc()
	if err != nil {
		return nil, err
	}
	cleanID := strings.TrimSpace(projectID)
	if cleanID == "" {
		return defSvc, nil
	}
	idx := editor.LoadProjectsIndex(a.baseDir)
	if customParent := strings.TrimSpace(idx[cleanID]); customParent != "" {
		return editor.NewService(customParent, filepath.Join(a.baseDir, "skill")), nil
	}
	return defSvc, nil
}

// EditorGetDefaultProjectsDir returns the default parent folder for new AI Editor projects.
func (a *App) EditorGetDefaultProjectsDir() string {
	if a.baseDir == "" {
		return ""
	}
	return filepath.Join(a.baseDir, "editor_projects")
}

// EditorPickProjectDir opens the native folder dialog to choose a parent directory for a new project.
func (a *App) EditorPickProjectDir(defaultDir string) (string, error) {
	if a.pickDir == nil {
		return "", errors.New("directory picker unavailable")
	}
	start := strings.TrimSpace(defaultDir)
	if start == "" {
		start = a.EditorGetDefaultProjectsDir()
	}
	chosen, err := a.pickDir("Choose Project Location Folder", start)
	if err != nil || strings.TrimSpace(chosen) == "" {
		return "", err
	}
	return filepath.Clean(chosen), nil
}

// EditorGetKinocutStatus checks whether `kino` or `uvx` is available on PATH.
func (a *App) EditorGetKinocutStatus() editor.KinocutStatus {
	return editor.CheckKinocut(a.baseCtx())
}

func (a *App) ensureHFStudio() *editor.StudioManager {
	if a.hfStudio == nil {
		a.hfStudio = editor.NewStudioManager("")
	}
	if strings.TrimSpace(a.baseDir) != "" {
		a.hfStudio.SetBaseDir(a.baseDir)
	}
	return a.hfStudio
}

func (a *App) studioProxyHandler() http.Handler {
	return a.ensureHFStudio().ProxyHandler()
}

// EditorGetHyperFramesStatus checks native embedded HyperFrames Studio readiness for projectID.
func (a *App) EditorGetHyperFramesStatus(projectID string) editor.HyperFramesStatus {
	projectDir := ""
	if strings.TrimSpace(projectID) != "" {
		if svc, err := a.editorSvcForProject(projectID); err == nil {
			projectDir = svc.ProjectDir(strings.TrimSpace(projectID))
		}
	}
	return a.ensureHFStudio().Status(projectDir)
}

// EditorStartHyperFramesPreview ensures <projectDir>/cache/hf exists and launches the native @hyperframes/studio-server sidecar.
func (a *App) EditorStartHyperFramesPreview(projectID string) (editor.HyperFramesStatus, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return editor.HyperFramesStatus{}, err
	}
	cleanID := strings.TrimSpace(projectID)
	return a.ensureHFStudio().Start(a.baseCtx(), cleanID, svc.ProjectDir(cleanID))
}

// EditorRenderHyperFrames syncs and renders the HyperFrames composition to a lock-free
// cache/v<N>_hf_draft_<unixMs>.mp4 file and returns its loopback preview URL.
func (a *App) EditorRenderHyperFrames(projectID string, version int) (string, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return "", err
	}
	if version <= 0 {
		version = 1
	}
	cleanID := strings.TrimSpace(projectID)
	projectDir := svc.ProjectDir(cleanID)
	p, loadErr := svc.LoadProject(cleanID)
	if loadErr != nil {
		return "", loadErr
	}
	p.ActiveVersion = version
	a.emitEditorProgress(EditorProgressEvent{
		ProjectID:  cleanID,
		StepType:   "sync",
		Phase:      "syncing",
		StepIndex:  1,
		TotalSteps: 2,
		Detail:     "Syncing captions, overlays, and BGM into HyperFrames...",
		Doing:      "Syncing HyperFrames timeline...",
	})
	if _, sErr := a.syncHyperFramesHybrid(svc, cleanID, projectDir, p); sErr != nil {
		a.emitEditorProgress(EditorProgressEvent{
			ProjectID: cleanID,
			StepType:  "render_error",
			Phase:     "error",
			Detail:    "HyperFrames sync failed: " + sErr.Error(),
		})
		return "", fmt.Errorf("sync HyperFrames before render: %w", sErr)
	}
	a.emitEditorProgress(EditorProgressEvent{
		ProjectID:  cleanID,
		StepType:   "render",
		Phase:      "rendering",
		StepIndex:  2,
		TotalSteps: 2,
		Detail:     fmt.Sprintf("Compositing HyperFrames v%d draft...", version),
		Doing:      "Rendering HyperFrames draft...",
	})
	hfDraftOut := filepath.Join(projectDir, "cache", fmt.Sprintf("v%d_hf_draft_%d.mp4", version, time.Now().UnixMilli()))
	if hfErr := editor.RenderHyperFramesStreaming(a.baseCtx(), projectDir, hfDraftOut, string(p.Format), editor.ExportOptions{
		Engine:     editor.EngineHyperFrames,
		Version:    version,
		OutputPath: hfDraftOut,
		Preset:     editor.Preset1080p30,
		Quality:    editor.QualityFast,
	}, nil); hfErr != nil {
		a.emitEditorProgress(EditorProgressEvent{
			ProjectID: cleanID,
			StepType:  "render_error",
			Phase:     "error",
			Detail:    "HyperFrames render failed: " + hfErr.Error(),
		})
		return "", fmt.Errorf("HyperFrames render failed: %w", hfErr)
	}
	editor.PruneOldHFDrafts(projectDir, version, hfDraftOut)
	a.emitEditorProgress(EditorProgressEvent{
		ProjectID:  cleanID,
		StepType:   "render_done",
		Phase:      "done",
		StepIndex:  2,
		TotalSteps: 2,
		Detail:     fmt.Sprintf("HyperFrames v%d draft ready.", version),
		Doing:      "Idle",
	})
	if a.media != nil {
		if info, statErr := os.Stat(hfDraftOut); statErr == nil {
			key := fmt.Sprintf("%s:v%d:hf:%d", cleanID, version, info.ModTime().UnixNano())
			return a.media.RegisterSafe("editor", key, hfDraftOut), nil
		}
	}
	return hfDraftOut, nil
}

// EditorSyncHyperFrames stages the project's local clips and captions into <projectDir>/cache/hf/
// and writes a matching index.html so HyperFrames Studio immediately shows them on its timeline.
func (a *App) EditorSyncHyperFrames(projectID string) (int, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return 0, err
	}
	cleanID := strings.TrimSpace(projectID)
	p, err := svc.LoadProject(cleanID)
	if err != nil {
		return 0, err
	}
	projectDir := svc.ProjectDir(cleanID)
	return a.syncHyperFramesHybrid(svc, cleanID, projectDir, p)
}

func (a *App) syncHyperFramesHybrid(svc *editor.Service, projectID, projectDir string, p editor.Project) (int, error) {
	captionsByClip := make(map[string][]editor.HFSyncCaption)
	for _, sc := range p.Scenes {
		for _, c := range sc.Clips {
			capPath := filepath.Join(projectDir, "captions", c.ID+".json")
			raw, rErr := os.ReadFile(capPath)
			if rErr != nil {
				continue
			}
			var lines []clips.CaptionLine
			if json.Unmarshal(raw, &lines) != nil || len(lines) == 0 {
				continue
			}
			hfLines := make([]editor.HFSyncCaption, 0, len(lines))
			for _, ln := range lines {
				hfLines = append(hfLines, editor.HFSyncCaption{
					StartSec:  ln.StartSec,
					EndSec:    ln.EndSec,
					Text:      ln.Text,
					Words:     ln.Words,
					Effect:    ln.Effect,
					Placement: ln.Placement,
				})
			}
			captionsByClip[c.ID] = hfLines
		}
	}
	notes, _ := svc.LoadNotes(projectID)
	ver := p.ActiveVersion
	if ver <= 0 {
		ver = 1
	}
	tools := clips.DetectMediaTools(a.lookPath)
	var vaultAssets []editor.VaultAsset
	if assetsDir := strings.TrimSpace(a.settings.Get().AssetsLocalDir); assetsDir != "" {
		vaultAssets, _ = editor.ScanAssetVault(a.baseCtx(), assetsDir, filepath.Join(a.baseDir, "cache"), tools, false)
	}
	scope := p.EffectiveScope()
	var rawDraft string
	if scope.Cuts {
		rawDraft = editor.ResolveRawDraftPath(projectDir, ver)
	}
	var track0Dur float64
	if rawDraft != "" && tools.FFprobe != "" {
		if meta, pErr := editor.ProbeClipMeta(a.baseCtx(), tools, rawDraft); pErr == nil && meta.DurationSec > 0.1 {
			track0Dur = meta.DurationSec
		}
	} else if rawDraft == "" && tools.FFprobe != "" {
		for _, sc := range p.Scenes {
			for _, c := range sc.Clips {
				d := c.DurationSec
				if c.TrimEndSec > c.TrimStartSec && c.TrimEndSec > 0 {
					d = c.TrimEndSec - c.TrimStartSec
				} else if meta, pErr := editor.ProbeClipMeta(a.baseCtx(), tools, c.SourcePath); pErr == nil && meta.DurationSec > 0.1 {
					d = meta.DurationSec
				}
				if d > 0 {
					track0Dur += d
				}
			}
		}
	}
	timingOffsetMs := 0
	if sp, sErr := svc.LoadStyleProfile("channel-dna"); sErr == nil {
		timingOffsetMs = sp.Constants.Captions.TimingOffsetMs
	}
	return editor.SyncHyperFramesHybrid(projectDir, p, editor.HFSyncOptions{
		DraftPath:         rawDraft,
		DraftVersion:      ver,
		Track0DurationSec: track0Dur,
		TimingOffsetMs:    timingOffsetMs,
		WorkflowPath:      filepath.Join(projectDir, "versions", fmt.Sprintf("v%d.workflow.json", ver)),
		AssPath:           editor.FindWorkflowASSPath(projectDir, ver),
		Scope:             &scope,
		Notes:             notes,
		CaptionsByClip:    captionsByClip,
		VaultAssets:       vaultAssets,
		CacheDir:          filepath.Join(a.baseDir, "cache"),
		FFmpegPath:        tools.FFmpeg,
		FFprobePath:       tools.FFprobe,
	})
}

// EditorPullHyperFrames pulls edited note text/timing back from cache/hf/index.html into notes.json.
func (a *App) EditorPullHyperFrames(projectID string) (int, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return 0, err
	}
	cleanID := strings.TrimSpace(projectID)
	notes, err := svc.LoadNotes(cleanID)
	if err != nil {
		return 0, err
	}
	merged, updated, err := editor.PullHyperFramesNotes(svc.ProjectDir(cleanID), notes)
	if err != nil {
		return 0, err
	}
	if updated > 0 {
		if err := svc.SaveNotes(cleanID, merged); err != nil {
			return 0, err
		}
	}
	return updated, nil
}

// EditorListProjects lists all AI Editor projects (default + custom locations) ordered by most recently updated.
func (a *App) EditorListProjects() ([]editor.Project, error) {
	svc, err := a.ensureEditorSvc()
	if err != nil {
		return nil, err
	}
	list, err := svc.ListProjects()
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(list))
	for _, p := range list {
		seen[p.ID] = true
	}
	skillDir := filepath.Join(a.baseDir, "skill")
	for id, customParent := range editor.LoadProjectsIndex(a.baseDir) {
		if seen[id] || strings.TrimSpace(customParent) == "" {
			continue
		}
		customSvc := editor.NewService(customParent, skillDir)
		if p, pErr := customSvc.LoadProject(id); pErr == nil {
			seen[p.ID] = true
			list = append(list, p)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].UpdatedAt.After(list[j].UpdatedAt) })
	if list == nil {
		return []editor.Project{}, nil
	}
	return list, nil
}



// EditorCreateProject creates a new AI Editor project directory in the default location.
// Remember: <EditorProject>/cache/ is strictly local and never synced to Google Drive.
func (a *App) EditorCreateProject(title string, format editor.FormatMode, brief string) (editor.Project, error) {
	return a.EditorCreateProjectAt(title, format, brief, "")
}

// EditorCreateProjectAt creates a new AI Editor project directory inside parentDir (or default if empty)
// and indexes custom locations so all project operations resolve it transparently.
func (a *App) EditorCreateProjectAt(title string, format editor.FormatMode, brief, parentDir string) (editor.Project, error) {
	defSvc, err := a.ensureEditorSvc()
	if err != nil {
		return editor.Project{}, err
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return editor.Project{}, errors.New("project title cannot be empty")
	}
	defaultParent := filepath.Clean(a.EditorGetDefaultProjectsDir())
	cleanParent := strings.TrimSpace(parentDir)
	isCustom := false
	svc := defSvc
	if cleanParent != "" {
		cleanParent = filepath.Clean(cleanParent)
		if !strings.EqualFold(cleanParent, defaultParent) {
			isCustom = true
			svc = editor.NewService(cleanParent, filepath.Join(a.baseDir, "skill"))
		}
	}
	proj, err := svc.CreateProject(title, format, brief)
	if err != nil {
		return editor.Project{}, err
	}
	if isCustom {
		idx := editor.LoadProjectsIndex(a.baseDir)
		idx[proj.ID] = cleanParent
		if sErr := editor.SaveProjectsIndex(a.baseDir, idx); sErr != nil {
			return proj, sErr
		}
	}
	return proj, nil
}

// EditorLoadProject reads a project's project.json by projectID.
func (a *App) EditorLoadProject(projectID string) (editor.Project, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return editor.Project{}, err
	}
	cleanID := strings.TrimSpace(projectID)
	p, err := svc.LoadProject(cleanID)
	if err != nil {
		return p, err
	}
	projectDir := svc.ProjectDir(cleanID)
	tools := clips.DetectMediaTools(a.lookPath)
	updated := false
	for si := range p.Scenes {
		for ci := range p.Scenes[si].Clips {
			c := &p.Scenes[si].Clips[ci]
			if strings.TrimSpace(c.SourcePath) == "" {
				continue
			}
			var probed float64
			if intel, iErr := editor.LoadClipIntel(projectDir, c.ID); iErr == nil && intel != nil && intel.DurationSec > 0.1 {
				probed = intel.DurationSec
			} else if tools.FFprobe != "" {
				if meta, mErr := editor.ProbeClipMeta(a.baseCtx(), tools, c.SourcePath); mErr == nil && meta.DurationSec > 0.1 {
					probed = meta.DurationSec
				}
			}
			if probed > 0.1 && (c.DurationSec <= 0 || math.Abs(probed-c.DurationSec) > 0.5) {
				c.DurationSec = math.Round(probed*100) / 100
				updated = true
			}
		}
	}
	if updated {
		_ = svc.SaveProject(p)
	}
	return p, nil
}

// EditorSaveProject persists project changes atomically.
func (a *App) EditorSaveProject(p editor.Project) error {
	if strings.TrimSpace(p.ID) == "" {
		return errors.New("project id cannot be empty")
	}
	cleanID := strings.TrimSpace(p.ID)
	svc, err := a.editorSvcForProject(cleanID)
	if err != nil {
		return err
	}
	prev, prevErr := svc.LoadProject(cleanID)
	if err := svc.SaveProject(p); err != nil {
		return err
	}
	if prevErr == nil && prev.EffectiveScope() != p.EffectiveScope() {
		_, _ = a.syncHyperFramesHybrid(svc, cleanID, svc.ProjectDir(cleanID), p)
	}
	return nil
}

// EditorReorderClips updates the clip sequence inside a scene and saves atomically.
func (a *App) EditorReorderClips(projectID, sceneID string, orderedClipIDs []string) (editor.Project, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return editor.Project{}, err
	}
	return svc.ReorderClips(strings.TrimSpace(projectID), strings.TrimSpace(sceneID), orderedClipIDs)
}

// EditorLoadNotes loads combined user and AI timestamped notes for a project.
func (a *App) EditorLoadNotes(projectID string) ([]editor.Note, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return nil, err
	}
	notes, err := svc.LoadNotes(strings.TrimSpace(projectID))
	if err != nil {
		return nil, err
	}
	if notes == nil {
		return []editor.Note{}, nil
	}
	return notes, nil
}

// EditorAddNote appends a timestamped note sorted by timestamp, re-syncs HyperFrames if initialized, and returns the updated list.
func (a *App) EditorAddNote(projectID string, n editor.Note) ([]editor.Note, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return nil, err
	}
	cleanID := strings.TrimSpace(projectID)
	out, err := svc.AddNote(cleanID, n)
	if err != nil {
		return nil, err
	}
	a.resyncHyperFramesIfInitialized(svc, cleanID)
	return out, nil
}

// EditorListStyles returns the base Channel DNA plus any read-only reference creator overlays.
func (a *App) EditorListStyles() ([]editor.StyleProfile, error) {
	svc, err := a.ensureEditorSvc()
	if err != nil {
		return nil, err
	}
	list, err := svc.ListStyleProfiles()
	if err != nil {
		return nil, err
	}
	if list == nil {
		return []editor.StyleProfile{}, nil
	}
	return list, nil
}

// EditorSaveStyle persists a StyleProfile under <skillDir>/styles/<id>.json.
func (a *App) EditorSaveStyle(sp editor.StyleProfile) error {
	svc, err := a.ensureEditorSvc()
	if err != nil {
		return err
	}
	if strings.TrimSpace(sp.ID) == "" {
		return errors.New("style profile id cannot be empty")
	}
	return svc.SaveStyleProfile(sp)
}

// EditorSetHumorLevel updates Channel DNA's humorLevel (1=Chill, 2=Witty, 3=Sarcastic, 4=Roast).
func (a *App) EditorSetHumorLevel(level int) (editor.StyleProfile, error) {
	svc, err := a.ensureEditorSvc()
	if err != nil {
		return editor.StyleProfile{}, err
	}
	if level < 1 {
		level = 1
	} else if level > 4 {
		level = 4
	}
	sp, lErr := svc.LoadStyleProfile("channel-dna")
	if lErr != nil {
		sp = editor.DefaultChannelDNA()
	}
	sp.Pacing.HumorLevel = level
	if err := svc.SaveStyleProfile(sp); err != nil {
		return sp, err
	}
	return sp, nil
}

func humorLevelDirective(level int) string {
	switch level {
	case 1:
		return "Humor Dial = 1 (Chill): keep editor comments sparse, dry, and understated."
	case 3:
		return "Humor Dial = 3 (Sarcastic): write sharp, ironic commentary calling out contradictions in the exact HUD/dialogue."
	case 4:
		return "Humor Dial = 4 (Roast): razor-sharp, deadpan Hinglish editor-vs-creator roasts calling out gameplay whiffs, karma moments, and overconfident callouts in exact dialogue/HUD — frequent punchy roasts, still YouTube-monetization safe (zero slurs or mean-spirited harassment)."
	default:
		return "Humor Dial = 2 (Witty): light, playful banter and punchy observational commentary."
	}
}

func extractHumorLevelFromContext(directorCtx string) int {
	for _, lvl := range []int{1, 2, 3, 4} {
		if strings.Contains(directorCtx, fmt.Sprintf(`"humorLevel": %d`, lvl)) {
			return lvl
		}
	}
	return 2
}

// EditorResolveDirectorContext builds the 3-layer prompt context (Wants -> Likes -> Might Like).
func (a *App) EditorResolveDirectorContext(projectID string) (string, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return "", err
	}
	cleanID := strings.TrimSpace(projectID)
	p, err := svc.LoadProject(cleanID)
	if err != nil {
		return "", err
	}
	notes, err := svc.LoadNotes(cleanID)
	if err != nil {
		return "", err
	}
	return svc.BuildDirectorContext(p, notes)
}

// EditorResolveBrief is an alias for EditorResolveDirectorContext returning the resolved 3-layer brief.
func (a *App) EditorResolveBrief(projectID string) (string, error) {
	return a.EditorResolveDirectorContext(projectID)
}

// EditorRecordLearning appends an Approve / Swap / Reject learning event to editing-learnings.jsonl.
func (a *App) EditorRecordLearning(entry editor.LearningEntry) error {
	svc, err := a.ensureEditorSvc()
	if err != nil {
		return err
	}
	return svc.AppendLearning(entry)
}



// EditorGetDraftStatus reports raw Kinocut vs. HyperFrames composited draft staleness metadata.
func (a *App) EditorGetDraftStatus(projectID string, version int) editor.DraftStatus {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return editor.DraftStatus{}
	}
	return editor.InspectDraftStatus(svc.ProjectDir(strings.TrimSpace(projectID)), version)
}

// EditorGetDraftPreviewURL registers the newest local rendered MP4 for the given version with the 127.0.0.1 Range server.
func (a *App) EditorGetDraftPreviewURL(projectID string, version int) string {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil || a.media == nil || version <= 0 {
		return ""
	}
	cleanID := strings.TrimSpace(projectID)
	bestPath := editor.ResolveDraftPath(svc.ProjectDir(cleanID), version)
	if bestPath == "" {
		return ""
	}
	info, statErr := os.Stat(bestPath)
	if statErr != nil || info.IsDir() {
		return ""
	}
	key := fmt.Sprintf("%s:v%d:%s:%d", cleanID, version, filepath.Base(bestPath), info.ModTime().UnixNano())
	return a.media.RegisterSafe("editor", key, bestPath)
}

// EditorRenderVersion executes Kinocut workflow-render inside <projectDir>/versions so relative
// workflow paths (sources/*, out/*) and v<N>.workflow.json resolve cleanly, then returns a 127.0.0.1 Range URL.
func (a *App) EditorRenderVersion(projectID string, version int, resume bool) (string, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return "", err
	}
	cleanID := strings.TrimSpace(projectID)
	if version <= 0 {
		version = 1
	}
	proj, _ := svc.LoadProject(cleanID)
	scope := proj.EffectiveScope()
	projectDir := svc.ProjectDir(cleanID)
	versionsDir := filepath.Join(projectDir, "versions")
	specPath := filepath.Join(versionsDir, fmt.Sprintf("v%d.workflow.json", version))
	if !scope.Cuts {
		a.emitEditorProgress(EditorProgressEvent{
			ProjectID:  cleanID,
			StepType:   "render",
			Phase:      "rendering",
			StepIndex:  1,
			TotalSteps: 3,
			Detail:     "Cuts unchecked in Edit Scope — skipping Kinocut raw prep (using uncut source clips)...",
			Doing:      "Skipping cuts (uncut mode)...",
		})
	} else if _, statErr := os.Stat(specPath); statErr == nil {
		hashPath := filepath.Join(projectDir, "cache", fmt.Sprintf("v%d_raw.sha256", version))
		wfHash := editor.ComputeRawWorkflowHash(projectDir, version)
		existingRaw := editor.ResolveRawDraftPath(projectDir, version)
		savedHash, _ := os.ReadFile(hashPath)
		skipKino := !resume && wfHash != "" && existingRaw != "" && strings.TrimSpace(string(savedHash)) == wfHash

		rawDst := filepath.Join(projectDir, "cache", fmt.Sprintf("v%d_raw.mp4", version))
		if skipKino {
			a.emitEditorProgress(EditorProgressEvent{
				ProjectID:  cleanID,
				StepType:   "render",
				Phase:      "rendering",
				StepIndex:  1,
				TotalSteps: 3,
				Detail:     "Kinocut raw prep unchanged — skipping to HyperFrames sync...",
				Doing:      "Skipping unchanged Kinocut prep...",
			})
			if !strings.EqualFold(filepath.Clean(existingRaw), filepath.Clean(rawDst)) {
				_ = editor.CopyFileAtomic(existingRaw, rawDst)
			}
		} else {
			a.emitEditorProgress(EditorProgressEvent{
				ProjectID:  cleanID,
				StepType:   "render",
				Phase:      "rendering",
				StepIndex:  1,
				TotalSteps: 3,
				Detail:     fmt.Sprintf("Running Kinocut raw prep for v%d...", version),
				Doing:      fmt.Sprintf("Kinocut raw prep (v%d)...", version),
			})
			receiptRel := fmt.Sprintf("v%d.receipt.json", version)
			receiptAbs := filepath.Join(versionsDir, receiptRel)
			useResume := resume
			if useResume {
				if _, rStatErr := os.Stat(receiptAbs); rStatErr != nil {
					useResume = false
				}
			}
			// Run with cwd = versionsDir and receipt strictly inside versionsDir so Kinocut's workspace containment passes.
			outLog, err := editor.RunWorkflowRender(a.baseCtx(), versionsDir, specPath, receiptRel, useResume)
			if err != nil {
				failMsg := ""
				if msg := editor.ReadReceiptFailure(receiptAbs); msg != "" {
					failMsg = fmt.Sprintf("kinocut render failed: %s", msg)
				} else if detail := strings.TrimSpace(outLog); detail != "" {
					if len(detail) > 600 {
						detail = detail[:600]
					}
					failMsg = fmt.Sprintf("kinocut render failed: %v — %s", err, detail)
				} else {
					failMsg = fmt.Sprintf("kinocut render failed: %v", err)
				}
				a.emitEditorProgress(EditorProgressEvent{
					ProjectID: cleanID,
					StepType:  "render_error",
					Phase:     "error",
					Detail:    failMsg,
					Doing:     "Render error",
				})
				return "", errors.New(failMsg)
			}
			if rawOut := editor.ResolveRawDraftPath(projectDir, version); rawOut != "" {
				if !strings.EqualFold(filepath.Clean(rawOut), filepath.Clean(rawDst)) {
					_ = editor.CopyFileAtomic(rawOut, rawDst)
				}
			}
			if wfHash != "" {
				_ = os.MkdirAll(filepath.Dir(hashPath), 0o755)
				_ = os.WriteFile(hashPath, []byte(wfHash+"\n"), 0o644)
			}
		}
	}
	// Sync HyperFrames BEFORE rendering draft so cache/hf/index.html has latest raw-prep, captions, GIFs, comments, and BGM.
	if p, loadErr := svc.LoadProject(cleanID); loadErr == nil {
		p.ActiveVersion = version
		a.emitEditorProgress(EditorProgressEvent{
			ProjectID:  cleanID,
			StepType:   "sync",
			Phase:      "syncing",
			StepIndex:  2,
			TotalSteps: 3,
			Detail:     "Syncing captions, overlays, and BGM into HyperFrames...",
			Doing:      "Syncing HyperFrames timeline...",
		})
		if _, sErr := a.syncHyperFramesHybrid(svc, cleanID, projectDir, p); sErr != nil {
			a.emitEditorProgress(EditorProgressEvent{
				ProjectID: cleanID,
				StepType:  "render_error",
				Phase:     "error",
				Detail:    "Sync HyperFrames failed: " + sErr.Error(),
				Doing:     "Render error",
			})
			return "", fmt.Errorf("sync HyperFrames before draft render: %w", sErr)
		}
		hfIndex := filepath.Join(editor.HyperFramesDir(projectDir), "index.html")
		if _, idxErr := os.Stat(hfIndex); idxErr == nil {
			a.emitEditorProgress(EditorProgressEvent{
				ProjectID:  cleanID,
				StepType:   "render",
				Phase:      "rendering",
				StepIndex:  3,
				TotalSteps: 3,
				Detail:     fmt.Sprintf("Compositing HyperFrames v%d draft...", version),
				Doing:      "Rendering HyperFrames draft...",
			})
			hfDraftOut := filepath.Join(projectDir, "cache", fmt.Sprintf("v%d_hf_draft_%d.mp4", version, time.Now().UnixMilli()))
			if hfErr := editor.RenderHyperFramesStreaming(a.baseCtx(), projectDir, hfDraftOut, string(p.Format), editor.ExportOptions{
				Engine:     editor.EngineHyperFrames,
				Version:    version,
				OutputPath: hfDraftOut,
				Preset:     editor.Preset1080p30,
				Quality:    editor.QualityFast,
			}, nil); hfErr != nil {
				a.logs.Error("EditorRenderVersion HyperFrames draft failed: %v", hfErr)
				a.emitEditorProgress(EditorProgressEvent{
					ProjectID: cleanID,
					StepType:  "render_error",
					Phase:     "error",
					Detail:    "HyperFrames draft render failed: " + hfErr.Error(),
				})
				return "", fmt.Errorf("hyperframes draft render failed: %w", hfErr)
			}
			editor.PruneOldHFDrafts(projectDir, version, hfDraftOut)
		}
	}
	bestPath := editor.ResolveDraftPath(projectDir, version)
	if bestPath == "" {
		errMsg := fmt.Sprintf("render completed but no output MP4 was found under %s or cache/", filepath.Join(versionsDir, "out"))
		a.emitEditorProgress(EditorProgressEvent{
			ProjectID: cleanID,
			StepType:  "render_error",
			Phase:     "error",
			Detail:    errMsg,
			Doing:     "Render error",
		})
		return "", errors.New(errMsg)
	}
	if a.media == nil {
		errMsg := "local loopback media server is not running"
		a.emitEditorProgress(EditorProgressEvent{
			ProjectID: cleanID,
			StepType:  "render_error",
			Phase:     "error",
			Detail:    errMsg,
			Doing:     "Render error",
		})
		return "", errors.New(errMsg)
	}
	info, err := os.Stat(bestPath)
	if err != nil {
		a.emitEditorProgress(EditorProgressEvent{
			ProjectID: cleanID,
			StepType:  "render_error",
			Phase:     "error",
			Detail:    err.Error(),
			Doing:     "Render error",
		})
		return "", err
	}
	a.emitEditorProgress(EditorProgressEvent{
		ProjectID:  cleanID,
		StepType:   "render_done",
		Phase:      "done",
		StepIndex:  3,
		TotalSteps: 3,
		Detail:     fmt.Sprintf("Draft v%d rendered and ready!", version),
		Doing:      "Idle",
	})
	key := fmt.Sprintf("%s:v%d:%s:%d", cleanID, version, filepath.Base(bestPath), info.ModTime().UnixNano())
	return a.media.RegisterSafe("editor", key, bestPath), nil
}

// EditorPickLocalClips opens the native multi-file dialog and returns ClipItem entries ready to append to a scene.
// Runs fast ffprobe metadata probing only (never blocks on Whisper or contact-sheet generation).
func (a *App) EditorPickLocalClips() ([]editor.ClipItem, error) {
	if a.pickFiles == nil {
		return nil, errors.New("file picker unavailable")
	}
	paths, err := a.pickFiles("Select Video Clips for AI Editor")
	if err != nil || len(paths) == 0 {
		return []editor.ClipItem{}, err
	}
	tools := clips.DetectMediaTools(a.lookPath)
	now := time.Now().UnixNano()
	out := make([]editor.ClipItem, 0, len(paths))
	for i, p := range paths {
		clean := filepath.Clean(p)
		base := strings.TrimSuffix(filepath.Base(clean), filepath.Ext(clean))
		item := editor.ClipItem{
			ID:            fmt.Sprintf("clip-%d-%d", now, i),
			SourcePath:    clean,
			SourceOrigin:  "local",
			Label:         base,
			FramingPreset: "split_facecam_top",
		}
		if tools.FFprobe != "" {
			if meta, pErr := editor.ProbeClipMeta(a.baseCtx(), tools, clean); pErr == nil {
				item.DurationSec = meta.DurationSec
				item.Width = meta.Width
				item.Height = meta.Height
				item.FPS = meta.FPS
				item.HasAudio = meta.HasAudio
			}
		}
		out = append(out, item)
	}
	return out, nil
}

// EditorIntelProgressEvent streams per-clip Video Intel analysis status to the frontend.
type EditorIntelProgressEvent struct {
	ProjectID string `json:"projectId"`
	ClipID    string `json:"clipId"`
	Stage     string `json:"stage"`
	Status    string `json:"status"` // "pending" | "ready" | "error"
	Error     string `json:"error,omitempty"`
}

// EditorGetClipIntel returns the cached ClipIntel summary for a clip if available.
func (a *App) EditorGetClipIntel(projectID, clipID string) (*editor.ClipIntel, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return nil, err
	}
	projectDir := svc.ProjectDir(strings.TrimSpace(projectID))
	intel, err := editor.LoadClipIntel(projectDir, strings.TrimSpace(clipID))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return intel, nil
}

func (a *App) lockClipBucket(buckets *map[string]*sync.Mutex, projectID, clipID string) func() {
	key := strings.TrimSpace(projectID) + ":" + strings.TrimSpace(clipID)
	a.clipWorkMu.Lock()
	if *buckets == nil {
		*buckets = make(map[string]*sync.Mutex)
	}
	mu := (*buckets)[key]
	if mu == nil {
		mu = &sync.Mutex{}
		(*buckets)[key] = mu
	}
	a.clipWorkMu.Unlock()
	mu.Lock()
	return mu.Unlock
}

func (a *App) lockClipWAV(projectID, clipID string) func() {
	return a.lockClipBucket(&a.wavLocks, projectID, clipID)
}

func (a *App) lockClipCaptions(projectID, clipID string) func() {
	return a.lockClipBucket(&a.captionLocks, projectID, clipID)
}

func (a *App) registerCaptionRun(projectID, clipID string) (context.Context, context.CancelFunc, func(), error) {
	key := strings.TrimSpace(projectID) + ":" + strings.TrimSpace(clipID)
	a.captionMu.Lock()
	if a.captionCancels == nil {
		a.captionCancels = make(map[string]captionCancelEntry)
	}
	if _, busy := a.captionCancels[key]; busy {
		a.captionMu.Unlock()
		return nil, nil, nil, errors.New("caption generation is already running for this clip")
	}
	a.captionRunSeq++
	myID := a.captionRunSeq
	capCtx, cancelCap := context.WithCancel(a.baseCtx())
	a.captionCancels[key] = captionCancelEntry{runID: myID, cancel: cancelCap}
	a.captionMu.Unlock()

	cleanup := func() {
		cancelCap()
		a.captionMu.Lock()
		if cur, ok := a.captionCancels[key]; ok && cur.runID == myID {
			delete(a.captionCancels, key)
		}
		a.captionMu.Unlock()
	}
	return capCtx, cancelCap, cleanup, nil
}

// EditorCancelClipCaptions cancels an in-flight caption generation or sync run for projectID + clipID.
func (a *App) EditorCancelClipCaptions(projectID, clipID string) error {
	key := strings.TrimSpace(projectID) + ":" + strings.TrimSpace(clipID)
	a.captionMu.Lock()
	entry, ok := a.captionCancels[key]
	a.captionMu.Unlock()
	if ok && entry.cancel != nil {
		entry.cancel()
	}
	return nil
}

// EditorAnalyzeProjectIntel triggers non-blocking Video Intel extraction (silences, audio peaks,
// scene cuts, fast short-clip Whisper segments, and contact sheets) for clips in projectID.
func (a *App) EditorAnalyzeProjectIntel(projectID string, force bool) error {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return err
	}
	cleanID := strings.TrimSpace(projectID)
	p, err := svc.LoadProject(cleanID)
	if err != nil {
		return err
	}
	projectDir := svc.ProjectDir(cleanID)
	cfg := a.settings.Get()
	wh := clips.DetectWhisper(a.baseDir, cfg.WhisperBinaryPath, cfg.WhisperModelName, cfg.WhisperCaptionMode, a.lookPath)
	whisperModelPath := ""
	vadModelPath := ""
	if wh.Installed {
		_, whisperModelPath = clips.ResolveWhisperModelForLanguage(wh, "hinglish")
		vadModelPath = clips.SileroVADPathIfInstalled(a.baseDir)
	}

	go func() {
		ctx := a.baseCtx()
		for si := range p.Scenes {
			for ci := range p.Scenes[si].Clips {
				clip := p.Scenes[si].Clips[ci]
				if strings.TrimSpace(clip.SourcePath) == "" {
					continue
				}
				if !force {
					if key, kErr := editor.BuildCacheKey(clip.SourcePath); kErr == nil {
						if cached, cErr := editor.LoadClipIntel(projectDir, clip.ID); cErr == nil && editor.IsIntelCacheValid(cached, key) {
							if clip.IntelStatus != "ready" {
								a.projectSaveMu.Lock()
								if latest, lErr := svc.LoadProject(cleanID); lErr == nil {
									for sIdx := range latest.Scenes {
										for cIdx := range latest.Scenes[sIdx].Clips {
											if latest.Scenes[sIdx].Clips[cIdx].ID == clip.ID {
												latest.Scenes[sIdx].Clips[cIdx].IntelStatus = "ready"
											}
										}
									}
									_ = svc.SaveProject(latest)
								}
								a.projectSaveMu.Unlock()
							}
							a.emit("editor:intel-progress", EditorIntelProgressEvent{
								ProjectID: cleanID,
								ClipID:    clip.ID,
								Stage:     "cached",
								Status:    "ready",
							})
							continue
						}
					}
				}
				a.emit("editor:intel-progress", EditorIntelProgressEvent{
					ProjectID: cleanID,
					ClipID:    clip.ID,
					Stage:     "starting",
					Status:    "pending",
				})
				intel, aErr := editor.AnalyzeClipIntel(ctx, projectDir, clip, editor.AnalyzeOptions{
					Force:         force,
					WhisperBinary: wh.BinaryPath,
					WhisperModel:  whisperModelPath,
					VADModelPath:  vadModelPath,
					LookPath:      a.lookPath,
					LockWAV:       func() func() { return a.lockClipWAV(cleanID, clip.ID) },
					LockCaptions:  func() func() { return a.lockClipCaptions(cleanID, clip.ID) },
					OnStage: func(stage string) {
						a.emit("editor:intel-progress", EditorIntelProgressEvent{
							ProjectID: cleanID,
							ClipID:    clip.ID,
							Stage:     stage,
							Status:    "pending",
						})
					},
				})
				if aErr != nil {
					a.projectSaveMu.Lock()
					if latest, lErr := svc.LoadProject(cleanID); lErr == nil {
						for sIdx := range latest.Scenes {
							for cIdx := range latest.Scenes[sIdx].Clips {
								if latest.Scenes[sIdx].Clips[cIdx].ID == clip.ID {
									latest.Scenes[sIdx].Clips[cIdx].IntelStatus = "error"
								}
							}
						}
						_ = svc.SaveProject(latest)
					}
					a.projectSaveMu.Unlock()
					a.emit("editor:intel-progress", EditorIntelProgressEvent{
						ProjectID: cleanID,
						ClipID:    clip.ID,
						Stage:     "failed",
						Status:    "error",
						Error:     aErr.Error(),
					})
					continue
				}
				a.projectSaveMu.Lock()
				if latest, lErr := svc.LoadProject(cleanID); lErr == nil {
					p = latest
				}
				for sIdx := range p.Scenes {
					for cIdx := range p.Scenes[sIdx].Clips {
						if p.Scenes[sIdx].Clips[cIdx].ID != clip.ID {
							continue
						}
						target := &p.Scenes[sIdx].Clips[cIdx]
						target.IntelStatus = "ready"
						if intel.DurationSec > 0 {
							target.DurationSec = intel.DurationSec
						}
						if intel.Width > 0 {
							target.Width = intel.Width
							target.Height = intel.Height
						}
						if intel.FPS > 0 {
							target.FPS = intel.FPS
						}
						target.HasAudio = intel.HasAudio
						if strings.TrimSpace(target.Transcript) == "" && len(intel.Segments) > 0 {
							var tb strings.Builder
							for _, seg := range intel.Segments {
								if tb.Len() > 0 {
									tb.WriteByte(' ')
								}
								tb.WriteString(strings.TrimSpace(seg.Text))
							}
							target.Transcript = strings.TrimSpace(tb.String())
						}
					}
				}
				_ = svc.SaveProject(p)
				a.projectSaveMu.Unlock()
				a.emit("editor:intel-progress", EditorIntelProgressEvent{
					ProjectID: cleanID,
					ClipID:    clip.ID,
					Stage:     "done",
					Status:    "ready",
				})
			}
		}
	}()
	return nil
}

// EditorImportableClip describes one clip from Clips Studio with verified local video availability.
type EditorImportableClip struct {
	ID            string              `json:"id"`
	Title         string              `json:"title"`
	VideoID       string              `json:"videoId"`
	StartSec      float64             `json:"startSec"`
	EndSec        float64             `json:"endSec"`
	DurationSec   float64             `json:"durationSec"`
	Reason        string              `json:"reason,omitempty"`
	VideoFileName string              `json:"videoFileName,omitempty"`
	LocalPath     string              `json:"localPath,omitempty"`
	LocalExists   bool                `json:"localExists"`
	SizeBytes     int64               `json:"sizeBytes,omitempty"`
	CaptionStatus string              `json:"captionStatus,omitempty"`
	CaptionCount  int                 `json:"captionCount"`
	Lines         []clips.CaptionLine `json:"lines,omitempty"`
}

// EditorChatOption is one clickable AI Studio–style option chip inside the AI Editor chat.
type EditorChatOption struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Value       string `json:"value"`
	Kind        string `json:"kind"` // "vibe" | "format" | "pacing" | "style" | "action"
	Recommended bool   `json:"recommended,omitempty"`
}

// EditorBGMSuggestion represents a playable local, Incompetech Free Archive, or YouTube Audio Library BGM card in Director Chat.
type EditorBGMSuggestion struct {
	ID              string  `json:"id"`
	Title           string  `json:"title"`
	Artist          string  `json:"artist,omitempty"`
	Source          string  `json:"source"` // "local" | "incompetech" | "youtube_audio_library"
	AssetPath       string  `json:"assetPath,omitempty"`
	PreviewURL      string  `json:"previewUrl,omitempty"`
	DownloadURL     string  `json:"downloadUrl,omitempty"`
	License         string  `json:"license,omitempty"`
	AttributionText string  `json:"attributionText,omitempty"`
	DurationSec     float64 `json:"durationSec,omitempty"`
	Mood            string  `json:"mood,omitempty"`
	Reason          string  `json:"reason,omitempty"`
	StartOffsetSec  float64 `json:"startOffsetSec,omitempty"`
	VolumeDB        float64 `json:"volumeDb,omitempty"`
	SearchQuery     string  `json:"searchQuery,omitempty"`
}

// EditorCueSuggestion represents a 1-click addable GIF/meme/cutaway/SFX suggestion in Director Chat.
type EditorCueSuggestion struct {
	ID             string  `json:"id"`
	Kind           string  `json:"kind"` // "gif" | "meme" | "cutaway" | "sfx"
	Title          string  `json:"title"`
	AssetPath      string  `json:"assetPath,omitempty"`
	TimestampS     float64 `json:"timestampSec"`
	DurationSec    float64 `json:"durationSec,omitempty"`
	Placement      string  `json:"placement,omitempty"`
	Reason         string  `json:"reason,omitempty"`
	SuggestedQuery string  `json:"suggestedQuery,omitempty"`
}

// EditorChatMessage persists one interactive Brief / AI Director conversation message.
type EditorChatMessage struct {
	ID             string                `json:"id"`
	Role           string                `json:"role"` // "user" | "assistant" | "system"
	Text           string                `json:"text"`
	Options        []EditorChatOption    `json:"options,omitempty"`
	BGMSuggestions []EditorBGMSuggestion `json:"bgmSuggestions,omitempty"`
	CueSuggestions []EditorCueSuggestion `json:"cueSuggestions,omitempty"`
	Timestamp      string                `json:"timestamp"`
	Tag            string                `json:"tag,omitempty"`
}

// EditorGetProjectDir returns the absolute local directory path for an AI Editor project.
func (a *App) EditorGetProjectDir(projectID string) string {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil || strings.TrimSpace(projectID) == "" {
		return ""
	}
	return svc.ProjectDir(strings.TrimSpace(projectID))
}

// EditorRegisterLocalMedia validates that localPath exists on disk and registers it with the loopback Range server.
func (a *App) EditorRegisterLocalMedia(localPath string) (string, error) {
	if a.media == nil {
		return "", errors.New("local loopback media server is not running")
	}
	clean := filepath.Clean(strings.TrimSpace(localPath))
	if clean == "" || clean == "." {
		return "", errors.New("clip source path is empty")
	}
	info, err := os.Stat(clean)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("local video file not found: %s", clean)
		}
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("source path is a directory, not a video file: %s", clean)
	}
	key := fmt.Sprintf("%s:%d:%d", clean, info.Size(), info.ModTime().UnixNano())
	return a.media.RegisterSafe("editor_clip", key, clean), nil
}

// EditorRemoveClip removes a clip from a scene, persists project.json, and returns the updated project.
func (a *App) EditorRemoveClip(projectID, sceneID, clipID string) (editor.Project, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return editor.Project{}, err
	}
	p, err := svc.LoadProject(strings.TrimSpace(projectID))
	if err != nil {
		return editor.Project{}, err
	}
	for i := range p.Scenes {
		if p.Scenes[i].ID != sceneID {
			continue
		}
		kept := make([]editor.ClipItem, 0, len(p.Scenes[i].Clips))
		for _, c := range p.Scenes[i].Clips {
			if c.ID != clipID {
				kept = append(kept, c)
			}
		}
		p.Scenes[i].Clips = kept
		break
	}
	if err := svc.SaveProject(p); err != nil {
		return editor.Project{}, err
	}
	return p, nil
}

// EditorInspectClipsProject lists all clips in a Clips Studio project and checks whether each local video exists.
func (a *App) EditorInspectClipsProject(clipsProjectID string) ([]EditorImportableClip, error) {
	if a.clipsMgr == nil {
		return nil, errors.New("Clips Studio manager is not initialized")
	}
	cp, err := a.clipsMgr.LoadProject(a.currentClipsConfig(), strings.TrimSpace(clipsProjectID))
	if err != nil {
		return nil, err
	}
	out := make([]EditorImportableClip, 0, len(cp.Clips))
	for _, c := range cp.Clips {
		item := EditorImportableClip{
			ID:            c.ID,
			Title:         c.Title,
			VideoID:       c.VideoID,
			StartSec:      c.StartSec,
			EndSec:        c.EndSec,
			DurationSec:   maxFloat(0, c.EndSec-c.StartSec),
			Reason:        c.Reason,
			VideoFileName: c.VideoFileName,
			CaptionStatus: string(c.CaptionStatus),
			CaptionCount:  len(c.Lines),
			Lines:         c.Lines,
		}
		if strings.TrimSpace(c.VideoFileName) != "" && strings.TrimSpace(cp.LocalDir) != "" {
			cand := filepath.Join(cp.LocalDir, "videos", c.VideoFileName)
			if st, statErr := os.Stat(cand); statErr == nil && !st.IsDir() {
				item.LocalPath = cand
				item.LocalExists = true
				item.SizeBytes = st.Size()
			}
		}
		out = append(out, item)
	}
	return out, nil
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// EditorSaveClipCaptions sanitizes edited caption lines (stripping meta-tags & rebuilding Words),
// writes captions/<clipID>.json atomically, and re-syncs HyperFrames.
func (a *App) EditorSaveClipCaptions(projectID, clipID string, lines []clips.CaptionLine) error {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return err
	}
	cleanProj := strings.TrimSpace(projectID)
	cleanClip := strings.TrimSpace(clipID)
	if cleanProj == "" || cleanClip == "" {
		return errors.New("projectID and clipID are required")
	}
	sanitized := clips.SanitizeCaptionLines(lines)
	projectDir := svc.ProjectDir(cleanProj)
	dir := filepath.Join(projectDir, "captions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	safeClip := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "..", "_").Replace(cleanClip)
	data, err := json.MarshalIndent(sanitized, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, safeClip+".json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if p, pErr := svc.LoadProject(cleanProj); pErr == nil {
		a.commitEditorCaptionSideEffects(svc, cleanProj, projectDir, cleanClip, 0, p, sanitized)
	} else {
		_ = editor.UpdateIntelSegments(projectDir, cleanClip, sanitized)
	}
	return nil
}

// EditorLoadClipCaptions reads saved caption lines for an imported clip, returning an empty slice if none exist.
func (a *App) EditorLoadClipCaptions(projectID, clipID string) ([]clips.CaptionLine, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return nil, err
	}
	cleanProj := strings.TrimSpace(projectID)
	cleanClip := strings.TrimSpace(clipID)
	if cleanProj == "" || cleanClip == "" {
		return []clips.CaptionLine{}, nil
	}
	safeClip := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "..", "_").Replace(cleanClip)
	path := filepath.Join(svc.ProjectDir(cleanProj), "captions", safeClip+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []clips.CaptionLine{}, nil
		}
		return nil, err
	}
	var lines []clips.CaptionLine
	if err := json.Unmarshal(raw, &lines); err != nil {
		return nil, err
	}
	if lines == nil {
		return []clips.CaptionLine{}, nil
	}
	return lines, nil
}

// EditorRealignClipCaptions extracts 16kHz audio for clipID, runs chunked vocal-leveled whisper-cli
// with Silero VAD and -pp progress streaming, and aligns existing captions/<clipID>.json lines onto real speech timestamps.
func (a *App) EditorRealignClipCaptions(projectID, clipID, language string) ([]clips.CaptionLine, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return nil, err
	}
	cleanProj := strings.TrimSpace(projectID)
	cleanClip := strings.TrimSpace(clipID)
	cleanLang := strings.TrimSpace(language)
	if cleanLang == "" {
		cleanLang = "hinglish"
	}
	if cleanProj == "" || cleanClip == "" {
		return nil, errors.New("projectID and clipID are required")
	}

	capCtx, cancelCap, cleanupCap, err := a.registerCaptionRun(cleanProj, cleanClip)
	if err != nil {
		return nil, err
	}
	defer cleanupCap()

	p, err := svc.LoadProject(cleanProj)
	if err != nil {
		return nil, err
	}
	existing, err := a.EditorLoadClipCaptions(cleanProj, cleanClip)
	if err != nil {
		return nil, err
	}
	if len(existing) == 0 {
		return nil, errors.New("no captions found for this clip to sync")
	}
	var targetClip *editor.ClipItem
	for si := range p.Scenes {
		for ci := range p.Scenes[si].Clips {
			if p.Scenes[si].Clips[ci].ID == cleanClip {
				cCopy := p.Scenes[si].Clips[ci]
				targetClip = &cCopy
				break
			}
		}
		if targetClip != nil {
			break
		}
	}
	if targetClip == nil || strings.TrimSpace(targetClip.SourcePath) == "" {
		return nil, fmt.Errorf("source video path missing for clip %s", cleanClip)
	}
	srcPath := strings.TrimSpace(targetClip.SourcePath)
	tools := clips.DetectMediaTools(a.lookPath)
	wst := a.GetWhisperStatus()
	if !wst.Installed || wst.BinaryPath == "" {
		return nil, errors.New("whisper-cli is not installed; install Whisper in Settings or Clips Studio")
	}
	_, modelPath := clips.ResolveWhisperModelForLanguage(wst, cleanLang)
	if modelPath == "" {
		return nil, errors.New("no Whisper GGML model downloaded")
	}

	startedAt := time.Now().UTC().Format(time.RFC3339)
	taskID, taskCtx := a.tasks.Start(capCtx, tasks.KindAgent, "Sync Caption Timings", "Extracting 16kHz audio...", cleanProj, "editor", -1, true)
	go func() {
		<-taskCtx.Done()
		cancelCap()
	}()

	projectDir := svc.ProjectDir(cleanProj)
	safeClip := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "..", "_").Replace(cleanClip)
	wavPath := filepath.Join(projectDir, "cache", "intel", safeClip+"_16k.wav")
	_ = os.MkdirAll(filepath.Dir(wavPath), 0o755)
	a.emitCaptionProgress(EditorCaptionProgressEvent{
		ProjectID:  cleanProj,
		ClipID:     cleanClip,
		Action:     "sync",
		Phase:      "analyzing",
		Stage:      "sync",
		Percent:    3,
		StartedAt:  startedAt,
		StepIndex:  1,
		TotalSteps: 3,
		Detail:     "Extracting 16kHz WAV for Whisper timing sync...",
	})
	failRealign := func(rErr error) ([]clips.CaptionLine, error) {
		if errors.Is(rErr, context.Canceled) || capCtx.Err() != nil {
			a.tasks.Complete(taskID, "Caption timing sync canceled")
			a.emitCaptionProgress(EditorCaptionProgressEvent{
				ProjectID: cleanProj,
				ClipID:    cleanClip,
				Action:    "sync",
				Phase:     "canceled",
				Stage:     "sync",
				StartedAt: startedAt,
				Detail:    "Caption sync canceled.",
			})
			return nil, context.Canceled
		}
		a.tasks.Fail(taskID, rErr)
		a.emitCaptionProgress(EditorCaptionProgressEvent{
			ProjectID: cleanProj,
			ClipID:    cleanClip,
			Action:    "sync",
			Phase:     "error",
			Stage:     "sync",
			StartedAt: startedAt,
			Detail:    "Sync Timings failed: " + rErr.Error(),
			Error:     rErr.Error(),
		})
		return nil, rErr
	}
	checkWAV := func() bool {
		if st, sErr := os.Stat(wavPath); sErr == nil && !st.IsDir() && st.Size() >= 1024 {
			if srcInfo, srcErr := os.Stat(srcPath); srcErr != nil || !st.ModTime().Before(srcInfo.ModTime()) {
				return true
			}
		}
		return false
	}
	if !checkWAV() {
		if tools.FFmpeg == "" {
			return failRealign(errors.New("ffmpeg is required to extract audio for timing sync"))
		}
		unlockWAV := a.lockClipWAV(cleanProj, cleanClip)
		if capCtx.Err() != nil {
			unlockWAV()
			return failRealign(capCtx.Err())
		}
		if !checkWAV() {
			if err := clips.ExtractAudioFile16kMonoWAV(capCtx, tools.FFmpeg, srcPath, wavPath); err != nil {
				unlockWAV()
				return failRealign(err)
			}
		}
		unlockWAV()
	}

	clipDur := targetClip.DurationSec
	if clipDur <= 0 && tools.FFprobe != "" {
		if meta, mErr := editor.ProbeClipMeta(capCtx, tools, srcPath); mErr == nil && meta.DurationSec > 0.1 {
			clipDur = meta.DurationSec
		}
	}
	var silences []clips.AudioPeak
	if cachedIntel, cErr := editor.LoadClipIntel(projectDir, cleanClip); cErr == nil {
		if k, kErr := editor.BuildCacheKey(srcPath); kErr == nil && editor.IsIntelCacheValid(cachedIntel, k) && len(cachedIntel.Silences) > 0 {
			for _, s := range cachedIntel.Silences {
				silences = append(silences, clips.AudioPeak{StartSec: s.StartSec, EndSec: s.EndSec, Label: "silence"})
			}
		}
	}
	silences = clips.DetectAdaptiveSilenceWindows(capCtx, wavPath, clipDur, silences, a.lookPath)
	if capCtx.Err() != nil {
		return failRealign(capCtx.Err())
	}

	vadPath := clips.SileroVADPathIfInstalled(a.baseDir)
	if vadPath == "" {
		if vp, vErr := clips.EnsureSileroVADModel(capCtx, a.baseDir, nil); vErr == nil {
			vadPath = vp
		}
	}

	aiWorkDir := filepath.Join(projectDir, "cache", "ai_turns")
	_ = os.MkdirAll(aiWorkDir, 0o755)
	var wLines []clips.CaptionLine
	var audioWords []clips.WordTiming
	var alignErr error

	if clipDur > 120.0 {
		chunks := clips.PlanCaptionChunks(silences, clipDur, 85.0)
		for ci, ch := range chunks {
			if capCtx.Err() != nil {
				return failRealign(capCtx.Err())
			}
			chunkIn := wavPath
			tempVocal := filepath.Join(aiWorkDir, fmt.Sprintf("sync_%s_c%d_%d.wav", safeClip, ci+1, time.Now().UnixNano()))
			if tools.FFmpeg != "" && clips.ExtractVocalChunk16kMonoWAV(capCtx, tools.FFmpeg, srcPath, ch.StartSec, ch.EndSec-ch.StartSec, tempVocal) == nil {
				chunkIn = tempVocal
			} else {
				tempVocal = ""
			}
			segs, cErr := clips.RunWhisperWithOptions(capCtx, wst.BinaryPath, modelPath, chunkIn, clips.WhisperRunOptions{
				Language:     cleanLang,
				FastMode:     true,
				VADModelPath: vadPath,
				OnPercent: func(p int) {
					pct := 6.0 + 84.0*((float64(ci)+float64(p)/100.0)/float64(len(chunks)))
					a.tasks.UpdateProgress(taskID, int(math.Round(pct)), fmt.Sprintf("Syncing timings chunk %d/%d (%.0f%%)...", ci+1, len(chunks), pct))
					a.emitCaptionProgress(EditorCaptionProgressEvent{
						ProjectID:  cleanProj,
						ClipID:     cleanClip,
						Action:     "sync",
						Phase:      "analyzing",
						Stage:      "sync",
						Percent:    pct,
						StartedAt:  startedAt,
						StepIndex:  ci + 1,
						TotalSteps: len(chunks),
						Detail:     fmt.Sprintf("Aligning chunk %d/%d (%.0f%%)...", ci+1, len(chunks), pct),
					})
				},
			})
			if tempVocal != "" {
				_ = os.Remove(tempVocal)
			}
			if capCtx.Err() != nil {
				return failRealign(capCtx.Err())
			}
			if cErr != nil {
				alignErr = cErr
				continue
			}
			for _, seg := range segs {
				cl := seg.CaptionLine
				cl.StartSec += ch.StartSec
				cl.EndSec += ch.StartSec
				for wi := range cl.Words {
					cl.Words[wi].StartSec += ch.StartSec
					cl.Words[wi].EndSec += ch.StartSec
					audioWords = append(audioWords, cl.Words[wi])
				}
				wLines = append(wLines, cl)
			}
		}
	} else {
		a.emitCaptionProgress(EditorCaptionProgressEvent{
			ProjectID:  cleanProj,
			ClipID:     cleanClip,
			Action:     "sync",
			Phase:      "analyzing",
			Stage:      "sync",
			Percent:    8,
			StartedAt:  startedAt,
			StepIndex:  2,
			TotalSteps: 3,
			Detail:     "Running Whisper + VAD word-level alignment...",
		})
		whIn := wavPath
		tempVocal := filepath.Join(aiWorkDir, fmt.Sprintf("sync_%s_%d.wav", safeClip, time.Now().UnixNano()))
		if tools.FFmpeg != "" && clips.ExtractVocalFile16kMonoWAV(capCtx, tools.FFmpeg, srcPath, tempVocal) == nil {
			whIn = tempVocal
		} else {
			tempVocal = ""
		}
		segs, wErr := clips.RunWhisperWithOptions(capCtx, wst.BinaryPath, modelPath, whIn, clips.WhisperRunOptions{
			Language:     cleanLang,
			VADModelPath: vadPath,
			OnPercent: func(p int) {
				pct := 8.0 + 82.0*(float64(p)/100.0)
				a.tasks.UpdateProgress(taskID, int(math.Round(pct)), fmt.Sprintf("Syncing timings (%d%%)...", p))
				a.emitCaptionProgress(EditorCaptionProgressEvent{
					ProjectID:  cleanProj,
					ClipID:     cleanClip,
					Action:     "sync",
					Phase:      "analyzing",
					Stage:      "sync",
					Percent:    pct,
					StartedAt:  startedAt,
					StepIndex:  p,
					TotalSteps: 100,
					Detail:     fmt.Sprintf("Aligning timings to Whisper + VAD (%d%%)...", p),
				})
			},
		})
		if tempVocal != "" {
			_ = os.Remove(tempVocal)
		}
		alignErr = wErr
		if wErr == nil {
			for _, seg := range segs {
				wLines = append(wLines, seg.CaptionLine)
				audioWords = append(audioWords, seg.CaptionLine.Words...)
			}
		}
	}
	if capCtx.Err() != nil {
		return failRealign(capCtx.Err())
	}

	var aligned []clips.CaptionLine
	hallucinated := clips.IsHallucinatedWhisperOutput(wLines)
	usedSpeechSnap := false
	if len(audioWords) > 0 && !hallucinated {
		aligned = clips.AlignCaptionLinesToWhisperWords(existing, audioWords)
	} else {
		aligned = append([]clips.CaptionLine(nil), existing...)
	}

	if len(silences) > 0 {
		speechWindows := clips.ComputeSpeechWindows(silences, clipDur)
		if len(speechWindows) > 0 {
			if snapped, ok := clips.DetectAndSnapCaptionSilenceDrift(aligned, speechWindows); ok {
				aligned = snapped
				usedSpeechSnap = true
			}
		}
	}
	if !usedSpeechSnap && len(audioWords) == 0 {
		if alignErr != nil {
			return failRealign(alignErr)
		}
		return failRealign(errors.New("whisper produced no word timestamps"))
	}
	sanitized := clips.SanitizeCaptionLines(aligned)
	unlockCaps := a.lockClipCaptions(cleanProj, cleanClip)
	dir := filepath.Join(projectDir, "captions")
	_ = os.MkdirAll(dir, 0o755)
	data, mErr := json.MarshalIndent(sanitized, "", "  ")
	if mErr != nil {
		unlockCaps()
		return failRealign(mErr)
	}
	path := filepath.Join(dir, safeClip+".json")
	tmp := path + ".tmp"
	if wErr := os.WriteFile(tmp, append(data, '\n'), 0o644); wErr != nil {
		unlockCaps()
		return failRealign(wErr)
	}
	if rErr := os.Rename(tmp, path); rErr != nil {
		_ = os.Remove(tmp)
		unlockCaps()
		return failRealign(rErr)
	}
	unlockCaps()

	_, _ = a.syncHyperFramesHybrid(svc, cleanProj, projectDir, p)
	a.tasks.Complete(taskID, fmt.Sprintf("Synced %d caption lines", len(sanitized)))
	a.emitCaptionProgress(EditorCaptionProgressEvent{
		ProjectID:  cleanProj,
		ClipID:     cleanClip,
		Action:     "sync",
		Phase:      "done",
		Stage:      "done",
		Percent:    100,
		StartedAt:  startedAt,
		StepIndex:  3,
		TotalSteps: 3,
		LineCount:  len(sanitized),
		Lines:      sanitized,
		Detail:     fmt.Sprintf("Synced word timings across %d caption lines.", len(sanitized)),
	})
	return sanitized, nil
}

func (a *App) writeEditorCaptionsFile(cleanProj, cleanClip, capPath string, cleanLines []clips.CaptionLine) error {
	unlockCaps := a.lockClipCaptions(cleanProj, cleanClip)
	defer unlockCaps()
	if err := os.MkdirAll(filepath.Dir(capPath), 0o755); err != nil {
		return err
	}
	data, mErr := json.MarshalIndent(cleanLines, "", "  ")
	if mErr != nil {
		return mErr
	}
	tmpPath := capPath + ".tmp"
	if wErr := os.WriteFile(tmpPath, append(data, '\n'), 0o644); wErr != nil {
		return wErr
	}
	if rErr := os.Rename(tmpPath, capPath); rErr != nil {
		_ = os.Remove(tmpPath)
		return rErr
	}
	return nil
}

func (a *App) commitEditorCaptionSideEffects(svc *editor.Service, cleanProj, projectDir, cleanClip string, clipDur float64, p editor.Project, cleanLines []clips.CaptionLine) {
	var tb strings.Builder
	for _, ln := range cleanLines {
		if t := strings.TrimSpace(ln.Text); t != "" {
			if tb.Len() > 0 {
				tb.WriteByte(' ')
			}
			tb.WriteString(t)
		}
	}
	transcriptText := strings.TrimSpace(tb.String())

	a.projectSaveMu.Lock()
	if latest, lErr := svc.LoadProject(cleanProj); lErr == nil {
		p = latest
	}
	for si := range p.Scenes {
		for ci := range p.Scenes[si].Clips {
			if p.Scenes[si].Clips[ci].ID == cleanClip {
				if clipDur > 0 && p.Scenes[si].Clips[ci].DurationSec <= 0 {
					p.Scenes[si].Clips[ci].DurationSec = clipDur
				}
				if transcriptText != "" {
					p.Scenes[si].Clips[ci].Transcript = transcriptText
				}
			}
		}
	}
	_ = svc.SaveProject(p)
	a.projectSaveMu.Unlock()

	_ = editor.UpdateIntelSegments(projectDir, cleanClip, cleanLines)
	_, _ = a.syncHyperFramesHybrid(svc, cleanProj, projectDir, p)
}

// EditorTriageClipCaptions runs fast Pass-2 triage on existing clip captions:
//   - "polish_text": 1-shot text-only AI spelling & Romanization cleanup (0 audio upload)
//   - "fix_unclear": surgical audio repair on ONLY Unclear=true caption windows (+-0.5s stitched WAV)
func (a *App) EditorTriageClipCaptions(projectID, clipID, mode, language string) ([]clips.CaptionLine, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return nil, err
	}
	cleanProj := strings.TrimSpace(projectID)
	cleanClip := strings.TrimSpace(clipID)
	cleanMode := strings.ToLower(strings.TrimSpace(mode))
	if cleanProj == "" || cleanClip == "" {
		return nil, errors.New("projectID and clipID are required")
	}
	if cleanMode != "polish_text" && cleanMode != "fix_unclear" {
		return nil, fmt.Errorf("unsupported triage mode %q", mode)
	}

	capCtx, cancelCap, cleanupCap, err := a.registerCaptionRun(cleanProj, cleanClip)
	if err != nil {
		return nil, err
	}
	defer cleanupCap()

	p, err := svc.LoadProject(cleanProj)
	if err != nil {
		return nil, err
	}
	existing, err := a.EditorLoadClipCaptions(cleanProj, cleanClip)
	if err != nil {
		return nil, err
	}
	if len(existing) == 0 {
		return nil, errors.New("no captions found for this clip to triage")
	}
	var targetClip *editor.ClipItem
	for si := range p.Scenes {
		for ci := range p.Scenes[si].Clips {
			if p.Scenes[si].Clips[ci].ID == cleanClip {
				cCopy := p.Scenes[si].Clips[ci]
				targetClip = &cCopy
				break
			}
		}
		if targetClip != nil {
			break
		}
	}
	if targetClip == nil {
		return nil, fmt.Errorf("clip %q not found in project", cleanClip)
	}

	cfg := a.settings.Get()
	ag, _ := a.agents.Find(cfg.ActiveAgentID)
	projectDir := svc.ProjectDir(cleanProj)
	safeClip := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "..", "_").Replace(cleanClip)
	wavPath := filepath.Join(projectDir, "cache", "intel", safeClip+"_16k.wav")
	aiWorkDir := filepath.Join(projectDir, "cache", "ai_turns")
	capPath := filepath.Join(projectDir, "captions", safeClip+".json")

	taskLabel := "Polish Hinglish Captions"
	initDetail := "Polishing Hinglish spelling (text-only)..."
	if cleanMode == "fix_unclear" {
		taskLabel = "Fix Unclear Captions"
		initDetail = "Extracting unclear audio windows..."
	}

	taskID, taskCtx := a.tasks.Start(capCtx, tasks.KindAgent, taskLabel, initDetail, cleanProj, "editor", -1, true)
	go func() {
		<-taskCtx.Done()
		cancelCap()
	}()

	failTriage := func(tErr error) ([]clips.CaptionLine, error) {
		if errors.Is(tErr, context.Canceled) || capCtx.Err() != nil {
			a.tasks.Complete(taskID, "Caption triage canceled")
			a.emitCaptionProgress(EditorCaptionProgressEvent{
				ProjectID: cleanProj,
				ClipID:    cleanClip,
				Action:    cleanMode,
				Phase:     "canceled",
				LineCount: len(existing),
				Detail:    "Caption triage canceled.",
			})
			return nil, context.Canceled
		}
		a.tasks.Fail(taskID, tErr)
		a.emitCaptionProgress(EditorCaptionProgressEvent{
			ProjectID: cleanProj,
			ClipID:    cleanClip,
			Action:    cleanMode,
			Phase:     "error",
			Detail:    "Caption triage failed: " + tErr.Error(),
			Error:     tErr.Error(),
		})
		return nil, tErr
	}

	a.emitCaptionProgress(EditorCaptionProgressEvent{
		ProjectID: cleanProj,
		ClipID:    cleanClip,
		Action:    cleanMode,
		Phase:     "planning",
		Detail:    initDetail,
	})

	opts := clips.TriageCaptionsOptions{
		Lines:       existing,
		MediaPath:   strings.TrimSpace(targetClip.SourcePath),
		WAVPath:     wavPath,
		AIWorkDir:   aiWorkDir,
		BundleDir:   projectDir,
		ClipID:      cleanClip,
		Title:       targetClip.Label,
		DurationSec: targetClip.DurationSec,
		Language:    language,
		Runner:      a.agentRunner,
		Agent:       ag,
		Model:       cfg.AgentModels[ag.ID],
		LookPath:    a.lookPath,
		OnProgress: func(phase, detail string, step, total int) {
			a.tasks.UpdateProgress(taskID, -1, detail)
			a.emitCaptionProgress(EditorCaptionProgressEvent{
				ProjectID:  cleanProj,
				ClipID:     cleanClip,
				Action:     cleanMode,
				Phase:      phase,
				StepIndex:  step,
				TotalSteps: total,
				Detail:     detail,
			})
		},
	}

	var updated []clips.CaptionLine
	var tErr error
	if cleanMode == "fix_unclear" {
		updated, tErr = clips.FixUnclearCaptionsWithAudio(capCtx, opts)
	} else {
		updated, tErr = clips.PolishCaptionsTextOnly(capCtx, opts)
	}
	if tErr != nil {
		return failTriage(tErr)
	}

	if wErr := a.writeEditorCaptionsFile(cleanProj, cleanClip, capPath, updated); wErr != nil {
		return failTriage(wErr)
	}
	a.commitEditorCaptionSideEffects(svc, cleanProj, projectDir, cleanClip, targetClip.DurationSec, p, updated)

	doneMsg := fmt.Sprintf("Polished %d caption line(s).", len(updated))
	if cleanMode == "fix_unclear" {
		remainingUnclear := 0
		for _, ln := range updated {
			if ln.Unclear {
				remainingUnclear++
			}
		}
		doneMsg = fmt.Sprintf("Repaired unclear lines (%d unclear remaining).", remainingUnclear)
	}
	a.tasks.Complete(taskID, doneMsg)
	a.emitCaptionProgress(EditorCaptionProgressEvent{
		ProjectID:  cleanProj,
		ClipID:     cleanClip,
		Action:     cleanMode,
		Phase:      "done",
		StepIndex:  1,
		TotalSteps: 1,
		LineCount:  len(updated),
		Lines:      updated,
		Detail:     doneMsg,
	})
	return updated, nil
}

// EditorGenerateClipCaptions generates speech-synced captions directly from any local AI Editor clip
// using the shared clips pipeline (vocal-tuned Whisper+VAD, optional Stage-2 Hinglish polish, and resume support).
func (a *App) EditorGenerateClipCaptions(projectID, clipID, mode, language string, resume bool) ([]clips.CaptionLine, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return nil, err
	}
	cleanProj := strings.TrimSpace(projectID)
	cleanClip := strings.TrimSpace(clipID)
	if cleanProj == "" || cleanClip == "" {
		return nil, errors.New("projectID and clipID are required")
	}

	capCtx, cancelCap, cleanupCap, err := a.registerCaptionRun(cleanProj, cleanClip)
	if err != nil {
		return nil, err
	}
	defer cleanupCap()

	p, err := svc.LoadProject(cleanProj)
	if err != nil {
		return nil, err
	}
	var targetClip *editor.ClipItem
	for si := range p.Scenes {
		for ci := range p.Scenes[si].Clips {
			if p.Scenes[si].Clips[ci].ID == cleanClip {
				cCopy := p.Scenes[si].Clips[ci]
				targetClip = &cCopy
				break
			}
		}
		if targetClip != nil {
			break
		}
	}
	if targetClip == nil {
		return nil, fmt.Errorf("clip %q not found in project", cleanClip)
	}
	srcPath := strings.TrimSpace(targetClip.SourcePath)
	if srcPath == "" {
		return nil, fmt.Errorf("source video path missing for clip %s", cleanClip)
	}

	tools := clips.DetectMediaTools(a.lookPath)
	clipDur := targetClip.DurationSec
	if clipDur <= 0 && tools.FFprobe != "" {
		if meta, mErr := editor.ProbeClipMeta(capCtx, tools, srcPath); mErr == nil && meta.DurationSec > 0.1 {
			clipDur = meta.DurationSec
		}
	}

	cfg := a.settings.Get()
	ag, _ := a.agents.Find(cfg.ActiveAgentID)
	wst := a.GetWhisperStatus()
	projectDir := svc.ProjectDir(cleanProj)
	safeClip := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "..", "_").Replace(cleanClip)
	wavPath := filepath.Join(projectDir, "cache", "intel", safeClip+"_16k.wav")
	aiWorkDir := filepath.Join(projectDir, "cache", "ai_turns")
	capPath := filepath.Join(projectDir, "captions", safeClip+".json")

	var cachedSilences []clips.AudioPeak
	if cachedIntel, cErr := editor.LoadClipIntel(projectDir, cleanClip); cErr == nil {
		if k, kErr := editor.BuildCacheKey(srcPath); kErr == nil && editor.IsIntelCacheValid(cachedIntel, k) && len(cachedIntel.Silences) > 0 {
			for _, s := range cachedIntel.Silences {
				cachedSilences = append(cachedSilences, clips.AudioPeak{StartSec: s.StartSec, EndSec: s.EndSec, Label: "silence"})
			}
		}
	}

	taskID, taskCtx := a.tasks.Start(capCtx, tasks.KindAgent, "Generate Captions", "Preparing audio...", cleanProj, "editor", -1, true)
	go func() {
		<-taskCtx.Done()
		cancelCap()
	}()

	writeCaptionsFile := func(cleanLines []clips.CaptionLine) error {
		return a.writeEditorCaptionsFile(cleanProj, cleanClip, capPath, cleanLines)
	}
	commitSideEffects := func(cleanLines []clips.CaptionLine) {
		a.commitEditorCaptionSideEffects(svc, cleanProj, projectDir, cleanClip, clipDur, p, cleanLines)
	}

	failGen := func(gErr error, partial []clips.CaptionLine) ([]clips.CaptionLine, error) {
		if errors.Is(gErr, context.Canceled) || capCtx.Err() != nil {
			if len(partial) > 0 {
				commitSideEffects(partial)
			}
			detail := "Caption generation canceled."
			if len(partial) > 0 {
				detail = fmt.Sprintf("Canceled (kept %d caption lines).", len(partial))
			}
			a.tasks.Complete(taskID, detail)
			a.emitCaptionProgress(EditorCaptionProgressEvent{
				ProjectID: cleanProj,
				ClipID:    cleanClip,
				Action:    "generate",
				Phase:     "canceled",
				LineCount: len(partial),
				Lines:     partial,
				Detail:    detail,
			})
			return partial, context.Canceled
		}
		a.tasks.Fail(taskID, gErr)
		a.emitCaptionProgress(EditorCaptionProgressEvent{
			ProjectID: cleanProj,
			ClipID:    cleanClip,
			Action:    "generate",
			Phase:     "error",
			Detail:    "Caption generation failed: " + gErr.Error(),
			Error:     gErr.Error(),
		})
		return nil, gErr
	}

	var existingCaps []clips.CaptionLine
	var resumeFromSec float64
	if resume {
		if loaded, lErr := a.EditorLoadClipCaptions(cleanProj, cleanClip); lErr == nil && len(loaded) > 0 {
			lastEnd := loaded[len(loaded)-1].EndSec
			if lastEnd > 0 && (clipDur <= 0 || lastEnd < clipDur-2.0) {
				existingCaps = loaded
				resumeFromSec = lastEnd
			}
		}
	}

	startedAt := time.Now().UTC().Format(time.RFC3339)
	a.emitCaptionProgress(EditorCaptionProgressEvent{
		ProjectID: cleanProj,
		ClipID:    cleanClip,
		Action:    "generate",
		Phase:     "analyzing",
		Stage:     "stage1",
		Percent:   1,
		StartedAt: startedAt,
		Detail:    "Preparing audio...",
	})

	cleanMode := strings.ToLower(strings.TrimSpace(mode))
	if cleanMode == "" {
		cleanMode = "ai_only"
	}
	maxConc := 2
	if cleanMode == "ai_only" {
		maxConc = 0 // auto-size from runtime CPU/RAM capacity inside GenerateCaptionsForMediaFile
	}

	lines, meta, genErr := clips.GenerateCaptionsForMediaFile(capCtx, clips.MediaCaptionOptions{
		MediaPath:           srcPath,
		BaseDir:             a.baseDir,
		WAVPath:             wavPath,
		AIWorkDir:           aiWorkDir,
		BundleDir:           projectDir,
		ClipID:              cleanClip,
		Title:               targetClip.Label,
		DurationSec:         clipDur,
		Mode:                cleanMode,
		Language:            language,
		WhisperStatus:       wst,
		Runner:              a.agentRunner,
		Agent:               ag,
		Model:               cfg.AgentModels[ag.ID],
		Effort:              cfg.AgentEffort,
		IncludeVerification: false,
		MaxConcurrency:      maxConc,
		CachedSilences:      cachedSilences,
		ResumeFromSec:       resumeFromSec,
		ExistingLines:       existingCaps,
		LookPath:            a.lookPath,
		LockWAV:             func() func() { return a.lockClipWAV(cleanProj, cleanClip) },
		OnPercent: func(pct float64, stage, phase, detail string, step, total int) {
			if phase == "" {
				phase = "analyzing"
			}
			a.tasks.UpdateProgress(taskID, int(math.Round(pct)), detail)
			a.emitCaptionProgress(EditorCaptionProgressEvent{
				ProjectID:  cleanProj,
				ClipID:     cleanClip,
				Action:     "generate",
				Phase:      phase,
				Stage:      stage,
				Percent:    pct,
				StartedAt:  startedAt,
				StepIndex:  step,
				TotalSteps: total,
				Detail:     detail,
			})
		},
		OnChunkReady: func(partialLines []clips.CaptionLine, doneChunks, totalChunks int) {
			if len(partialLines) == 0 || capCtx.Err() != nil {
				return
			}
			_ = writeCaptionsFile(partialLines)
			a.emitCaptionProgress(EditorCaptionProgressEvent{
				ProjectID:  cleanProj,
				ClipID:     cleanClip,
				Action:     "generate",
				Phase:      "planning",
				Stage:      "stage1",
				StartedAt:  startedAt,
				StepIndex:  doneChunks,
				TotalSteps: totalChunks,
				LineCount:  len(partialLines),
				Lines:      partialLines,
				Detail:     fmt.Sprintf("Chunk %d/%d ready (%d lines)...", doneChunks, totalChunks, len(partialLines)),
			})
		},
	})
	if genErr != nil {
		return failGen(genErr, meta.PartialLines)
	}

	sanitized := clips.SanitizeCaptionLines(lines)
	if err := writeCaptionsFile(sanitized); err != nil {
		return failGen(err, meta.PartialLines)
	}
	commitSideEffects(sanitized)

	a.tasks.Complete(taskID, fmt.Sprintf("Generated %d caption lines", len(sanitized)))
	a.emitCaptionProgress(EditorCaptionProgressEvent{
		ProjectID:  cleanProj,
		ClipID:     cleanClip,
		Action:     "generate",
		Phase:      "done",
		Stage:      "done",
		Percent:    100,
		StartedAt:  startedAt,
		StepIndex:  meta.ChunkCount,
		TotalSteps: meta.ChunkCount,
		LineCount:  len(sanitized),
		Lines:      sanitized,
		Detail:     fmt.Sprintf("Generated %d caption lines.", len(sanitized)),
	})
	return sanitized, nil
}

// EditorProgressEvent streams live AI Director execution steps into the AI Pulse box.
type EditorProgressEvent struct {
	ProjectID     string `json:"projectId"`
	TaskID        string `json:"taskId,omitempty"`
	StepType      string `json:"stepType"`
	ToolName      string `json:"toolName,omitempty"`
	Detail        string `json:"detail"`
	Understanding string `json:"understanding,omitempty"`
	Doing         string `json:"doing,omitempty"`
	Next          string `json:"next,omitempty"`
	StepIndex     int    `json:"stepIndex,omitempty"`
	TotalSteps    int    `json:"totalSteps,omitempty"`
	Phase         string `json:"phase,omitempty"`
	Timestamp     string `json:"timestamp"`
}

// EditorBGMSegment defines a single BGM act/range for multi-act long-form videos.
type EditorBGMSegment = editor.BGMSegment

// EditorBGMConfig persists the optional background music track(s) for an AI Editor project.
type EditorBGMConfig = editor.BGMConfig


// EditorGetBGM loads the project's background music configuration.
func (a *App) EditorGetBGM(projectID string) EditorBGMConfig {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return EditorBGMConfig{VolumeDB: -18, Enabled: false}
	}
	cfg := EditorBGMConfig{VolumeDB: -18, Enabled: false}
	if raw, rErr := os.ReadFile(svc.SidecarPath(projectID, "bgm.json")); rErr == nil {
		_ = json.Unmarshal(raw, &cfg)
	}
	return cfg
}

// EditorSaveBGM saves the project's background music configuration atomically,
// probes quiet-intro offset on new local MP3s, records BGM learnings, and re-syncs HyperFrames.
func (a *App) EditorSaveBGM(projectID string, cfg EditorBGMConfig) error {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return err
	}
	cleanID := strings.TrimSpace(projectID)
	prev := a.EditorGetBGM(cleanID)
	if cfg.Name == "" && strings.TrimSpace(cfg.Path) != "" {
		cfg.Name = filepath.Base(cfg.Path)
	}
	if cfg.Enabled && strings.TrimSpace(cfg.Path) != "" && cfg.StartOffsetSec == 0 {
		if !strings.EqualFold(strings.TrimSpace(prev.Path), strings.TrimSpace(cfg.Path)) {
			tools := clips.DetectMediaTools(a.lookPath)
			introOff, _ := editor.DetectBGMIntroOffset(a.baseCtx(), tools.FFmpeg, tools.FFprobe, cfg.Path)
			cfg.StartOffsetSec = introOff
		}
	}
	if err := svc.WriteSidecarJSON(cleanID, "bgm.json", cfg); err != nil {
		return err
	}
	if cfg.Enabled && strings.TrimSpace(cfg.Path) != "" {
		_, _ = editor.UpsertBGMHistory(svc.ProjectDir(cleanID), []editor.BGMHistoryItem{{
			Title:           cfg.Name,
			Artist:          cfg.Artist,
			Source:          cfg.Source,
			AssetPath:       cfg.Path,
			License:         cfg.License,
			AttributionText: cfg.AttributionText,
			VolumeDB:        cfg.VolumeDB,
		}})
	}
	if cfg.Enabled && strings.TrimSpace(cfg.Path) != "" && !strings.EqualFold(strings.TrimSpace(prev.Path), strings.TrimSpace(cfg.Path)) {
		if p, pErr := svc.LoadProject(cleanID); pErr == nil {
			_ = svc.AppendLearning(editor.LearningEntry{
				ProjectID: cleanID,
				Origin:    "self",
				Vibe:      p.Vibe,
				Kind:      "bgm",
				Asset:     cfg.Path,
				Action:    "approved",
			})
		}
	}
	if p, pErr := svc.LoadProject(cleanID); pErr == nil {
		if _, stErr := os.Stat(editor.HyperFramesDir(svc.ProjectDir(cleanID))); stErr == nil {
			_, _ = a.syncHyperFramesHybrid(svc, cleanID, svc.ProjectDir(cleanID), p)
		}
	}
	return nil
}

// EditorPickBGM opens the native file picker to choose a local background music file.
func (a *App) EditorPickBGM() (string, error) {
	if a.pickFiles == nil {
		return "", errors.New("file picker unavailable")
	}
	paths, err := a.pickFiles("Select Background Music Track (MP3, WAV, M4A, OGG)")
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return filepath.Clean(paths[0]), nil
}

// EditorSearchFreeBGM searches the cached Incompetech royalty-free BGM catalog.
func (a *App) EditorSearchFreeBGM(query, mood string) ([]editor.FreeArchiveTrack, error) {
	cacheDir := filepath.Join(a.baseDir, "cache")
	tracks, err := editor.LoadOrFetchIncompetechCatalog(a.baseCtx(), cacheDir, nil)
	if err != nil {
		return nil, err
	}
	return editor.SearchFreeArchiveBGM(tracks, query, mood, 30), nil
}

// EditorLoadBGMHistory returns deduplicated project BGM tracks with re-minted /proxy-audio/ URLs.
func (a *App) EditorLoadBGMHistory(projectID string) ([]editor.BGMHistoryItem, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return nil, err
	}
	cleanID := strings.TrimSpace(projectID)
	items, err := editor.LoadBGMHistory(svc.ProjectDir(cleanID))
	if err != nil {
		return nil, err
	}
	var proxyFn func(string) string
	if a.media != nil {
		proxyFn = a.media.ProxyAudioURL
	}
	rehydrateBGMHistoryItems(items, a.settings.Get().AssetsLocalDir, proxyFn)
	return items, nil
}

// EditorRemoveBGMHistoryItem removes one track from <projectDir>/bgm_history.json.
func (a *App) EditorRemoveBGMHistoryItem(projectID, id string) ([]editor.BGMHistoryItem, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return nil, err
	}
	cleanID := strings.TrimSpace(projectID)
	items, err := editor.RemoveBGMHistoryItem(svc.ProjectDir(cleanID), id)
	if err != nil {
		return nil, err
	}
	var proxyFn func(string) string
	if a.media != nil {
		proxyFn = a.media.ProxyAudioURL
	}
	rehydrateBGMHistoryItems(items, a.settings.Get().AssetsLocalDir, proxyFn)
	return items, nil
}

func rehydrateBGMHistoryItems(items []editor.BGMHistoryItem, assetsLocalDir string, proxyFn func(string) string) {
	for i := range items {
		it := &items[i]
		if it.AssetPath != "" {
			if st, err := os.Stat(it.AssetPath); err == nil && !st.IsDir() {
				it.Source = "local"
				it.PreviewURL = ""
				continue
			}
			it.AssetPath = ""
		}
		dl := strings.TrimSpace(it.DownloadURL)
		if dl != "" && editor.ValidateFreeArchiveURL(dl) == nil {
			if localPath := editor.DownloadedFreeArchivePath(assetsLocalDir, dl, it.Title); localPath != "" {
				if st, err := os.Stat(localPath); err == nil && !st.IsDir() && st.Size() > 1024 {
					it.Source = "local"
					it.AssetPath = localPath
					it.PreviewURL = ""
					continue
				}
			}
			if proxyFn != nil {
				it.Source = "incompetech"
				it.PreviewURL = proxyFn(dl)
			}
		}
	}
}

func isMusicIntent(msg string) bool {
	low := strings.ToLower(strings.TrimSpace(msg))
	for _, kw := range []string{"bgm", "music", "song", "track", "audio", "soundtrack", "beat", "lofi", "lo-fi"} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

// EditorLabelAssetVault batch-labels unlabeled Vault GIFs/memes/cutaways (that have vault_thumbs/*.jpg)
// using the active AI agent, persisting meaning, bestUsedWhen, tags, and peakOffsetSec.
func (a *App) EditorLabelAssetVault() (int, error) {
	cfg := a.settings.Get()
	assetsDir := strings.TrimSpace(cfg.AssetsLocalDir)
	if assetsDir == "" {
		return 0, errors.New("Assets local folder is not configured in Settings")
	}
	if a.agentRunner == nil {
		return 0, errors.New("AI runner is not configured — choose an agent in Settings")
	}
	ag, ok := a.agents.Find(cfg.ActiveAgentID)
	if !ok {
		return 0, fmt.Errorf("active agent %q not found in agents.json", cfg.ActiveAgentID)
	}
	cacheDir := filepath.Join(a.baseDir, "cache")
	tools := clips.DetectMediaTools(a.lookPath)
	all, err := editor.ScanAssetVault(a.baseCtx(), assetsDir, cacheDir, tools, false)
	if err != nil {
		return 0, err
	}
	var unlabeled []editor.VaultAsset
	for _, va := range all {
		if strings.TrimSpace(va.Meaning) != "" || strings.TrimSpace(va.ThumbPath) == "" {
			continue
		}
		if st, sErr := os.Stat(va.ThumbPath); sErr == nil && !st.IsDir() {
			unlabeled = append(unlabeled, va)
		}
	}
	if len(unlabeled) == 0 {
		return 0, nil
	}

	taskID, taskCtx := a.tasks.Start(a.baseCtx(), tasks.KindAgent, "Labeling Asset Vault", fmt.Sprintf("Labeling %d unlabeled assets...", len(unlabeled)), "", "editor", 0, true)
	thumbsDir := filepath.Join(cacheDir, "vault_thumbs")
	labeledCount := 0
	for start := 0; start < len(unlabeled); start += 10 {
		end := start + 10
		if end > len(unlabeled) {
			end = len(unlabeled)
		}
		batch := unlabeled[start:end]
		var pb strings.Builder
		pb.WriteString("Inspect these Vault contact-sheet thumbnails using your file-read tool and return ONLY valid JSON matching:\n")
		pb.WriteString(`{"vaultAnnotations":[{"relPath":"...","meaning":"...","bestUsedWhen":"...","tags":["..."],"peakOffsetSec":0.5,"recommendedDelivery":"overlay|cutaway|sfx"}]}` + "\n\nAssets:\n")
		for _, va := range batch {
			fmt.Fprintf(&pb, "- relPath=%q | kind=%s | dur=%.1fs | thumb=`%s`\n", va.RelPath, va.Kind, va.DurationSec, va.ThumbPath)
		}
		outPath := filepath.Join(cacheDir, fmt.Sprintf("vault_label_batch_%d.json", time.Now().UnixNano()))
		req := ai.RunRequest{
			Agent:      ag,
			Model:      cfg.AgentModels[ag.ID],
			Effort:     "low",
			BundleDir:  cacheDir,
			ExtraDirs:  []string{thumbsDir},
			OutputPath: outPath,
			Prompt:     pb.String(),
		}
		res, rErr := a.agentRunner.RunJSON(taskCtx, req)
		_ = os.Remove(outPath)
		if rErr != nil {
			a.tasks.Fail(taskID, rErr)
			return labeledCount, rErr
		}
		var parsed struct {
			VaultAnnotations []struct {
				RelPath             string   `json:"relPath"`
				Meaning             string   `json:"meaning"`
				BestUsedWhen        string   `json:"bestUsedWhen"`
				Tags                []string `json:"tags"`
				PeakOffsetSec       float64  `json:"peakOffsetSec"`
				RecommendedDelivery string   `json:"recommendedDelivery"`
			} `json:"vaultAnnotations"`
		}
		if json.Unmarshal(res.JSON, &parsed) == nil {
			for _, va := range parsed.VaultAnnotations {
				if strings.TrimSpace(va.RelPath) != "" && strings.TrimSpace(va.Meaning) != "" {
					if uErr := editor.UpsertVaultSemantics(cacheDir, va.RelPath, va.Meaning, va.BestUsedWhen, va.Tags, va.PeakOffsetSec, va.RecommendedDelivery); uErr == nil {
						labeledCount++
					}
				}
			}
		}
		pct := (end * 100) / len(unlabeled)
		a.tasks.UpdateProgress(taskID, pct, fmt.Sprintf("Labeled %d/%d assets...", labeledCount, len(unlabeled)))
	}
	a.tasks.Complete(taskID, fmt.Sprintf("Labeled %d Vault assets", labeledCount))
	return labeledCount, nil
}

// EditorDownloadFreeBGM validates trackURL, downloads the MP3 atomically into <AssetsLocalDir>/BGM/,
// saves attribution/license on bgm.json, and sets it as the active project BGM.
func (a *App) EditorDownloadFreeBGM(
	projectID, trackURL, title, artist, attributionText string,
	volumeDb float64,
) (string, error) {
	cfg := a.settings.Get()
	destPath, err := editor.DownloadFreeArchiveMP3(a.baseCtx(), nil, trackURL, cfg.AssetsLocalDir, title)
	if err != nil {
		return "", err
	}
	if volumeDb == 0 {
		volumeDb = -18
	}
	name := strings.TrimSpace(title)
	if name == "" {
		name = filepath.Base(destPath)
	}
	tools := clips.DetectMediaTools(a.lookPath)
	introOff, _ := editor.DetectBGMIntroOffset(a.baseCtx(), tools.FFmpeg, tools.FFprobe, destPath)
	if err := a.EditorSaveBGM(projectID, EditorBGMConfig{
		Path:            destPath,
		Name:            name,
		VolumeDB:        volumeDb,
		Enabled:         true,
		License:         "CC BY 4.0",
		AttributionText: strings.TrimSpace(attributionText),
		Artist:          strings.TrimSpace(artist),
		Source:          "incompetech",
		StartOffsetSec:  introOff,
	}); err != nil {
		return "", err
	}
	// Refresh Vault index asynchronously so future turns see the downloaded track as local [bgm].
	go func() {
		cacheDir := filepath.Join(a.baseDir, "cache")
		tools := clips.DetectMediaTools(a.lookPath)
		_, _ = editor.ScanAssetVault(a.baseCtx(), cfg.AssetsLocalDir, cacheDir, tools, false)
	}()
	return destPath, nil
}

// EditorPickNoteAttachment opens the native file picker to attach a GIF, image, audio, or video file to a note.
func (a *App) EditorPickNoteAttachment() (string, error) {
	if a.pickFiles == nil {
		return "", errors.New("file picker unavailable")
	}
	paths, err := a.pickFiles("Attach GIF, Image, Audio, or Video File to Note")
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return filepath.Clean(paths[0]), nil
}

// EditorDeleteNote removes one note by ID from notes.json (optionally recording a tombstone) and re-syncs HyperFrames if initialized.
func (a *App) EditorDeleteNote(projectID, noteID string, tombstone bool) ([]editor.Note, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return nil, err
	}
	cleanID := strings.TrimSpace(projectID)
	target := strings.TrimSpace(noteID)
	out, err := svc.DeleteNoteWithTombstone(cleanID, target, tombstone)
	if err != nil {
		return nil, err
	}
	a.resyncHyperFramesIfInitialized(svc, cleanID)
	return out, nil
}

// EditorUpdateNote updates an existing cue/note (clearing any asset tombstone if swapped/attached) and re-syncs HyperFrames if initialized.
func (a *App) EditorUpdateNote(projectID string, note editor.Note) ([]editor.Note, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return nil, err
	}
	cleanID := strings.TrimSpace(projectID)
	p, err := svc.LoadProject(cleanID)
	if err != nil {
		return nil, err
	}
	out, err := svc.UpdateNote(cleanID, note, projectTotalDurationSec(p))
	if err != nil {
		return nil, err
	}
	a.resyncHyperFramesIfInitialized(svc, cleanID)
	return out, nil
}

// EditorToggleNoteLock toggles Locked on a cue/note in notes.json.
func (a *App) EditorToggleNoteLock(projectID, noteID string, locked bool) ([]editor.Note, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return nil, err
	}
	return svc.ToggleNoteLock(strings.TrimSpace(projectID), strings.TrimSpace(noteID), locked)
}

// EditorGetAssetVault scans or returns the cached local Semantic Asset Vault for AI Editor.
func (a *App) EditorGetAssetVault(force bool) ([]editor.VaultAsset, error) {
	cfg := a.settings.Get()
	cacheDir := filepath.Join(a.baseDir, "cache")
	if !force {
		if items := editor.LoadAssetVault(cacheDir); len(items) > 0 {
			return items, nil
		}
	}
	tools := clips.DetectMediaTools(a.lookPath)
	return editor.ScanAssetVault(a.baseCtx(), cfg.AssetsLocalDir, cacheDir, tools, force)
}

func (a *App) resyncHyperFramesIfInitialized(svc *editor.Service, projectID string) {
	projectDir := svc.ProjectDir(projectID)
	if _, err := os.Stat(filepath.Join(editor.HyperFramesDir(projectDir), "index.html")); err != nil {
		return
	}
	if p, err := svc.LoadProject(projectID); err == nil {
		_, _ = a.syncHyperFramesHybrid(svc, projectID, projectDir, p)
	}
}

func projectTotalDurationSec(p editor.Project) float64 {
	total := 0.0
	for _, sc := range p.Scenes {
		for _, c := range sc.Clips {
			d := c.DurationSec
			if c.TrimEndSec > c.TrimStartSec && c.TrimEndSec > 0 {
				d = c.TrimEndSec - c.TrimStartSec
			}
			if d > 0 {
				total += d
			}
		}
	}
	return total
}

// EditorDirectorState persists last pulse telemetry and BGM recommendation outside internal/editor.
type EditorDirectorState struct {
	Understanding     string `json:"understanding,omitempty"`
	Doing             string `json:"doing,omitempty"`
	Next              string `json:"next,omitempty"`
	BGMRecommendation string `json:"bgmRecommendation,omitempty"`
}

// EditorVaultAnnotation allows agy to persist visual understanding of an unlabeled Vault meme/GIF.
type EditorVaultAnnotation struct {
	RelPath             string   `json:"relPath"`
	Meaning             string   `json:"meaning,omitempty"`
	BestUsedWhen        string   `json:"bestUsedWhen,omitempty"`
	Tags                []string `json:"tags,omitempty"`
	PeakOffsetSec       float64  `json:"peakOffsetSec,omitempty"`
	RecommendedDelivery string   `json:"recommendedDelivery,omitempty"`
}

// EditorDirectorResponse is the structured JSON contract returned by the AI Editor agent.
// EditorCaptionUpdate lets the AI Director apply kinetic effects, lower-band placement, text edits, or timing fixes.
type EditorCaptionUpdate struct {
	ClipID    string             `json:"clipId"`
	LineID    string             `json:"lineId"`
	Effect    string             `json:"effect,omitempty"`    // "standard" | "countdown" | "repeat_scatter" | "scream_escalate" | "slam" | "whisper"
	Placement string             `json:"placement,omitempty"` // "lower-center" | "lower-left" | "lower-right"
	Text      string             `json:"text,omitempty"`
	StartSec  *float64           `json:"startSec,omitempty"`
	EndSec    *float64           `json:"endSec,omitempty"`
	OffsetMs  *float64           `json:"offsetMs,omitempty"`
	Words     []clips.WordTiming `json:"words,omitempty"`
}

type EditorDirectorResponse struct {
	Understanding     string                  `json:"understanding,omitempty"`
	Doing             string                  `json:"doing,omitempty"`
	Next              string                  `json:"next,omitempty"`
	BGMRecommendation string                  `json:"bgmRecommendation,omitempty"`
	AssistantMessage  string                  `json:"assistantMessage"`
	BriefUpdate       string                  `json:"briefUpdate,omitempty"`
	VibeUpdate        string                  `json:"vibeUpdate,omitempty"`
	FormatUpdate      string                  `json:"formatUpdate,omitempty"`
	ReplaceComments   bool                    `json:"replaceComments,omitempty"`
	CaptionOffsetMs   *float64                `json:"captionOffsetMs,omitempty"`
	Notes             []editor.Note           `json:"notes,omitempty"`
	CaptionUpdates    []EditorCaptionUpdate   `json:"captionUpdates,omitempty"`
	BGMSuggestions    []EditorBGMSuggestion   `json:"bgmSuggestions,omitempty"`
	CueSuggestions    []EditorCueSuggestion   `json:"cueSuggestions,omitempty"`
	VaultAnnotations  []EditorVaultAnnotation `json:"vaultAnnotations,omitempty"`
	WorkflowSpec      json.RawMessage         `json:"workflowSpec,omitempty"`
	TargetVersion     int                     `json:"targetVersion,omitempty"`
	ShouldRender      bool                    `json:"shouldRender,omitempty"`
	Options           []EditorChatOption      `json:"options,omitempty"`
}




func loadEditorDirectorState(svc *editor.Service, projectID string) EditorDirectorState {
	var st EditorDirectorState
	_ = svc.ReadSidecarJSON(projectID, "director_state.json", &st)
	return st
}

func saveEditorDirectorState(svc *editor.Service, projectID string, st EditorDirectorState) {
	_ = svc.WriteSidecarJSON(projectID, "director_state.json", st)
}

// EditorBoundingBox describes an element's visual rectangle on the preview canvas.
type EditorBoundingBox struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// EditorSelectedElement describes the currently selected canvas/DOM element in HyperFrames Studio.
type EditorSelectedElement struct {
	ID          string             `json:"id,omitempty"`
	HfID        string             `json:"hfId,omitempty"`
	Selector    string             `json:"selector,omitempty"`
	TagName     string             `json:"tagName,omitempty"`
	Label       string             `json:"label,omitempty"`
	SourceFile  string             `json:"sourceFile,omitempty"`
	TextContent string             `json:"textContent,omitempty"`
	BoundingBox *EditorBoundingBox `json:"boundingBox,omitempty"`
}

// EditorLiveContext carries a snapshot of live HyperFrames Studio / preview player UI state for an AI turn.
type EditorLiveContext struct {
	PlayheadSec            float64                `json:"playheadSec,omitempty"`
	DurationSec            float64                `json:"durationSec,omitempty"`
	ActiveCompPath         string                 `json:"activeCompPath,omitempty"`
	SelectedTimelineClipID string                 `json:"selectedTimelineClipId,omitempty"`
	SelectedElement        *EditorSelectedElement `json:"selectedElement,omitempty"`
}

func hasEditorLiveContext(ctx *EditorLiveContext) bool {
	if ctx == nil {
		return false
	}
	return ctx.PlayheadSec > 0 ||
		ctx.DurationSec > 0 ||
		strings.TrimSpace(ctx.ActiveCompPath) != "" ||
		strings.TrimSpace(ctx.SelectedTimelineClipID) != "" ||
		ctx.SelectedElement != nil
}

func buildEditorDirectorPrompt(
	p editor.Project,
	directorCtx string,
	notes []editor.Note,
	chat []EditorChatMessage,
	skillPath string,
	projectDir string,
	outPath string,
	kino editor.KinocutStatus,
	targetVersion int,
	userMsg string,
	forceAction bool,
	liveCtx *EditorLiveContext,
) string {
	return buildEditorDirectorPromptWithVault(
		p, directorCtx, notes, chat, skillPath, projectDir, outPath, kino,
		targetVersion, userMsg, forceAction, liveCtx, editor.BlueprintState{}, nil,
	)
}

func buildEditorDirectorPromptWithVault(
	p editor.Project,
	directorCtx string,
	notes []editor.Note,
	chat []EditorChatMessage,
	skillPath string,
	projectDir string,
	outPath string,
	kino editor.KinocutStatus,
	targetVersion int,
	userMsg string,
	forceAction bool,
	liveCtx *EditorLiveContext,
	bpState editor.BlueprintState,
	vaultItems []editor.VaultAsset,
) string {
	return buildEditorDirectorPromptFull(
		p, directorCtx, notes, chat, skillPath, projectDir, outPath, kino,
		targetVersion, userMsg, forceAction, liveCtx, bpState, vaultItems, nil,
	)
}

func filterVaultItemsByScope(items []editor.VaultAsset, scope editor.EditScope) []editor.VaultAsset {
	out := make([]editor.VaultAsset, 0, len(items))
	for _, it := range items {
		k := strings.ToLower(strings.TrimSpace(it.Kind))
		switch k {
		case "bgm":
			if !scope.BGM {
				continue
			}
		case "sfx":
			if !scope.SFX {
				continue
			}
		default: // "gif", "meme", "cutaway", "video", "image"
			if !scope.Memes {
				continue
			}
		}
		out = append(out, it)
	}
	return out
}

func formatScopeSummaryLines(scope editor.EditScope) (enabled []string, disabled []string) {
	items := []struct {
		label string
		on    bool
	}{
		{"Cuts (Kinocut trims/jump-cuts)", scope.Cuts},
		{"Captions (CC styling & kinetic effects)", scope.Captions},
		{"Comments (Humor Dial editor comments)", scope.Comments},
		{"Memes / GIFs / Cutaways", scope.Memes},
		{"Zooms (camera punch-ins)", scope.Zooms},
		{"SFX (sound effects)", scope.SFX},
		{"BGM (background music)", scope.BGM},
	}
	for _, it := range items {
		if it.on {
			enabled = append(enabled, it.label)
		} else {
			disabled = append(disabled, it.label)
		}
	}
	return enabled, disabled
}

func buildEditorDirectorPromptFull(
	p editor.Project,
	directorCtx string,
	notes []editor.Note,
	chat []EditorChatMessage,
	skillPath string,
	projectDir string,
	outPath string,
	kino editor.KinocutStatus,
	targetVersion int,
	userMsg string,
	forceAction bool,
	liveCtx *EditorLiveContext,
	bpState editor.BlueprintState,
	vaultItems []editor.VaultAsset,
	archiveTracks []editor.FreeArchiveTrack,
) string {
	scope := p.EffectiveScope()
	var b strings.Builder
	b.WriteString("You are ShortFlow's AI Video Director & Editor.\n")
	if skillPath != "" {
		fmt.Fprintf(&b, "Follow the editing grammar & workflow guidelines in: %s\n", skillPath)
	}
	b.WriteString("\n### Critical Rules (Do NOT Loop!)\n")
	b.WriteString("- Read the conversation history carefully. NEVER repeat a question the user already answered.\n")
	b.WriteString("- NEVER execute `kino`, `kino.exe`, `kinocut`, `hyperframes`, or `ffmpeg` directly via shell/terminal commands, and NEVER manually copy files into `versions/sources/`. Always rely on ShortFlow's built-in render pipeline.\n")
	if scope.Cuts {
		b.WriteString("- You should bias strongly toward ACTION: inspect available clips/captions, design a concrete edit plan, place AI timeline markers in `notes` (respecting Active Edit Scope), and emit a Kinocut declarative workflow JSON in `workflowSpec`.\n")
		if forceAction {
			b.WriteString("- THE USER EXPLICITLY ASKED YOU TO START EDITING NOW. Do NOT ask more setup questions. Produce a concrete edit plan, enabled timeline notes, and `workflowSpec` (and set `shouldRender: true` if Kinocut is installed).\n")
		} else {
			b.WriteString("- Ask at most 1 concise clarifying question ONLY if critical info is genuinely missing; otherwise proceed immediately to planning/building.\n")
		}
	} else {
		b.WriteString("- Cuts are OFF in Edit Scope — keep the clip(s) UNCUT, ALWAYS return `\"workflowSpec\": null`, and focus ONLY on the ENABLED Edit Scope categories.\n")
		if forceAction {
			b.WriteString("- THE USER EXPLICITLY ASKED YOU TO START EDITING NOW. Do NOT ask more setup questions. Build the plan for ENABLED Edit Scope categories only (`\"workflowSpec\": null`, `shouldRender: true` to composite via HyperFrames).\n")
		} else {
			b.WriteString("- Ask at most 1 concise clarifying question ONLY if critical info is genuinely missing; otherwise proceed immediately.\n")
		}
	}
	fmt.Fprintf(&b, "- Project workspace dir: `%s`\n", projectDir)
	fmt.Fprintf(&b, "- HyperFrames Studio workspace (local-only): `%s`\n", editor.HyperFramesDir(projectDir))
	specPath := filepath.Join(projectDir, "versions", fmt.Sprintf("v%d.workflow.json", targetVersion))
	_, specErr := os.Stat(specPath)
	draftStatus := editor.InspectDraftStatus(projectDir, targetVersion)
	tools := clips.DetectMediaTools(nil)
	var rawDur, hfDur, firstCapStart, lastCapEnd float64
	if scope.Cuts && draftStatus.RawPath != "" && tools.FFprobe != "" {
		if m, mErr := editor.ProbeClipMeta(context.Background(), tools, draftStatus.RawPath); mErr == nil {
			rawDur = m.DurationSec
		}
	}
	if draftStatus.HFDraftPath != "" && tools.FFprobe != "" {
		if m, mErr := editor.ProbeClipMeta(context.Background(), tools, draftStatus.HFDraftPath); mErr == nil {
			hfDur = m.DurationSec
		}
	}
	hasCapRange := false
	hasSpeechStart := false
	firstSpeechStart := 0.0
	for _, sc := range p.Scenes {
		for _, c := range sc.Clips {
			if !hasSpeechStart {
				if ci, iErr := editor.LoadClipIntel(projectDir, c.ID); iErr == nil && ci != nil && len(ci.Silences) > 0 {
					silPeaks := make([]clips.AudioPeak, 0, len(ci.Silences))
					for _, sil := range ci.Silences {
						silPeaks = append(silPeaks, clips.AudioPeak{StartSec: sil.StartSec, EndSec: sil.EndSec})
					}
					totalD := ci.DurationSec
					if totalD <= 0 {
						totalD = c.DurationSec
					}
					if sws := clips.ComputeSpeechWindows(silPeaks, totalD); len(sws) > 0 {
						firstSpeechStart = sws[0].StartSec
						hasSpeechStart = true
					}
				}
			}
			capPath := filepath.Join(projectDir, "captions", c.ID+".json")
			if rawCap, rErr := os.ReadFile(capPath); rErr == nil {
				var lines []clips.CaptionLine
				if json.Unmarshal(rawCap, &lines) == nil {
					for _, ln := range lines {
						if !hasCapRange || ln.StartSec < firstCapStart {
							firstCapStart = ln.StartSec
						}
						if ln.EndSec > lastCapEnd {
							lastCapEnd = ln.EndSec
						}
						hasCapRange = true
					}
				}
			}
		}
	}
	fmt.Fprintf(&b, "\n### Artifact State (Ground Truth for `v%d`)\n", targetVersion)
	if !scope.Cuts {
		b.WriteString("- Cuts: DISABLED in Edit Scope (keep clips uncut; `workflowSpec` must be `null`).\n")
	} else {
		fmt.Fprintf(&b, "- Workflow Spec: `%s` (exists=%v)\n", specPath, specErr == nil)
		if draftStatus.RawPath != "" {
			fmt.Fprintf(&b, "- Kinocut Raw Prep: `%s` (exists=true, probedDur=%.2fs)\n", draftStatus.RawPath, rawDur)
		} else {
			fmt.Fprintf(&b, "- Kinocut Raw Prep (`cache/v%d_raw.mp4`): exists=false\n", targetVersion)
		}
	}
	if draftStatus.HFDraftPath != "" {
		fmt.Fprintf(&b, "- HyperFrames Composited Draft: `%s` (exists=true, probedDur=%.2fs, stale=%v)\n", draftStatus.HFDraftPath, hfDur, draftStatus.HFStale)
		if draftStatus.HFStale && draftStatus.Reason != "" {
			fmt.Fprintf(&b, "  - Stale reason: %s\n", draftStatus.Reason)
		}
	} else {
		fmt.Fprintf(&b, "- HyperFrames Composited Draft: exists=false (stale=%v)\n", draftStatus.HFStale)
	}
	if scope.Captions && hasCapRange {
		fmt.Fprintf(&b, "- Captions Range: `%.2fs` – `%.2fs`", firstCapStart, lastCapEnd)
		if hasSpeechStart && firstCapStart < firstSpeechStart-0.30 {
			fmt.Fprintf(&b, " (**WARNING:** captions start at `%.2fs` inside opening silence `[0.00-%.2fs]` — shift via `captionOffsetMs` or `captionUpdates[]`!)", firstCapStart, firstSpeechStart)
		}
		if scope.Cuts && rawDur > 0 && lastCapEnd > rawDur+0.25 {
			fmt.Fprintf(&b, " (**WARNING:** last caption ends at `%.2fs`, beyond raw prep duration `%.2fs`!)", lastCapEnd, rawDur)
		}
		b.WriteByte('\n')
	}
	fmt.Fprintf(&b, "- Kinocut CLI installed: %v", kino.Installed)
	if kino.Command != "" {
		fmt.Fprintf(&b, " (`%s`)", kino.Command)
	}
	b.WriteString("\n\n### 3-Layer Director Context (Wants -> Likes -> Might Like)\n")
	b.WriteString(directorCtx)

	b.WriteString("\n### Source Clips On Disk\n")
	clipCount := 0
	for _, sc := range p.Scenes {
		for _, c := range sc.Clips {
			clipCount++
			fmt.Fprintf(&b, "- Scene `%s` | Clip `%s` (%s) | origin=%s | dur=%.1fs | trim=%.1f-%.1fs | path=`%s`\n",
				sc.Title, c.ID, c.Label, c.SourceOrigin, c.DurationSec, c.TrimStartSec, c.TrimEndSec, c.SourcePath)
			capPath := filepath.Join(projectDir, "captions", c.ID+".json")
			hasCapFile := false
			if st, err := os.Stat(capPath); err == nil && st.Size() > 2 {
				hasCapFile = true
				fmt.Fprintf(&b, "  captions JSON: `%s`\n", capPath)
			}
			if intel, iErr := editor.LoadClipIntel(projectDir, c.ID); iErr == nil && intel != nil {
				b.WriteString(editor.FormatIntelDigest(c, intel, projectDir))
			} else if tr := strings.TrimSpace(c.Transcript); tr != "" {
				if len(tr) <= editor.InlineTranscriptLimit {
					fmt.Fprintf(&b, "  transcript: %s\n", tr)
				} else if hasCapFile {
					fmt.Fprintf(&b, "  transcript: (%d chars — read `%s` instead of inlining)\n", len(tr), capPath)
				} else {
					fmt.Fprintf(&b, "  transcript_preview: %s...\n", tr[:editor.InlineTranscriptLimit])
				}
			}
		}
	}
	if clipCount == 0 {
		b.WriteString("- (No clips added yet. You can still plan the structure or ask the user to add/import clips.)\n")
	}

	if len(notes) > 0 {
		var activeNoteLines []string
		hiddenCount := 0
		for _, n := range notes {
			if !scope.AllowsNote(n) {
				hiddenCount++
				continue
			}
			line := fmt.Sprintf("- @%.1fs [%s/%s]: %s", n.TimestampS, n.Author, n.Kind, n.Text)
			if strings.TrimSpace(n.AssetPath) != "" {
				line += fmt.Sprintf(" (attached file: `%s`)", n.AssetPath)
			}
			activeNoteLines = append(activeNoteLines, line)
		}
		if len(activeNoteLines) > 0 || hiddenCount > 0 {
			fmt.Fprintf(&b, "\n### Existing Timeline Notes (%d)\n", len(activeNoteLines))
			for _, ln := range activeNoteLines {
				b.WriteString(ln + "\n")
			}
			if hiddenCount > 0 {
				fmt.Fprintf(&b, "- (%d off-scope cues hidden by Edit Scope)\n", hiddenCount)
			}
		}
	}

	b.WriteString("\n### Background Music (BGM)\n")
	if !scope.BGM {
		b.WriteString("- BGM is OFF in Edit Scope — do NOT suggest music, and return `bgmSuggestions: []` and `bgmRecommendation: \"\"`.\n")
	} else if bgmPath := filepath.Join(projectDir, "bgm.json"); true {
		var bgm EditorBGMConfig
		if raw, err := os.ReadFile(bgmPath); err == nil && json.Unmarshal(raw, &bgm) == nil && bgm.Enabled && strings.TrimSpace(bgm.Path) != "" {
			fmt.Fprintf(&b, "- Active BGM: `%s` (volume %.1f dB, notes: %s)\n", bgm.Path, bgm.VolumeDB, strings.TrimSpace(bgm.Notes))
		} else {
			b.WriteString("- No BGM track selected yet. Recommend 1-2 copyright-free / context-matching BGM styles (genre, BPM, mood, and when to drop music to silence for punchlines) in `bgmRecommendation`.\n")
		}
	}

	if len(chat) > 0 {
		start := 0
		if len(chat) > 8 {
			start = len(chat) - 8
		}
		b.WriteString("\n### Recent Conversation\n")
		for _, m := range chat[start:] {
			text := strings.TrimSpace(m.Text)
			if len(text) > 400 {
				text = text[:400] + "..."
			}
			fmt.Fprintf(&b, "- %s: %s\n", strings.ToUpper(m.Role), text)
		}
	}

	if hasEditorLiveContext(liveCtx) {
		b.WriteString("\n### Live Studio Context\n")
		if liveCtx.PlayheadSec > 0 || liveCtx.DurationSec > 0 {
			if liveCtx.DurationSec > 0 {
				fmt.Fprintf(&b, "- Playhead: `%.2fs` / `%.2fs`\n", liveCtx.PlayheadSec, liveCtx.DurationSec)
			} else {
				fmt.Fprintf(&b, "- Playhead: `%.2fs`\n", liveCtx.PlayheadSec)
			}
		}
		if comp := strings.TrimSpace(liveCtx.ActiveCompPath); comp != "" {
			fmt.Fprintf(&b, "- Active Composition: `%s`\n", comp)
		}
		if clipID := strings.TrimSpace(liveCtx.SelectedTimelineClipID); clipID != "" {
			fmt.Fprintf(&b, "- Selected Timeline Clip: `%s`\n", clipID)
		}
		if el := liveCtx.SelectedElement; el != nil {
			b.WriteString("- Selected Element:\n")
			if v := strings.TrimSpace(el.Label); v != "" {
				fmt.Fprintf(&b, "  - label: %s\n", v)
			}
			if v := strings.TrimSpace(el.TagName); v != "" {
				fmt.Fprintf(&b, "  - tagName: `%s`\n", v)
			}
			if v := strings.TrimSpace(el.ID); v != "" {
				fmt.Fprintf(&b, "  - id: `%s`\n", v)
			}
			if v := strings.TrimSpace(el.HfID); v != "" {
				fmt.Fprintf(&b, "  - hfId: `%s`\n", v)
			}
			if v := strings.TrimSpace(el.Selector); v != "" {
				fmt.Fprintf(&b, "  - selector: `%s`\n", v)
			}
			if v := strings.TrimSpace(el.SourceFile); v != "" {
				fmt.Fprintf(&b, "  - sourceFile: `%s`\n", v)
			}
			if v := strings.TrimSpace(el.TextContent); v != "" {
				fmt.Fprintf(&b, "  - textContent: %q\n", v)
			}
			if bb := el.BoundingBox; bb != nil {
				fmt.Fprintf(&b, "  - boundingBox: {x: %.1f, y: %.1f, width: %.1f, height: %.1f}\n", bb.X, bb.Y, bb.Width, bb.Height)
			}
		}
	}

	var lockedLines []string
	hiddenLocked := 0
	for _, n := range notes {
		if !n.Locked {
			continue
		}
		if !scope.AllowsNote(n) {
			hiddenLocked++
			continue
		}
		lockedLines = append(lockedLines, fmt.Sprintf("- [%s] @%.2fs (dur=%.2fs, asset=%q): %s", n.Kind, n.TimestampS, n.DurationSec, n.AssetPath, n.Text))
	}
	if len(lockedLines) > 0 || hiddenLocked > 0 {
		b.WriteString("\n### Locked Timeline Cues (Strictly Preserve — Do NOT modify or remove)\n")
		for _, ln := range lockedLines {
			b.WriteString(ln + "\n")
		}
		if hiddenLocked > 0 {
			fmt.Fprintf(&b, "- (%d locked off-scope cues hidden by Edit Scope)\n", hiddenLocked)
		}
	}
	if len(bpState.ExcludedCues) > 0 || len(bpState.ExcludedAssets) > 0 {
		b.WriteString("\n### Removed / Excluded Assets (Do NOT re-add)\n")
		for _, id := range bpState.ExcludedCues {
			fmt.Fprintf(&b, "- excluded cue id: `%s`\n", id)
		}
		for _, ap := range bpState.ExcludedAssets {
			fmt.Fprintf(&b, "- excluded asset: `%s`\n", ap)
		}
	}
	filteredVault := filterVaultItemsByScope(vaultItems, scope)
	if len(filteredVault) > 0 {
		if digest := editor.FormatVaultDigest(filteredVault, 50); digest != "" {
			b.WriteString("\n### Available Meme / GIF / SFX / BGM Vault\n")
			b.WriteString(digest)
		}
	}
	if scope.BGM && len(archiveTracks) > 0 {
		if fDigest := editor.FormatFreeArchiveDigest(archiveTracks, p.Vibe, 25); fDigest != "" {
			b.WriteString("\n### Verified Free-Archive BGM Catalog (Incompetech CC BY 4.0 — Instant In-App Playback)\n")
			b.WriteString("Prefer local `[bgm]` Vault tracks first; otherwise pick from these verified Incompetech tracks (`source: \"incompetech\"`) or grep the full catalog index `incompetech_index.tsv` (`Title | Feel | BPM | DurationSec | Instruments`) in your attached cache dir:\n")
			b.WriteString(fDigest)
		}
	}

	if scope.Comments {
		fmt.Fprintf(&b, "\n### Humor Dial\n%s\n", humorLevelDirective(extractHumorLevelFromContext(directorCtx)))
	} else {
		b.WriteString("\n### Humor Dial\n- Comments are OFF in Edit Scope — do NOT emit `kind: \"comment\"` notes.\n")
	}

	enabledScope, disabledScope := formatScopeSummaryLines(scope)
	b.WriteString("\n### Active Edit Scope (Strict Session Boundaries)\n")
	if len(enabledScope) > 0 {
		fmt.Fprintf(&b, "- ENABLED: %s\n", strings.Join(enabledScope, ", "))
	} else {
		b.WriteString("- ENABLED: (none)\n")
	}
	if len(disabledScope) > 0 {
		fmt.Fprintf(&b, "- DISABLED: %s\n", strings.Join(disabledScope, ", "))
	} else {
		b.WriteString("- DISABLED: (none — Full Edit Mode)\n")
	}
	b.WriteString("- Respect DISABLED categories strictly: never emit notes, cues, `captionUpdates`, `bgmSuggestions`, or `workflowSpec` cuts for a disabled category. If the user explicitly asks in chat for a disabled feature (e.g., BGM while BGM is unchecked), politely remind them it is currently unchecked in Edit Scope (left pane) and ask them to enable it instead of emitting suggestions for it.\n")

	fmt.Fprintf(&b, "\n### Current User Message\n%s\n", userMsg)
	fmt.Fprintf(&b, `
### Required Output
Write ONLY valid JSON (matching the schema below) to: %s
Do NOT wrap the file contents in markdown fences.

{
  "understanding": "1 concise sentence summarizing what you know about the edit goal",
  "doing": "1 concise sentence summarizing what you just planned/built",
  "next": "1 concise sentence recommending the next concrete step",
  "bgmRecommendation": "optional 1-2 sentence license-safe BGM recommendation matching the video context and user music taste",
  "assistantMessage": "Clear, concise creator-facing explanation of the edit plan, provenance (Channel DNA vs. borrowed Reference), cuts, memes/SFX, or next action.",
  "briefUpdate": "optional updated project brief string if refined",
  "vibeUpdate": "optional vibe slug (e.g. gaming_fail, hype_clutch, chat_roast, storytime, tutorial)",
  "formatUpdate": "optional aspect ratio e.g. '9:16', '16:9', '4:3', '3:4', '1:1', or custom 'W:H'",
  "replaceComments": false,
  "captionOffsetMs": null,
  "captionUpdates": [
    {"clipId": "clip-id", "lineId": "line-001", "effect": "standard|countdown|repeat_scatter|scream_escalate|slam|whisper", "placement": "lower-center|lower-left|lower-right", "startSec": null, "endSec": null, "offsetMs": null}
  ],
  "notes": [
    {
      "timestampSec": 0.0,
      "durationSec": 2.0,
      "author": "ai",
      "kind": "gif|cutaway|meme|comment|zoom|sfx|cut|hook|overlay|caption|feedback",
      "label": "optional short Blueprint card title (never rendered on video)",
      "text": "On-screen viewer text (for kind:'comment', e.g. '(famous *last* words)' — NEVER an edit instruction)",
      "assetPath": "optional exact localPath from Vault (omit or leave empty if none fits)",
      "placement": "top-left|top-right|center-top|full",
      "scalePct": 100,
      "effect": "optional standard|slam|scream_escalate|whisper",
      "removeBg": false,
      "zoomScale": 1.18,
      "volume": 0.85,
      "muted": false,
      "reason": "1-line internal Director note / creative context",
      "suggestedQuery": "optional search query when assetPath is empty on a gif/meme/sfx cue"
    }
  ],
  "vaultAnnotations": [
    {"relPath": "Memes/example.gif", "meaning": "visual meaning", "bestUsedWhen": "when to use", "tags": ["reaction"], "peakOffsetSec": 0.5, "recommendedDelivery": "overlay|cutaway|sfx"}
  ],
  "bgmSuggestions": [
    {"id": "bgm-1", "title": "Only populate if BGM is NOT active yet or user explicitly asked for music; otherwise return []"}
  ],
  "cueSuggestions": [
    {"id": "cue-sug-1", "kind": "gif|meme|cutaway|sfx", "title": "Cue Title", "assetPath": "exact localPath from Vault if available", "timestampSec": 4.5, "durationSec": 2.0, "placement": "top-right", "reason": "why it fits", "suggestedQuery": "search query if no local file"}
  ],
  "workflowSpec": null,
  "targetVersion": %d,
  "shouldRender": false,
  "options": [
    {"id": "opt-1", "label": "Short action label", "value": "Exact prompt or command to send", "kind": "action", "recommended": true}
  ]
}
`, outPath, targetVersion)
	if scope.Cuts {
		fmt.Fprintf(&b, `
Kinocut 2.4.0 "workflowSpec" (schema_version:1, raw media prep ONLY — cuts/trims/reframe, NO burn_in captions and NO BGM; HyperFrames renders captions/GIFs/comments/zooms/SFX/BGM):
ShortFlow automatically stages the project's primary clip as "sources/v<N>_base.mp4" inside versions/ whenever referenced in workflowSpec.sources.*.path (NEVER copy files into versions/sources/ manually via shell):
{"schema_version":1,"name":"v1-draft","sources":{"base":{"path":"sources/v1_base.mp4"}},"outputs":{"final":{"path":"out/v1_draft.mp4"}},"steps":[{"id":"prep_cut","op":"trim","inputs":{"src":"@sources.base"},"params":{"start":1.0,"end":32.0},"output":"@outputs.final"}]}
HyperFrames syncs automatically in Go from your rendered draft (or raw clips), captions/<clipId>.json, and notes — never emit HTML/CSS.
`)
	} else {
		b.WriteString("\nCuts are DISABLED in Edit Scope: ALWAYS set `\"workflowSpec\": null` (HyperFrames syncs the raw uncut clips directly without Kinocut trims/cuts).\n")
	}
	return b.String()
}

// stageWorkflowSources auto-stages missing relative sources/*.mp4 files referenced by workflowSpec
// from matching project clips (or the primary clip for v<N>_base.mp4) inside versions/.
func stageWorkflowSources(projectDir string, p editor.Project, rawSpec []byte) {
	var spec struct {
		Sources map[string]struct {
			Path string `json:"path"`
		} `json:"sources"`
	}
	if json.Unmarshal(rawSpec, &spec) != nil || len(spec.Sources) == 0 {
		return
	}
	var allClips []editor.ClipItem
	for _, sc := range p.Scenes {
		for _, c := range sc.Clips {
			if strings.TrimSpace(c.SourcePath) != "" {
				allClips = append(allClips, c)
			}
		}
	}
	if len(allClips) == 0 {
		return
	}
	vDir := filepath.Join(projectDir, "versions")
	for _, entry := range spec.Sources {
		rel := strings.TrimSpace(entry.Path)
		if rel == "" || strings.Contains(rel, "..") || filepath.IsAbs(rel) {
			continue
		}
		dest := filepath.Join(vDir, filepath.FromSlash(rel))
		if st, err := os.Stat(dest); err == nil && !st.IsDir() && st.Size() > 0 {
			continue
		}
		baseLow := strings.ToLower(strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel)))
		srcClipPath := allClips[0].SourcePath
		for _, c := range allClips {
			if strings.EqualFold(c.ID, baseLow) || strings.Contains(baseLow, strings.ToLower(c.ID)) {
				srcClipPath = c.SourcePath
				break
			}
		}
		if st, err := os.Stat(srcClipPath); err == nil && !st.IsDir() && st.Size() > 0 {
			_ = os.MkdirAll(filepath.Dir(dest), 0o755)
			_ = editor.CopyFileAtomic(srcClipPath, dest)
		}
	}
}

// validateWorkflowSpecJSON guards against malformed LLM placeholder specs (such as literal "<key>")
// and (when versionsDir is provided) missing/unsafe source files before saving versions/v<N>.workflow.json.
func validateWorkflowSpecJSON(raw []byte, versionsDir ...string) error {
	var spec map[string]any
	if err := json.Unmarshal(raw, &spec); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	vDir := ""
	if len(versionsDir) > 0 {
		vDir = strings.TrimSpace(versionsDir[0])
	}
	for _, section := range []string{"sources", "outputs"} {
		v, ok := spec[section]
		if !ok {
			return fmt.Errorf("missing %q object", section)
		}
		m, ok := v.(map[string]any)
		if !ok || len(m) == 0 {
			return fmt.Errorf("%q must be a non-empty object", section)
		}
		for k, entry := range m {
			if strings.Contains(k, "<") || strings.Contains(k, ">") {
				return fmt.Errorf("%s.%s contains placeholder key", section, k)
			}
			obj, isObj := entry.(map[string]any)
			if !isObj {
				return fmt.Errorf("%s.%s must be an object with a path", section, k)
			}
			if section == "sources" && vDir != "" {
				pStr, _ := obj["path"].(string)
				pStr = strings.TrimSpace(pStr)
				if pStr == "" || strings.Contains(pStr, "..") || filepath.IsAbs(pStr) {
					return fmt.Errorf("sources.%s.path %q must be a safe relative path inside versions/", k, pStr)
				}
				full := filepath.Join(vDir, filepath.FromSlash(pStr))
				if st, sErr := os.Stat(full); sErr != nil || st.IsDir() {
					return fmt.Errorf("sources.%s.path %q does not exist inside versions/", k, pStr)
				}
			}
		}
	}
	stepsVal, ok := spec["steps"]
	if !ok {
		return fmt.Errorf("missing \"steps\" array")
	}
	steps, ok := stepsVal.([]any)
	if !ok || len(steps) == 0 {
		return fmt.Errorf("\"steps\" must be a non-empty array")
	}
	for i, s := range steps {
		sm, ok := s.(map[string]any)
		if !ok {
			return fmt.Errorf("steps[%d] must be an object", i)
		}
		for k := range sm {
			if strings.Contains(k, "<") || strings.Contains(k, ">") {
				return fmt.Errorf("steps[%d].%s contains placeholder key", i, k)
			}
		}
	}
	return nil
}

// EditorBriefTurnResult wraps the updated chat messages, project, notes, and optional rendered preview URL.
type EditorBriefTurnResult struct {
	Messages    []EditorChatMessage `json:"messages"`
	Project     editor.Project      `json:"project"`
	Notes       []editor.Note       `json:"notes,omitempty"`
	RenderedURL string              `json:"renderedUrl,omitempty"`
	TaskID      string              `json:"taskId,omitempty"`
	Pulse       EditorDirectorState `json:"pulse"`
}

// EditorCaptionProgressEvent streams decoupled live caption progress into the CC tab only.
type EditorCaptionProgressEvent struct {
	ProjectID  string              `json:"projectId"`
	ClipID     string              `json:"clipId"`
	Action     string              `json:"action"` // "generate" | "sync" | "polish_text" | "fix_unclear"
	Phase      string              `json:"phase"`  // "analyzing" | "planning" | "done" | "error" | "canceled"
	Stage      string              `json:"stage,omitempty"`
	Percent    float64             `json:"percent,omitempty"`
	StartedAt  string              `json:"startedAt,omitempty"`
	Detail     string              `json:"detail"`
	StepIndex  int                 `json:"stepIndex,omitempty"`
	TotalSteps int                 `json:"totalSteps,omitempty"`
	LineCount  int                 `json:"lineCount,omitempty"`
	Lines      []clips.CaptionLine `json:"lines,omitempty"`
	Error      string              `json:"error,omitempty"`
	Timestamp  string              `json:"timestamp"`
}

func (a *App) emitCaptionProgress(ev EditorCaptionProgressEvent) {
	if ev.Timestamp == "" {
		ev.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}
	a.emit("editor:caption-progress", ev)
}

func (a *App) emitEditorProgress(ev EditorProgressEvent) {
	if ev.Timestamp == "" {
		ev.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}
	a.emit("shortflow:editor-progress", ev)
}

func starterBriefPrompt(p editor.Project) EditorChatMessage {
	now := time.Now().UTC().Format(time.RFC3339)
	return EditorChatMessage{
		ID:        fmt.Sprintf("msg-init-%d", time.Now().UnixNano()),
		Role:      "assistant",
		Timestamp: now,
		Tag:       "brief_start",
		Text: fmt.Sprintf(
			"Ready to direct **%s** (%s). Pick a quick vibe or hit **Start Editing** anytime and I'll analyze your clips, build the edit plan + timeline markers, and generate the `v1` workflow.",
			p.Title,
			p.Format,
		),
		Options: []EditorChatOption{
			{ID: "act-start", Label: "Start Editing Now (Build v1)", Value: "Start editing the video now. Inspect my clips, build the edit plan, add AI timeline markers, and write versions/v1.workflow.json.", Kind: "start_edit", Recommended: true},
			{ID: "vibe-fail", Label: "Gaming Fail", Value: "gaming_fail", Kind: "vibe"},
			{ID: "vibe-roast", Label: "Chat Roast", Value: "chat_roast", Kind: "vibe"},
			{ID: "vibe-clutch", Label: "Hype Clutch", Value: "hype_clutch", Kind: "vibe"},
			{ID: "vibe-story", Label: "Storytime", Value: "storytime", Kind: "vibe"},
		},
	}
}

// EditorSendBriefTurn runs a stateless per-turn AI Director agent turn via a.agentRunner,
// streams live progress to AI Pulse, applies notes/brief/workflowSpec updates, and optionally renders the draft MP4.
func (a *App) EditorSendBriefTurn(projectID, userText, optionKind, optionValue string, liveCtx *EditorLiveContext) (EditorBriefTurnResult, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return EditorBriefTurnResult{}, err
	}
	cleanID := strings.TrimSpace(projectID)
	p, err := svc.LoadProject(cleanID)
	if err != nil {
		return EditorBriefTurnResult{}, err
	}
	msgs, err := a.EditorLoadChat(cleanID)
	if err != nil {
		return EditorBriefTurnResult{}, err
	}
	notes, _ := svc.LoadNotes(cleanID)
	state := loadEditorDirectorState(svc, cleanID)

	now := time.Now().UTC().Format(time.RFC3339)
	display := strings.TrimSpace(userText)
	if display == "" {
		display = strings.TrimSpace(optionValue)
	}
	if display == "" {
		return EditorBriefTurnResult{Messages: msgs, Project: p, Notes: notes, Pulse: state}, nil
	}

	// Apply immediate deterministic metadata changes when user clicks quick chips
	if optionKind == "vibe" && optionValue != "" {
		p.Vibe = optionValue
		_ = svc.SaveProject(p)
	} else if optionKind == "format" && editor.IsValidAspectRatio(optionValue) {
		p.Format = editor.FormatMode(editor.NormalizeAspectRatio(optionValue))
		_ = svc.SaveProject(p)
	}

	// Record user turn immediately
	msgs = append(msgs, EditorChatMessage{
		ID:        fmt.Sprintf("msg-u-%d", time.Now().UnixNano()),
		Role:      "user",
		Text:      display,
		Timestamp: now,
		Tag:       optionKind,
	})
	_ = svc.WriteSidecarJSON(cleanID, "chat.json", msgs)

	// Fast local-only action: Resolve 3-Layer Context without invoking agent
	if optionKind == "action" && optionValue == "resolve_context" {
		ctxText, ctxErr := svc.BuildDirectorContext(p, notes)
		replyText := ctxText
		if ctxErr != nil {
			replyText = "Could not resolve Director Context: " + ctxErr.Error()
		}
		msgs = append(msgs, EditorChatMessage{
			ID:        fmt.Sprintf("msg-a-%d", time.Now().UnixNano()+1),
			Role:      "assistant",
			Timestamp: now,
			Tag:       "context_resolved",
			Text:      replyText,
			Options: []EditorChatOption{
				{ID: "act-start", Label: "Start Editing Now (Build v1)", Value: "Start editing the video now using this resolved context.", Kind: "start_edit", Recommended: true},
			},
		})
		_ = svc.WriteSidecarJSON(cleanID, "chat.json", msgs)
		state.Doing = "Idle"
		state.Next = "Click Start Editing Now to let the AI build v1."
		saveEditorDirectorState(svc, cleanID, state)
		return EditorBriefTurnResult{Messages: msgs, Project: p, Notes: notes, Pulse: state}, nil
	}

	// Resolve active AI agent configured in Settings
	if a.agentRunner == nil {
		return EditorBriefTurnResult{Messages: msgs, Project: p, Notes: notes, Pulse: state}, errors.New("AI runner is not configured — choose an agent in Settings")
	}
	cfg := a.settings.Get()
	ag, ok := a.agents.Find(cfg.ActiveAgentID)
	if !ok {
		return EditorBriefTurnResult{Messages: msgs, Project: p, Notes: notes, Pulse: state}, fmt.Errorf("active agent %q not found in agents.json", cfg.ActiveAgentID)
	}

	targetVersion := p.ActiveVersion
	if targetVersion <= 0 {
		targetVersion = 1
	}
	lowMsg := strings.ToLower(display + " " + optionValue)
	forceAction := optionKind == "start_edit" ||
		strings.Contains(lowMsg, "start editing") ||
		strings.Contains(lowMsg, "build v") ||
		strings.Contains(lowMsg, "go ahead") ||
		strings.Contains(lowMsg, "just edit") ||
		strings.Contains(lowMsg, "render")

	directorCtx, _ := svc.BuildDirectorContext(p, notes)
	kino := editor.CheckKinocut(a.baseCtx())
	skillPath, _ := a.skill.EffectiveSkillPath("shortflow-ai-editor")
	projectDir := svc.ProjectDir(cleanID)
	workDir := filepath.Join(projectDir, "cache", "ai_turns")
	_ = os.MkdirAll(workDir, 0o755)
	outPath := filepath.Join(workDir, fmt.Sprintf("turn_%d.json", time.Now().UnixNano()))

	// Include clicked vibe/format intent clearly inside prompt
	effectiveUserMsg := display
	if optionKind == "vibe" {
		effectiveUserMsg = fmt.Sprintf("Set vibe to %s. Confirm briefly and propose the concrete edit plan or start building v%d right away (do NOT loop asking the vibe again).", optionValue, targetVersion)
	}

	bpState := editor.LoadBlueprintState(projectDir)
	vaultCacheDir := filepath.Join(a.baseDir, "cache")
	vaultItems := editor.LoadAssetVault(vaultCacheDir)
	if len(vaultItems) == 0 && strings.TrimSpace(cfg.AssetsLocalDir) != "" {
		tools := clips.DetectMediaTools(a.lookPath)
		vaultItems, _ = editor.ScanAssetVault(a.baseCtx(), cfg.AssetsLocalDir, vaultCacheDir, tools, false)
	}

	scope := p.EffectiveScope()
	localBGMCount := 0
	for _, it := range vaultItems {
		if it.Kind == "bgm" {
			localBGMCount++
		}
	}
	bgmCfg := a.EditorGetBGM(cleanID)
	var archiveTracks []editor.FreeArchiveTrack
	if scope.BGM && localBGMCount < 2 && (!bgmCfg.Enabled || isMusicIntent(effectiveUserMsg)) {
		archiveTracks, _ = editor.LoadOrFetchIncompetechCatalog(a.baseCtx(), vaultCacheDir, nil)
	}

	prompt := buildEditorDirectorPromptFull(
		p, directorCtx, notes, msgs, skillPath, projectDir, outPath, kino,
		targetVersion, effectiveUserMsg, forceAction, liveCtx, bpState, vaultItems, archiveTracks,
	)

	taskID, taskCtx := a.tasks.Start(a.baseCtx(), tasks.KindAgent, "AI Director", "Analyzing clips & style...", cleanID, "editor", -1, true)
	var stepCounter atomic.Int32
	a.emitEditorProgress(EditorProgressEvent{
		ProjectID: cleanID,
		TaskID:    taskID,
		StepType:  "start",
		Phase:     "analyzing",
		Detail:    fmt.Sprintf("Running %s for %s (v%d)...", ag.Name, p.Title, targetVersion),
		Doing:     fmt.Sprintf("Running %s...", ag.Name),
	})

	extraDirs := []string{
		editor.IntelDir(projectDir),
		filepath.Join(projectDir, "captions"),
		vaultCacheDir,
	}
	if strings.TrimSpace(cfg.AssetsLocalDir) != "" {
		extraDirs = append(extraDirs, cfg.AssetsLocalDir)
	}

	req := ai.RunRequest{
		Agent:          ag,
		Model:          cfg.AgentModels[ag.ID],
		Effort:         cfg.AgentEffort,
		ConversationID: "",
		BundleDir:      projectDir,
		SkillDir:       filepath.Dir(skillPath),
		ExtraDirs:      extraDirs,
		OutputPath:     outPath,
		ShortID:        cleanID,
		Prompt:         prompt,
		OnProgress: func(ev ai.ProgressEvent) {
			detail := strings.TrimSpace(ev.Detail)
			if detail == "" && ev.ToolName != "" {
				detail = "Using tool: " + ev.ToolName
			}
			if detail != "" {
				cur := int(stepCounter.Add(1))
				plannedTotal := 4
				if cur+1 > plannedTotal {
					plannedTotal = cur + 1
				}
				phase := "planning"
				if ev.ToolName != "" {
					phase = "analyzing"
				}
				a.tasks.UpdateProgress(taskID, -1, detail)
				a.emitEditorProgress(EditorProgressEvent{
					ProjectID:  cleanID,
					TaskID:     taskID,
					StepType:   ev.StepType,
					ToolName:   ev.ToolName,
					Phase:      phase,
					StepIndex:  cur,
					TotalSteps: plannedTotal,
					Detail:     detail,
					Doing:      detail,
				})
			}
		},
	}

	res, err := a.agentRunner.RunJSON(taskCtx, req)
	if err != nil {
		a.tasks.Fail(taskID, err)
		state.Doing = "Error"
		state.Next = "Check AI agent settings or try again."
		saveEditorDirectorState(svc, cleanID, state)
		a.emitEditorProgress(EditorProgressEvent{
			ProjectID: cleanID,
			TaskID:    taskID,
			StepType:  "error",
			Phase:     "error",
			Detail:    "AI Director run failed: " + err.Error(),
			Doing:     "Error",
		})
		msgs = append(msgs, EditorChatMessage{
			ID:        fmt.Sprintf("msg-err-%d", time.Now().UnixNano()),
			Role:      "assistant",
			Timestamp: time.Now().UTC().Format(time.RFC3339),
			Tag:       "error",
			Text:      "AI Director run failed: " + err.Error(),
		})
		_ = svc.WriteSidecarJSON(cleanID, "chat.json", msgs)
		return EditorBriefTurnResult{Messages: msgs, Project: p, Notes: notes, TaskID: taskID, Pulse: state}, err
	}

	var parsed EditorDirectorResponse
	if err := json.Unmarshal(res.JSON, &parsed); err != nil {
		// One silent automatic JSON-repair retry using only this turn's conversation ID (discarded afterward).
		repairConvID := res.ConversationID
		contextHint := ""
		if repairConvID == "" {
			contextHint = fmt.Sprintf("Project workspace: %q.\n", projectDir)
		}
		repairReq := req
		repairReq.ConversationID = repairConvID
		repairReq.Prompt = fmt.Sprintf(
			"Your previous AI Director response failed JSON parsing: %v.\n%s"+
				"Write ONLY a valid JSON object matching the EditorDirectorResponse schema directly to %q (no markdown fences).",
			err, contextHint, outPath,
		)
		repairReq.OnProgress = nil
		if repairRes, repairErr := a.agentRunner.RunJSON(taskCtx, repairReq); repairErr == nil {
			err = json.Unmarshal(repairRes.JSON, &parsed)
		}
		if err != nil {
			a.tasks.Fail(taskID, err)
			state.Doing = "Error"
			saveEditorDirectorState(svc, cleanID, state)
			a.emitEditorProgress(EditorProgressEvent{
				ProjectID: cleanID,
				TaskID:    taskID,
				StepType:  "error",
				Phase:     "error",
				Detail:    fmt.Sprintf("parse AI Director JSON: %v", err),
				Doing:     "Error",
			})
			return EditorBriefTurnResult{Messages: msgs, Project: p, Notes: notes, TaskID: taskID, Pulse: state}, fmt.Errorf("parse AI Director JSON: %w", err)
		}
	}

	if strings.TrimSpace(parsed.Understanding) != "" {
		state.Understanding = strings.TrimSpace(parsed.Understanding)
	}
	if strings.TrimSpace(parsed.Doing) != "" {
		state.Doing = strings.TrimSpace(parsed.Doing)
	} else {
		state.Doing = "Idle"
	}
	if strings.TrimSpace(parsed.Next) != "" {
		state.Next = strings.TrimSpace(parsed.Next)
	}
	if strings.TrimSpace(parsed.BGMRecommendation) != "" && scope.BGM {
		state.BGMRecommendation = strings.TrimSpace(parsed.BGMRecommendation)
	} else if !scope.BGM {
		state.BGMRecommendation = ""
	}

	if strings.TrimSpace(parsed.BriefUpdate) != "" {
		p.Brief = strings.TrimSpace(parsed.BriefUpdate)
	}
	if strings.TrimSpace(parsed.VibeUpdate) != "" {
		p.Vibe = strings.TrimSpace(parsed.VibeUpdate)
	}
	if editor.IsValidAspectRatio(parsed.FormatUpdate) {
		p.Format = editor.FormatMode(editor.NormalizeAspectRatio(parsed.FormatUpdate))
	}

	// Persist any semantic Vault annotations agy discovered from vault_thumbs/.
	for _, va := range parsed.VaultAnnotations {
		if strings.TrimSpace(va.RelPath) != "" {
			_ = editor.UpsertVaultSemantics(
				vaultCacheDir, va.RelPath, va.Meaning, va.BestUsedWhen,
				va.Tags, va.PeakOffsetSec, va.RecommendedDelivery,
			)
		}
	}

	// Enforce EditScope + locked cues, tombstones, unlocked comment replacement, and safe-zone/timing clamping before saving notes.json.
	if len(parsed.Notes) > 0 {
		scopedNotes := make([]editor.Note, 0, len(parsed.Notes))
		for _, n := range parsed.Notes {
			if scope.AllowsNote(n) {
				scopedNotes = append(scopedNotes, n)
			}
		}
		if len(scopedNotes) > 0 {
			replaceComments := parsed.ReplaceComments || shouldReplaceCommentsFromPrompt(effectiveUserMsg)
			mergedNotes, _ := editor.SanitizeAndMergeAICues(notes, scopedNotes, bpState, projectTotalDurationSec(p), replaceComments)
			if sErr := svc.SaveNotes(cleanID, mergedNotes); sErr == nil {
				notes = mergedNotes
			}
		}
	}

	// Apply any AI Director caption timing / kinetic effect updates to captions/<clipId>.json when captions are enabled.
	if scope.Captions && (len(parsed.CaptionUpdates) > 0 || (parsed.CaptionOffsetMs != nil && *parsed.CaptionOffsetMs != 0)) {
		applyDirectorCaptionUpdates(a, cleanID, p, parsed.CaptionUpdates, parsed.CaptionOffsetMs)
	}

	// Persist Kinocut workflowSpec ONLY if Cuts are enabled in EditScope
	ver := targetVersion
	if parsed.TargetVersion > 0 {
		ver = parsed.TargetVersion
	}
	renderedURL := ""
	trimmedSpec := strings.TrimSpace(string(parsed.WorkflowSpec))
	wroteSpec := false
	specValidationErr := ""
	if scope.Cuts && trimmedSpec != "" && trimmedSpec != "null" && trimmedSpec != "{}" {
		stageWorkflowSources(projectDir, p, []byte(trimmedSpec))
		versionsDir := filepath.Join(projectDir, "versions")
		if vErr := validateWorkflowSpecJSON([]byte(trimmedSpec), versionsDir); vErr != nil {
			specValidationErr = vErr.Error()
			a.emitEditorProgress(EditorProgressEvent{
				ProjectID: cleanID,
				TaskID:    taskID,
				StepType:  "spec_error",
				Detail:    fmt.Sprintf("Skipped invalid v%d workflowSpec: %s", ver, specValidationErr),
			})
		} else {
			specPath := filepath.Join(projectDir, "versions", fmt.Sprintf("v%d.workflow.json", ver))
			if err := os.MkdirAll(filepath.Dir(specPath), 0o755); err == nil {
				tmp := specPath + ".tmp"
				if os.WriteFile(tmp, []byte(trimmedSpec+"\n"), 0o644) == nil && os.Rename(tmp, specPath) == nil {
					wroteSpec = true
					p.ActiveVersion = ver
					rec := editor.VersionRecord{
						Version:     ver,
						SpecFile:    fmt.Sprintf("versions/v%d.workflow.json", ver),
						DraftMP4:    fmt.Sprintf("cache/v%d_draft.mp4", ver),
						ReceiptFile: fmt.Sprintf("cache/v%d_receipt.json", ver),
						Summary:     state.Doing,
						CreatedAt:   time.Now().UTC(),
					}
					replaced := false
					for i := range p.Versions {
						if p.Versions[i].Version == ver {
							p.Versions[i] = rec
							replaced = true
							break
						}
					}
					if !replaced {
						p.Versions = append(p.Versions, rec)
					}
					a.emitEditorProgress(EditorProgressEvent{
						ProjectID: cleanID,
						TaskID:    taskID,
						StepType:  "spec",
						Detail:    fmt.Sprintf("Saved %s", rec.SpecFile),
						Doing:     fmt.Sprintf("Saved v%d workflow spec", ver),
					})
				}
			}
		}
	}

	_ = svc.SaveProject(p)

	replyText := strings.TrimSpace(parsed.AssistantMessage)
	if replyText == "" {
		replyText = "Updated your project plan."
	}
	if specValidationErr != "" {
		replyText += fmt.Sprintf("\n\n*(Skipped saving `versions/v%d.workflow.json` because the generated workflow spec was invalid: %s)*", ver, specValidationErr)
	}

	// Render draft MP4 automatically if requested (even when workflowSpec was omitted/unchanged)
	specFilePath := filepath.Join(projectDir, "versions", fmt.Sprintf("v%d.workflow.json", ver))
	_, specFileErr := os.Stat(specFilePath)
	hasSpecOnDisk := scope.Cuts && specFileErr == nil
	hasClipsOrHF := false
	for _, sc := range p.Scenes {
		if len(sc.Clips) > 0 {
			hasClipsOrHF = true
			break
		}
	}
	if !hasClipsOrHF {
		if _, hfErr := os.Stat(filepath.Join(editor.HyperFramesDir(projectDir), "index.html")); hfErr == nil {
			hasClipsOrHF = true
		}
	}
	if parsed.ShouldRender && (wroteSpec || hasSpecOnDisk || hasClipsOrHF) {
		if hasSpecOnDisk && !kino.Installed {
			replyText += fmt.Sprintf("\n\n*(Saved `versions/v%d.workflow.json`. Install `uv` / `kinocut==%s` to render drafts inside ShortFlow.)*", ver, editor.KinocutVersion)
			doneIdx := int(stepCounter.Load())
			if doneIdx < 1 {
				doneIdx = 1
			}
			a.emitEditorProgress(EditorProgressEvent{
				ProjectID:  cleanID,
				TaskID:     taskID,
				StepType:   "complete",
				Phase:      "done",
				StepIndex:  doneIdx,
				TotalSteps: doneIdx,
				Detail:     "Plan updated (Kinocut unavailable).",
			})
		} else {
			cur := int(stepCounter.Load())
			a.emitEditorProgress(EditorProgressEvent{
				ProjectID:  cleanID,
				TaskID:     taskID,
				StepType:   "render",
				Phase:      "rendering",
				StepIndex:  cur + 1,
				TotalSteps: cur + 3,
				Detail:     fmt.Sprintf("Rendering v%d draft via Kinocut & HyperFrames...", ver),
				Doing:      fmt.Sprintf("Rendering v%d draft...", ver),
			})
			url, rErr := a.EditorRenderVersion(cleanID, ver, false)
			if rErr != nil {
				replyText += fmt.Sprintf("\n\n*(Render failed for `v%d`: %v)*", ver, rErr)
				a.emitEditorProgress(EditorProgressEvent{
					ProjectID: cleanID,
					TaskID:    taskID,
					StepType:  "render_error",
					Phase:     "error",
					Detail:    "Render failed: " + rErr.Error(),
				})
			} else {
				renderedURL = url
				replyText += fmt.Sprintf("\n\n**Draft `v%d` rendered** and loaded in the player.", ver)
				doneIdx := int(stepCounter.Load()) + 3
				a.emitEditorProgress(EditorProgressEvent{
					ProjectID:  cleanID,
					TaskID:     taskID,
					StepType:   "render_done",
					Phase:      "done",
					StepIndex:  doneIdx,
					TotalSteps: doneIdx,
					Detail:     fmt.Sprintf("Draft v%d rendered and ready!", ver),
				})
			}
		}
	} else {
		if len(parsed.Notes) > 0 {
			a.resyncHyperFramesIfInitialized(svc, cleanID)
		}
		doneIdx := int(stepCounter.Load())
		if doneIdx < 1 {
			doneIdx = 1
		}
		a.emitEditorProgress(EditorProgressEvent{
			ProjectID:  cleanID,
			TaskID:     taskID,
			StepType:   "complete",
			Phase:      "done",
			StepIndex:  doneIdx,
			TotalSteps: doneIdx,
			Detail:     "Plan updated.",
		})
	}
	// Always detect an updated rendered MP4 (e.g. if the agent rendered directly via Kinocut CLI/MCP during this turn).
	if renderedURL == "" {
		renderedURL = a.EditorGetDraftPreviewURL(cleanID, ver)
	}

	// Validate & enrich bgmSuggestions (local -> Incompetech verified archive -> manual YT Studio fallback) ONLY when BGM is in scope.
	var validBGMs []EditorBGMSuggestion
	if scope.BGM {
		if len(parsed.BGMSuggestions) > 0 && len(archiveTracks) == 0 {
			archiveTracks, _ = editor.LoadOrFetchIncompetechCatalog(a.baseCtx(), vaultCacheDir, nil)
		}
		var proxyFn func(string) string
		if a.media != nil {
			proxyFn = a.media.ProxyAudioURL
		}
		validBGMs = enrichBGMSuggestions(parsed.BGMSuggestions, archiveTracks, proxyFn)
		if !bgmCfg.Enabled || isMusicIntent(effectiveUserMsg) {
			if len(validBGMs) > 0 {
				histItems := make([]editor.BGMHistoryItem, 0, len(validBGMs))
				for _, bg := range validBGMs {
					histItems = append(histItems, editor.BGMHistoryItem{
						ID:              bg.ID,
						Title:           bg.Title,
						Artist:          bg.Artist,
						Source:          bg.Source,
						AssetPath:       bg.AssetPath,
						PreviewURL:      bg.PreviewURL,
						DownloadURL:     bg.DownloadURL,
						License:         bg.License,
						AttributionText: bg.AttributionText,
						DurationSec:     bg.DurationSec,
						Mood:            bg.Mood,
						Reason:          bg.Reason,
						VolumeDB:        bg.VolumeDB,
						SearchQuery:     bg.SearchQuery,
					})
				}
				_, _ = editor.UpsertBGMHistory(projectDir, histItems)
			}
		} else {
			// Suppress unrequested BGM spam on non-music turns when BGM is already active
			validBGMs = nil
		}
	}
	validCues := make([]EditorCueSuggestion, 0, len(parsed.CueSuggestions))
	for i, cs := range parsed.CueSuggestions {
		if !scope.AllowsNoteKind(cs.Kind) {
			continue
		}
		if strings.TrimSpace(cs.ID) == "" {
			cs.ID = fmt.Sprintf("csug-%d-%d", time.Now().UnixNano(), i)
		}
		ap := strings.TrimSpace(cs.AssetPath)
		if ap != "" {
			if st, sErr := os.Stat(ap); sErr != nil || st.IsDir() {
				cs.AssetPath = ""
			}
		}
		validCues = append(validCues, cs)
	}

	saveEditorDirectorState(svc, cleanID, state)
	msgs = append(msgs, EditorChatMessage{
		ID:             fmt.Sprintf("msg-a-%d", time.Now().UnixNano()+1),
		Role:           "assistant",
		Timestamp:      time.Now().UTC().Format(time.RFC3339),
		Tag:            "director_reply",
		Text:           replyText,
		Options:        parsed.Options,
		BGMSuggestions: validBGMs,
		CueSuggestions: validCues,
	})
	_ = svc.WriteSidecarJSON(cleanID, "chat.json", msgs)
	a.tasks.Complete(taskID, "AI Director updated project")
	return EditorBriefTurnResult{
		Messages:    msgs,
		Project:     p,
		Notes:       notes,
		RenderedURL: renderedURL,
		TaskID:      taskID,
		Pulse:       state,
	}, nil
}

// enrichBGMSuggestions validates local paths, matches Incompetech free-archive tracks for instant
// loopback streaming preview + attribution, and falls back to youtube_audio_library when unmatched.
func enrichBGMSuggestions(suggestions []EditorBGMSuggestion, catalog []editor.FreeArchiveTrack, proxyFn func(string) string) []EditorBGMSuggestion {
	out := make([]EditorBGMSuggestion, 0, len(suggestions))
	for i, bg := range suggestions {
		if strings.TrimSpace(bg.ID) == "" {
			bg.ID = fmt.Sprintf("bsug-%d-%d", time.Now().UnixNano(), i)
		}
		if bg.VolumeDB == 0 {
			bg.VolumeDB = -18
		}
		ap := strings.TrimSpace(bg.AssetPath)
		if ap != "" {
			if st, sErr := os.Stat(ap); sErr == nil && !st.IsDir() {
				bg.Source = "local"
				bg.AssetPath = ap
				out = append(out, bg)
				continue
			}
			bg.AssetPath = ""
		}
		if tr, ok := editor.MatchFreeArchiveTrack(catalog, bg.Title, bg.Artist); ok {
			bg.Source = "incompetech"
			bg.Title = tr.Title
			bg.Artist = tr.Artist
			bg.DownloadURL = tr.MP3URL
			bg.License = tr.License
			bg.AttributionText = tr.AttributionText
			bg.DurationSec = tr.DurationSec
			if proxyFn != nil {
				bg.PreviewURL = proxyFn(tr.MP3URL)
			}
		} else {
			bg.Source = "youtube_audio_library"
		}
		out = append(out, bg)
	}
	return out
}

func shouldReplaceCommentsFromPrompt(msg string) bool {
	low := strings.ToLower(strings.TrimSpace(msg))
	if !strings.Contains(low, "comment") && !strings.Contains(low, "roast") {
		return false
	}
	for _, verb := range []string{"change", "replace", "rewrite", "redo", "update", "swap", "regenerate", "new "} {
		if strings.Contains(low, verb) {
			return true
		}
	}
	return false
}

func applyDirectorCaptionUpdates(a *App, projectID string, p editor.Project, updates []EditorCaptionUpdate, captionOffsetMsOpt ...*float64) {
	var globalOffMs float64
	if len(captionOffsetMsOpt) > 0 && captionOffsetMsOpt[0] != nil {
		globalOffMs = *captionOffsetMsOpt[0]
	}
	if len(updates) == 0 && globalOffMs == 0 {
		return
	}
	defaultClipID := ""
	if len(p.Scenes) > 0 && len(p.Scenes[0].Clips) > 0 {
		defaultClipID = p.Scenes[0].Clips[0].ID
	}
	byClip := map[string][]EditorCaptionUpdate{}
	if globalOffMs != 0 {
		for _, sc := range p.Scenes {
			for _, c := range sc.Clips {
				if _, ok := byClip[c.ID]; !ok {
					byClip[c.ID] = nil
				}
			}
		}
	}
	for _, u := range updates {
		cid := strings.TrimSpace(u.ClipID)
		if cid == "" {
			cid = defaultClipID
		}
		if cid == "" || strings.TrimSpace(u.LineID) == "" {
			continue
		}
		byClip[cid] = append(byClip[cid], u)
	}
	for cid, list := range byClip {
		lines, err := a.EditorLoadClipCaptions(projectID, cid)
		if err != nil || len(lines) == 0 {
			continue
		}
		changed := false
		if globalOffMs != 0 {
			offSec := globalOffMs / 1000.0
			for i := range lines {
				origDur := math.Max(0.1, lines[i].EndSec-lines[i].StartSec)
				ns := math.Max(0, lines[i].StartSec+offSec)
				ne := ns + origDur
				lines[i].Words = clips.RescaleLineWords(lines[i], lines[i].StartSec, lines[i].EndSec, ns, ne)
				lines[i].StartSec = math.Round(ns*1000) / 1000
				lines[i].EndSec = math.Round(ne*1000) / 1000
			}
			changed = true
		}
		for _, u := range list {
			for i := range lines {
				if lines[i].ID != u.LineID {
					continue
				}
				oldS, oldE := lines[i].StartSec, lines[i].EndSec
				timingChanged := false
				if u.OffsetMs != nil && *u.OffsetMs != 0 {
					off := *u.OffsetMs / 1000.0
					dur := math.Max(0.1, lines[i].EndSec-lines[i].StartSec)
					lines[i].StartSec = math.Max(0, lines[i].StartSec+off)
					lines[i].EndSec = lines[i].StartSec + dur
					timingChanged = true
				}
				if u.StartSec != nil && *u.StartSec >= 0 {
					lines[i].StartSec = math.Round(*u.StartSec*1000) / 1000
					timingChanged = true
				}
				if u.EndSec != nil && *u.EndSec > lines[i].StartSec {
					lines[i].EndSec = math.Round(*u.EndSec*1000) / 1000
					timingChanged = true
				}
				if lines[i].EndSec <= lines[i].StartSec {
					lines[i].EndSec = lines[i].StartSec + 0.2
				}
				if len(u.Words) > 0 {
					lines[i].Words = u.Words
					changed = true
				} else if timingChanged {
					lines[i].Words = clips.RescaleLineWords(lines[i], oldS, oldE, lines[i].StartSec, lines[i].EndSec)
					changed = true
				}
				if strings.TrimSpace(u.Effect) != "" {
					lines[i].Effect = strings.TrimSpace(u.Effect)
					changed = true
				}
				if strings.TrimSpace(u.Placement) != "" {
					lines[i].Placement = strings.TrimSpace(u.Placement)
					changed = true
				}
				if strings.TrimSpace(u.Text) != "" && strings.TrimSpace(u.Text) != lines[i].Text {
					lines[i].Text = strings.TrimSpace(u.Text)
					lines[i].Words = clips.RemapWordTimingsToText(lines[i].Text, lines[i].StartSec, lines[i].EndSec, lines[i].Confidence, lines[i].Words)
					changed = true
				}
			}
		}
		if changed {
			_ = a.EditorSaveClipCaptions(projectID, cid, lines)
		}
	}
}

// EditorLoadChat loads persistent AI Director chat history for a project (seeding starter options if empty).
func (a *App) EditorLoadChat(projectID string) ([]EditorChatMessage, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return nil, err
	}
	cleanID := strings.TrimSpace(projectID)
	raw, err := os.ReadFile(svc.SidecarPath(cleanID, "chat.json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			p, pErr := svc.LoadProject(cleanID)
			if pErr != nil {
				return []EditorChatMessage{}, nil
			}
			seeded := []EditorChatMessage{starterBriefPrompt(p)}
			_ = svc.WriteSidecarJSON(cleanID, "chat.json", seeded)
			return seeded, nil
		}
		return nil, err
	}
	var msgs []EditorChatMessage
	if err := json.Unmarshal(raw, &msgs); err != nil {
		return nil, err
	}
	var proxyFn func(string) string
	if a.media != nil {
		proxyFn = a.media.ProxyAudioURL
	}
	rehydrateChatBGMSuggestions(msgs, a.settings.Get().AssetsLocalDir, proxyFn)
	if len(msgs) == 0 {
		if p, pErr := svc.LoadProject(cleanID); pErr == nil {
			msgs = []EditorChatMessage{starterBriefPrompt(p)}
			_ = svc.WriteSidecarJSON(cleanID, "chat.json", msgs)
		}
	}
	return msgs, nil
}

// rehydrateChatBGMSuggestions fixes ephemeral loopback /proxy-audio/ URLs after app restart
// with zero network calls, and auto-promotes tracks already downloaded into <AssetsLocalDir>/BGM/.
func rehydrateChatBGMSuggestions(msgs []EditorChatMessage, assetsLocalDir string, proxyFn func(string) string) {
	for mi := range msgs {
		for bi := range msgs[mi].BGMSuggestions {
			bg := &msgs[mi].BGMSuggestions[bi]
			if bg.AssetPath != "" {
				if st, err := os.Stat(bg.AssetPath); err == nil && !st.IsDir() {
					bg.Source = "local"
					bg.PreviewURL = ""
					continue
				}
				bg.AssetPath = ""
			}
			dl := strings.TrimSpace(bg.DownloadURL)
			if dl != "" && editor.ValidateFreeArchiveURL(dl) == nil {
				if localPath := editor.DownloadedFreeArchivePath(assetsLocalDir, dl, bg.Title); localPath != "" {
					if st, err := os.Stat(localPath); err == nil && !st.IsDir() && st.Size() > 1024 {
						bg.Source = "local"
						bg.AssetPath = localPath
						bg.PreviewURL = ""
						continue
					}
				}
				if proxyFn != nil {
					bg.Source = "incompetech"
					bg.PreviewURL = proxyFn(dl)
				}
			}
		}
	}
}

// EditorClearChat resets the project's Brief/Director chat and resume state back to the starter question.
func (a *App) EditorClearChat(projectID string) ([]EditorChatMessage, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return nil, err
	}
	cleanID := strings.TrimSpace(projectID)
	p, err := svc.LoadProject(cleanID)
	if err != nil {
		return nil, err
	}
	saveEditorDirectorState(svc, cleanID, EditorDirectorState{})
	seeded := []EditorChatMessage{starterBriefPrompt(p)}
	if err := svc.WriteSidecarJSON(cleanID, "chat.json", seeded); err != nil {
		return nil, err
	}
	return seeded, nil
}

// EditorLoadDirectorState returns the last persisted Pulse state for a project.
func (a *App) EditorLoadDirectorState(projectID string) EditorDirectorState {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return EditorDirectorState{}
	}
	return loadEditorDirectorState(svc, strings.TrimSpace(projectID))
}

// EditorExportProgressEvent streams live export progress to the frontend.
type EditorExportProgressEvent struct {
	ProjectID  string `json:"projectId"`
	Stage      string `json:"stage"`
	Percent    int    `json:"percent"`
	Line       string `json:"line,omitempty"`
	Status     string `json:"status"` // "running" | "done" | "error" | "canceled"
	OutputPath string `json:"outputPath,omitempty"`
	SRTPath    string `json:"srtPath,omitempty"`
	FileSize   int64  `json:"fileSize,omitempty"`
	Error      string `json:"error,omitempty"`
}

func computeExportDefaults(svc *editor.Service, cleanID string, version int) (*editor.ExportDefaults, error) {
	p, err := svc.LoadProject(cleanID)
	if err != nil {
		return nil, err
	}
	if version <= 0 {
		version = p.ActiveVersion
	}
	if version <= 0 {
		version = 1
	}
	projectDir := svc.ProjectDir(cleanID)
	clipCount := 0
	hasCaptions := false
	for _, sc := range p.Scenes {
		for _, c := range sc.Clips {
			clipCount++
			capPath := filepath.Join(projectDir, "captions", c.ID+".json")
			if st, sErr := os.Stat(capPath); sErr == nil && st.Size() > 2 {
				hasCaptions = true
			}
		}
	}
	if !hasCaptions && editor.FindWorkflowASSPath(projectDir, version) != "" {
		hasCaptions = true
	}

	specPath := filepath.Join(projectDir, "versions", fmt.Sprintf("v%d.workflow.json", version))
	hasSpec := false
	if st, sErr := os.Stat(specPath); sErr == nil && !st.IsDir() && st.Size() > 2 {
		hasSpec = true
	}

	draftPath := editor.ResolveDraftPath(projectDir, version)
	hasDraft := false
	var draftSize int64
	if draftPath != "" {
		if st, sErr := os.Stat(draftPath); sErr == nil && !st.IsDir() && st.Size() > 0 {
			hasDraft = true
			draftSize = st.Size()
		}
	}

	hfIndex := filepath.Join(editor.HyperFramesDir(projectDir), "index.html")
	hasHF := false
	if st, sErr := os.Stat(hfIndex); sErr == nil && !st.IsDir() && st.Size() > 0 {
		hasHF = true
	}

	canExport := clipCount > 0 || hasDraft || hasHF
	disabledReason := ""
	if !canExport {
		disabledReason = "Add a clip or build a draft before exporting"
	}

	return &editor.ExportDefaults{
		DefaultOutputPath: editor.DefaultExportPath(projectDir, &p, version),
		HasDraft:          hasDraft,
		DraftPath:         draftPath,
		DraftSizeBytes:    draftSize,
		HasWorkflowSpec:   hasSpec,
		HasHFWorkspace:    hasHF,
		HasCaptions:       hasCaptions,
		CanExport:         canExport,
		DisabledReason:    disabledReason,
		Aspect:            editor.NormalizeAspectRatio(string(p.Format)),
		ClipCount:         clipCount,
	}, nil
}

// EditorGetExportDefaults returns export readiness, default path, and caption/draft status for projectID.
func (a *App) EditorGetExportDefaults(projectID string, version int) (*editor.ExportDefaults, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return nil, err
	}
	return computeExportDefaults(svc, strings.TrimSpace(projectID), version)
}

// EditorPickExportPath opens a native Save As dialog for choosing the exported MP4 destination.
func (a *App) EditorPickExportPath(projectID, currentPath string) (string, error) {
	if a.saveFile == nil {
		return "", errors.New("save dialog unavailable")
	}
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return "", err
	}
	cleanID := strings.TrimSpace(projectID)
	p, err := svc.LoadProject(cleanID)
	if err != nil {
		return "", err
	}
	defPath := strings.TrimSpace(currentPath)
	if defPath == "" {
		defPath = editor.DefaultExportPath(svc.ProjectDir(cleanID), &p, p.ActiveVersion)
	}
	defDir := filepath.Dir(defPath)
	_ = os.MkdirAll(defDir, 0o755)
	defName := filepath.Base(defPath)
	chosen, err := a.saveFile("Export Video MP4", defDir, defName, []runtime.FileFilter{
		{DisplayName: "MP4 Video (*.mp4)", Pattern: "*.mp4"},
	})
	if err != nil || strings.TrimSpace(chosen) == "" {
		return "", err
	}
	clean := filepath.Clean(chosen)
	if !strings.EqualFold(filepath.Ext(clean), ".mp4") {
		clean += ".mp4"
	}
	return clean, nil
}

// EditorCancelExport cancels an in-progress export for projectID.
func (a *App) EditorCancelExport(projectID string) error {
	cleanID := strings.TrimSpace(projectID)
	a.exportMu.Lock()
	cancel := a.exportCancels[cleanID]
	a.exportMu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

// EditorExportVideo renders or copies the project video to opts.OutputPath with optional .srt captions.
func (a *App) EditorExportVideo(projectID string, opts editor.ExportOptions) (*editor.ExportResult, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return nil, err
	}
	cleanID := strings.TrimSpace(projectID)
	p, err := svc.LoadProject(cleanID)
	if err != nil {
		return nil, err
	}
	ver := opts.Version
	if ver <= 0 {
		ver = p.ActiveVersion
	}
	if ver <= 0 {
		ver = 1
	}

	defs, err := computeExportDefaults(svc, cleanID, ver)
	if err != nil {
		return nil, err
	}
	if !defs.CanExport {
		return nil, errors.New(defs.DisabledReason)
	}

	// Guard against concurrent exports on the same project.
	a.exportMu.Lock()
	if a.exportCancels == nil {
		a.exportCancels = make(map[string]context.CancelFunc)
	}
	if _, busy := a.exportCancels[cleanID]; busy {
		a.exportMu.Unlock()
		return nil, errors.New("an export is already in progress for this project")
	}
	exportCtx, cancelExport := context.WithCancel(a.baseCtx())
	a.exportCancels[cleanID] = cancelExport
	a.exportMu.Unlock()

	defer func() {
		cancelExport()
		a.exportMu.Lock()
		delete(a.exportCancels, cleanID)
		a.exportMu.Unlock()
	}()

	projectDir := svc.ProjectDir(cleanID)
	outPath := strings.TrimSpace(opts.OutputPath)
	if outPath == "" {
		outPath = defs.DefaultOutputPath
	}
	outPath = filepath.Clean(outPath)
	if !strings.EqualFold(filepath.Ext(outPath), ".mp4") {
		outPath += ".mp4"
	}

	engine := opts.Engine
	if engine == "" {
		engine = editor.EngineHyperFrames
	}
	preset := opts.Preset
	if preset == "" {
		preset = editor.Preset1080p30
	}
	quality := opts.Quality
	if quality == "" {
		quality = editor.QualityBalanced
	}

	taskID, taskCtx := a.tasks.Start(exportCtx, tasks.KindAgent, "Exporting video", filepath.Base(outPath), cleanID, "editor", 5, true)
	go func() {
		<-taskCtx.Done()
		cancelExport()
	}()

	emitProg := func(stage string, pct int, line, status, srtPath string, size int64, errStr string) {
		a.tasks.UpdateProgress(taskID, pct, stage)
		a.emit("editor:export-progress", EditorExportProgressEvent{
			ProjectID:  cleanID,
			Stage:      stage,
			Percent:    pct,
			Line:       line,
			Status:     status,
			OutputPath: outPath,
			SRTPath:    srtPath,
			FileSize:   size,
			Error:      errStr,
		})
	}

	emitProg("Preparing export...", 10, "", "running", "", 0, "")

	width, height, fps := editor.ResolveExportDims(defs.Aspect, preset)

	var exportErr error
	switch engine {
	case editor.EngineDraftCopy:
		if !defs.HasDraft {
			exportErr = errors.New("no rendered draft MP4 found for this version — build draft first")
			break
		}
		if preset == editor.PresetSource {
			emitProg("Copying draft MP4...", 60, "", "running", "", 0, "")
			exportErr = editor.CopyFileAtomic(defs.DraftPath, outPath)
		} else {
			tools := clips.DetectMediaTools(a.lookPath)
			emitProg(fmt.Sprintf("Transcoding %dx%d @ %dfps...", width, height, fps), 40, "", "running", "", 0, "")
			exportErr = editor.TranscodeDraftFFmpeg(exportCtx, tools.FFmpeg, defs.DraftPath, outPath, width, height, fps, quality, func(line string) {
				emitProg("Encoding...", 65, line, "running", "", 0, "")
			})
		}
	case editor.EngineHyperFrames:
		emitProg("Syncing HyperFrames composition...", 20, "", "running", "", 0, "")
		if _, sErr := a.syncHyperFramesHybrid(svc, cleanID, projectDir, p); sErr != nil {
			exportErr = fmt.Errorf("sync HyperFrames before export: %w", sErr)
			break
		}
		emitProg(fmt.Sprintf("Rendering %dx%d @ %dfps...", width, height, fps), 40, "", "running", "", 0, "")
		exportErr = editor.RenderHyperFramesStreaming(exportCtx, projectDir, outPath, defs.Aspect, opts, func(line string) {
			emitProg("Rendering HyperFrames...", 70, line, "running", "", 0, "")
		})
	default:
		exportErr = fmt.Errorf("unsupported export engine: %s", engine)
	}

	if exportErr != nil {
		status := "error"
		if errors.Is(exportErr, context.Canceled) {
			status = "canceled"
		}
		a.tasks.Fail(taskID, exportErr)
		emitProg("Export failed", -1, "", status, "", 0, exportErr.Error())
		return nil, exportErr
	}

	var srtPath string
	var srtLines int
	if opts.ExportSRT {
		emitProg("Writing .srt captions...", 92, "", "running", "", 0, "")
		if srtText, cnt, sErr := editor.BuildProjectSRT(projectDir, &p, ver); sErr == nil && cnt > 0 && srtText != "" {
			candSRT := strings.TrimSuffix(outPath, filepath.Ext(outPath)) + ".srt"
			tmpSRT := candSRT + ".tmp"
			if os.WriteFile(tmpSRT, []byte(srtText), 0o644) == nil && os.Rename(tmpSRT, candSRT) == nil {
				srtPath = candSRT
				srtLines = cnt
			}
		}
	}

	var sizeBytes int64
	if info, stErr := os.Stat(outPath); stErr == nil {
		sizeBytes = info.Size()
	}

	a.tasks.Complete(taskID, "Exported "+filepath.Base(outPath))
	emitProg("Export complete", 100, "", "done", srtPath, sizeBytes, "")

	return &editor.ExportResult{
		OutputPath:    outPath,
		FileSizeBytes: sizeBytes,
		Width:         width,
		Height:        height,
		FPS:           fps,
		Preset:        preset,
		Quality:       quality,
		SRTPath:       srtPath,
		SRTLineCount:  srtLines,
		Engine:        engine,
	}, nil
}
