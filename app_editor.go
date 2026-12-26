package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/clips"
	"short-flow/internal/editor"
	"short-flow/internal/tasks"
	"sort"
	"strings"
	"time"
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

// EditorRenderHyperFrames renders the HyperFrames composition to cache/v<N>_draft.mp4 and returns its loopback preview URL.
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
	outPath := filepath.Join(projectDir, "cache", fmt.Sprintf("v%d_draft.mp4", version))
	outLog, runErr := editor.RenderHyperFrames(a.baseCtx(), projectDir, outPath)
	if runErr != nil {
		return "", fmt.Errorf("HyperFrames render failed: %v (%s)", runErr, strings.TrimSpace(outLog))
	}
	if a.media != nil {
		if info, statErr := os.Stat(outPath); statErr == nil {
			key := fmt.Sprintf("%s:v%d:hf:%d", cleanID, version, info.ModTime().UnixNano())
			return a.media.RegisterSafe("editor", key, outPath), nil
		}
	}
	return outPath, nil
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
					StartSec: ln.StartSec,
					EndSec:   ln.EndSec,
					Text:     ln.Text,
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
	return editor.SyncHyperFramesHybrid(projectDir, p, editor.HFSyncOptions{
		DraftPath:      editor.ResolveDraftPath(projectDir, ver),
		DraftVersion:   ver,
		AssPath:        editor.FindWorkflowASSPath(projectDir, ver),
		Notes:          notes,
		CaptionsByClip: captionsByClip,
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
	return svc.LoadProject(strings.TrimSpace(projectID))
}

// EditorSaveProject persists project changes atomically.
func (a *App) EditorSaveProject(p editor.Project) error {
	if strings.TrimSpace(p.ID) == "" {
		return errors.New("project id cannot be empty")
	}
	svc, err := a.editorSvcForProject(p.ID)
	if err != nil {
		return err
	}
	return svc.SaveProject(p)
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

// EditorAddNote appends a timestamped note sorted by timestamp and returns the updated list.
func (a *App) EditorAddNote(projectID string, n editor.Note) ([]editor.Note, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return nil, err
	}
	return svc.AddNote(strings.TrimSpace(projectID), n)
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
	projectDir := svc.ProjectDir(cleanID)
	versionsDir := filepath.Join(projectDir, "versions")
	specPath := filepath.Join(versionsDir, fmt.Sprintf("v%d.workflow.json", version))
	if _, statErr := os.Stat(specPath); statErr != nil {
		return "", fmt.Errorf("workflow spec not found at %s — click Edit first to generate v%d.workflow.json", specPath, version)
	}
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
		if msg := editor.ReadReceiptFailure(receiptAbs); msg != "" {
			return "", fmt.Errorf("kinocut render failed: %s", msg)
		}
		detail := strings.TrimSpace(outLog)
		if len(detail) > 600 {
			detail = detail[:600]
		}
		if detail != "" {
			return "", fmt.Errorf("kinocut render failed: %w — %s", err, detail)
		}
		return "", fmt.Errorf("kinocut render failed: %w", err)
	}
	bestPath := editor.ResolveDraftPath(projectDir, version)
	if bestPath == "" {
		return "", fmt.Errorf("render completed but no output MP4 was found under %s or cache/", filepath.Join(versionsDir, "out"))
	}
	// Best-effort zero-token forward sync so HyperFrames Studio immediately shows the rendered draft, .ass captions, and notes.
	if p, loadErr := svc.LoadProject(cleanID); loadErr == nil {
		p.ActiveVersion = version
		_, _ = a.syncHyperFramesHybrid(svc, cleanID, projectDir, p)
	}
	if a.media == nil {
		return "", errors.New("local loopback media server is not running")
	}
	info, err := os.Stat(bestPath)
	if err != nil {
		return "", err
	}
	key := fmt.Sprintf("%s:v%d:%s:%d", cleanID, version, filepath.Base(bestPath), info.ModTime().UnixNano())
	return a.media.RegisterSafe("editor", key, bestPath), nil
}

