package pipeline

import (
	"context"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/cache"
	"short-flow/internal/media"
	"short-flow/internal/store"
	"short-flow/internal/tasks"
	"strings"
	"testing"
	"time"
)

type stubAgentRunner struct {
	fn     func(ctx context.Context, req ai.RunRequest) (ai.RunResult, error)
	jsonFn func(ctx context.Context, req ai.RunRequest) (ai.RawRunResult, error)
}

func (s *stubAgentRunner) Run(ctx context.Context, req ai.RunRequest) (ai.RunResult, error) {
	return s.fn(ctx, req)
}

func (s *stubAgentRunner) RunJSON(ctx context.Context, req ai.RunRequest) (ai.RawRunResult, error) {
	if s.jsonFn != nil {
		return s.jsonFn(ctx, req)
	}
	return ai.RawRunResult{}, nil
}

func TestShow4AIPackagingLearningsAndMarkUploaded(t *testing.T) {
	baseDir := t.TempDir()
	cacheMgr := cache.NewManager(t.TempDir())
	mediaSrv, err := media.Start()
	if err != nil {
		t.Fatalf("media.Start failed: %v", err)
	}
	defer mediaSrv.Close()

	skillStore := store.NewSkillStore(baseDir, filepath.Join(t.TempDir(), "short-flow"))
	if _, err := skillStore.EnsureFiles(); err != nil {
		t.Fatalf("EnsureFiles failed: %v", err)
	}

	tracker := tasks.NewTracker(nil)
	svc, err := NewService(baseDir, cacheMgr, mediaSrv, tracker)
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	svc.now = func() time.Time { return time.Date(2026, 12, 13, 0, 10, 0, 0, time.UTC) }

	md := newMockDrive()
	ctx := context.Background()
	layout, err := svc.BootstrapRoot(ctx, md, "", "ShortFlow", "editor-1")
	if err != nil {
		t.Fatalf("BootstrapRoot failed: %v", err)
	}
	shortDir := md.putFolder(layout.EditorIDs["editor-1"], "morning-hook")
	md.putFile(shortDir.ID, "v1.mp4", []byte("SHORT_VIDEO_BYTES"))
	if _, err := svc.SyncAll(ctx, md, layout.RootID, "ShortFlow", "editor-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApproveDraft(ctx, md, "morning-hook", 1); err != nil {
		t.Fatal(err)
	}

	var capturedReqs []ai.RunRequest
	runner := &stubAgentRunner{
		fn: func(ctx context.Context, req ai.RunRequest) (ai.RunResult, error) {
			capturedReqs = append(capturedReqs, req)
			if req.OnProgress != nil {
				req.OnProgress(ai.ProgressEvent{StepType: "thinking", Detail: "Inspecting 29s clip..."})
			}
			// Simulate stale conversation fallback on the 2nd invocation if requested.
			if req.ConversationID == "conv-stale" {
				return ai.RunResult{}, os.ErrNotExist
			}
			return ai.RunResult{
				ConversationID: "conv-123",
				Meta: ai.MetaData{
					SchemaVersion:      1,
					ShortID:            req.ShortID,
					SelectedTitleIndex: 0,
					Titles: []string{
						"Why Your Morning Routine Fails",
						"Stop Doing This at 7 AM",
						"Fix Your Morning in 30 Seconds",
					},
					Title:              "Why Your Morning Routine Fails",
					Description:        "Quick breakdown.\n\n#Shorts",
					Tags:               []string{"morning", "habits", "shorts"},
					PinnedComment:      "Which one will you try tomorrow?",
					AnalyticsRationale: "Top channel Shorts favor curiosity-gap 'Why' framing.",
					AgentID:            req.Agent.ID,
					GeneratedAt:        "2026-12-13T00:10:00Z",
				},
			}, nil
		},
	}
	svc.ConfigureAI(skillStore, runner, nil)

	// 1. Run agent packaging with AIBrief + ExtraDirs + Effort -> ensures cache, writes context.json, uploads meta.json + metadata.txt.
	extraDir := t.TempDir()
	var activityCount int
	ag := store.DefaultAgents()[0]
	snap, err := svc.RunAgentPackaging(ctx, md, ag, "", "morning-hook", RunAgentOptions{
		Effort:           "low",
		ExtraContextDirs: []string{extraDir},
		Brief: &AIBrief{
			PresetID:    "tutorial",
			AngleNotes:  "Focus on the 7 AM coffee timing mistake",
			ScriptNotes: "Mention circadian rhythm",
			StyleChips:  []string{"Outcome-First"},
		},
		OnActivity: func(ev ai.ProgressEvent) { activityCount++ },
	})
	if err != nil {
		t.Fatalf("RunAgentPackaging failed: %v", err)
	}
	if len(snap.ToBeUploaded) != 1 || snap.ToBeUploaded[0].AIStatus != AIDone || snap.ToBeUploaded[0].Meta == nil {
		t.Fatalf("unexpected ToBeUploaded after RunAgentPackaging: %+v", snap.ToBeUploaded)
	}
	if snap.ToBeUploaded[0].LastConversationID != "conv-123" || snap.ToBeUploaded[0].AIBrief == nil || activityCount == 0 {
		t.Fatalf("expected LastConversationID, AIBrief, and activity events: %+v (%d)", snap.ToBeUploaded[0], activityCount)
	}
	capturedReq := capturedReqs[0]
	if capturedReq.Effort != "low" || len(capturedReq.ExtraDirs) != 1 || !strings.Contains(capturedReq.Prompt, "7 AM coffee timing mistake") {
		t.Fatalf("expected brief/effort/extraDirs forwarded: %+v", capturedReq)
	}
	if _, err := os.Stat(capturedReq.ContextPath); err != nil {
		t.Fatalf("expected context.json written at %s: %v", capturedReq.ContextPath, err)
	}

	// Verify meta.json and metadata.txt exist on Drive.
	tbuChildren, _ := md.ListChildren(ctx, snap.ToBeUploaded[0].DriveFolderID)
	hasMeta, hasTxt := false, false
	for _, c := range tbuChildren {
		if c.Name == "meta.json" {
			hasMeta = true
		}
		if c.Name == "metadata.txt" {
			hasTxt = true
		}
	}
	if !hasMeta || !hasTxt {
		t.Fatalf("expected meta.json and metadata.txt on Drive, got %+v", tbuChildren)
	}

	// 2. Client picks alternate title #2, edits description, tags reason "Too clickbaity", and marks Ready -> logs learning entry.
	editedMeta := *snap.ToBeUploaded[0].Meta
	editedMeta.SelectedTitleIndex = 1
	editedMeta.Title = editedMeta.Titles[1]
	editedMeta.Description = "Updated CTA\n\n#Shorts"
	snap, err = svc.SaveShortMetadata(ctx, md, "morning-hook", editedMeta, true, []string{"Too clickbaity"})
	if err != nil {
		t.Fatalf("SaveShortMetadata failed: %v", err)
	}
	if snap.ToBeUploaded[0].AIStatus != AIReady || !snap.ToBeUploaded[0].Meta.ClientEdited {
		t.Fatalf("expected AIReady + ClientEdited=true, got %+v", snap.ToBeUploaded[0])
	}

	// 3. Re-run with regeneration feedback -> reuses LastConversationID ("conv-123") + appends feedback.
	snap, err = svc.RunAgentPackaging(ctx, md, ag, "", "morning-hook", RunAgentOptions{
		RegenerationNote: "Make titles shorter and punchier",
	})
	if err != nil {
		t.Fatalf("Regenerate RunAgentPackaging failed: %v", err)
	}
	if capturedReqs[1].ConversationID != "conv-123" || !strings.Contains(capturedReqs[1].Prompt, "Make titles shorter and punchier") {
		t.Fatalf("expected second run to reuse ConversationID with refinement prompt: %+v", capturedReqs[1])
	}
	if len(snap.ToBeUploaded[0].Meta.RegenerationFeedback) != 1 {
		t.Fatalf("expected regeneration feedback preserved: %+v", snap.ToBeUploaded[0].Meta)
	}

	// 4. Mark as Uploaded -> moves Drive bundle to Uploaded/, relocates cache, logs "uploaded" learning.
	snap, err = svc.MarkAsUploaded(ctx, md, "morning-hook", "https://youtube.com/shorts/abc123")
	if err != nil {
		t.Fatalf("MarkAsUploaded failed: %v", err)
	}
	if len(snap.ToBeUploaded) != 0 || len(snap.Uploaded) != 1 {
		t.Fatalf("expected 0 ToBeUploaded and 1 Uploaded, got tbu=%d up=%d", len(snap.ToBeUploaded), len(snap.Uploaded))
	}
	up := snap.Uploaded[0]
	if up.YouTubeURL != "https://youtube.com/shorts/abc123" || up.Meta == nil || !up.Versions[0].Cached {
		t.Fatalf("unexpected Uploaded item: %+v", up)
	}

	learnings, err := skillStore.ReadRecentLearnings(10)
	if err != nil || len(learnings) < 3 || len(learnings[0].ReasonTags) != 1 {
		t.Fatalf("expected >= 3 learning entries with ReasonTags, got %+v (%v)", learnings, err)
	}

	// 5. Verify external manual meta.json import works cleanly too.
	shortDir2 := md.putFolder(layout.EditorIDs["editor-1"], "manual-pack")
	md.putFile(shortDir2.ID, "v1.mp4", []byte("MANUAL_VIDEO"))
	if _, err := svc.SyncAll(ctx, md, layout.RootID, "ShortFlow", "editor-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApproveDraft(ctx, md, "manual-pack", 1); err != nil {
		t.Fatal(err)
	}
	promptInfo, err := svc.PrepareAgentPrompt(ctx, md, "manual-pack", "", nil)
	if err != nil || !strings.Contains(promptInfo.Prompt, "manual-pack") {
		t.Fatalf("PrepareAgentPrompt failed: %v", err)
	}
	if err := os.WriteFile(promptInfo.OutputPath, []byte(`{"titles":["Manual Title 1","Manual Title 2"],"description":"Desc","tags":["shorts"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	snap, found, err := svc.ImportExternalBundleMeta(ctx, md, "manual-pack")
	if err != nil || !found || snap.ToBeUploaded[0].AIStatus != AIDone {
		t.Fatalf("ImportExternalBundleMeta failed: found=%v err=%v (%+v)", found, err, snap.ToBeUploaded)
	}

	// 6. Send manual-pack back from ToBeUploaded to Drafts with a revision note.
	snap, err = svc.ReturnToDrafts(ctx, md, "manual-pack", "Need tighter caption sync")
	if err != nil || len(snap.ToBeUploaded) != 0 || len(snap.Drafts) != 1 {
		t.Fatalf("ReturnToDrafts failed: %v (tbu=%d drafts=%d)", err, len(snap.ToBeUploaded), len(snap.Drafts))
	}
	if snap.Drafts[0].Stage != StageDraftChangesRequested || len(snap.Drafts[0].FeedbackRounds) != 1 {
		t.Fatalf("expected restored draft in Changes Requested with reason feedback, got %+v", snap.Drafts[0])
	}

	// 7. Auto-fill 4 compact BrandProfile fields via Channel Audit skill.
	runner.jsonFn = func(ctx context.Context, req ai.RunRequest) (ai.RawRunResult, error) {
		if req.OnProgress != nil {
			req.OnProgress(ai.ProgressEvent{StepType: "tool_call", Detail: "Reading YT Analytics"})
		}
		return ai.RawRunResult{
			JSON: []byte(`{"nicheAndAudience":"Creators building micro-tools","winningExamples":["Why 1 binary beats 10 services"],"avoidAndCta":"No hype caps. Keep Shorts link-free.","analyticsNotes":"Under 55-char titles hold 82% Viewed.","titleTargetChars":60,"includeShortsTag":true}`),
		}, nil
	}
	auditProf, auditMD, err := svc.RunChannelAudit(ctx, md, ag, "", "low", "@CreatorHandle", nil, nil)
	if err != nil || auditProf.NicheAndAudience == "" || len(auditProf.WinningExamples) != 1 || !strings.Contains(auditMD, "82% Viewed") {
		t.Fatalf("RunChannelAudit failed: err=%v prof=%+v md=%s", err, auditProf, auditMD)
	}
}
