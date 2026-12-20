package ai

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"short-flow/internal/store"
	"strings"
	"testing"
	"time"
)

func TestHelperAgentProcess(t *testing.T) {
	if os.Getenv("SHORTFLOW_AI_HELPER") != "1" {
		return
	}
	mode := os.Getenv("SHORTFLOW_HELPER_MODE")
	outPath := os.Getenv("SHORTFLOW_HELPER_OUT")
	_, _ = io.ReadAll(os.Stdin)

	switch mode {
	case "write_file":
		payload := `{"schemaVersion":1,"shortId":"hook-1","selectedTitleIndex":1,"titles":["Title A","Title B","Title C"],"description":"Desc","tags":["shorts","dev"],"pinnedComment":"Which one?","analyticsRationale":"Checked analytics."}`
		_ = os.WriteFile(outPath, []byte(payload), 0o644)
	case "agy_stdout":
		fmt.Println("warning: startup notice")
		fmt.Println(`{"conversation_id":"conv-1","status":"success","response":"Here is your metadata:\n` + "```json" + `\n{\"titles\":[\"Stdout Win 1\",\"Stdout Win 2\"],\"description\":\"From stdout\",\"tags\":[\"yt\",\"shorts\"],\"pinnedComment\":\"Drop thoughts\",\"analyticsRationale\":\"Matched top hook.\"}\n` + "```" + `"}`)
	case "agy_stream":
		fmt.Println(`{"event":"init","conversation_id":"conv-stream-42","init":{"cwd":"."}}`)
		fmt.Println(`{"event":"step_update","step_update":{"conversation_id":"conv-stream-42","step_index":0,"state":"DONE","step_type":"user_input"}}`)
		fmt.Println(`{"event":"step_update","step_update":{"conversation_id":"conv-stream-42","step_index":1,"state":"ACTIVE","step_type":"tool_call","tool_name":"view_file","path":"demo.mp4"}}`)
		fmt.Println(`{"event":"step_update","step_update":{"conversation_id":"conv-stream-42","step_index":2,"state":"ACTIVE","step_type":"agent_response","text_delta":"..."}}`)
		fmt.Println(`{"event":"result","result":{"conversation_id":"conv-stream-42","status":"SUCCESS","response":"{\"titles\":[\"Stream Title 1\",\"Stream Title 2\"],\"description\":\"Stream desc\",\"tags\":[\"shorts\"],\"pinnedComment\":\"Hi\",\"analyticsRationale\":\"Stream rationale\"}","duration_seconds":1.25}}`)
	case "audit_stream":
		fmt.Println(`{"event":"init","conversation_id":"audit-conv-1","init":{"cwd":"."}}`)
		fmt.Println(`{"event":"result","result":{"conversation_id":"audit-conv-1","status":"SUCCESS","response":"{\"nicheAndAudience\":\"Tech devs\",\"winningExamples\":[\"Why Go wins\"],\"avoidAndCta\":\"No clickbait\",\"analyticsNotes\":\"Top Shorts stay under 55 chars\"}"}}`)
	case "sleep":
		time.Sleep(10 * time.Second)
	}
	os.Exit(0)
}

func TestExtractJSONAndParseMeta(t *testing.T) {
	raw := "Thinking...\n```json\n{\"titles\":[\"One\",\"Two\"],\"description\":\"Desc\",\"tags\":[\"a\",\"b\"]}\n```"
	obj, err := ExtractJSONObject(raw)
	if err != nil {
		t.Fatalf("ExtractJSONObject failed: %v", err)
	}
	meta, err := ParseAndNormalizeMeta(obj, "agy", "demo-short", []string{"shorter title"}, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("ParseAndNormalizeMeta failed: %v", err)
	}
	if meta.Title != "One" || len(meta.Titles) != 2 || len(meta.RegenerationFeedback) != 1 {
		t.Fatalf("unexpected normalized meta: %+v", meta)
	}
}

