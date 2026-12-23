package clips

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/store"
	"strings"
	"time"
)

// CaptionUpdate represents AI-returned structured captions for one clip.
type CaptionUpdate struct {
	ClipID           string              `json:"clipId"`
	Lines            []CaptionLine       `json:"lines"`
	Verification     VerificationVerdict `json:"verification,omitempty"`
	VerificationNote string              `json:"verificationNote,omitempty"`
}

// TurnResponse is the structured JSON contract returned by the Clips Studio AI agent.
type TurnResponse struct {
	Understanding    string          `json:"understanding,omitempty"`
	Doing            string          `json:"doing,omitempty"`
	Next             string          `json:"next,omitempty"`
	AssistantMessage string          `json:"assistantMessage"`
	Questions        []ScoutQuestion `json:"questions,omitempty"`
	Videos           []VideoSource   `json:"videos,omitempty"`
	Clips            []ClipItem      `json:"clips,omitempty"`
	RemoveClipIDs    []string        `json:"removeClipIds,omitempty"`
	CaptionUpdates   []CaptionUpdate `json:"captionUpdates,omitempty"`
	ContentIdeas     []string        `json:"contentIdeas,omitempty"`
	FollowUpPrompts  []string        `json:"followUpPrompts,omitempty"`
}

// ScoutTurnResult returns the refreshed project plus the AI's follow-up prompt chips.
type ScoutTurnResult struct {
	Project         Project  `json:"project"`
	AssistantReply  string   `json:"assistantReply"`
	FollowUpPrompts []string `json:"followUpPrompts,omitempty"`
	ClipsChanged    int      `json:"clipsChanged"`
}

// RunScoutTurn executes one conversational Clips Studio turn, resuming HeadConversationID when available
// or seeding cleanly from session.json's portable digest when switching machines or after expiration.
func (m *Manager) RunScoutTurn(
	ctx context.Context,
	cfg Config,
	projectID, userMessage, focusVideoID string,
	runner ai.Runner,
	agent store.AgentConfig,
	model, effort string,
	onProgress func(ai.ProgressEvent),
) (ScoutTurnResult, error) {
	if runner == nil {
		return ScoutTurnResult{}, errors.New("AI runner is not configured yet — select an agent in Settings")
	}
	msg := strings.TrimSpace(userMessage)
	if msg == "" {
		return ScoutTurnResult{}, errors.New("message cannot be empty")
	}
	proj, err := m.findLocalProject(cfg.LocalDir, projectID)
	if err != nil {
		return ScoutTurnResult{}, err
	}

	nowISO := m.now().UTC().Format(time.RFC3339)
	proj.ChatLog = append(proj.ChatLog, ChatMessage{
		ID:        newShortID("msg"),
		Role:      "user",
		Text:      msg,
		Timestamp: nowISO,
	})
	if err := m.writeSession(proj); err != nil {
		return ScoutTurnResult{}, err
	}

	workDir := filepath.Join(proj.LocalDir, cacheDirName, "ai_turns")
	_ = os.MkdirAll(workDir, 0o755)
	outPath := filepath.Join(workDir, fmt.Sprintf("turn_%d.json", m.now().UnixNano()))
	prompt := buildScoutPrompt(proj, msg, focusVideoID, outPath)

	req := ai.RunRequest{
		Agent:          agent,
		Model:          model,
		Effort:         effort,
		ConversationID: proj.HeadConversationID,
		BundleDir:      proj.LocalDir,
		OutputPath:     outPath,
		ShortID:        proj.ID,
		Prompt:         prompt,
		OnProgress:     onProgress,
	}
	res, err := runner.RunJSON(ctx, req)
	if err != nil && proj.HeadConversationID != "" && ctx.Err() == nil {
		// Resume failed (e.g. expired or synced from another PC): retry fresh seeded with full project digest.
		req.ConversationID = ""
		res, err = runner.RunJSON(ctx, req)
	}
	if err != nil {
		return ScoutTurnResult{}, err
	}

	var parsed TurnResponse
	if err := json.Unmarshal(res.JSON, &parsed); err != nil {
		return ScoutTurnResult{}, fmt.Errorf("parse scout AI response JSON: %w", err)
	}

	clipsChanged := m.applyTurnResponse(&proj, parsed)
	proj.PendingEvents = nil
	if parsed.Understanding != "" || parsed.Doing != "" || parsed.Next != "" {
		proj.Pulse = ScoutPulse{
			Understanding: strings.TrimSpace(parsed.Understanding),
			Doing:         strings.TrimSpace(parsed.Doing),
			Next:          strings.TrimSpace(parsed.Next),
		}
	}
	proj.PendingQuestions = parsed.Questions
	if res.ConversationID != "" {
		proj.HeadConversationID = res.ConversationID
	}
	reply := strings.TrimSpace(parsed.AssistantMessage)
	if reply == "" {
		reply = "Updated project videos and clips."
	}
	proj.ChatLog = append(proj.ChatLog, ChatMessage{
		ID:        newShortID("msg"),
		Role:      "assistant",
		Text:      reply,
		Timestamp: m.now().UTC().Format(time.RFC3339),
	})
	saved, err := m.SaveProject(proj)
	if err != nil {
		return ScoutTurnResult{}, err
	}
	return ScoutTurnResult{
		Project:         saved,
		AssistantReply:  reply,
		FollowUpPrompts: parsed.FollowUpPrompts,
		ClipsChanged:    clipsChanged,
	}, nil
}

