package main

import (
	"context"
	"encoding/json"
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

// EditorSaveClipCaptions sanitizes edited caption lines (stripping meta-tags & rebuilding Words)
// and writes captions/<clipID>.json atomically.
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
