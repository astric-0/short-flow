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

type bundleContext struct {
	SchemaVersion        int                   `json:"schemaVersion"`
	ShortID              string                `json:"shortId"`
	DisplayName          string                `json:"displayName,omitempty"`
	Editor               string                `json:"editor"`
	VideoPath            string                `json:"videoPath"`
	OutputPath           string                `json:"outputPath"`
	ChannelProfilePath   string                `json:"channelProfilePath,omitempty"`
	LearningsPath        string                `json:"learningsPath,omitempty"`
	FeedbackRounds       []FeedbackRound       `json:"feedbackRounds"`
	RegenerationFeedback []string              `json:"regenerationFeedback"`
	PreviousMeta         *ai.MetaData          `json:"previousMeta,omitempty"`
	RecentLearnings      []store.LearningEntry `json:"recentLearnings"`
}

// PrepareAgentPrompt caches the promoted Short locally if needed, writes context.json, and builds a prompt.
func (s *Service) PrepareAgentPrompt(ctx context.Context, cli drive.Client, shortID, regenerationNote string) (AgentPromptInfo, error) {
	st, err := s.getToBeUploadedShort(shortID)
	if err != nil {
		return AgentPromptInfo{}, err
	}
	play, err := s.EnsureVideoPlayable(ctx, cli, "to_be_uploaded", shortID, st.LatestVersion)
	if err != nil {
		return AgentPromptInfo{}, err
	}

	bundleDir := filepath.Dir(play.LocalPath)
	contextPath := filepath.Join(bundleDir, "context.json")
	outputPath := filepath.Join(bundleDir, "meta.json")

	regenHistory := collectRegenHistory(st.Meta, regenerationNote)

	var profilePath, learningsPath, profileText string
	var recentLearnings []store.LearningEntry
	if s.skillStore != nil {
		skillSt := s.skillStore.Status()
		profilePath = skillSt.ChannelProfilePath
		learningsPath = skillSt.LearningsPath
		profileText, _ = s.skillStore.ReadChannelProfile()
		recentLearnings, _ = s.skillStore.ReadRecentLearnings(15)
	}
	if recentLearnings == nil {
		recentLearnings = []store.LearningEntry{}
	}

	ctxPayload := bundleContext{
		SchemaVersion:        1,
		ShortID:              st.ShortID,
		DisplayName:          st.DisplayName,
		Editor:               st.Editor,
		VideoPath:            play.LocalPath,
		OutputPath:           outputPath,
		ChannelProfilePath:   profilePath,
		LearningsPath:        learningsPath,
		FeedbackRounds:       st.FeedbackRounds,
		RegenerationFeedback: regenHistory,
		PreviousMeta:         st.Meta,
		RecentLearnings:      recentLearnings,
	}
	rawCtx, err := json.MarshalIndent(ctxPayload, "", "  ")
	if err != nil {
		return AgentPromptInfo{}, err
	}
	if err := store.WriteAtomic(contextPath, append(rawCtx, '\n')); err != nil {
		return AgentPromptInfo{}, err
	}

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

// RunAgentPackaging executes the configured local agent on a ToBeUploaded Short, validates meta.json, and syncs to Drive.
func (s *Service) RunAgentPackaging(
	ctx context.Context,
	cli drive.Client,
	ag store.AgentConfig,
	model, shortID, regenerationNote string,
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

	prevState, err := s.getToBeUploadedShort(shortID)
	if err != nil {
		return Snapshot{}, err
	}
	info, err := s.PrepareAgentPrompt(ctx, cli, shortID, regenerationNote)
	if err != nil {
		return Snapshot{}, err
	}

	skillDir := ""
	if skillStore != nil {
		skillDir = filepath.Dir(skillStore.Status().CoreSkillPath)
	}

	taskTitle := fmt.Sprintf("✦ %s packaging %s", ag.ID, shortID)
	taskID, taskCtx := s.startTask(ctx, tasks.KindAgent, taskTitle, "Inspecting video & YT Analytics...", shortID, string(StageToBeUploaded), -1, true)

	_ = s.updateToBeUploadedState(shortID, func(st *ShortState) {
		st.AIStatus = AIRunning
		st.AIError = ""
		st.UpdatedAt = s.now().UTC().Format(time.RFC3339)
	})

	regenHistory := collectRegenHistory(prevState.Meta, regenerationNote)
	meta, runErr := runner.Run(taskCtx, ai.RunRequest{
		Agent:        ag,
		Model:        model,
		BundleDir:    info.BundleDir,
		SkillDir:     skillDir,
		VideoPath:    info.VideoPath,
		ContextPath:  info.ContextPath,
		OutputPath:   info.OutputPath,
		ShortID:      shortID,
		RegenHistory: regenHistory,
		Prompt:       info.Prompt,
	})
	if runErr != nil {
		s.failTask(taskID, runErr)
		isCanceled := errors.Is(runErr, context.Canceled)
		snap := s.updateToBeUploadedState(shortID, func(st *ShortState) {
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
		_ = snap
		return Snapshot{}, runErr
	}

	meta.RegenerationFeedback = regenHistory
	meta.ClientEdited = false
	if err := s.persistAndSyncBundleMeta(ctx, cli, info.BundleDir, shortID, meta, AIDone); err != nil {
		s.failTask(taskID, err)
		return Snapshot{}, err
	}

	if strings.TrimSpace(regenerationNote) != "" && skillStore != nil && prevState.Meta != nil {
		_ = skillStore.AppendLearning(store.LearningEntry{
			Timestamp:            s.now().UTC().Format(time.RFC3339),
			ShortID:              shortID,
			AgentID:              ag.ID,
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
	if err := s.persistAndSyncBundleMeta(ctx, cli, bundleDir, shortID, meta, AIDone); err != nil {
		return Snapshot{}, false, err
	}
	return s.Snapshot(), true, nil
}

// SaveShortMetadata saves client title choice/edits, updates Drive meta.json + metadata.txt, and logs learnings.
func (s *Service) SaveShortMetadata(ctx context.Context, cli drive.Client, shortID string, updated ai.MetaData, markReady bool) (Snapshot, error) {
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

	if err := s.persistAndSyncBundleMeta(ctx, cli, bundleDir, shortID, norm, nextAIStatus); err != nil {
		return Snapshot{}, err
	}

	s.mu.Lock()
	skillStore := s.skillStore
	s.mu.Unlock()
	if skillStore != nil && (markReady || edited) {
		action := "edited"
		if markReady {
			action = "ready"
		}
		_ = skillStore.AppendLearning(store.LearningEntry{
			Timestamp:            s.now().UTC().Format(time.RFC3339),
			ShortID:              shortID,
			AgentID:              norm.AgentID,
			AISuggestedTitles:    norm.Titles,
			FinalTitle:           norm.Title,
			ChosenIndex:          norm.SelectedTitleIndex,
			ClientEdited:         norm.ClientEdited,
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
		_ = skillStore.AppendLearning(store.LearningEntry{
			Timestamp:            nowStr,
			ShortID:              shortID,
			AgentID:              target.Meta.AgentID,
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

func (s *Service) persistAndSyncBundleMeta(ctx context.Context, cli drive.Client, bundleDir, shortID string, meta ai.MetaData, aiStatus AIStatus) error {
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
	st.UpdatedAt = s.now().UTC().Format(time.RFC3339)
	if err := s.writeStateToDrive(ctx, cli, st.DriveFolderID, st); err != nil {
		return err
	}

	s.updateToBeUploadedState(shortID, func(cur *ShortState) {
		cur.AIStatus = aiStatus
		cur.AIError = ""
		cur.Meta = &meta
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
	b.WriteString("1. Inspect the video file natively (`read_file`) and consult YouTube Analytics tools if available.\n")
	b.WriteString("2. Write valid JSON matching the schema to `meta.json` at the target path AND also return that JSON object in your final response.\n")
	return b.String()
}