// GenerateClipCaptions runs Local Whisper (if enabled & installed) and/or AI cleanup to produce
// speaker-labeled, pure-dialogue captions (zero emojis in text) with separate per-line emoji recommendations.
func (m *Manager) GenerateClipCaptions(
	ctx context.Context,
	cfg Config,
	projectID, clipID string,
	whisperStatus WhisperStatus,
	runner ai.Runner,
	agent store.AgentConfig,
	model, effort string,
	writeSRT bool,
	lookPath func(string) (string, error),
	onProgress func(msg string),
) (Project, ClipItem, error) {
	proj, err := m.findLocalProject(cfg.LocalDir, projectID)
	if err != nil {
		return Project{}, ClipItem{}, err
	}
	cIdx := -1
	for i := range proj.Clips {
		if proj.Clips[i].ID == clipID {
			cIdx = i
			break
		}
	}
	if cIdx < 0 {
		return Project{}, ClipItem{}, fmt.Errorf("clip %q not found", clipID)
	}
	clip := proj.Clips[cIdx]
	notify := func(s string) {
		if onProgress != nil {
			onProgress(s)
		}
	}

	mode := strings.ToLower(strings.TrimSpace(whisperStatus.CaptionMode))
	if mode == "" {
		mode = "whisper_ai"
	}

	var draftLines []CaptionLine
	wavPath := filepath.Join(VideoCacheDir(proj, clip.VideoID), fmt.Sprintf("clip_%s.wav", clip.ID))
	hasWAV := false
	usedWhisper := false

	// Stage 1: Prefer local whisper.cpp to save tokens when configured and installed.
	if mode != "ai_only" && whisperStatus.Installed && whisperStatus.BinaryPath != "" {
		modelFile := ""
		for _, spec := range whisperStatus.Catalog {
			if strings.EqualFold(spec.Name, whisperStatus.ActiveModel) {
				cand := filepath.Join(whisperStatus.ModelsDir, spec.FileName)
				if info, stErr := os.Stat(cand); stErr == nil && !info.IsDir() {
					modelFile = cand
				}
				break
			}
		}
		if modelFile != "" {
			notify("Extracting clip audio (16 kHz mono WAV)...")
			if aErr := ExtractClipAudioWAV(ctx, proj, clip, wavPath, lookPath); aErr == nil {
				hasWAV = true
				notify(fmt.Sprintf("Running local whisper.cpp (%s)...", whisperStatus.ActiveModel))
				if wLines, wErr := RunWhisperOnWAV(ctx, whisperStatus.BinaryPath, modelFile, wavPath); wErr == nil && len(wLines) > 0 {
					draftLines = wLines
					usedWhisper = true
				}
			}
		}
	}

	// Fallback draft from cached YouTube VTT transcript if Whisper isn't ready.
	if len(draftLines) == 0 {
		if tLines, tErr := ReadVideoTranscript(proj, clip.VideoID); tErr == nil && len(tLines) > 0 {
			draftLines = SliceTranscriptLines(tLines, clip.StartSec, clip.EndSec, true)
		}
	}

	// Whisper-only shortcut (0 AI tokens!).
	if mode == "whisper_only" {
		if len(draftLines) == 0 {
			return Project{}, ClipItem{}, errors.New("no Whisper or transcript lines available — install Whisper in Settings or ingest video captions first")
		}
		status := CaptionWhisper
		if !usedWhisper {
			status = CaptionReady
		}
		return m.SaveClipCaptions(cfg, projectID, clipID, draftLines, status, writeSRT)
	}

	if runner == nil {
		if len(draftLines) > 0 {
			return m.SaveClipCaptions(cfg, projectID, clipID, draftLines, CaptionWhisper, writeSRT)
		}
		return Project{}, ClipItem{}, errors.New("AI runner is not configured yet and no local Whisper draft was generated")
	}

	if !hasWAV {
		notify("Extracting short clip audio slice for speaker/clarity verification...")
		if aErr := ExtractClipAudioWAV(ctx, proj, clip, wavPath, lookPath); aErr == nil {
			hasWAV = true
		}
	}

	workDir := filepath.Join(proj.LocalDir, cacheDirName, "ai_turns")
	_ = os.MkdirAll(workDir, 0o755)
	outPath := filepath.Join(workDir, fmt.Sprintf("cap_%s_%d.json", clip.ID, m.now().UnixNano()))
	prompt := buildCaptionPrompt(proj, clip, draftLines, wavPath, hasWAV, usedWhisper, outPath)

	notify("Labeling speakers, marking [inaudible] parts, and suggesting separate emojis...")
	res, err := runner.RunJSON(ctx, ai.RunRequest{
		Agent:      agent,
		Model:      model,
		Effort:     effort,
		BundleDir:  proj.LocalDir,
		OutputPath: outPath,
		ShortID:    clip.ID,
		Prompt:     prompt,
	})
	if err != nil {
		if len(draftLines) > 0 {
			// Preserve Whisper/VTT draft rather than losing work on AI error.
			_, _, _ = m.SaveClipCaptions(cfg, projectID, clipID, draftLines, CaptionWhisper, writeSRT)
		}
		return Project{}, ClipItem{}, err
	}

	var update CaptionUpdate
	if err := json.Unmarshal(res.JSON, &update); err != nil {
		return Project{}, ClipItem{}, fmt.Errorf("parse caption JSON: %w", err)
	}
	if len(update.Lines) == 0 && len(draftLines) > 0 {
		update.Lines = draftLines
	}

	if update.Verification != "" {
		proj, err = m.findLocalProject(cfg.LocalDir, projectID)
		if err == nil {
			for i := range proj.Clips {
				if proj.Clips[i].ID == clipID {
					proj.Clips[i].Verification = update.Verification
					if update.VerificationNote != "" {
						proj.Clips[i].VerificationNote = update.VerificationNote
					}
					_, _ = m.SaveProject(proj)
					break
				}
			}
		}
	}
	saved, updated, err := m.SaveClipCaptions(cfg, projectID, clipID, update.Lines, CaptionReady, writeSRT)
	if err == nil {
		srcTag := "AI + transcript"
		if usedWhisper {
			srcTag = "Whisper + AI cleanup"
		}
		_, _ = m.AppendChatMessage(cfg, projectID, "system",
			fmt.Sprintf("Generated %d caption line(s) for %q (%s).", len(updated.Lines), updated.Title, srcTag),
			"captions_generated")
		saved, _ = m.LoadProject(cfg, projectID)
	}
	return saved, updated, err
}

