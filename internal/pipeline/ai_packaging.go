package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/cache"
	"short-flow/internal/drive"
	"short-flow/internal/store"
	"short-flow/internal/tasks"
	"short-flow/skills"
	"strings"
	"time"
)

// RunAgentOptions configures one packaging or refinement pass on a ToBeUploaded Short.
type RunAgentOptions struct {
	Effort           string
	ExtraContextDirs []string
	Brief            *AIBrief
	RegenerationNote string
	ForceFresh       bool
	OnActivity       func(ai.ProgressEvent)
}

type bundleContext struct {
	SchemaVersion        int                   `json:"schemaVersion"`
	ShortID              string                `json:"shortId"`
	DisplayName          string                `json:"displayName,omitempty"`
	Editor               string                `json:"editor"`
	VideoPath            string                `json:"videoPath"`
	OutputPath           string                `json:"outputPath"`
	ChannelProfilePath   string                `json:"channelProfilePath,omitempty"`
	LearningsPath        string                `json:"learningsPath,omitempty"`
	ExtraContextDirs     []string              `json:"extraContextDirs,omitempty"`
	Brief                *AIBrief              `json:"brief,omitempty"`
	Preset               *store.StylePreset    `json:"preset,omitempty"`
	FeedbackRounds       []FeedbackRound       `json:"feedbackRounds"`
	RegenerationFeedback []string              `json:"regenerationFeedback"`
	PreviousMeta         *ai.MetaData          `json:"previousMeta,omitempty"`
	RecentLearnings      []store.LearningEntry `json:"recentLearnings"`
}

// SaveShortBrief stores the per-Short creative brief in state.json (and Drive) prior to or between AI runs.
func (s *Service) SaveShortBrief(ctx context.Context, cli drive.Client, shortID string, brief AIBrief) (Snapshot, error) {
	norm := normalizeAIBrief(brief)
	snap := s.updateToBeUploadedState(shortID, func(st *ShortState) {
		b := norm
		st.AIBrief = &b
		st.UpdatedAt = s.now().UTC().Format(time.RFC3339)
	})
	st, err := s.getToBeUploadedShort(shortID)
	if err != nil {
		return Snapshot{}, err
	}
	if cli != nil && st.DriveFolderID != "" {
		if err := s.writeStateToDrive(ctx, cli, st.DriveFolderID, st); err != nil {
			return Snapshot{}, err
		}
	}
	return snap, nil
}

// PrepareAgentPrompt caches the promoted Short locally if needed, writes context.json, and builds a prompt.
func (s *Service) PrepareAgentPrompt(ctx context.Context, cli drive.Client, shortID, regenerationNote string, extraDirs []string) (AgentPromptInfo, error) {
	st, err := s.getToBeUploadedShort(shortID)
	if err != nil {
		return AgentPromptInfo{}, err
	}
	play, err := s.EnsureVideoPlayable(ctx, cli, "to_be_uploaded", shortID, st.LatestVersion)
	if err != nil {
		return AgentPromptInfo{}, err
	}
	ctxPayload, _, contextPath, outputPath, err := s.buildAndWriteBundleContext(st, play.LocalPath, regenerationNote, extraDirs)
	if err != nil {
		return AgentPromptInfo{}, err
	}
	profileText := ""
	if s.skillStore != nil {
		profileText, _ = s.skillStore.ReadChannelProfile()
	}
	bundleDir := filepath.Dir(play.LocalPath)
	prompt := buildPackagingPrompt(ctxPayload, profileText)
	cliHint := fmt.Sprintf(`agy --add-dir "%s" -p "Follow the short-flow skill on %s and write meta.json"`, bundleDir, contextPath)
	return AgentPromptInfo{
		ShortID:     st.ShortID,
		BundleDir:   bundleDir,
		VideoPath:   play.LocalPath,
		ContextPath: contextPath,
		OutputPath:  outputPath,
		Prompt:      prompt,
		CLIHint:     cliHint,
	}, nil
}

