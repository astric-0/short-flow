package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"short-flow/internal/clips"
	"short-flow/internal/editor"
	"short-flow/internal/tasks"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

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
	draftStatus := editor.InspectDraftStatus(projectDir, version)
	hasDraft := false
	var draftSize int64
	if draftStatus.DraftPath != "" {
		if st, sErr := os.Stat(draftStatus.DraftPath); sErr == nil && !st.IsDir() && st.Size() > 0 {
			hasDraft = true
			draftSize = st.Size()
		}
	}

	canExport := clipCount > 0 || hasDraft || draftStatus.DriftPath != ""
	disabledReason := ""
	if !canExport {
		disabledReason = "Add a clip or import a .drift project before exporting"
	}

	return &editor.ExportDefaults{
		DefaultOutputPath: editor.DefaultExportPath(projectDir, &p, version),
		HasDraft:          hasDraft,
		DraftPath:         draftStatus.DraftPath,
		DraftSizeBytes:    draftSize,
		HasDriftProject:   draftStatus.DriftPath != "",
		DriftPath:         draftStatus.DriftPath,
		EditedManually:    draftStatus.EditedManually,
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
	defs, err := computeExportDefaults(svc, strings.TrimSpace(projectID), version)
	if err != nil {
		return nil, err
	}
	if ds := a.EditorGetDriftStatus(); ds.Installed {
		defs.PreferredCodec = ds.PreferredCodec
	}
	return defs, nil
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
		engine = editor.EngineDrift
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
	case editor.EngineDrift:
		driftStatus := a.EditorGetDriftStatus()
		if !driftStatus.Installed {
			exportErr = errors.New(driftStatus.Detail)
			break
		}
		client, cErr := editor.StartDriftMCP(exportCtx, driftStatus.BinaryPath, projectDir)
		if cErr != nil {
			exportErr = cErr
			break
		}
		if _, iErr := client.Initialize(exportCtx); iErr != nil {
			client.Close()
			exportErr = iErr
			break
		}
		driftPath := editor.DriftVersionFile(projectDir, ver)
		st := editor.InspectDraftStatus(projectDir, ver)
		if st.DriftPath != "" && st.EditedManually {
			emitProg("Opening manually edited .drift timeline...", 22, "", "running", "", 0, "")
			exportErr = client.OpenProject(exportCtx, driftPath)
		} else {
			emitProg("Compiling .drift project...", 22, "", "running", "", 0, "")
			_, exportErr = a.buildDriftProjectFile(svc, cleanID, projectDir, p, ver, driftStatus, client)
		}
		if exportErr == nil {
			crf := 20
			switch quality {
			case editor.QualityFast:
				crf = 24
			case editor.QualityHigh:
				crf = 16
			}
			expFPS := fps
			expH := height
			if preset == editor.PresetSource {
				expFPS = 0
				expH = 0
			}
			emitProg(fmt.Sprintf("GPU rendering %dx%d @ %dfps (%s)...", width, height, fps, driftStatus.PreferredCodec), 35, "", "running", "", 0, "")
			exportErr = client.ExportMP4(exportCtx, outPath, driftStatus.PreferredCodec, "", crf, expFPS, expH, func(pct int, line string) {
				overall := 35 + int(float64(pct)*0.55)
				emitProg(fmt.Sprintf("GPU Encoding (%s) %d%%", driftStatus.PreferredCodec, pct), overall, line, "running", "", 0, "")
			})
		}
		client.Close()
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
