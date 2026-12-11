//go:build unix

package telegram

import (
	"os"
	"syscall"
)

func openRegularFileNonBlocking(path string) (*os.File, error) {
	// Fast pre-check rejects FIFOs/directories before opening.
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, os.ErrInvalid
	}
	// O_NONBLOCK prevents hanging if the path is swapped to a FIFO with no
	// writer between os.Stat and OpenFile.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	finfo, statErr := f.Stat()
	if statErr != nil || !finfo.Mode().IsRegular() {
		_ = f.Close()
		return nil, os.ErrInvalid
	}
	return f, nil
}
