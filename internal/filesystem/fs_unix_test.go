// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix

package filesystem

import (
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestReadFileRejectsFIFOWithoutBlocking(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "named.sql")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatalf("Mkfifo: %v", err)
	}

	errCh := make(chan error, 1)
	go func() {
		_, err := ReadFile(fifo)
		errCh <- err
	}()

	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("ReadFile(FIFO) succeeded, want error")
		}
		if !strings.Contains(err.Error(), "not a regular file") {
			t.Errorf("ReadFile(FIFO) error = %q, want substring %q", err.Error(), "not a regular file")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ReadFile(FIFO) blocked on named pipe without O_NONBLOCK")
	}
}
