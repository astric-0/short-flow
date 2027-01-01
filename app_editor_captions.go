package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"short-flow/internal/clips"
	"short-flow/internal/editor"
	"short-flow/internal/tasks"
	"strings"
	"time"
)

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

// EditorGenerateClipCaptions generates speech-synced captions directly from any local AI Editor clip
// using the shared clips pipeline (vocal-tuned Whisper+VAD, optional Stage-2 Hinglish polish, and resume support).
func (a *App) EditorGenerateClipCaptions(projectID, clipID, mode, language string, resume bool) ([]clips.CaptionLine, error) {
	return a.generateClipCaptionsCore(projectID, clipID, mode, language, resume, true)
}

func (a *App) generateClipCaptionsCore(projectID, clipID, mode, language string, resume, emitFinalDone bool) ([]clips.CaptionLine, error) {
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
	if emitFinalDone {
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
	}
	return sanitized, nil
}

// EditorGenerateClipCaptionsEx runs caption generation and, when AI mode is active,
// runs the unified audio+moment visual pass for expressive hotspots and/or editor comments.
func (a *App) EditorGenerateClipCaptionsEx(
	projectID, clipID, mode, language string,
	resume, expressive, generateComments bool,
) ([]clips.CaptionLine, error) {
	cleanMode := strings.ToLower(strings.TrimSpace(mode))
	if cleanMode != "whisper_only" && (expressive || generateComments) && a.agentRunner != nil {
		if svc, sErr := a.editorSvcForProject(projectID); sErr == nil {
			if p, pErr := svc.LoadProject(strings.TrimSpace(projectID)); pErr == nil {
				sc := p.EffectiveScope()
				expressive = expressive && sc.Captions
				generateComments = generateComments && sc.Comments
			}
		}
	}
	willRunStage2 := cleanMode != "whisper_only" && (expressive || generateComments) && a.agentRunner != nil
	lines, err := a.generateClipCaptionsCore(projectID, clipID, mode, language, resume, !willRunStage2)
	if err != nil {
		return lines, err
	}
	if !willRunStage2 {
		return lines, nil
	}
	return a.runEditorExpressiveAndComments(projectID, clipID, lines, expressive, generateComments, "generate")
}

// EditorGenerateCommentsForClip generates contextual AI Editor's Comments independently
// from existing captions + audio WAV + low-res peak moments.
func (a *App) EditorGenerateCommentsForClip(projectID, clipID string) ([]editor.Note, error) {
	cleanProj := strings.TrimSpace(projectID)
	cleanClip := strings.TrimSpace(clipID)
	if cleanProj == "" || cleanClip == "" {
		return nil, errors.New("projectID and clipID are required")
	}
	if a.agentRunner == nil {
		return nil, errors.New("AI runner is not configured")
	}
	svc, err := a.editorSvcForProject(cleanProj)
	if err != nil {
		return nil, err
	}
	p, err := svc.LoadProject(cleanProj)
	if err != nil {
		return nil, err
	}
	if !p.EffectiveScope().Comments {
		return nil, errors.New("Comments are disabled in Edit Scope — enable Comments in the left panel first")
	}
	lines, err := a.EditorLoadClipCaptions(cleanProj, cleanClip)
	if err != nil || len(lines) == 0 {
		return nil, errors.New("generate captions first so comments have dialogue context")
	}
	if _, err := a.runEditorExpressiveAndComments(cleanProj, cleanClip, lines, false, true, "comments"); err != nil {
		return nil, err
	}
	return svc.LoadNotes(cleanProj)
}