func (m *Manager) applyTurnResponse(proj *Project, parsed TurnResponse) int {
	changed := 0
	nowISO := m.now().UTC().Format(time.RFC3339)

	// Merge any videos discovered or returned by the AI (e.g. from a channel URL search).
	for _, incoming := range parsed.Videos {
		vID, canonURL, err := ExtractYouTubeVideoID(incoming.ID)
		if err != nil {
			vID, canonURL, err = ExtractYouTubeVideoID(incoming.URL)
			if err != nil {
				continue
			}
		}
		found := -1
		for i := range proj.Videos {
			if proj.Videos[i].ID == vID {
				found = i
				break
			}
		}
		if found >= 0 {
			if strings.TrimSpace(incoming.Title) != "" && strings.HasPrefix(proj.Videos[found].Title, "YouTube Video (") {
				proj.Videos[found].Title = strings.TrimSpace(incoming.Title)
			}
			if incoming.Channel != "" && proj.Videos[found].Channel == "" {
				proj.Videos[found].Channel = incoming.Channel
			}
			if incoming.DurationSec > 0 && proj.Videos[found].DurationSec == 0 {
				proj.Videos[found].DurationSec = incoming.DurationSec
			}
			if incoming.ThumbnailURL != "" && proj.Videos[found].ThumbnailURL == "" {
				proj.Videos[found].ThumbnailURL = incoming.ThumbnailURL
			}
			if incoming.Summary != "" {
				proj.Videos[found].Summary = incoming.Summary
			}
			if incoming.HasTranscript {
				proj.Videos[found].HasTranscript = true
			}
			if incoming.HasComments {
				proj.Videos[found].HasComments = true
				if incoming.CommentsCount > 0 {
					proj.Videos[found].CommentsCount = incoming.CommentsCount
				}
			}
			if incoming.IngestStatus == "ready" {
				proj.Videos[found].IngestStatus = "ready"
			}
		} else {
			v := incoming
			v.ID = vID
			v.URL = canonURL
			if strings.TrimSpace(v.Title) == "" {
				v.Title = "YouTube Video (" + vID + ")"
			}
			if v.ThumbnailURL == "" {
				v.ThumbnailURL = "https://i.ytimg.com/vi/" + vID + "/mqdefault.jpg"
			}
			if v.IngestStatus == "" {
				v.IngestStatus = "pending"
			}
			v.EmbedAllowed = true
			if v.AddedAt == "" {
				v.AddedAt = nowISO
			}
			proj.Videos = append(proj.Videos, v)
			changed++
		}
	}

	if len(parsed.RemoveClipIDs) > 0 {
		rm := map[string]bool{}
		for _, id := range parsed.RemoveClipIDs {
			rm[strings.TrimSpace(id)] = true
		}
		kept := make([]ClipItem, 0, len(proj.Clips))
		for _, c := range proj.Clips {
			if rm[c.ID] {
				changed++
				continue
			}
			kept = append(kept, c)
		}
		for i := range kept {
			kept[i].Order = i + 1
		}
		proj.Clips = kept
	}

	for _, incoming := range parsed.Clips {
		c := incoming
		if strings.TrimSpace(c.ID) == "" {
			c.ID = newShortID("clip")
			c.CreatedAt = nowISO
		}
		if c.StartSec < 0 {
			c.StartSec = 0
		}
		if c.EndSec <= c.StartSec {
			c.EndSec = c.StartSec + 20
		}
		if c.Source == "" {
			c.Source = "ai"
		}
		if c.Status == "" {
			c.Status = ClipCandidate
		}
		if c.CaptionStatus == "" {
			c.CaptionStatus = CaptionNone
		}
		if c.Verification == "" {
			c.Verification = VerdictUnverified
		}
		if len(c.Lines) > 0 {
			c.Lines = SanitizeCaptionLines(c.Lines)
		}
		c.UpdatedAt = nowISO

		found := -1
		for i := range proj.Clips {
			if proj.Clips[i].ID == c.ID {
				found = i
				break
			}
		}
		if found >= 0 {
			if c.Order == 0 {
				c.Order = proj.Clips[found].Order
			}
			if c.CreatedAt == "" {
				c.CreatedAt = proj.Clips[found].CreatedAt
			}
			if c.VideoFileName == "" {
				c.VideoFileName = proj.Clips[found].VideoFileName
			}
			if c.SRTFileName == "" {
				c.SRTFileName = proj.Clips[found].SRTFileName
			}
			if c.CaptionFileName == "" {
				c.CaptionFileName = proj.Clips[found].CaptionFileName
			}
			proj.Clips[found] = c
		} else {
			c.Order = len(proj.Clips) + 1
			proj.Clips = append(proj.Clips, c)
		}
		if len(c.Lines) > 0 {
			_ = m.writeClipMarkdown(proj, &c)
		}
		changed++
	}

	ensureVideosForClips(proj, nowISO)

	for _, cu := range parsed.CaptionUpdates {
		for i := range proj.Clips {
			if proj.Clips[i].ID != cu.ClipID {
				continue
			}
			proj.Clips[i].Lines = SanitizeCaptionLines(cu.Lines)
			if len(proj.Clips[i].Lines) > 0 {
				proj.Clips[i].CaptionStatus = CaptionReady
			}
			if cu.Verification != "" {
				proj.Clips[i].Verification = cu.Verification
			}
			if cu.VerificationNote != "" {
				proj.Clips[i].VerificationNote = cu.VerificationNote
			}
			proj.Clips[i].UpdatedAt = nowISO
			_ = m.writeClipMarkdown(proj, &proj.Clips[i])
			changed++
			break
		}
	}

	if len(parsed.ContentIdeas) > 0 {
		seen := map[string]bool{}
		for _, old := range proj.ContentIdeas {
			seen[strings.ToLower(old)] = true
		}
		for _, idea := range parsed.ContentIdeas {
			t := strings.TrimSpace(idea)
			if t == "" || seen[strings.ToLower(t)] {
				continue
			}
			seen[strings.ToLower(t)] = true
			proj.ContentIdeas = append(proj.ContentIdeas, t)
		}
	}
	return changed
}