func (s *Service) buildAndWriteBundleContext(st ShortState, localVideoPath, regenerationNote string, extraDirs []string) (bundleContext, string, string, string, error) {
	bundleDir := filepath.Dir(localVideoPath)
	contextPath := filepath.Join(bundleDir, "context.json")
	outputPath := filepath.Join(bundleDir, "meta.json")
	regenHistory := collectRegenHistory(st.Meta, regenerationNote)

	var profilePath, learningsPath string
	var recentLearnings []store.LearningEntry
	var resolvedPreset *store.StylePreset
	if s.skillStore != nil {
		skillSt := s.skillStore.Status()
		profilePath = skillSt.ChannelProfilePath
		learningsPath = skillSt.LearningsPath
		recentLearnings, _ = s.skillStore.ReadRecentLearnings(15)
		if st.AIBrief != nil && strings.TrimSpace(st.AIBrief.PresetID) != "" {
			if p, ok := s.skillStore.FindStylePreset(st.AIBrief.PresetID); ok {
				cp := p
				resolvedPreset = &cp
			}
		}
	}
	if recentLearnings == nil {
		recentLearnings = []store.LearningEntry{}
	}

	ctxPayload := bundleContext{
		SchemaVersion:        1,
		ShortID:              st.ShortID,
		DisplayName:          st.DisplayName,
		Editor:               st.Editor,
		VideoPath:            localVideoPath,
		OutputPath:           outputPath,
		ChannelProfilePath:   profilePath,
		LearningsPath:        learningsPath,
		ExtraContextDirs:     extraDirs,
		Brief:                st.AIBrief,
		Preset:               resolvedPreset,
		FeedbackRounds:       st.FeedbackRounds,
		RegenerationFeedback: regenHistory,
		PreviousMeta:         st.Meta,
		RecentLearnings:      recentLearnings,
	}
	rawCtx, err := json.MarshalIndent(ctxPayload, "", "  ")
	if err != nil {
		return bundleContext{}, "", "", "", err
	}
	if err := store.WriteAtomic(contextPath, append(rawCtx, '\n')); err != nil {
		return bundleContext{}, "", "", "", err
	}
	return ctxPayload, bundleDir, contextPath, outputPath, nil
}

// RunAgentPackaging executes the configured local agent on a ToBeUploaded Short, validates meta.json, and syncs to Drive.
func (s *Service) RunAgentPackaging(
	ctx context.Context,
	cli drive.Client,
	ag store.AgentConfig,
	model, shortID string,
	opts RunAgentOptions,
) (Snapshot, error) {
	if cli == nil {
		return Snapshot{}, errors.New("Google Drive client is not connected")
	}
	s.mu.Lock()
	runner := s.agentRunner
	skillStore := s.skillStore
	s.mu.Unlock()
	if runner == nil {
		return Snapshot{}, errors.New("agent runner is not configured")
	}

	if opts.Brief != nil {
		if _, err := s.SaveShortBrief(ctx, cli, shortID, *opts.Brief); err != nil {
			return Snapshot{}, err
		}
	}
	prevState, err := s.getToBeUploadedShort(shortID)
	if err != nil {
		return Snapshot{}, err
	}
	play, err := s.EnsureVideoPlayable(ctx, cli, "to_be_uploaded", shortID, prevState.LatestVersion)
	if err != nil {
		return Snapshot{}, err
	}
	ctxPayload, bundleDir, contextPath, outputPath, err := s.buildAndWriteBundleContext(prevState, play.LocalPath, opts.RegenerationNote, opts.ExtraContextDirs)
	if err != nil {
		return Snapshot{}, err
	}

	skillDir := ""
	profileText := ""
	if skillStore != nil {
		skillDir = filepath.Dir(skillStore.Status().CoreSkillPath)
		profileText, _ = skillStore.ReadChannelProfile()
	}

	taskTitle := fmt.Sprintf("✦ %s packaging %s", ag.ID, shortID)
	taskID, taskCtx := s.startTask(ctx, tasks.KindAgent, taskTitle, "Starting local agent session...", shortID, string(StageToBeUploaded), -1, true)

	_ = s.updateToBeUploadedState(shortID, func(st *ShortState) {
		st.AIStatus = AIRunning
		st.AIError = ""
		st.UpdatedAt = s.now().UTC().Format(time.RFC3339)
	})

	convID := ""
	if !opts.ForceFresh && strings.TrimSpace(prevState.LastConversationID) != "" {
		convID = strings.TrimSpace(prevState.LastConversationID)
	}
	regenHistory := collectRegenHistory(prevState.Meta, opts.RegenerationNote)
	fullPrompt := buildPackagingPrompt(ctxPayload, profileText)
	prompt := fullPrompt
	if convID != "" {
		prompt = buildRefinementPrompt(ctxPayload)
	}

	req := ai.RunRequest{
		Agent:          ag,
		Model:          model,
		Effort:         opts.Effort,
		ConversationID: convID,
		BundleDir:      bundleDir,
		SkillDir:       skillDir,
		ExtraDirs:      opts.ExtraContextDirs,
		VideoPath:      play.LocalPath,
		ContextPath:    contextPath,
		OutputPath:     outputPath,
		ShortID:        shortID,
		RegenHistory:   regenHistory,
		Prompt:         prompt,
		OnProgress: func(ev ai.ProgressEvent) {
			if ev.Detail != "" {
				s.updateTask(taskID, -1, ev.Detail)
			}
			if opts.OnActivity != nil {
				opts.OnActivity(ev)
			}
		},
	}

	res, runErr := runner.Run(taskCtx, req)
	// If resuming a prior conversation ID fails (e.g., pruned session), retry cleanly with a fresh pass.
	if runErr != nil && req.ConversationID != "" && taskCtx.Err() == nil && ctx.Err() == nil {
		s.updateTask(taskID, -1, "Prior session unavailable; starting fresh pass...")
		if opts.OnActivity != nil {
			opts.OnActivity(ai.ProgressEvent{StepType: "fallback", Detail: "Prior conversation expired; retrying with fresh analysis..."})
		}
		req.ConversationID = ""
		req.Prompt = fullPrompt
		res, runErr = runner.Run(taskCtx, req)
	}

	if runErr != nil {
		s.failTask(taskID, runErr)
		isCanceled := errors.Is(runErr, context.Canceled)
		s.updateToBeUploadedState(shortID, func(st *ShortState) {
			if isCanceled {
				if st.Meta != nil {
					st.AIStatus = AIDone
				} else {
					st.AIStatus = AIPending
				}
				st.AIError = ""
			} else {
				st.AIStatus = AIFailed
				st.AIError = runErr.Error()
			}
			st.UpdatedAt = s.now().UTC().Format(time.RFC3339)
		})
		if stAfter, gErr := s.getToBeUploadedShort(shortID); gErr == nil && stAfter.DriveFolderID != "" && !isCanceled {
			_ = s.writeStateToDrive(context.Background(), cli, stAfter.DriveFolderID, stAfter)
		}
		return Snapshot{}, runErr
	}

	meta := res.Meta
	meta.RegenerationFeedback = regenHistory
	meta.ClientEdited = false
	nextConvID := res.ConversationID
	if nextConvID == "" && !opts.ForceFresh {
		nextConvID = prevState.LastConversationID
	}
	if err := s.persistAndSyncBundleMeta(ctx, cli, bundleDir, shortID, meta, AIDone, nextConvID); err != nil {
		s.failTask(taskID, err)
		return Snapshot{}, err
	}

	if strings.TrimSpace(opts.RegenerationNote) != "" && skillStore != nil && prevState.Meta != nil {
		presetID := ""
		if prevState.AIBrief != nil {
			presetID = prevState.AIBrief.PresetID
		}
		_ = skillStore.AppendLearning(store.LearningEntry{
			Timestamp:            s.now().UTC().Format(time.RFC3339),
			ShortID:              shortID,
			AgentID:              ag.ID,
			PresetID:             presetID,
			AISuggestedTitles:    prevState.Meta.Titles,
			FinalTitle:           meta.Title,
			ChosenIndex:          meta.SelectedTitleIndex,
			ClientEdited:         false,
			RegenerationFeedback: regenHistory,
			FinalTags:            meta.Tags,
			Action:               "regenerate",
		})
	}

	s.completeTask(taskID, "meta.json ready for review")
	return s.Snapshot(), nil
}

