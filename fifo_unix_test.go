//go:build unix

package telegram_test

import (
	"errors"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/bowerbird-si/laravel-go-telegram"
)

func TestLocalUploadRejectsFIFOWithoutBlocking(t *testing.T) {
	fifoPath := filepath.Join(t.TempDir(), "pipe.fifo")
	if err := syscall.Mkfifo(fifoPath, 0o600); err != nil {
		t.Fatalf("Mkfifo: %v", err)
	}

	// Auto-detect File() must not block and must reject the non-regular FIFO path.
	fAuto := telegram.NewFile().File(fifoPath, telegram.FileTypeDocument)
	if !errors.Is(fAuto.Err(), telegram.ErrInvalidFileIdentifier) {
		t.Fatalf("File(fifo) err = %v, want ErrInvalidFileIdentifier", fAuto.Err())
	}

	// Explicit FilePath() must not block and must reject the FIFO with ErrFileAccess.
	if _, err := telegram.NewFile().FilePath(fifoPath, telegram.FileTypeDocument).ToMultipart(); !errors.Is(err, telegram.ErrFileAccess) {
		t.Fatalf("FilePath(fifo).ToMultipart() err = %v, want ErrFileAccess", err)
	}
}