func buildScoutPrompt(proj Project, userMsg, focusVideoID, outPath string) string {
	var b strings.Builder
	b.WriteString("You are ShortFlow Clip Scout, helping a creator analyze YouTube livestreams/VODs (audio/transcript/comments) and select high-performing clips.\n\n")
	b.WriteString(BuildProjectContextDigest(proj))
	if focusVideoID != "" {
		b.WriteString("\nFocused Video ID: " + focusVideoID + "\n")
	}
	// Attach compact local digests (never giant raw comment dumps).
	for _, v := range proj.Videos {
		if d, err := ReadVideoDigest(proj, v.ID); err == nil {
			raw, _ := json.Marshal(d)
			b.WriteString(fmt.Sprintf("\nDigest for video %s (%s):\n%s\n", v.ID, v.Title, string(raw)))
		}
	}
	b.WriteString("\nUser message:\n" + userMsg + "\n\n")
	b.WriteString("STRICT UX & CONCISENESS RULES:\n")
	b.WriteString("1. Keep assistantMessage VERY SHORT (1-3 crisp sentences max). DO NOT list every video, clip, timestamp, URL, or reason inside assistantMessage — the Mid Pane renders videos[] and the Right Pane renders clips[]!\n")
	b.WriteString("2. Always fill understanding (1 short line), doing (what you analyzed/changed), and next (best next step).\n")
	b.WriteString("3. Whenever you discover or analyze YouTube videos (e.g. from a channel URL), ALWAYS include every video inside videos[] with id, url, title, channel, durationSec, thumbnailUrl, ingestStatus, hasTranscript, hasComments, commentsCount, summary.\n")
	b.WriteString("4. Always notice Pending events (e.g. newly added videos) and acknowledge them briefly.\n")
	b.WriteString("5. Ask 1-2 focused clarifying questions inside questions[] (with clickable options[]) whenever the user's goal, editing style, clip length, or target video isn't settled yet.\n")
	b.WriteString("6. Cross-check comment timestamps against transcript/audio. Set verification to: verified, sarcasm_or_meme, false_claim, or unverified. Keep reason and verificationNote VERY SHORT (1 sentence max each — zero technical ffmpeg/pipeline dumps!).\n")
	b.WriteString("7. NEVER put emojis inside caption line text; put suggested emojis strictly in line.emojis[]. Label all audible speakers (You, TM1, TM2, or aliases) and mark unclear audio as [inaudible].\n")
	b.WriteString("8. Write ONLY valid JSON to " + outPath + " matching:\n")
	b.WriteString(`{"understanding":"...","doing":"...","next":"...","assistantMessage":"1-3 short sentences only","questions":[{"id":"q1","prompt":"...","multiSelect":false,"options":[{"id":"o1","label":"...","hint":"...","recommended":true}]}],"videos":[{"id":"...","url":"...","title":"...","channel":"...","durationSec":0,"thumbnailUrl":"...","ingestStatus":"ready","hasTranscript":true,"hasComments":false,"commentsCount":0,"summary":"..."}],"clips":[{"videoId":"...","title":"...","startSec":0,"endSec":30,"tags":["..."],"reason":"...","verification":"verified|sarcasm_or_meme|false_claim|unverified","verificationNote":"..."}],"removeClipIds":[],"captionUpdates":[],"contentIdeas":[],"followUpPrompts":["..."]}`)
	return b.String()
}