// ImportExternalBundleMeta checks for a meta.json written externally by a manual agent session, validates it, and syncs to Drive.
func (s *Service) ImportExternalBundleMeta(ctx context.Context, cli drive.Client, shortID string) (Snapshot, bool, error) {
	if cli == nil {
		return Snapshot{}, false, errors.New("Google Drive client is not connected")
	}
	st, err := s.getToBeUploadedShort(shortID)
	if err != nil {
		return Snapshot{}, false, err
	}
	if len(st.Versions) == 0 || s.cacheMgr == nil {
		return Snapshot{}, false, nil
	}
	targetPath, err := s.cacheMgr.TargetPath(cache.Spec{
		Stage:    "to_be_uploaded",
		ShortID:  st.ShortID,
		FileName: st.Versions[0].FileName,
	})
	if err != nil {
		return Snapshot{}, false, err
	}
	bundleDir := filepath.Dir(targetPath)
	metaFile := filepath.Join(bundleDir, "meta.json")
	raw, err := os.ReadFile(metaFile)
	if errors.Is(err, os.ErrNotExist) || len(strings.TrimSpace(string(raw))) == 0 {
		return s.Snapshot(), false, nil
	}
	if err != nil {
		return Snapshot{}, false, err
	}
	meta, err := ai.ParseAndNormalizeMeta(raw, "external", shortID, nil, s.now())
	if err != nil {
		return Snapshot{}, false, err
	}
	if err := s.persistAndSyncBundleMeta(ctx, cli, bundleDir, shortID, meta, AIDone, ""); err != nil {
		return Snapshot{}, false, err
	}
	return s.Snapshot(), true, nil
}

