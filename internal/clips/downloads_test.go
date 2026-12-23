package clips

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseBatchURLInput(t *testing.T) {
	raw := `
# comment line
https://youtu.be/dQw4w9WgXcQ
https://www.youtube.com/watch?v=VlSrzIZJ1hA 14:22-14:58
https://youtu.be/dCf00ZUUqaQ 1:05:10-1:06:00 | Clutch Moment
https://vimeo.com/12345
`
	items, errs := ParseBatchURLInput(raw)
	if len(items) != 3 {
		t.Fatalf("expected 3 valid items, got %d (%v)", len(items), items)
	}
	if len(errs) != 1 {
		t.Fatalf("expected 1 invalid line error, got %v", errs)
	}
	if items[1].StartSec != 862 || items[1].EndSec != 898 {
		t.Fatalf("unexpected range on item 1: %+v", items[1])
	}
	if items[2].Title != "Clutch Moment" || items[2].StartSec != 3910 {
		t.Fatalf("unexpected item 2: %+v", items[2])
	}
}

func TestDownloadManagerParallelAndStartNow(t *testing.T) {
	base := t.TempDir()
	dm, err := NewDownloadManager(base, filepath.Join(base, "dl"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	var curRunning atomic.Int32
	var maxObserved atomic.Int32
	release := make(chan struct{})
	var mu sync.Mutex
	started := map[string]bool{}

	dm.runDownloadFn = func(ctx context.Context, item DownloadItem, onProgress func(int, string, string, string)) (string, string, error) {
		n := curRunning.Add(1)
		for {
			prev := maxObserved.Load()
			if n <= prev || maxObserved.CompareAndSwap(prev, n) {
				break
			}
		}
		mu.Lock()
		started[item.VideoID] = true
		mu.Unlock()
		onProgress(50, "2.0MiB/s", "00:05", "Downloading 50%")
		select {
		case <-release:
			curRunning.Add(-1)
			return item.VideoID + ".mp4", filepath.Join(base, item.VideoID+".mp4"), nil
		case <-ctx.Done():
			curRunning.Add(-1)
			return "", "", ctx.Err()
		}
	}

	// Default maxParallel = 2: enqueue 3 items -> only 2 start automatically.
	st, errs := dm.EnqueueStandalone(
		"https://youtu.be/aaaaaaaaaaa\nhttps://youtu.be/bbbbbbbbbbb\nhttps://youtu.be/ccccccccccc",
		filepath.Join(base, "dl"),
		1,
	)
	if len(errs) != 0 {
		t.Fatalf("unexpected parse errors: %v", errs)
	}
	time.Sleep(80 * time.Millisecond)
	if got := maxObserved.Load(); got != 2 {
		t.Fatalf("expected exactly 2 running concurrently by default, got %d", got)
	}

	// Find the still-queued 3rd item and trigger StartNow to bypass limit.
	var queuedID string
	for _, it := range dm.State().Items {
		if it.Status == DLQueued {
			queuedID = it.ID
			break
		}
	}
	if queuedID == "" {
		t.Fatalf("expected 1 item queued, state=%+v", st)
	}
	dm.StartNow(queuedID)
	time.Sleep(80 * time.Millisecond)
	if got := maxObserved.Load(); got != 3 {
		t.Fatalf("expected StartNow to run 3rd download concurrently, got max=%d", got)
	}

	close(release)
	time.Sleep(100 * time.Millisecond)
	final := dm.State()
	if final.CompletedCount != 3 || final.RunningCount != 0 {
		t.Fatalf("expected all 3 completed, got %+v", final)
	}
}
