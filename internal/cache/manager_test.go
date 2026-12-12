package cache

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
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
}