func buildCaptionPrompt(proj Project, clip ClipItem, draftLines []CaptionLine, wavPath string, hasWAV, usedWhisper bool, outPath string) string {
	var b strings.Builder
	b.WriteString("You are generating accurate, speaker-labeled, timestamped captions for a YouTube/Shorts clip.\n\n")
	b.WriteString(fmt.Sprintf("Project: %s\nClip: %s (%s - %s, duration %.1fs)\n",
		proj.Title, clip.Title, FormatTimestamp(clip.StartSec), FormatTimestamp(clip.EndSec), clip.EndSec-clip.StartSec))
	if len(proj.SpeakerAliases) > 0 {
		raw, _ := json.Marshal(proj.SpeakerAliases)
		b.WriteString("Known speaker aliases: " + string(raw) + "\n")
	}
	if hasWAV {
		b.WriteString("Local clip audio WAV path (16kHz mono): " + wavPath + "\n")
	}
	if usedWhisper {
		b.WriteString("Draft below came from local whisper.cpp (lines with unclear=true had low confidence — verify carefully):\n")
	} else {
		b.WriteString("Draft transcript slice (timestamps re-based to 0s):\n")
	}
	if len(draftLines) > 0 {
		raw, _ := json.Marshal(draftLines)
		b.WriteString(string(raw) + "\n")
	} else {
		b.WriteString("(no draft transcript available — transcribe directly from the audio WAV)\n")
	}
	b.WriteString("\nStrict Rules:\n")
	b.WriteString("1. Label every audible speaker (You, TM1, TM2, or known alias). Include teammates/Discord voice.\n")
	b.WriteString("2. If speech is muffled, overlapping, or uncertain, DO NOT guess — write [inaudible] or [overlapping / unclear] and set unclear:true.\n")
	b.WriteString("3. Put ZERO emojis inside text. Put optional suggested emojis strictly inside emojis[] per line.\n")
	b.WriteString("4. Keep timestamps relative to the clip start (0.0s .. duration).\n")
	b.WriteString("5. Keep verificationNote to ONE short sentence max (no ffmpeg/technical tool logs).\n")
	b.WriteString("6. Write ONLY valid JSON to " + outPath + " matching:\n")
	b.WriteString(`{"clipId":"` + clip.ID + `","verification":"verified|sarcasm_or_meme|false_claim|unverified","verificationNote":"...","lines":[{"startSec":0,"endSec":2.5,"speaker":"You","text":"...","unclear":false,"emojis":["🔥"]}]}`)
	return b.String()
}
