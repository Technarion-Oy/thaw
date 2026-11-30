// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !unix

package filesystem

import "os"

func openFileNoBlock(path string) (*os.File, error) {
	return os.Open(path)
}
