package cache

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEnsureCachedHitPromoteAndCancel(t *testing.T) {
	mgr := NewManager(t.TempDir())
	payload := strings.Repeat("0123456789abcdef", 64)
	spec := Spec{
		Stage:        "drafts",
		ShortID:      "morning-hook",
		FileName:     "v1.mp4",
		DriveFileID:  "file-1",
		ModifiedTime: "2026-12-12T10:00:00Z",
		SizeBytes:    int64(len(payload)),
	}

	downloads := 0
	var reported []int64
	path, hit, err := mgr.EnsureCached(context.Background(), spec, func(ctx context.Context, id string, w io.Writer) error {
		downloads++
		_, err := io.WriteString(w, payload)
		return err
	}, func(downloaded, total int64) {
		reported = append(reported, downloaded)
	})
	if err != nil || hit {
		t.Fatalf("expected cache miss + download, hit=%v err=%v", hit, err)
	}
	if downloads != 1 || len(reported) == 0 {
		t.Fatalf("expected 1 download with progress, got %d / %v", downloads, reported)
	}

	// Second call with identical metadata must hit cache without downloading again.
	path2, hit2, err := mgr.EnsureCached(context.Background(), spec, func(ctx context.Context, id string, w io.Writer) error {
		downloads++
		return nil
	}, nil)
	if err != nil || !hit2 || path2 != path || downloads != 1 {
		t.Fatalf("expected cache hit without download, hit=%v downloads=%d err=%v", hit2, downloads, err)
	}

	// Modified Drive version must invalidate cache and re-download.
	specV2 := spec
	specV2.ModifiedTime = "2026-12-12T11:00:00Z"
	_, hit3, err := mgr.EnsureCached(context.Background(), specV2, func(ctx context.Context, id string, w io.Writer) error {
		downloads++
		_, err := io.WriteString(w, payload)
		return err
	}, nil)
	if err != nil || hit3 || downloads != 2 {
		t.Fatalf("expected re-download on modified time, hit=%v downloads=%d err=%v", hit3, downloads, err)
	}

	// PromoteCopy mirrors file locally without re-downloading.
	dstSpec := Spec{
		Stage:        "to_be_uploaded",
		ShortID:      "morning-hook",
		FileName:     "2026-12-12_morning-hook.mp4",
		DriveFileID:  "file-promoted",
		ModifiedTime: "2026-12-12T12:00:00Z",
		SizeBytes:    int64(len(payload)),
	}
	promotedPath, err := mgr.PromoteCopy(path, dstSpec)
	if err != nil || promotedPath == "" {
		t.Fatalf("PromoteCopy failed: %v", err)
	}
	if _, ok := mgr.Lookup(dstSpec); !ok {
		t.Fatal("expected promoted copy to satisfy cache lookup")
	}

	// Canceled download must not commit target file.
	cancelSpec := Spec{
		Stage:       "drafts",
		ShortID:     "canceled-clip",
		FileName:    "v1.mp4",
		DriveFileID: "file-cancel",
		SizeBytes:   100,
	}
	ctx, cancel := context.WithCancel(context.Background())
	_, _, err = mgr.EnsureCached(ctx, cancelSpec, func(c context.Context, id string, w io.Writer) error {
		_, _ = io.WriteString(w, "partial")
		cancel()
		return c.Err()
	}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	targetCancel, _ := mgr.TargetPath(cancelSpec)
	if _, statErr := os.Stat(targetCancel); !os.IsNotExist(statErr) {
		t.Fatalf("expected partial canceled file not to be committed at %s", targetCancel)
	}

	// Truncated download mismatching SizeBytes must fail fast without committing.
	truncSpec := Spec{
		Stage:       "drafts",
		ShortID:     "trunc-clip",
		FileName:    "v1.mp4",
		DriveFileID: "file-trunc",
		SizeBytes:   500,
	}
	_, _, err = mgr.EnsureCached(context.Background(), truncSpec, func(c context.Context, id string, w io.Writer) error {
		_, err := io.WriteString(w, "short")
		return err
	}, nil)
	if err == nil {
		t.Fatal("expected incomplete download error")
	}
}

func TestCacheLRUEnforcementProtectedAIAndClearScopes(t *testing.T) {
	base := t.TempDir()
	mgr := NewManager(base)

	var recycled []string
	var evicted []string
	var lastBytes int64
	mgr.recycleFn = func(p string) error {
		recycled = append(recycled, p)
		return os.Remove(p)
	}
	mgr.isLockedFn = func(string) bool { return false }
	mgr.SetOnEvict(func(p string) { evicted = append(evicted, p) })
	mgr.SetOnChange(func(b int64) { lastBytes = b })
	mgr.SetProtectedFunc(func() map[string]bool {
		return map[string]bool{"active-short": true}
	})

	writeBlob := func(stage, shortID, name, id string, size int, age time.Duration) string {
		data := strings.Repeat("A", size)
		p, _, err := mgr.EnsureCached(context.Background(), Spec{
			Stage:       stage,
			ShortID:     shortID,
			FileName:    name,
			DriveFileID: id,
			SizeBytes:   int64(size),
		}, func(ctx context.Context, _ string, w io.Writer) error {
			_, err := io.WriteString(w, data)
			return err
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		ts := time.Now().Add(-age)
		_ = os.Chtimes(p, ts, ts)
		return p
	}

	prevPath := writeBlob("assets_preview", "asset-1", "bg.png", "a1", 400, 10*time.Minute)
	upPath := writeBlob("uploaded", "done-short", "final.mp4", "u1", 400, 5*time.Minute)
	draftPath := writeBlob("drafts", "draft-short", "v1.mp4", "d1", 400, 2*time.Minute)
	activePath := writeBlob("to_be_uploaded", "active-short", "2026-12-12_active-short.mp4", "t1", 400, 1*time.Minute)

	// Create reserved AI metadata beside activePath — must NEVER be deleted by Clear/LRU.
	ctxJSON := filepath.Join(filepath.Dir(activePath), "context.json")
	metaJSON := filepath.Join(filepath.Dir(activePath), "meta.json")
	_ = os.WriteFile(ctxJSON, []byte(`{"ok":true}`), 0o644)
	_ = os.WriteFile(metaJSON, []byte(`{"title":"hi"}`), 0o644)

	st, err := mgr.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if st.TotalBytes != 1600 || st.PreviewBytes != 400 || st.UploadedBytes != 400 || lastBytes != 1600 {
		t.Fatalf("unexpected Stats (assets_preview must be counted): %+v lastBytes=%d", st, lastBytes)
	}

	// Set cap to 900 bytes -> LRU must evict assets_preview (400) + uploaded (400), leaving 800 <= 900.
	mgr.SetMaxBytes(900)
	evRes, err := mgr.EnforceLimit()
	if err != nil {
		t.Fatal(err)
	}
	if evRes.RemovedCount != 2 || evRes.Remaining.TotalBytes != 800 {
		t.Fatalf("expected 2 lowest-priority items evicted, got %+v", evRes)
	}
	if _, err := os.Stat(prevPath); !os.IsNotExist(err) {
		t.Fatalf("expected preview evicted first")
	}
	if _, err := os.Stat(upPath); !os.IsNotExist(err) {
		t.Fatalf("expected uploaded evicted second")
	}
	if _, err := os.Stat(draftPath); err != nil {
		t.Fatalf("expected draft kept within 900B budget: %v", err)
	}
	if len(evicted) != 2 {
		t.Fatalf("expected 2 OnEvict callbacks, got %v", evicted)
	}

	// ClearAllMedia must remove draftPath, skip protected activePath, and preserve context.json + meta.json!
	clrRes, err := mgr.Clear(ClearAllMedia)
	if err != nil {
		t.Fatal(err)
	}
	if clrRes.RemovedCount != 1 || clrRes.SkippedCount != 1 || clrRes.Remaining.TotalBytes != 400 {
		t.Fatalf("unexpected ClearAllMedia result: %+v", clrRes)
	}
	if _, err := os.Stat(activePath); err != nil {
		t.Fatalf("expected active-short protected from Clear: %v", err)
	}
	if _, err := os.Stat(ctxJSON); err != nil {
		t.Fatalf("expected AI context.json preserved: %v", err)
	}
	if _, err := os.Stat(metaJSON); err != nil {
		t.Fatalf("expected AI meta.json preserved: %v", err)
	}
}