// SaveShortMetadata saves client title choice/edits, updates Drive meta.json + metadata.txt, and logs learnings.
func (s *Service) SaveShortMetadata(ctx context.Context, cli drive.Client, shortID string, updated ai.MetaData, markReady bool, reasonTags []string) (Snapshot, error) {
	if cli == nil {
		return Snapshot{}, errors.New("Google Drive client is not connected")
	}
	prev, err := s.getToBeUploadedShort(shortID)
	if err != nil {
		return Snapshot{}, err
	}
	raw, err := json.Marshal(updated)
	if err != nil {
		return Snapshot{}, err
	}
	norm, err := ai.ParseAndNormalizeMeta(raw, updated.AgentID, shortID, updated.RegenerationFeedback, s.now())
	if err != nil {
		return Snapshot{}, err
	}

	edited := prev.Meta == nil ||
		prev.Meta.Title != norm.Title ||
		prev.Meta.SelectedTitleIndex != norm.SelectedTitleIndex ||
		prev.Meta.Description != norm.Description ||
		strings.Join(prev.Meta.Tags, ",") != strings.Join(norm.Tags, ",") ||
		prev.Meta.PinnedComment != norm.PinnedComment
	norm.ClientEdited = prev.Meta != nil && (prev.Meta.ClientEdited || edited)

	bundleDir := ""
	if s.cacheMgr != nil && len(prev.Versions) > 0 {
		if tp, tErr := s.cacheMgr.TargetPath(cache.Spec{
			Stage:    "to_be_uploaded",
			ShortID:  prev.ShortID,
			FileName: prev.Versions[0].FileName,
		}); tErr == nil {
			bundleDir = filepath.Dir(tp)
		}
	}

	nextAIStatus := prev.AIStatus
	if markReady {
		nextAIStatus = AIReady
	} else if nextAIStatus == "" || nextAIStatus == AIPending || nextAIStatus == AIFailed {
		nextAIStatus = AIDone
	}

	if err := s.persistAndSyncBundleMeta(ctx, cli, bundleDir, shortID, norm, nextAIStatus, ""); err != nil {
		return Snapshot{}, err
	}

	cleanedReasons := cleanStringSlice(reasonTags)
	s.mu.Lock()
	skillStore := s.skillStore
	s.mu.Unlock()
	if skillStore != nil && (markReady || edited || len(cleanedReasons) > 0) {
		action := "edited"
		if markReady {
			action = "ready"
		}
		presetID := ""
		if prev.AIBrief != nil {
			presetID = prev.AIBrief.PresetID
		}
		_ = skillStore.AppendLearning(store.LearningEntry{
			Timestamp:            s.now().UTC().Format(time.RFC3339),
			ShortID:              shortID,
			AgentID:              norm.AgentID,
			PresetID:             presetID,
			AISuggestedTitles:    norm.Titles,
			FinalTitle:           norm.Title,
			ChosenIndex:          norm.SelectedTitleIndex,
			ClientEdited:         norm.ClientEdited,
			ReasonTags:           cleanedReasons,
			RegenerationFeedback: norm.RegenerationFeedback,
			FinalTags:            norm.Tags,
			Action:               action,
		})
	}

	return s.Snapshot(), nil
}

