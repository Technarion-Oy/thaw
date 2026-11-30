// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix

package filesystem

import (
	"os"
	"syscall"
)

// openFileNoBlock opens path read-only with O_NONBLOCK so opening a FIFO
// (named pipe) with no writer returns immediately instead of blocking before
// f.Stat() can verify info.Mode().IsRegular(). On regular files O_NONBLOCK has
// no effect on subsequent Read calls.
func openFileNoBlock(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}
