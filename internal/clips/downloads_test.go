package clips

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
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
	if got := dm.State(); got.MaxParallel != DefaultMaxParallel || got.DefaultFragments != DefaultConcurrentFragments {
		t.Fatalf("expected default maxParallel=%d fragments=%d, got %+v", DefaultMaxParallel, DefaultConcurrentFragments, got)
	}
	// Disable inter-job stagger for this concurrency-slot test and raise parallel limit to 2.
	dm.mu.Lock()
	dm.interJobCooldown = 0
	dm.mu.Unlock()
	dm.SetMaxParallel(2)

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

	// With maxParallel = 2: enqueue 3 items -> only 2 start automatically.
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
		t.Fatalf("expected exactly 2 running concurrently, got %d", got)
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

func TestDownloadManagerMigrationAndFragmentsPersistence(t *testing.T) {
	base := t.TempDir()
	storePath := filepath.Join(base, "clips_downloads.json")
	// Legacy v1 store had maxParallel=2 (old default) and no storeVersion -> migrates to 1.
	if err := os.WriteFile(storePath, []byte(`{"maxParallel":2,"defaultOutDir":"dl","items":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	dm, err := NewDownloadManager(base, filepath.Join(base, "dl"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if dm.State().MaxParallel != 1 || dm.State().DefaultFragments != 2 {
		t.Fatalf("expected migration to maxParallel=1 fragments=2, got %+v", dm.State())
	}

	// Set fragments to 1 and maxParallel clamped at 3 (passing 99 -> 3).
	dm.SetDefaultFragments(1)
	dm.SetMaxParallel(99)
	if st := dm.State(); st.MaxParallel != 3 || st.DefaultFragments != 1 {
		t.Fatalf("expected clamped maxParallel=3 and fragments=1, got %+v", st)
	}

	dm.runDownloadFn = func(ctx context.Context, item DownloadItem, _ func(int, string, string, string)) (string, string, error) {
		return item.VideoID + ".mp4", filepath.Join(base, item.VideoID+".mp4"), nil
	}
	st, errs := dm.EnqueueStandalone("https://youtu.be/aaaaaaaaaaa", "", 0)
	if len(errs) != 0 || len(st.Items) != 1 || st.Items[0].ConcurrentFragments != 1 {
		t.Fatalf("expected item to snapshot concurrentFragments=1, got %+v errs=%v", st, errs)
	}
	for i := 0; i < 40; i++ {
		if dm.State().RunningCount == 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func TestDownloadManagerCooldownAndRateLimitBackoff(t *testing.T) {
	base := t.TempDir()
	dm, err := NewDownloadManager(base, filepath.Join(base, "dl"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	var sleepCalls []time.Duration
	var sleepDetails []string
	var mu sync.Mutex
	var clockMu sync.Mutex
	curTime := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	var calls atomic.Int32
	gateSecondSleep := make(chan struct{})
	inSecondSleep := make(chan struct{})

	dm.mu.Lock()
	dm.interJobCooldown = 2 * time.Second
	dm.rateLimitCooldown = 20 * time.Second
	dm.now = func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return curTime
	}
	dm.sleepFn = func(ctx context.Context, d time.Duration) error {
		detail := ""
		for _, it := range dm.State().Items {
			if it.Status == DLDownloading {
				detail = it.Detail
				break
			}
		}
		clockMu.Lock()
		curTime = curTime.Add(d)
		clockMu.Unlock()

		mu.Lock()
		sleepCalls = append(sleepCalls, d)
		sleepDetails = append(sleepDetails, detail)
		callIdx := len(sleepCalls)
		mu.Unlock()
		if callIdx == 2 {
			close(inSecondSleep)
			select {
			case <-gateSecondSleep:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return nil
	}
	dm.mu.Unlock()

	dm.runDownloadFn = func(ctx context.Context, item DownloadItem, _ func(int, string, string, string)) (string, string, error) {
		n := calls.Add(1)
		if n == 1 {
			return "", "", errors.New("YouTube rate-limited requests (HTTP 429 / sign-in required)")
		}
		return item.VideoID + ".mp4", filepath.Join(base, item.VideoID+".mp4"), nil
	}

	// Queue 3 items with MaxParallel=1:
	// 1) Item A starts immediately (0 sleeps) and fails with 429 -> triggers 20s rate-limit cooldown.
	// 2) Item B sleeps ~20s (verified via sleepDetails containing "Rate-limit cooldown"), then succeeds -> triggers 2s stagger.
	// 3) Item C enters ~2s sleep and gets canceled mid-cooldown.
	_, errs := dm.EnqueueStandalone(
		"https://youtu.be/aaaaaaaaaaa\nhttps://youtu.be/bbbbbbbbbbb\nhttps://youtu.be/ccccccccccc",
		filepath.Join(base, "dl"),
		0,
	)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}

	select {
	case <-inSecondSleep:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for item C cooldown sleep")
	}

	// Cancel item C while it is sleeping in cooldown.
	var itemCID string
	for _, it := range dm.State().Items {
		if it.VideoID == "ccccccccccc" {
			itemCID = it.ID
			break
		}
	}
	dm.Cancel(itemCID)
	for i := 0; i < 60; i++ {
		dm.mu.Lock()
		pendingCancels := len(dm.cancels)
		dm.mu.Unlock()
		if dm.State().RunningCount == 0 && pendingCancels == 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	mu.Lock()
	gotCalls := append([]time.Duration(nil), sleepCalls...)
	gotDetails := append([]string(nil), sleepDetails...)
	mu.Unlock()

	if len(gotCalls) != 2 {
		t.Fatalf("expected 2 cooldown sleeps (item A immediate, item B 20s, item C 2s), got %v", gotCalls)
	}
	if gotCalls[0] < 19*time.Second || !strings.Contains(gotDetails[0], "Rate-limit cooldown") {
		t.Fatalf("expected ~20s rate-limit cooldown on item B, got d=%v detail=%q", gotCalls[0], gotDetails[0])
	}
	if gotCalls[1] < 1*time.Second || gotCalls[1] > 3*time.Second {
		t.Fatalf("expected ~2s inter-job stagger on item C, got %v", gotCalls[1])
	}
	final := dm.State()
	if final.FailedCount != 1 || final.CompletedCount != 1 {
		t.Fatalf("expected 1 failed, 1 completed, 1 canceled; got %+v", final)
	}
}

func TestDownloadManagerCancelStartupAndOverlapRaces(t *testing.T) {
	base := t.TempDir()
	dm, err := NewDownloadManager(base, filepath.Join(base, "dl"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dm.mu.Lock()
	dm.interJobCooldown = 0
	dm.mu.Unlock()

	// Part 1: Cancel-before-execute startup race.
	// Claim item, call Cancel before execute() runs -> execute() must exit immediately without calling runDownloadFn.
	var staleCalls atomic.Int32
	dm.runDownloadFn = func(ctx context.Context, item DownloadItem, _ func(int, string, string, string)) (string, string, error) {
		staleCalls.Add(1)
		return item.VideoID + ".mp4", filepath.Join(base, item.VideoID+".mp4"), nil
	}

	dm.mu.Lock()
	dm.doc.Items = []DownloadItem{{
		ID:       "dl-stale",
		VideoID:  "aaaaaaaaaaa",
		URL:      "https://youtu.be/aaaaaaaaaaa",
		Title:    "Stale",
		OutDir:   filepath.Join(base, "dl"),
		Status:   DLQueued,
		Progress: 0,
	}}
	claimed := dm.claimNextLocked()
	dm.mu.Unlock()
	if len(claimed) != 1 {
		t.Fatalf("expected 1 claimed item, got %d", len(claimed))
	}
	dm.Cancel("dl-stale")
	dm.execute(claimed[0]) // synchronous call simulating delayed goroutine entry
	if staleCalls.Load() != 0 {
		t.Fatalf("canceled item should not invoke runDownloadFn, got %d calls", staleCalls.Load())
	}

	// Part 2: Cancel -> StartNow overlap while run #1 is still unwinding.
	run1Started := make(chan struct{})
	run1Canceled := make(chan struct{})
	releaseRun1Unwind := make(chan struct{})
	run2Started := make(chan struct{})
	releaseRun2 := make(chan struct{})
	var runCount atomic.Int32

	dm.runDownloadFn = func(ctx context.Context, item DownloadItem, onProgress func(int, string, string, string)) (string, string, error) {
		n := runCount.Add(1)
		if n == 1 {
			close(run1Started)
			<-ctx.Done()
			close(run1Canceled)
			<-releaseRun1Unwind // simulate slow subprocess WaitDelay teardown
			onProgress(99, "1MB/s", "00:01", "stale progress")
			return "", "", ctx.Err()
		}
		close(run2Started)
		<-releaseRun2
		return item.VideoID + ".mp4", filepath.Join(base, item.VideoID+".mp4"), nil
	}

	st, errs := dm.EnqueueStandalone("https://youtu.be/bbbbbbbbbbb", "", 0)
	if len(errs) != 0 || len(st.Items) == 0 {
		t.Fatalf("unexpected enqueue result: %+v errs=%v", st, errs)
	}
	idB := st.Items[0].ID
	<-run1Started

	// Cancel run #1, wait for its context cancellation, and immediately StartNow (run #2) BEFORE run #1 unwinds.
	dm.Cancel(idB)
	<-run1Canceled
	dm.StartNow(idB)
	<-run2Started

	// Now let run #1 unwind and exit while run #2 is active.
	close(releaseRun1Unwind)
	time.Sleep(40 * time.Millisecond)

	dm.mu.Lock()
	_, hasCancel2 := dm.cancels[idB]
	dm.mu.Unlock()
	curB := dm.State().Items[0]
	if curB.Status != DLDownloading || !hasCancel2 {
		t.Fatalf("stale run #1 corrupted active run #2: status=%s hasCancel=%v", curB.Status, hasCancel2)
	}

	// Complete run #2 cleanly.
	close(releaseRun2)
	for i := 0; i < 40; i++ {
		if dm.State().RunningCount == 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	final := dm.State().Items[0]
	if final.Status != DLCompleted {
		t.Fatalf("expected run #2 to complete, got %+v", final)
	}
}

func TestDownloadManagerRetryRefreshesDefaults(t *testing.T) {
	base := t.TempDir()
	dm, err := NewDownloadManager(base, filepath.Join(base, "dl"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dm.mu.Lock()
	dm.interJobCooldown = 0
	dm.mu.Unlock()

	var attempts atomic.Int32
	dm.runDownloadFn = func(ctx context.Context, item DownloadItem, _ func(int, string, string, string)) (string, string, error) {
		if attempts.Add(1) == 1 {
			return "", "", errors.New("boom")
		}
		return item.VideoID + ".mp4", filepath.Join(base, item.VideoID+".mp4"), nil
	}

	st, errs := dm.EnqueueStandalone("https://youtu.be/ddddddddddd", "", 0)
	if len(errs) != 0 || len(st.Items) != 1 {
		t.Fatalf("enqueue failed: %+v errs=%v", st, errs)
	}
	id := st.Items[0].ID
	for i := 0; i < 40; i++ {
		if dm.State().FailedCount == 1 && dm.State().RunningCount == 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	// User lowers quality & fragments after failure, then clicks Retry.
	dm.SetDefaultQuality("1080")
	dm.SetDefaultFragments(1)
	retried := dm.Retry(id)
	if retried.Items[0].Quality != Quality1080p || retried.Items[0].ConcurrentFragments != 1 {
		t.Fatalf("expected Retry to refresh quality=1080 and fragments=1, got %+v", retried.Items[0])
	}
	for i := 0; i < 40; i++ {
		if dm.State().CompletedCount == 1 && dm.State().RunningCount == 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
}
