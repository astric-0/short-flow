package tasks

import (
	"context"
	"errors"
	"sync"
	"testing"
)

func TestTrackerLifecycleAndCancellation(t *testing.T) {
	var mu sync.Mutex
	var events [][]Task
	tr := NewTracker(func(snapshot []Task) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, snapshot)
	})

	id1, ctx1 := tr.Start(context.Background(), KindCache, "Caching hook-v2.mp4", "0 / 18 MB", "hook-v2", "drafts", 0, true)
	tr.UpdateProgress(id1, 55, "10 / 18 MB")

	id2, _ := tr.Start(context.Background(), KindAgent, "agy packaging intro", "Running", "intro", "to_be_uploaded", -1, true)
	tr.Complete(id2, "meta.json ready")

	if !tr.Cancel(id1) {
		t.Fatal("expected running cancellable task to cancel")
	}
	if ctx1.Err() == nil {
		t.Fatal("expected canceled task context to report cancellation")
	}
	// Duplicate cancel should return false.
	if tr.Cancel(id1) {
		t.Fatal("expected duplicate cancel to return false")
	}

	id3, _ := tr.Start(context.Background(), KindSync, "Syncing Drive", "Checking drafts", "", "", -1, false)
	if tr.Cancel(id3) {
		t.Fatal("expected non-cancellable task not to cancel")
	}
	tr.Fail(id3, errors.New("network timeout"))

	list := tr.List()
	if len(list) != 3 {
		t.Fatalf("expected 3 tasks, got %d", len(list))
	}
	if list[0].ID != id3 || list[0].Status != StatusFailed || list[0].Error != "network timeout" {
		t.Fatalf("unexpected newest task: %+v", list[0])
	}

	mu.Lock()
	defer mu.Unlock()
	if len(events) < 5 {
		t.Fatalf("expected >= 5 state emission snapshots, got %d", len(events))
	}
}