// MarkAsUploaded updates state.json with optional YouTube URL, moves the bundle to Uploaded/, and relocates local cache.
func (s *Service) MarkAsUploaded(ctx context.Context, cli drive.Client, shortID, youtubeURL string) (Snapshot, error) {
	if cli == nil {
		return Snapshot{}, errors.New("Google Drive client is not connected")
	}
	s.mu.Lock()
	snap := cloneSnapshot(s.snapshot)
	skillStore := s.skillStore
	s.mu.Unlock()

	var target *ShortState
	for i := range snap.ToBeUploaded {
		if snap.ToBeUploaded[i].ShortID == shortID {
			c := cloneShort(snap.ToBeUploaded[i])
			target = &c
			break
		}
	}
	if target == nil || target.DriveFolderID == "" {
		return Snapshot{}, fmt.Errorf("short %q not found in ToBeUploaded", shortID)
	}
	if snap.Layout.ToBeUploadedID == "" || snap.Layout.UploadedID == "" {
		return Snapshot{}, errors.New("Drive layout incomplete; sync Google Drive first")
	}

	taskID, taskCtx := s.startTask(ctx, tasks.KindSync, "Archiving "+shortID+" to Uploaded", "Updating state & moving Drive folder", shortID, string(StageUploaded), -1, false)

	nowStr := s.now().UTC().Format(time.RFC3339)
	target.Stage = StageUploaded
	target.AIStatus = AIReady
	target.YouTubeURL = strings.TrimSpace(youtubeURL)
	target.PublishedAt = nowStr
	target.UpdatedAt = nowStr

	if err := s.writeStateToDrive(taskCtx, cli, target.DriveFolderID, *target); err != nil {
		s.failTask(taskID, err)
		return Snapshot{}, err
	}
	if _, err := cli.MoveFile(taskCtx, target.DriveFolderID, snap.Layout.ToBeUploadedID, snap.Layout.UploadedID, target.ShortID); err != nil {
		s.failTask(taskID, err)
		return Snapshot{}, err
	}

	if s.cacheMgr != nil && len(target.Versions) > 0 {
		for _, v := range target.Versions {
			_ = s.cacheMgr.MoveCachedFile("to_be_uploaded", target.ShortID, v.FileName, "uploaded", target.ShortID, v.FileName, v.DriveFileID, v.ModifiedTime, v.SizeBytes)
		}
	}

	if skillStore != nil && target.Meta != nil {
		presetID := ""
		if target.AIBrief != nil {
			presetID = target.AIBrief.PresetID
		}
		_ = skillStore.AppendLearning(store.LearningEntry{
			Timestamp:            nowStr,
			ShortID:              shortID,
			AgentID:              target.Meta.AgentID,
			PresetID:             presetID,
			AISuggestedTitles:    target.Meta.Titles,
			FinalTitle:           target.Meta.Title,
			ChosenIndex:          target.Meta.SelectedTitleIndex,
			ClientEdited:         target.Meta.ClientEdited,
			RegenerationFeedback: target.Meta.RegenerationFeedback,
			FinalTags:            target.Meta.Tags,
			Action:               "uploaded",
		})
	}

	s.completeTask(taskID, "Moved to Uploaded/")
	return s.SyncAll(ctx, cli, snap.Layout.RootID, snap.Layout.RootName, target.Editor)
}

func (s *Service) persistAndSyncBundleMeta(ctx context.Context, cli drive.Client, bundleDir, shortID string, meta ai.MetaData, aiStatus AIStatus, conversationID string) error {
	rawMeta, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	rawMeta = append(rawMeta, '\n')
	metaTxt := renderMetadataText(meta)

	if bundleDir != "" {
		_ = store.WriteAtomic(filepath.Join(bundleDir, "meta.json"), rawMeta)
		_ = store.WriteAtomic(filepath.Join(bundleDir, "metadata.txt"), []byte(metaTxt))
	}

	st, err := s.getToBeUploadedShort(shortID)
	if err != nil {
		return err
	}
	if st.DriveFolderID == "" {
		return errors.New("Drive folder missing for short")
	}

	if _, err := cli.UpsertTextFile(ctx, st.DriveFolderID, "meta.json", "application/json", rawMeta); err != nil {
		return err
	}
	if _, err := cli.UpsertTextFile(ctx, st.DriveFolderID, "metadata.txt", "text/plain", []byte(metaTxt)); err != nil {
		return err
	}

	st.AIStatus = aiStatus
	st.AIError = ""
	st.Meta = &meta
	if conversationID != "" {
		st.LastConversationID = conversationID
	}
	st.UpdatedAt = s.now().UTC().Format(time.RFC3339)
	if err := s.writeStateToDrive(ctx, cli, st.DriveFolderID, st); err != nil {
		return err
	}

	s.updateToBeUploadedState(shortID, func(cur *ShortState) {
		cur.AIStatus = aiStatus
		cur.AIError = ""
		cur.Meta = &meta
		if conversationID != "" {
			cur.LastConversationID = conversationID
		}
		cur.UpdatedAt = st.UpdatedAt
	})
	return nil
}

func (s *Service) getToBeUploadedShort(shortID string) (ShortState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.snapshot.ToBeUploaded {
		if s.snapshot.ToBeUploaded[i].ShortID == shortID {
			return cloneShort(s.snapshot.ToBeUploaded[i]), nil
		}
	}
	return ShortState{}, fmt.Errorf("short %q not found in ToBeUploaded", shortID)
}

func (s *Service) updateToBeUploadedState(shortID string, mutate func(*ShortState)) Snapshot {
	s.mu.Lock()
	for i := range s.snapshot.ToBeUploaded {
		if s.snapshot.ToBeUploaded[i].ShortID == shortID {
			mutate(&s.snapshot.ToBeUploaded[i])
			break
		}
	}
	s.refreshCacheFlagsLocked()
	_ = s.saveIndexLocked()
	snap := cloneSnapshot(s.snapshot)
	cb := s.onStateChange
	s.mu.Unlock()
	if cb != nil {
		cb(snap)
	}
	return snap
}

func collectRegenHistory(prev *ai.MetaData, note string) []string {
	var out []string
	if prev != nil {
		out = append(out, prev.RegenerationFeedback...)
	}
	if trimmed := strings.TrimSpace(note); trimmed != "" {
		out = append(out, trimmed)
	}
	if out == nil {
		return []string{}
	}
	return out
}

