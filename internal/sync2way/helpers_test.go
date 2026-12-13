package sync2way

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"short-flow/internal/drive"
	"testing"
)

func TestValidateFilenameAndCategoryRelPath(t *testing.T) {
	if got, err := ValidateFilename("clip.mkv", "Boss Fight", true); err != nil || got != "Boss Fight.mkv" {
		t.Fatalf("expected extension preserved, got %q err=%v", got, err)
	}
	if _, err := ValidateFilename("clip.mkv", "CON", true); err == nil {
		t.Fatal("expected Windows reserved device name rejected")
	}
	if _, err := ValidateFilename("clip.mkv", "bad/name", true); err == nil {
		t.Fatal("expected slash rejected in filename")
	}
	if got, err := ValidateCategoryRelPath(`  SFX\Transitions\Whooshes\ `); err != nil || got != "SFX/Transitions/Whooshes" {
		t.Fatalf("unexpected category path: %q err=%v", got, err)
	}
	if _, err := ValidateCategoryRelPath("../outside"); err == nil {
		t.Fatal("expected traversal rejected")
	}
}

type fakeTruncDrive struct {
	drive.Client
	payload []byte
}

func (f *fakeTruncDrive) DownloadFile(ctx context.Context, fileID string, w io.Writer) error {
	_, err := w.Write(f.payload)
	return err
}

func TestDownloadToDirAtomicAbortsOnSizeMismatch(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "avatar.png")
	if err := os.WriteFile(existing, []byte("KEEP_EXISTING"), 0o644); err != nil {
		t.Fatal(err)
	}
	var trashed []string
	cli := &fakeTruncDrive{payload: []byte("SHORT")}
	_, err := DownloadToDirAtomic(
		context.Background(),
		cli,
		"drv-1",
		dir,
		"avatar.png",
		100,
		0,
		func(p string) error {
			trashed = append(trashed, p)
			return os.Rename(p, filepath.Join(t.TempDir(), filepath.Base(p)))
		},
		func() error {
			t.Fatal("preOverwrite should NOT run before size verification succeeds")
			return nil
		},
	)
	if err == nil {
		t.Fatal("expected byte mismatch error")
	}
	if len(trashed) != 1 {
		t.Fatalf("expected failed tmp discarded cleanly, trashed=%v", trashed)
	}
	got, _ := os.ReadFile(existing)
	if string(got) != fmt.Sprint("KEEP_EXISTING") {
		t.Fatalf("existing file unexpectedly modified: %q", got)
	}
}