// EditorRegenerateLineExpression pulls a low-res moment clip + audio slice around lineID
// and generates a fresh Spider-Verse-inspired expression for that single caption line.
func (a *App) EditorRegenerateLineExpression(projectID, clipID, lineID string) ([]clips.CaptionLine, error) {
	cleanProj := strings.TrimSpace(projectID)
	cleanClip := strings.TrimSpace(clipID)
	cleanLine := strings.TrimSpace(lineID)
	if cleanProj == "" || cleanClip == "" || cleanLine == "" {
		return nil, errors.New("projectID, clipID, and lineID are required")
	}
	if a.agentRunner == nil {
		return nil, errors.New("AI runner is not configured")
	}
	svc, err := a.editorSvcForProject(cleanProj)
	if err != nil {
		return nil, err
	}
	p, err := svc.LoadProject(cleanProj)
	if err != nil {
		return nil, err
	}
	if !p.EffectiveScope().Captions {
		return nil, errors.New("Captions are disabled in Edit Scope — enable Captions in the left panel first")
	}
	clip, ok := findClipInProject(p, cleanClip)
	if !ok {
		return nil, fmt.Errorf("clip %q not found", cleanClip)
	}
	lines, err := a.EditorLoadClipCaptions(cleanProj, cleanClip)
	if err != nil || len(lines) == 0 {
		return nil, errors.New("no captions found for clip")
	}

	capCtx, cancelCap, cleanupCap, err := a.registerCaptionRun(cleanProj, cleanClip)
	if err != nil {
		return nil, err
	}
	defer cleanupCap()

	cfg := a.settings.Get()
	ag, ok := a.agents.Find(cfg.ActiveAgentID)
	if !ok {
		return nil, fmt.Errorf("active agent %q not found", cfg.ActiveAgentID)
	}
	tools := clips.DetectMediaTools(a.lookPath)
	projectDir := svc.ProjectDir(cleanProj)

	taskID, taskCtx := a.tasks.Start(capCtx, tasks.KindAgent, "Re-express Caption", "Inspecting moment clip...", cleanProj, "editor", -1, true)
	go func() {
		<-taskCtx.Done()
		cancelCap()
	}()

	updated, err := editor.RunSingleLineExpressionPass(capCtx, editor.ExpressivePassOptions{
		Project:    p,
		ProjectDir: projectDir,
		Clip:       clip,
		Lines:      lines,
		FFmpegPath: tools.FFmpeg,
		RunJSON:    a.agentRunner.RunJSON,
		Agent:      ag,
		Model:      cfg.AgentModels[ag.ID],
		Effort:     cfg.AgentEffort,
	}, cleanLine)
	if err != nil {
		a.tasks.Fail(taskID, err)
		return nil, err
	}
	if err := a.EditorSaveClipCaptions(cleanProj, cleanClip, updated); err != nil {
		a.tasks.Fail(taskID, err)
		return nil, err
	}
	a.tasks.Complete(taskID, "Updated caption expression")
	return a.EditorLoadClipCaptions(cleanProj, cleanClip)
}