// EditorPickLocalClips opens the native multi-file dialog and returns ClipItem entries ready to append to a scene.
func (a *App) EditorPickLocalClips() ([]editor.ClipItem, error) {
	if a.pickFiles == nil {
		return nil, errors.New("file picker unavailable")
	}
	paths, err := a.pickFiles("Select Video Clips for AI Editor")
	if err != nil || len(paths) == 0 {
		return []editor.ClipItem{}, err
	}
	now := time.Now().UnixNano()
	out := make([]editor.ClipItem, 0, len(paths))
	for i, p := range paths {
		clean := filepath.Clean(p)
		base := strings.TrimSuffix(filepath.Base(clean), filepath.Ext(clean))
		out = append(out, editor.ClipItem{
			ID:            fmt.Sprintf("clip-%d-%d", now, i),
			SourcePath:    clean,
			SourceOrigin:  "local",
			Label:         base,
			FramingPreset: "split_facecam_top",
		})
	}
	return out, nil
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

// EditorChatMessage persists one interactive Brief / AI Director conversation message.
type EditorChatMessage struct {
	ID        string             `json:"id"`
	Role      string             `json:"role"` // "user" | "assistant" | "system"
	Text      string             `json:"text"`
	Options   []EditorChatOption `json:"options,omitempty"`
	Timestamp string             `json:"timestamp"`
	Tag       string             `json:"tag,omitempty"`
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

// EditorSaveClipCaptions persists imported Clips Studio captions beside the AI Editor project.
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
	dir := filepath.Join(svc.ProjectDir(cleanProj), "captions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	safeClip := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "..", "_").Replace(cleanClip)
	data, err := json.MarshalIndent(lines, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, safeClip+".json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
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
	Timestamp     string `json:"timestamp"`
}

// EditorBGMConfig persists the optional background music track for an AI Editor project.
type EditorBGMConfig struct {
	Path     string  `json:"path,omitempty"`
	Name     string  `json:"name,omitempty"`
	VolumeDB float64 `json:"volumeDb"`
	Enabled  bool    `json:"enabled"`
	Notes    string  `json:"notes,omitempty"`
}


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

// EditorSaveBGM saves the project's background music configuration atomically.
func (a *App) EditorSaveBGM(projectID string, cfg EditorBGMConfig) error {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return err
	}
	if cfg.Name == "" && strings.TrimSpace(cfg.Path) != "" {
		cfg.Name = filepath.Base(cfg.Path)
	}
	return svc.WriteSidecarJSON(projectID, "bgm.json", cfg)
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

// EditorDeleteNote removes one note by ID from notes.json and returns the updated list.
func (a *App) EditorDeleteNote(projectID, noteID string) ([]editor.Note, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return nil, err
	}
	cleanID := strings.TrimSpace(projectID)
	target := strings.TrimSpace(noteID)
	notes, err := svc.LoadNotes(cleanID)
	if err != nil {
		return nil, err
	}
	kept := make([]editor.Note, 0, len(notes))
	for _, n := range notes {
		if n.ID != target {
			kept = append(kept, n)
		}
	}
	path := filepath.Join(svc.ProjectDir(cleanID), "notes.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(kept, "", "  ")
	if err != nil {
		return nil, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return nil, err
	}
	return kept, nil
}

// EditorDirectorState persists last pulse telemetry and BGM recommendation outside internal/editor.
type EditorDirectorState struct {
	Understanding     string `json:"understanding,omitempty"`
	Doing             string `json:"doing,omitempty"`
	Next              string `json:"next,omitempty"`
	BGMRecommendation string `json:"bgmRecommendation,omitempty"`
}

// EditorDirectorResponse is the structured JSON contract returned by the AI Editor agent.
type EditorDirectorResponse struct {
	Understanding     string             `json:"understanding,omitempty"`
	Doing             string             `json:"doing,omitempty"`
	Next              string             `json:"next,omitempty"`
	BGMRecommendation string             `json:"bgmRecommendation,omitempty"`
	AssistantMessage  string             `json:"assistantMessage"`
	BriefUpdate      string             `json:"briefUpdate,omitempty"`
	VibeUpdate       string             `json:"vibeUpdate,omitempty"`
	FormatUpdate     string             `json:"formatUpdate,omitempty"`
	Notes            []editor.Note      `json:"notes,omitempty"`
	WorkflowSpec     json.RawMessage    `json:"workflowSpec,omitempty"`
	TargetVersion    int                `json:"targetVersion,omitempty"`
	ShouldRender     bool               `json:"shouldRender,omitempty"`
	Options          []EditorChatOption `json:"options,omitempty"`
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
	var b strings.Builder
	b.WriteString("You are ShortFlow's AI Video Director & Editor.\n")
	if skillPath != "" {
		fmt.Fprintf(&b, "Follow the editing grammar & workflow guidelines in: %s\n", skillPath)
	}
	b.WriteString("\n### Critical Rules (Do NOT Loop!)\n")
	b.WriteString("- Read the conversation history carefully. NEVER repeat a question the user already answered.\n")
	b.WriteString("- You should bias strongly toward ACTION: inspect available clips/captions, design a concrete edit plan, place AI timeline markers in `notes`, and emit a Kinocut declarative workflow JSON in `workflowSpec`.\n")
	if forceAction {
		b.WriteString("- THE USER EXPLICITLY ASKED YOU TO START EDITING NOW. Do NOT ask more setup questions. Produce a concrete edit plan, AI timeline notes, and `workflowSpec` (and set `shouldRender: true` if Kinocut is installed).\n")
	} else {
		b.WriteString("- Ask at most 1 concise clarifying question ONLY if critical info is genuinely missing; otherwise proceed immediately to planning/building.\n")
	}
	fmt.Fprintf(&b, "- Project workspace dir: `%s`\n", projectDir)
	fmt.Fprintf(&b, "- HyperFrames Studio workspace (local-only): `%s`\n", editor.HyperFramesDir(projectDir))
	specPath := filepath.Join(projectDir, "versions", fmt.Sprintf("v%d.workflow.json", targetVersion))
	draftPath := filepath.Join(projectDir, "cache", fmt.Sprintf("v%d_draft.mp4", targetVersion))
	_, specErr := os.Stat(specPath)
	_, draftErr := os.Stat(draftPath)
	fmt.Fprintf(&b, "- Target version: `v%d` (spec: `%s`, exists=%v)\n", targetVersion, specPath, specErr == nil)
	fmt.Fprintf(&b, "- Draft output target: `%s` (exists=%v)\n", draftPath, draftErr == nil)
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
			if strings.TrimSpace(c.Transcript) != "" {
				fmt.Fprintf(&b, "  transcript: %s\n", strings.TrimSpace(c.Transcript))
			}
			capPath := filepath.Join(projectDir, "captions", c.ID+".json")
			if st, err := os.Stat(capPath); err == nil && st.Size() > 2 {
				fmt.Fprintf(&b, "  captions JSON: `%s`\n", capPath)
			}
		}
	}
	if clipCount == 0 {
		b.WriteString("- (No clips added yet. You can still plan the structure or ask the user to add/import clips.)\n")
	}

	if len(notes) > 0 {
		fmt.Fprintf(&b, "\n### Existing Timeline Notes (%d)\n", len(notes))
		for _, n := range notes {
			fmt.Fprintf(&b, "- @%.1fs [%s/%s]: %s", n.TimestampS, n.Author, n.Kind, n.Text)
			if strings.TrimSpace(n.AssetPath) != "" {
				fmt.Fprintf(&b, " (attached file: `%s`)", n.AssetPath)
			}
			b.WriteString("\n")
		}
	}

	b.WriteString("\n### Background Music (BGM)\n")
	if bgmPath := filepath.Join(projectDir, "bgm.json"); true {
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
  "notes": [
    {"timestampSec": 0.0, "author": "ai", "kind": "cut|caption|meme|sfx|feedback", "text": "Concise change marker"}
  ],
  "workflowSpec": null,
  "targetVersion": %d,
  "shouldRender": false,
  "options": [
    {"id": "opt-1", "label": "Short action label", "value": "Exact prompt or command to send", "kind": "action", "recommended": true}
  ]
}

Kinocut 2.4.0 "workflowSpec" (schema_version:1, real keys — NEVER "<key>", relative paths inside versions/ — no "../"):
{"schema_version":1,"name":"v1-draft","sources":{"base":{"path":"sources/v1_base.mp4"},"captions":{"path":"sources/v1_captions.ass"}},"outputs":{"final":{"path":"out/v1_draft.mp4"}},"steps":[{"id":"burn_captions","op":"burn_in","inputs":{"srcs":["@sources.base","@sources.captions"]},"params":{},"output":"@outputs.final"}]}
HyperFrames syncs automatically in Go from your rendered draft, .ass/JSON captions, and notes — never emit HTML/CSS.
`, outPath, targetVersion)
	return b.String()
}

// validateWorkflowSpecJSON guards against malformed LLM placeholder specs (such as literal "<key>")
// before overwriting an existing versions/v<N>.workflow.json.
func validateWorkflowSpecJSON(raw []byte) error {
	var spec map[string]any
	if err := json.Unmarshal(raw, &spec); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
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
			if _, isObj := entry.(map[string]any); !isObj {
				return fmt.Errorf("%s.%s must be an object with a path", section, k)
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

	prompt := buildEditorDirectorPrompt(p, directorCtx, notes, msgs, skillPath, projectDir, outPath, kino, targetVersion, effectiveUserMsg, forceAction, liveCtx)

	taskID, taskCtx := a.tasks.Start(a.baseCtx(), tasks.KindAgent, "AI Editor directing...", "Analyzing clips & style...", cleanID, "editor", -1, true)
	a.emitEditorProgress(EditorProgressEvent{
		ProjectID: cleanID,
		TaskID:    taskID,
		StepType:  "start",
		Detail:    fmt.Sprintf("Running %s for %s (v%d)...", ag.Name, p.Title, targetVersion),
		Doing:     fmt.Sprintf("Running %s...", ag.Name),
	})

	req := ai.RunRequest{
		Agent:          ag,
		Model:          cfg.AgentModels[ag.ID],
		Effort:         cfg.AgentEffort,
		ConversationID: "",
		BundleDir:      projectDir,
		SkillDir:       filepath.Dir(skillPath),
		OutputPath:     outPath,
		ShortID:        cleanID,
		Prompt:         prompt,
		OnProgress: func(ev ai.ProgressEvent) {
			detail := strings.TrimSpace(ev.Detail)
			if detail == "" && ev.ToolName != "" {
				detail = "Using tool: " + ev.ToolName
			}
			if detail != "" {
				a.tasks.UpdateProgress(taskID, -1, detail)
				a.emitEditorProgress(EditorProgressEvent{
					ProjectID: cleanID,
					TaskID:    taskID,
					StepType:  ev.StepType,
					ToolName:  ev.ToolName,
					Detail:    detail,
					Doing:     detail,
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
	if strings.TrimSpace(parsed.BGMRecommendation) != "" {
		state.BGMRecommendation = strings.TrimSpace(parsed.BGMRecommendation)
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

	// Apply AI timeline change markers into notes.json (deduplicating identical existing notes)
	for _, n := range parsed.Notes {
		text := strings.TrimSpace(n.Text)
		if text == "" {
			continue
		}
		if n.Author == "" {
			n.Author = "ai"
		}
		if n.Kind == "" {
			n.Kind = "feedback"
		}
		dup := false
		for _, ex := range notes {
			if ex.Author == n.Author && ex.Kind == n.Kind && strings.TrimSpace(ex.Text) == text &&
				(ex.TimestampS-n.TimestampS) > -0.2 && (ex.TimestampS-n.TimestampS) < 0.2 {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		updatedNotes, nErr := svc.AddNote(cleanID, n)
		if nErr == nil {
			notes = updatedNotes
		}
	}

	// Persist Kinocut workflowSpec if provided
	ver := targetVersion
	if parsed.TargetVersion > 0 {
		ver = parsed.TargetVersion
	}
	renderedURL := ""
	trimmedSpec := strings.TrimSpace(string(parsed.WorkflowSpec))
	wroteSpec := false
	specValidationErr := ""
	if trimmedSpec != "" && trimmedSpec != "null" && trimmedSpec != "{}" {
		if vErr := validateWorkflowSpecJSON([]byte(trimmedSpec)); vErr != nil {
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

	// Render draft MP4 automatically if requested and workflow spec exists
	if wroteSpec && parsed.ShouldRender {
		if kino.Installed {
			a.emitEditorProgress(EditorProgressEvent{
				ProjectID: cleanID,
				TaskID:    taskID,
				StepType:  "render",
				Detail:    fmt.Sprintf("Rendering v%d draft via Kinocut...", ver),
				Doing:     fmt.Sprintf("Rendering v%d draft...", ver),
			})
			url, rErr := a.EditorRenderVersion(cleanID, ver, false)
			if rErr != nil {
				replyText += fmt.Sprintf("\n\n*(Saved `versions/v%d.workflow.json`, but Kinocut render failed: %v)*", ver, rErr)
				a.emitEditorProgress(EditorProgressEvent{
					ProjectID: cleanID,
					TaskID:    taskID,
					StepType:  "render_error",
					Detail:    "Kinocut render failed: " + rErr.Error(),
				})
			} else {
				renderedURL = url
				replyText += fmt.Sprintf("\n\n**Draft `v%d` rendered** and loaded in the player.", ver)
				a.emitEditorProgress(EditorProgressEvent{
					ProjectID: cleanID,
					TaskID:    taskID,
					StepType:  "render_done",
					Detail:    fmt.Sprintf("Draft v%d rendered and ready!", ver),
				})
			}
		} else {
			replyText += fmt.Sprintf("\n\n*(Saved `versions/v%d.workflow.json`. Install `uv` / `kinocut==%s` to render drafts inside ShortFlow.)*", ver, editor.KinocutVersion)
		}
	}
	// Always detect an updated rendered MP4 (e.g. if the agent rendered directly via Kinocut CLI/MCP during this turn).
	if renderedURL == "" {
		renderedURL = a.EditorGetDraftPreviewURL(cleanID, ver)
	}

	saveEditorDirectorState(svc, cleanID, state)
	msgs = append(msgs, EditorChatMessage{
		ID:        fmt.Sprintf("msg-a-%d", time.Now().UnixNano()+1),
		Role:      "assistant",
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Tag:       "director_reply",
		Text:      replyText,
		Options:   parsed.Options,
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
	if len(msgs) == 0 {
		if p, pErr := svc.LoadProject(cleanID); pErr == nil {
			msgs = []EditorChatMessage{starterBriefPrompt(p)}
			_ = svc.WriteSidecarJSON(cleanID, "chat.json", msgs)
		}
	}
	return msgs, nil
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
