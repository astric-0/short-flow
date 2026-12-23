package clips

import (
	"context"
	"encoding/json"
	"path/filepath"
	"short-flow/internal/ai"
	"short-flow/internal/store"
	"strings"
	"testing"
)

type stubClipsRunner struct {
	lastReq ai.RunRequest
	resp    []byte
	convID  string
}

func (s *stubClipsRunner) Run(_ context.Context, _ ai.RunRequest) (ai.RunResult, error) {
	return ai.RunResult{}, nil
}

func (s *stubClipsRunner) RunJSON(_ context.Context, req ai.RunRequest) (ai.RawRunResult, error) {
	s.lastReq = req
	return ai.RawRunResult{JSON: s.resp, ConversationID: s.convID}, nil
}

func TestScoutTurnAndEmojiSanitization(t *testing.T) {
	base := t.TempDir()
	cfg := Config{LocalDir: filepath.Join(base, "projects")}
	mgr, err := NewManager(base, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := mgr.CreateProject(cfg, "VOD Scout Test", "Find funny moments")
	if err != nil {
		t.Fatal(err)
	}
	proj, _, err = mgr.AddVideo(cfg, proj.ID, "https://youtu.be/dQw4w9WgXcQ", "Test Stream")
	if err != nil {
		t.Fatal(err)
	}

	replyObj := TurnResponse{
		Understanding:    "Find funny clutch highlights from the latest stream",
		Doing:            "Cross-checked transcript and chat comments",
		Next:             "Review clip bounds or pick caption style",
		AssistantMessage: "Spotted 1 strong verified clip in Test Stream.",
		Questions: []ScoutQuestion{
			{ID: "q1", Prompt: "Preferred clip length?", Options: []ScoutOption{{ID: "o1", Label: "30-45s", Recommended: true}}},
		},
		Videos: []VideoSource{
			{ID: "abcDEF12345", Title: "Discovered Stream 2", DurationSec: 1800, IngestStatus: "ready", HasTranscript: true},
		},
		Clips: []ClipItem{
			{
				VideoID:          "dQw4w9WgXcQ",
				Title:            "Fakeout Clutch",
				StartSec:         60,
				EndSec:           95,
				Tags:             []string{"funny", "clutch"},
				Reason:           "Sarcastic chat comment actually turned into a real win",
				Verification:     VerdictSarcasmOrMeme,
				VerificationNote: "Comment joked 'aimbot' because he whiffed then landed a flick.",
				Lines: []CaptionLine{
					{StartSec: 0, EndSec: 2, Speaker: "You", Text: "Nice aim bro 😂", Emojis: []string{"😂", "💀"}},
				},
			},
		},
		FollowUpPrompts: []string{"Generate clean captions for Fakeout Clutch"},
	}
	raw, _ := json.Marshal(replyObj)
	runner := &stubClipsRunner{resp: raw, convID: "conv-123"}

	res, err := mgr.RunScoutTurn(context.Background(), cfg, proj.ID, "Analyze the video I just added", "dQw4w9WgXcQ", runner, store.AgentConfig{ID: "agy"}, "", "", nil)
	if err != nil {
		t.Fatalf("RunScoutTurn: %v", err)
	}
	if !strings.Contains(runner.lastReq.Prompt, "new_video_added:dQw4w9WgXcQ") {
		t.Fatalf("expected prompt to include pending new video event")
	}
	if res.Project.HeadConversationID != "conv-123" || len(res.Project.PendingEvents) != 0 {
		t.Fatalf("expected convID saved and pending events cleared, got %+v", res.Project)
	}
	if len(res.Project.Clips) != 1 || res.Project.Clips[0].Verification != VerdictSarcasmOrMeme {
		t.Fatalf("expected 1 sarcasm clip, got %+v", res.Project.Clips)
	}
	if strings.Contains(res.Project.Clips[0].Lines[0].Text, "😂") {
		t.Fatalf("expected emoji stripped from AI dialogue line, got %q", res.Project.Clips[0].Lines[0].Text)
	}
	if len(res.Project.Videos) != 2 || res.Project.Videos[1].ID != "abcDEF12345" {
		t.Fatalf("expected discovered video auto-added to project.Videos, got %+v", res.Project.Videos)
	}
	if res.Project.Pulse.Doing == "" || len(res.Project.PendingQuestions) != 1 {
		t.Fatalf("expected pulse and interactive questions saved, got pulse=%+v q=%+v", res.Project.Pulse, res.Project.PendingQuestions)
	}
}
