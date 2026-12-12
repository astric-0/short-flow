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
	meta1, err := runner.Run(context.Background(), RunRequest{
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
	if meta1.Title != "Title B" || meta1.SelectedTitleIndex != 1 {
		t.Fatalf("unexpected meta1: %+v", meta1)
	}

	// 2. Agent prints AgyResult JSON to stdout without writing disk.
	outPath2 := filepath.Join(t.TempDir(), "meta.json")
	meta2, err := runner.Run(context.Background(), RunRequest{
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
	if meta2.Title != "Stdout Win 1" || len(meta2.Tags) != 2 {
		t.Fatalf("unexpected meta2: %+v", meta2)
	}
	if raw, rErr := os.ReadFile(outPath2); rErr != nil || !strings.Contains(string(raw), "Stdout Win 1") {
		t.Fatalf("expected runner to persist meta.json from stdout fallback: %v (%s)", rErr, string(raw))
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