func TestCLIRunnerFileOutputStdoutFallbackAndCancel(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	lookPath := func(name string) (string, error) { return exe, nil }
	runner := NewCLIRunner(lookPath, nil)

	bundle := t.TempDir()
	outPath := filepath.Join(bundle, "meta.json")
	ag := store.AgentConfig{
		ID:           "agy",
		Command:      "agy",
		RunArgs:      []string{"-test.run=^TestHelperAgentProcess$"},
		PromptVia:    "stdin",
		OutputFormat: "agy-json",
	}

	// 1. Agent writes meta.json directly to disk.
	res1, err := runner.Run(context.Background(), RunRequest{
		Agent:      ag,
		BundleDir:  bundle,
		OutputPath: outPath,
		ShortID:    "hook-1",
		Prompt:     "package video",
		ExtraEnv: []string{
			"SHORTFLOW_AI_HELPER=1",
			"SHORTFLOW_HELPER_MODE=write_file",
			"SHORTFLOW_HELPER_OUT=" + outPath,
		},
	})
	if err != nil {
		t.Fatalf("write_file run failed: %v", err)
	}
	if res1.Meta.Title != "Title B" || res1.Meta.SelectedTitleIndex != 1 {
		t.Fatalf("unexpected res1: %+v", res1)
	}

	// 2. Agent prints AgyResult JSON to stdout without writing disk.
	outPath2 := filepath.Join(t.TempDir(), "meta.json")
	res2, err := runner.Run(context.Background(), RunRequest{
		Agent:      ag,
		BundleDir:  filepath.Dir(outPath2),
		OutputPath: outPath2,
		ShortID:    "hook-2",
		Prompt:     "package video",
		ExtraEnv: []string{
			"SHORTFLOW_AI_HELPER=1",
			"SHORTFLOW_HELPER_MODE=agy_stdout",
		},
	})
	if err != nil {
		t.Fatalf("agy_stdout run failed: %v", err)
	}
	if res2.Meta.Title != "Stdout Win 1" || len(res2.Meta.Tags) != 2 || res2.ConversationID != "conv-1" {
		t.Fatalf("unexpected res2: %+v", res2)
	}
	if raw, rErr := os.ReadFile(outPath2); rErr != nil || !strings.Contains(string(raw), "Stdout Win 1") {
		t.Fatalf("expected runner to persist meta.json from stdout fallback: %v (%s)", rErr, string(raw))
	}

	// 2b. Agent streams NDJSON events via stream-json and emits progress updates + conversation ID.
	outPathStream := filepath.Join(t.TempDir(), "meta.json")
	var steps []ProgressEvent
	streamAg := ag
	streamAg.OutputFormat = "agy-stream"
	resStream, err := runner.Run(context.Background(), RunRequest{
		Agent:      streamAg,
		BundleDir:  filepath.Dir(outPathStream),
		OutputPath: outPathStream,
		ShortID:    "hook-stream",
		Prompt:     "package video",
		OnProgress: func(ev ProgressEvent) { steps = append(steps, ev) },
		ExtraEnv: []string{
			"SHORTFLOW_AI_HELPER=1",
			"SHORTFLOW_HELPER_MODE=agy_stream",
		},
	})
	if err != nil {
		t.Fatalf("agy_stream run failed: %v", err)
	}
	if resStream.ConversationID != "conv-stream-42" || resStream.Meta.Title != "Stream Title 1" || len(steps) < 3 {
		t.Fatalf("unexpected stream result=%+v steps=%+v", resStream, steps)
	}

	// 2c. RunJSON extracts arbitrary JSON for channel-audit prompts cleanly.
	auditRes, err := runner.RunJSON(context.Background(), RunRequest{
		Agent:      streamAg,
		BundleDir:  t.TempDir(),
		OutputPath: filepath.Join(t.TempDir(), "audit-output.json"),
		ShortID:    "channel-audit",
		Prompt:     "audit channel",
		ExtraEnv: []string{
			"SHORTFLOW_AI_HELPER=1",
			"SHORTFLOW_HELPER_MODE=audit_stream",
		},
	})
	if err != nil || auditRes.ConversationID != "audit-conv-1" || !strings.Contains(string(auditRes.JSON), "Why Go wins") {
		t.Fatalf("RunJSON failed: %+v (%v)", auditRes, err)
	}

	// Verify buildCLIArgs injects --effort, --conversation, and valid ExtraDirs cleanly.
	extraDir := t.TempDir()
	built := buildCLIArgs(RunRequest{
		Agent:          store.DefaultAgents()[0],
		BundleDir:      bundle,
		SkillDir:       bundle,
		ExtraDirs:      []string{extraDir},
		Effort:         "low",
		ConversationID: "conv-stream-42",
		SettingsPath:   "C:\\tmp\\studio-settings.json",
	})
	joinedArgs := strings.Join(built, " ")
	for _, want := range []string{"--effort low", "--conversation conv-stream-42", "--settings C:\\tmp\\studio-settings.json", "--add-dir " + extraDir} {
		if !strings.Contains(joinedArgs, want) {
			t.Fatalf("expected %q in built args %q", want, joinedArgs)
		}
	}

	// Verify MCP permission denial detection from stream_update.
	var gotProg ProgressEvent
	col := streamCollector{
		req: RunRequest{
			OnProgress: func(ev ProgressEvent) { gotProg = ev },
		},
	}
	col.handleLine(`{"event":"step_update","step_update":{"conversation_id":"c1","step_index":4,"state":"ERROR","step_type":"tool","tool_name":"call_mcp_tool","error":"Permission denied for MCP tool","tool_info":{"name":"call_mcp_tool","parameters":{"ServerName":"photopea","ToolName":"photopea_list_fonts"}}}}`)
	if gotProg.DeniedRule != "mcp(photopea/*)" || gotProg.ServerName != "photopea" {
		t.Fatalf("expected DeniedRule=mcp(photopea/*), got %+v", gotProg)
	}
	stderrRule, _ := DetectStderrPermissionDenial(
		`jetski: no output produced — a tool required the "mcp" permission that headless mode cannot prompt for, so it was auto-denied. Add an allow-rule under permissions.allow in settings.json (e.g. mcp(<target>)).`,
		"call_mcp_tool", "photopea", "photopea_create_document", "", "",
	)
	if stderrRule != "mcp(photopea/*)" {
		t.Fatalf("expected DetectStderrPermissionDenial=mcp(photopea/*), got %q", stderrRule)
	}

	// 3. Context cancellation terminates subprocess cleanly.
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	_, err = runner.Run(ctx, RunRequest{
		Agent:      ag,
		BundleDir:  bundle,
		OutputPath: filepath.Join(t.TempDir(), "meta.json"),
		ShortID:    "hook-3",
		ExtraEnv: []string{
			"SHORTFLOW_AI_HELPER=1",
			"SHORTFLOW_HELPER_MODE=sleep",
		},
	})
	if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation error, got %v", err)
	}
}