func (a *App) runEditorExpressiveAndComments(
	projectID, clipID string,
	lines []clips.CaptionLine,
	expressive, generateComments bool,
	actionName string,
) ([]clips.CaptionLine, error) {
	svc, err := a.editorSvcForProject(projectID)
	if err != nil {
		return lines, err
	}
	cleanProj := strings.TrimSpace(projectID)
	cleanClip := strings.TrimSpace(clipID)
	p, err := svc.LoadProject(cleanProj)
	if err != nil {
		return lines, err
	}
	clip, ok := findClipInProject(p, cleanClip)
	if !ok {
		return lines, nil
	}
	scope := p.EffectiveScope()
	if generateComments && !scope.Comments {
		generateComments = false
	}
	if expressive && !scope.Captions {
		expressive = false
	}
	if !expressive && !generateComments {
		return lines, nil
	}
	cfg := a.settings.Get()
	ag, ok := a.agents.Find(cfg.ActiveAgentID)
	if !ok {
		return lines, fmt.Errorf("active agent %q not found", cfg.ActiveAgentID)
	}

	capCtx, cancelCap, cleanupCap, err := a.registerCaptionRun(cleanProj, cleanClip)
	if err != nil {
		return lines, err
	}
	defer cleanupCap()

	projectDir := svc.ProjectDir(cleanProj)
	safeClip := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "..", "_").Replace(cleanClip)
	wavPath := filepath.Join(projectDir, "cache", "intel", safeClip+"_16k.wav")
	tools := clips.DetectMediaTools(a.lookPath)

	// Extract 16kHz WAV on demand if missing (F-05) so Expressive/Comments passes always have valid audio.
	if _, sErr := os.Stat(wavPath); sErr != nil {
		if tools.FFmpeg != "" && strings.TrimSpace(clip.SourcePath) != "" {
			dur := clip.DurationSec
			if dur <= 0 {
				dur = 600
			}
			if editor.ExtractAudioSliceWAV(capCtx, tools.FFmpeg, clip.SourcePath, 0, dur, wavPath) != nil {
				wavPath = ""
			}
		} else {
			wavPath = ""
		}
	}

	taskID, taskCtx := a.tasks.Start(capCtx, tasks.KindAgent, "Expressive Captions", "Analyzing vocal emotion & moment clips...", cleanProj, "editor", -1, true)
	go func() {
		<-taskCtx.Done()
		cancelCap()
	}()

	failStage2 := func(sErr error) ([]clips.CaptionLine, error) {
		if errors.Is(sErr, context.Canceled) || capCtx.Err() != nil {
			a.tasks.Complete(taskID, "Canceled")
			a.emitCaptionProgress(EditorCaptionProgressEvent{
				ProjectID: cleanProj,
				ClipID:    cleanClip,
				Action:    actionName,
				Phase:     "canceled",
				LineCount: len(lines),
				Lines:     lines,
				Detail:    "Canceled.",
			})
			return lines, context.Canceled
		}
		a.tasks.Fail(taskID, sErr)
		a.emitCaptionProgress(EditorCaptionProgressEvent{
			ProjectID: cleanProj,
			ClipID:    cleanClip,
			Action:    actionName,
			Phase:     "error",
			Detail:    sErr.Error(),
			Error:     sErr.Error(),
		})
		return lines, sErr
	}

	a.emitCaptionProgress(EditorCaptionProgressEvent{
		ProjectID: cleanProj,
		ClipID:    cleanClip,
		Action:    actionName,
		Phase:     "planning",
		Stage:     "stage2",
		Percent:   92,
		Detail:    "Inspecting moment clips for expression hotspots & comments...",
	})

	intel, _ := editor.LoadClipIntel(projectDir, cleanClip)
	momentsDir := filepath.Join(projectDir, "cache", "moments", safeClip)
	moments := editor.PreparePeakMoments(capCtx, tools.FFmpeg, clip.SourcePath, momentsDir, intel, 4)
	if capCtx.Err() != nil {
		return failStage2(capCtx.Err())
	}

	humor := 2
	if sp, sErr := svc.LoadStyleProfile("channel-dna"); sErr == nil && sp.Pacing.HumorLevel > 0 {
		humor = sp.Pacing.HumorLevel
	}

	updatedLines, newComments, runErr := editor.RunExpressiveCaptionAndCommentPass(capCtx, editor.ExpressivePassOptions{
		Project:             p,
		ProjectDir:          projectDir,
		Clip:                clip,
		Lines:               lines,
		WAVPath:             wavPath,
		Intel:               intel,
		Moments:             moments,
		FFmpegPath:          tools.FFmpeg,
		HumorLevel:          humor,
		GenerateExpressions: expressive,
		GenerateComments:    generateComments,
		RunJSON:             a.agentRunner.RunJSON,
		Agent:               ag,
		Model:               cfg.AgentModels[ag.ID],
		Effort:              cfg.AgentEffort,
	})
	if runErr != nil {
		return failStage2(runErr)
	}

	if expressive && len(updatedLines) > 0 {
		if err := a.EditorSaveClipCaptions(cleanProj, cleanClip, updatedLines); err == nil {
			lines = updatedLines
		}
	}
	if generateComments && len(newComments) > 0 {
		seqStart, trimStart, trimEnd, hasSpan := editor.ResolveClipTimelineSpan(p, cleanClip)
		spanEnd := seqStart + (trimEnd - trimStart)
		existingNotes, _ := svc.LoadNotes(cleanProj)
		var kept []editor.Note
		for _, n := range existingNotes {
			isUnlockedAIComment := n.Kind == "comment" && !n.Locked && n.Author != "user"
			sameClip := strings.EqualFold(n.ClipID, cleanClip) ||
				(n.ClipID == "" && hasSpan && n.TimestampS >= seqStart-0.05 && n.TimestampS <= spanEnd+0.05)
			if isUnlockedAIComment && sameClip {
				continue
			}
			kept = append(kept, n)
		}
		kept = append(kept, newComments...)
		_ = svc.SaveNotes(cleanProj, kept)
		a.emit("editor:notes-updated", map[string]any{"projectId": cleanProj, "count": len(kept)})
	}

	a.tasks.Complete(taskID, fmt.Sprintf("Done (%d lines, %d comments)", len(lines), len(newComments)))
	a.emitCaptionProgress(EditorCaptionProgressEvent{
		ProjectID: cleanProj,
		ClipID:    cleanClip,
		Action:    actionName,
		Phase:     "done",
		Stage:     "done",
		Percent:   100,
		LineCount: len(lines),
		Lines:     lines,
		Detail:    fmt.Sprintf("Captions & expressions ready (%d comments).", len(newComments)),
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	})
	return lines, nil
}

func findClipInProject(p editor.Project, clipID string) (editor.ClipItem, bool) {
	for _, sc := range p.Scenes {
		for _, c := range sc.Clips {
			if c.ID == clipID {
				return c, true
			}
		}
	}
	return editor.ClipItem{}, false
}