func renderMetadataText(m ai.MetaData) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("TITLE:\n%s\n\n", m.Title))
	if len(m.Titles) > 1 {
		b.WriteString("ALTERNATE TITLES:\n")
		for i, t := range m.Titles {
			marker := " "
			if i == m.SelectedTitleIndex {
				marker = "*"
			}
			b.WriteString(fmt.Sprintf(" [%s] %d. %s\n", marker, i+1, t))
		}
		b.WriteString("\n")
	}
	b.WriteString(fmt.Sprintf("DESCRIPTION:\n%s\n\n", m.Description))
	b.WriteString(fmt.Sprintf("TAGS:\n%s\n\n", strings.Join(m.Tags, ", ")))
	if strings.TrimSpace(m.PinnedComment) != "" {
		b.WriteString(fmt.Sprintf("PINNED COMMENT:\n%s\n\n", m.PinnedComment))
	}
	if strings.TrimSpace(m.AnalyticsRationale) != "" {
		b.WriteString(fmt.Sprintf("ANALYTICS RATIONALE (%s):\n%s\n", m.AgentID, m.AnalyticsRationale))
	}
	return b.String()
}

func buildPackagingPrompt(ctx bundleContext, channelProfile string) string {
	var b strings.Builder
	b.WriteString("You are packaging an approved YouTube Short for ShortFlow.\n\n")
	b.WriteString("## Core Skill Instructions\n")
	b.WriteString(skills.CoreSkill)
	b.WriteString("\n\n## Exact Inputs For This Run\n")
	b.WriteString(fmt.Sprintf("- Short ID: `%s`\n", ctx.ShortID))
	if ctx.DisplayName != "" {
		b.WriteString(fmt.Sprintf("- Display Name: `%s`\n", ctx.DisplayName))
	}
	b.WriteString(fmt.Sprintf("- Local Video File (inspect natively with read_file): `%s`\n", ctx.VideoPath))
	b.WriteString(fmt.Sprintf("- Context JSON: `%s`\n", filepath.Join(filepath.Dir(ctx.OutputPath), "context.json")))
	b.WriteString(fmt.Sprintf("- Target meta.json path: `%s`\n", ctx.OutputPath))
	if len(ctx.ExtraContextDirs) > 0 {
		b.WriteString(fmt.Sprintf("- Extra Client Context Dirs: `%s`\n", strings.Join(ctx.ExtraContextDirs, "`, `")))
	}
	writeBriefSections(&b, ctx)
	if len(ctx.RegenerationFeedback) > 0 {
		b.WriteString("\n## Client Regeneration Feedback (MUST ADDRESS)\n")
		for _, fb := range ctx.RegenerationFeedback {
			b.WriteString(fmt.Sprintf("- %s\n", fb))
		}
	}
	if strings.TrimSpace(channelProfile) != "" {
		b.WriteString("\n## Client Channel Profile\n")
		b.WriteString(channelProfile)
		b.WriteString("\n")
	}
	if len(ctx.RecentLearnings) > 0 {
		b.WriteString("\n## Recent Channel Learnings (what the client picked/edited previously)\n")
		for _, l := range ctx.RecentLearnings {
			raw, _ := json.Marshal(l)
			b.WriteString(string(raw))
			b.WriteString("\n")
		}
	}
	b.WriteString("\n## Output Contract\n")
	b.WriteString("1. Inspect the video file natively (`read_file`), honor any creative brief & format preset above, and consult YouTube Analytics tools if available.\n")
	b.WriteString("2. Write valid JSON matching the schema to `meta.json` at the target path AND also return that JSON object in your final response.\n")
	return b.String()
}

func buildRefinementPrompt(ctx bundleContext) string {
	var b strings.Builder
	b.WriteString("You are refining YouTube Shorts packaging in our existing ShortFlow session.\n\n")
	b.WriteString(fmt.Sprintf("- Short ID: `%s`\n", ctx.ShortID))
	b.WriteString(fmt.Sprintf("- Updated Context JSON: `%s`\n", filepath.Join(filepath.Dir(ctx.OutputPath), "context.json")))
	b.WriteString(fmt.Sprintf("- Target meta.json path (overwrite cleanly): `%s`\n", ctx.OutputPath))
	writeBriefSections(&b, ctx)
	if len(ctx.RegenerationFeedback) > 0 {
		b.WriteString("\n## Requested Adjustments (MUST APPLY)\n")
		for _, fb := range ctx.RegenerationFeedback {
			b.WriteString(fmt.Sprintf("- %s\n", fb))
		}
	}
	b.WriteString("\n## Output Contract\n")
	b.WriteString("Apply the adjustments while staying truthful to the video already analyzed, write updated valid JSON to `meta.json` at the target path, and return the JSON object.\n")
	return b.String()
}

