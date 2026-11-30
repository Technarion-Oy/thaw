// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix

package app

import (
	"path/filepath"
	"syscall"
	"testing"
)

func TestParseLaunchArgsRejectsFIFO(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "pipe.sql")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatalf("Mkfifo: %v", err)
	}
	got := parseLaunchArgs([]string{fifo}, dir)
	if len(got.files) != 0 || len(got.dirs) != 0 {
		t.Fatalf("expected FIFO %s to be rejected, got %+v", fifo, got)
	}
}
