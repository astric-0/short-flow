package tasks

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// Kind identifies the category of background work shown in the seamless title bar.
type Kind string

const (
	KindSync   Kind = "sync"
	KindCache  Kind = "cache"
	KindUpload Kind = "upload"
	KindAgent  Kind = "agent"
	KindUpdate Kind = "update"
)

// Status represents a background task lifecycle state.
type Status string

const (
	StatusRunning  Status = "running"
	StatusDone     Status = "done"
	StatusFailed   Status = "failed"
	StatusCanceled Status = "canceled"
)

// Task describes one background operation surfaced in the title-bar Activity Pill.
type Task struct {
	ID          string `json:"id"`
	Kind        Kind   `json:"kind"`
	Title       string `json:"title"`
	Detail      string `json:"detail"`
	ShortID     string `json:"shortId,omitempty"`
	Stage       string `json:"stage,omitempty"`
	Progress    int    `json:"progress"` // 0..100, or -1 for indeterminate
	Status      Status `json:"status"`
	Cancellable bool   `json:"cancellable"`
	Error       string `json:"error,omitempty"`
	StartedAt   string `json:"startedAt"`
	EndedAt     string `json:"endedAt,omitempty"`
}

type taskEntry struct {
	task      Task
	cancel    context.CancelFunc
	startedAt time.Time
	seq       uint64
}

// Tracker manages concurrent background tasks and emits immutable snapshots on state changes.
type Tracker struct {
	mu       sync.Mutex
	entries  map[string]*taskEntry
	seq      atomic.Uint64
	maxDone  int
	onChange func([]Task)
	now      func() time.Time
}

// NewTracker creates a Tracker invoking onChange (if non-nil) outside its mutex.
func NewTracker(onChange func([]Task)) *Tracker {
	return &Tracker{
		entries:  make(map[string]*taskEntry),
		maxDone:  20,
		onChange: onChange,
		now:      time.Now,
	}
}

// Start registers a new running task and returns its ID and derived context.
func (t *Tracker) Start(parent context.Context, kind Kind, title, detail, shortID, stage string, progress int, cancellable bool) (string, context.Context) {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	seq := t.seq.Add(1)
	id := fmt.Sprintf("task-%d", seq)
	now := t.now().UTC()

	task := Task{
		ID:          id,
		Kind:        kind,
		Title:       title,
		Detail:      detail,
		ShortID:     shortID,
		Stage:       stage,
		Progress:    clampProgress(progress),
		Status:      StatusRunning,
		Cancellable: cancellable,
		StartedAt:   now.Format(time.RFC3339),
	}

	t.mu.Lock()
	t.entries[id] = &taskEntry{
		task:      task,
		cancel:    cancel,
		startedAt: now,
		seq:       seq,
	}
	snapshot := t.snapshotLocked()
	t.mu.Unlock()

	t.emit(snapshot)
	return id, ctx
}

// UpdateProgress updates a running task's progress and detail message.
func (t *Tracker) UpdateProgress(id string, progress int, detail string) {
	t.mu.Lock()
	entry, ok := t.entries[id]
	if !ok || entry.task.Status != StatusRunning {
		t.mu.Unlock()
		return
	}
	entry.task.Progress = clampProgress(progress)
	if detail != "" {
		entry.task.Detail = detail
	}
	snapshot := t.snapshotLocked()
	t.mu.Unlock()

	t.emit(snapshot)
}

// Complete marks a running task as done.
func (t *Tracker) Complete(id, detail string) {
	t.finish(id, StatusDone, 100, detail, "")
}

// Fail marks a running task as failed (or canceled if err is context.Canceled).
func (t *Tracker) Fail(id string, err error) {
	if err == nil {
		t.Complete(id, "")
		return
	}
	if err == context.Canceled {
		t.finish(id, StatusCanceled, -1, "Canceled", "")
		return
	}
	t.finish(id, StatusFailed, -1, "", err.Error())
}

// Cancel requests cancellation for a cancellable running task.
func (t *Tracker) Cancel(id string) bool {
	t.mu.Lock()
	entry, ok := t.entries[id]
	if !ok || entry.task.Status != StatusRunning || !entry.task.Cancellable {
		t.mu.Unlock()
		return false
	}
	cancel := entry.cancel
	entry.task.Status = StatusCanceled
	entry.task.Detail = "Canceled"
	entry.task.EndedAt = t.now().UTC().Format(time.RFC3339)
	t.pruneDoneLocked()
	snapshot := t.snapshotLocked()
	t.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	t.emit(snapshot)
	return true
}

// List returns a sorted snapshot (running tasks first, newest first).
func (t *Tracker) List() []Task {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.snapshotLocked()
}

func (t *Tracker) finish(id string, status Status, progress int, detail, errMsg string) {
	t.mu.Lock()
	entry, ok := t.entries[id]
	if !ok || entry.task.Status != StatusRunning {
		t.mu.Unlock()
		return
	}
	cancel := entry.cancel
	entry.task.Status = status
	if progress >= 0 {
		entry.task.Progress = clampProgress(progress)
	}
	if detail != "" {
		entry.task.Detail = detail
	}
	if errMsg != "" {
		entry.task.Error = errMsg
	}
	entry.task.EndedAt = t.now().UTC().Format(time.RFC3339)
	t.pruneDoneLocked()
	snapshot := t.snapshotLocked()
	t.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	t.emit(snapshot)
}

func (t *Tracker) pruneDoneLocked() {
	if t.maxDone <= 0 {
		return
	}
	var finished []*taskEntry
	for _, e := range t.entries {
		if e.task.Status != StatusRunning {
			finished = append(finished, e)
		}
	}
	if len(finished) <= t.maxDone {
		return
	}
	sort.Slice(finished, func(i, j int) bool {
		return finished[i].seq < finished[j].seq
	})
	excess := len(finished) - t.maxDone
	for i := 0; i < excess; i++ {
		delete(t.entries, finished[i].task.ID)
	}
}

func (t *Tracker) snapshotLocked() []Task {
	items := make([]*taskEntry, 0, len(t.entries))
	for _, e := range t.entries {
		items = append(items, e)
	}
	sort.Slice(items, func(i, j int) bool {
		iRun := items[i].task.Status == StatusRunning
		jRun := items[j].task.Status == StatusRunning
		if iRun != jRun {
			return iRun
		}
		return items[i].seq > items[j].seq
	})
	out := make([]Task, len(items))
	for i, e := range items {
		out[i] = e.task
	}
	return out
}

func (t *Tracker) emit(snapshot []Task) {
	if t.onChange != nil {
		t.onChange(snapshot)
	}
}

func clampProgress(p int) int {
	if p < -1 {
		return -1
	}
	if p > 100 {
		return 100
	}
	return p
}