func writeBriefSections(b *strings.Builder, ctx bundleContext) {
	if ctx.Preset != nil && strings.TrimSpace(ctx.Preset.Instructions) != "" {
		b.WriteString(fmt.Sprintf("\n## Format Preset: %s\n", ctx.Preset.Name))
		if len(ctx.Preset.HookStyles) > 0 {
			b.WriteString("- Preferred Hook Angles: " + strings.Join(ctx.Preset.HookStyles, ", ") + "\n")
		}
		b.WriteString("- Instructions: " + ctx.Preset.Instructions + "\n")
	}
	if ctx.Brief != nil {
		hasBrief := strings.TrimSpace(ctx.Brief.AngleNotes) != "" ||
			strings.TrimSpace(ctx.Brief.ScriptNotes) != "" ||
			len(ctx.Brief.StyleChips) > 0
		if hasBrief {
			b.WriteString("\n## Per-Short Creative Brief (Client Steering — Prioritize This)\n")
			if strings.TrimSpace(ctx.Brief.AngleNotes) != "" {
				b.WriteString("- **Focus Angle / Hook Goal:** " + strings.TrimSpace(ctx.Brief.AngleNotes) + "\n")
			}
			if len(ctx.Brief.StyleChips) > 0 {
				b.WriteString("- **Style Preferences:** " + strings.Join(ctx.Brief.StyleChips, ", ") + "\n")
			}
			if strings.TrimSpace(ctx.Brief.ScriptNotes) != "" {
				b.WriteString("- **Script / Transcript / Sponsor / Notes:**\n" + strings.TrimSpace(ctx.Brief.ScriptNotes) + "\n")
			}
		}
	}
}

type uploadedSummary struct {
	ShortID     string `json:"shortId"`
	Title       string `json:"title,omitempty"`
	YouTubeURL  string `json:"youtubeUrl,omitempty"`
	PublishedAt string `json:"publishedAt,omitempty"`
}

type channelAuditContext struct {
	OutputPath       string             `json:"outputPath"`
	ChannelHint      string             `json:"channelHint,omitempty"`
	ExistingProfile  store.BrandProfile `json:"existingProfile"`
	UploadedShorts   []uploadedSummary  `json:"uploadedShorts"`
	LearningsPath    string             `json:"learningsPath,omitempty"`
	ExtraContextDirs []string           `json:"extraContextDirs,omitempty"`
}

// RunChannelAudit runs the embedded channel-audit skill via agy to inspect YT Analytics + local history
// and auto-populate the 4 compact Channel DNA fields.
func (s *Service) RunChannelAudit(
	ctx context.Context,
	cli drive.Client,
	ag store.AgentConfig,
	model, effort, channelHint string,
	extraDirs []string,
	onActivity func(ai.ProgressEvent),
) (store.BrandProfile, string, error) {
	s.mu.Lock()
	runner := s.agentRunner
	skillStore := s.skillStore
	snap := cloneSnapshot(s.snapshot)
	s.mu.Unlock()
	if runner == nil {
		return store.BrandProfile{}, "", errors.New("agent runner is not configured")
	}
	if skillStore == nil {
		return store.BrandProfile{}, "", errors.New("skill store is not configured")
	}
	skillSt, err := skillStore.EnsureFiles()
	if err != nil {
		return store.BrandProfile{}, "", err
	}

	existingProfile, _ := skillStore.ReadBrandProfile()
	auditDir := filepath.Dir(skillSt.AuditSkillPath)
	contextPath := filepath.Join(auditDir, "audit-context.json")
	outputPath := filepath.Join(auditDir, "audit-output.json")

	uploaded := make([]uploadedSummary, 0, len(snap.Uploaded))
	for _, u := range snap.Uploaded {
		title := u.DisplayName
		if u.Meta != nil && u.Meta.Title != "" {
			title = u.Meta.Title
		}
		uploaded = append(uploaded, uploadedSummary{
			ShortID:     u.ShortID,
			Title:       title,
			YouTubeURL:  u.YouTubeURL,
			PublishedAt: u.PublishedAt,
		})
		if len(uploaded) >= 30 {
			break
		}
	}

	auditCtx := channelAuditContext{
		OutputPath:       outputPath,
		ChannelHint:      strings.TrimSpace(channelHint),
		ExistingProfile:  existingProfile,
		UploadedShorts:   uploaded,
		LearningsPath:    skillSt.LearningsPath,
		ExtraContextDirs: extraDirs,
	}
	rawCtx, err := json.MarshalIndent(auditCtx, "", "  ")
	if err != nil {
		return store.BrandProfile{}, "", err
	}
	if err := store.WriteAtomic(contextPath, append(rawCtx, '\n')); err != nil {
		return store.BrandProfile{}, "", err
	}

	taskID, taskCtx := s.startTask(
		ctx,
		tasks.KindAgent,
		fmt.Sprintf("✦ %s channel audit", ag.ID),
		"Inspecting YouTube Analytics & Shorts history...",
		"__channel_audit__",
		"settings",
		-1,
		true,
	)

	prompt := buildChannelAuditPrompt(auditCtx)
	skillDir := filepath.Dir(skillSt.CoreSkillPath)
	res, err := runner.RunJSON(taskCtx, ai.RunRequest{
		Agent:       ag,
		Model:       model,
		Effort:      effort,
		BundleDir:   auditDir,
		SkillDir:    skillDir,
		ExtraDirs:   extraDirs,
		ContextPath: contextPath,
		OutputPath:  outputPath,
		ShortID:     "channel-audit",
		Prompt:      prompt,
		OnProgress: func(ev ai.ProgressEvent) {
			if ev.Detail != "" {
				s.updateTask(taskID, -1, ev.Detail)
			}
			if onActivity != nil {
				onActivity(ev)
			}
		},
	})
	if err != nil {
		s.failTask(taskID, err)
		return store.BrandProfile{}, "", err
	}

	var parsed store.BrandProfile
	if err := json.Unmarshal(res.JSON, &parsed); err != nil {
		s.failTask(taskID, err)
		return store.BrandProfile{}, "", fmt.Errorf("invalid channel audit JSON: %w", err)
	}
	// Preserve existing user values for any field the agent left empty.
	if strings.TrimSpace(parsed.NicheAndAudience) == "" {
		parsed.NicheAndAudience = existingProfile.NicheAndAudience
	}
	if len(parsed.WinningExamples) == 0 {
		parsed.WinningExamples = existingProfile.WinningExamples
	}
	if strings.TrimSpace(parsed.AvoidAndCTA) == "" {
		parsed.AvoidAndCTA = existingProfile.AvoidAndCTA
	}
	if strings.TrimSpace(parsed.AnalyticsNotes) == "" {
		parsed.AnalyticsNotes = existingProfile.AnalyticsNotes
	}
	if parsed.TitleTargetChars == 0 {
		parsed.TitleTargetChars = existingProfile.TitleTargetChars
	}

	saved, compiledMD, err := skillStore.SaveBrandProfile(parsed, "")
	if err != nil {
		s.failTask(taskID, err)
		return store.BrandProfile{}, "", err
	}
	s.completeTask(taskID, "Channel DNA updated")
	_ = cli
	return saved, compiledMD, nil
}

func buildChannelAuditPrompt(ctx channelAuditContext) string {
	var b strings.Builder
	b.WriteString("You are running ShortFlow's YouTube Channel Audit to auto-fill the client's Channel DNA fields.\n\n")
	b.WriteString("## Channel Audit Skill Instructions\n")
	b.WriteString(skills.ChannelAuditSkill)
	b.WriteString("\n\n## Inputs\n")
	b.WriteString(fmt.Sprintf("- Audit Context JSON: `%s`\n", filepath.Join(filepath.Dir(ctx.OutputPath), "audit-context.json")))
	b.WriteString(fmt.Sprintf("- Target Output JSON: `%s`\n", ctx.OutputPath))
	if ctx.ChannelHint != "" {
		b.WriteString(fmt.Sprintf("- Client Channel Hint / Handle: `%s`\n", ctx.ChannelHint))
	}
	b.WriteString("\n## Output Contract\n")
	b.WriteString("1. Check live YouTube Analytics tools if available, plus `learnings.jsonl` and `uploadedShorts`.\n")
	b.WriteString("2. Write valid JSON with `nicheAndAudience`, `winningExamples`, `avoidAndCta`, `analyticsNotes`, `titleTargetChars`, and `includeShortsTag` to `" + ctx.OutputPath + "` AND return that JSON object in your response.\n")
	return b.String()
}

func normalizeAIBrief(in AIBrief) AIBrief {
	in.PresetID = strings.TrimSpace(in.PresetID)
	in.AngleNotes = strings.TrimSpace(in.AngleNotes)
	in.ScriptNotes = strings.TrimSpace(in.ScriptNotes)
	in.StyleChips = cleanStringSlice(in.StyleChips)
	return in
}

func cleanStringSlice(in []string) []string {
	out := []string{}
	seen := make(map[string]bool)
	for _, s := range in {
		t := strings.TrimSpace(s)
		if t == "" {
			continue
		}
		k := strings.ToLower(t)
		if !seen[k] {
			seen[k] = true
			out = append(out, t)
		}
	}
	return out
}
