// SPDX-License-Identifier: GPL-3.0-or-later

package filesystem

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"
)

// NotFoundMarker is a locale-independent substring included in the error
// returned when a file does not exist. The OS-level "no such file" message is
// localized (e.g. on non-English Windows), so callers — including the frontend
// over the Wails bridge — must match on this stable marker instead.
const NotFoundMarker = "file not found"

// FileEntry describes a single file or directory.
type FileEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	IsDir bool   `json:"isDir"`
	Size  int64  `json:"size"`
}

// MaxReadFileBytes caps the maximum size of a text file loaded into an editor
// or notebook tab so giant files or swapped FIFOs/devices cannot exhaust memory.
const MaxReadFileBytes = 64 * 1024 * 1024 // 64 MiB

// ReadFile returns the full text content of the file at path. It opens with
// O_NONBLOCK on Unix (so a FIFO with no writer cannot block open), validates
// on the opened file descriptor that the target is a regular file within
// MaxReadFileBytes (eliminating stat-to-read TOCTOU against FIFOs/devices),
// and refuses files that look binary (a NUL byte in the first 8 KB, the same
// heuristic git uses) so the editor never dumps garbage from a non-text file.
func ReadFile(path string) (string, error) {
	f, err := openFileNoBlock(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("%s: %s", NotFoundMarker, path)
		}
		return "", err
	}
	defer f.Close() //nolint:errcheck

	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", filepath.Base(path))
	}
	if info.Size() > MaxReadFileBytes {
		return "", fmt.Errorf("%s exceeds the %d MiB file size limit", filepath.Base(path), MaxReadFileBytes/(1024*1024))
	}

	data, err := io.ReadAll(io.LimitReader(f, MaxReadFileBytes+1))
	if err != nil {
		return "", err
	}
	if int64(len(data)) > MaxReadFileBytes {
		return "", fmt.Errorf("%s exceeds the %d MiB file size limit", filepath.Base(path), MaxReadFileBytes/(1024*1024))
	}

	head := data
	if len(head) > 8000 {
		head = head[:8000]
	}
	if bytes.IndexByte(head, 0) >= 0 {
		return "", fmt.Errorf("%s looks like a binary file — only text files can be opened", filepath.Base(path))
	}
	return string(data), nil
}

// ReadFileHead returns the first maxBytes bytes of the file at path as a string.
// If the file is smaller than maxBytes, the full content is returned.
// This is intended for lightweight previews and is safe to call on large files.
func ReadFileHead(path string, maxBytes int) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("%s: %s", NotFoundMarker, path)
		}
		return "", err
	}
	defer f.Close() //nolint:errcheck

	buf := make([]byte, maxBytes)
	n, err := io.ReadFull(f, buf)
	if err == io.ErrUnexpectedEOF || err == io.EOF {
		err = nil
	}
	if err != nil {
		return "", err
	}
	return string(buf[:n]), nil
}

// WriteFile creates or overwrites the file at path with content.
// Parent directories are created if they do not exist.
func WriteFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

// WriteFileAtomic writes data to path by writing a temp file in the same
// directory and renaming it over the target. Rename is atomic within a
// filesystem (Go maps it to MoveFileEx with replace on Windows), so a concurrent
// reader — including a second process — never observes a half-written file, even
// if the writer is killed mid-write. The parent directory is created (mode 0700,
// suited to per-user config/data) if missing and perm is applied to the result.
// It is the shared implementation for config.Save, gitrepo, and sfconfig.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".thaw-atomic-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) //nolint:errcheck // best-effort; no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close() //nolint:errcheck
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// ListDir returns the direct children of dir, directories first then files,
// both groups sorted alphabetically.
//
// An empty directory yields an empty, non-nil slice: a nil Go slice serializes
// as JSON `null` over the Wails bridge, and the frontend's `entries.map(...)`
// then throws inside a React state updater — a render-phase TypeError that
// unmounts the whole React root (blank window, issue #875). Keep `dirs`
// pre-allocated so the returned slice is never nil on success.
func ListDir(dir string) ([]FileEntry, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	dirs := make([]FileEntry, 0, len(entries))
	var files []FileEntry
	for _, e := range entries {
		info, _ := e.Info()
		size := int64(0)
		if info != nil && !e.IsDir() {
			size = info.Size()
		}
		fe := FileEntry{
			Name:  e.Name(),
			Path:  filepath.Join(dir, e.Name()),
			IsDir: e.IsDir(),
			Size:  size,
		}
		if e.IsDir() {
			dirs = append(dirs, fe)
		} else {
			files = append(files, fe)
		}
	}

	return append(dirs, files...), nil
}

// RevealInFinder opens the platform file manager and selects the given path.
// On macOS it runs `open -R`, on Windows `explorer /select,`, on Linux `xdg-open`
// (opens the parent directory since most Linux file managers don't support select).
// The path must be inside or equal to allowedRoot. Unlike mutating operations,
// reveal is read-only so allowing the root itself is safe.
//
// The actual OS invocation lives in revealInFileManager, which is implemented per
// platform (reveal_windows.go vs reveal_other.go): Windows Explorer needs a
// syscall.SysProcAttr{CmdLine} workaround that only exists on Windows builds.
func RevealInFinder(path, allowedRoot string) error {
	if err := validateInsideOrEqual(path, allowedRoot); err != nil {
		return err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	return revealInFileManager(abs)
}

// RuntimeOS returns the current OS identifier (darwin, windows, linux).
// Used by the frontend to display platform-appropriate labels.
func RuntimeOS() string {
	return runtime.GOOS
}

// DeleteFile removes the file (or symlink) at path. It refuses to delete
// directories; use DeleteDirectory for that. The path must be inside allowedRoot.
// Uses Lstat so symlinks pointing to directories can still be deleted as files.
// Note: validateExistingPath resolves symlinks and checks the resolved path, while
// the actual deletion operates on the original path. A symlink swap between
// validation and deletion is theoretically possible but impractical on a desktop app.
func DeleteFile(path, allowedRoot string) error {
	if err := validateExistingPath(path, allowedRoot); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("path is a directory, use DeleteDirectory instead")
	}
	return os.Remove(path)
}

// DeleteDirectory removes the directory at path and all its contents.
// The path must be strictly inside allowedRoot (cannot delete the root itself).
// Uses Lstat so that a symlink pointing to a directory is treated as a symlink
// (removed via os.Remove) rather than recursively deleting the target.
// Note: same TOCTOU gap as DeleteFile — resolved path is validated, original is deleted.
func DeleteDirectory(path, allowedRoot string) error {
	if err := validateExistingPath(path, allowedRoot); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	// Symlink: remove the link itself regardless of what it points to.
	if info.Mode()&os.ModeSymlink != 0 {
		return os.Remove(path)
	}
	if !info.IsDir() {
		return fmt.Errorf("path is not a directory")
	}
	return os.RemoveAll(path)
}

// RenameFile renames (moves) oldPath to newPath. Both must be inside allowedRoot.
// For newPath (which doesn't exist yet), the parent directory is validated instead.
// Note: the destination-exists check is not atomic with os.Rename (TOCTOU window).
// On a single-user desktop app this is acceptable; concurrent creation of the
// same filename between the check and rename is extremely unlikely.
func RenameFile(oldPath, newPath, allowedRoot string) error {
	if err := validateExistingPath(oldPath, allowedRoot); err != nil {
		return err
	}
	if err := validateNewPath(newPath, allowedRoot); err != nil {
		return err
	}
	if newInfo, err := os.Stat(newPath); err == nil {
		// Allow case-only renames (e.g. File.sql → file.sql) on any filesystem:
		// os.SameFile checks inode/file-ID, so it works correctly regardless of
		// whether the FS is case-sensitive or case-insensitive.
		oldInfo, errOld := os.Stat(oldPath)
		if errOld != nil || !os.SameFile(oldInfo, newInfo) {
			return fmt.Errorf("destination already exists: %s", filepath.Base(newPath))
		}
	}
	return os.Rename(oldPath, newPath)
}

// MkDir creates a directory (and any necessary parents) at path.
// The path must be inside allowedRoot. Since the target doesn't exist yet,
// the parent directory is validated instead.
//
// Returns an error if the target already exists, mirroring WriteFileInRoot's
// O_EXCL behavior. os.MkdirAll alone succeeds silently on an existing
// directory, which left the caller unable to tell "created" from "was already
// there" — the file browser's inline create reported success and added a second
// tree node for a folder it hadn't created. Parents are still created freely;
// it's only the target itself that must be new.
//
// Callers that genuinely want "make sure this path exists" should call
// os.MkdirAll themselves rather than loosening this: the sole caller today
// (App.CreateDirectory, behind the file browser's inline create) depends on
// being told when it created nothing.
//
// The target always goes through os.Mkdir, which fails atomically with ErrExist
// rather than check-then-act. That matters because "Open Folder in New Window…"
// puts two live processes on one export directory: an Lstat-then-MkdirAll pair
// lets two racing New Folder calls for the same name both pass the check and
// both report success. Only the intermediate parents are created with MkdirAll,
// whose idempotence is the point of "and any necessary parents".
func MkDir(path, allowedRoot string) error {
	if err := validateNewPath(path, allowedRoot); err != nil {
		return err
	}
	err := os.Mkdir(path, 0o755)
	if os.IsNotExist(err) {
		// A missing intermediate parent. Build the chain, then retry the target
		// itself exclusively so the guarantee above still holds for it.
		if mkErr := os.MkdirAll(filepath.Dir(path), 0o755); mkErr != nil {
			return mkErr
		}
		err = os.Mkdir(path, 0o755)
	}
	switch {
	case err == nil:
		return nil
	case os.IsExist(err):
		// Also covers a plain file sitting on the target path (EEXIST).
		return fmt.Errorf("file or folder already exists: %s", filepath.Base(path))
	default:
		return err
	}
}

// WriteFileInRoot creates a new file at path with content.
// Parent directories are created if needed. The path must be inside allowedRoot.
// Returns an error if the file already exists (prevents accidental overwrites).
func WriteFileInRoot(path, content, allowedRoot string) error {
	if err := validateNewPath(path, allowedRoot); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644) // #nosec G302 — SQL files need group/other read
	if err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("file already exists: %s", filepath.Base(path))
		}
		return err
	}
	if _, err := f.WriteString(content); err != nil {
		f.Close() //nolint:errcheck
		return err
	}
	return f.Close()
}

// validateExistingPath checks that an existing path is strictly inside allowedRoot,
// resolving symlinks to prevent escaping the root via symbolic links.
func validateExistingPath(path, allowedRoot string) error {
	realPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return fmt.Errorf("invalid path: %w", err)
	}
	realRoot, err := filepath.EvalSymlinks(allowedRoot)
	if err != nil {
		return fmt.Errorf("invalid root: %w", err)
	}
	return checkStrictlyInside(realPath, realRoot)
}

// resolveViaAncestor resolves symlinks for a path that may or may not exist by
// walking up to the nearest existing ancestor directory, resolving symlinks on
// it, and reconstructing the full path. This lets callers validate paths that
// don't exist on disk yet (new files) or no longer exist (files deleted from the
// working tree but still present in a git commit).
func resolveViaAncestor(path string) (string, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("invalid path: %w", err)
	}
	// Walk up to find the nearest existing ancestor and resolve symlinks on it.
	ancestor := absPath
	for {
		if _, statErr := os.Stat(ancestor); statErr == nil {
			break
		}
		parent := filepath.Dir(ancestor)
		if parent == ancestor {
			// Reached filesystem root without finding an existing ancestor.
			return "", fmt.Errorf("no existing ancestor for path: %s", path)
		}
		ancestor = parent
	}
	realAncestor, err := filepath.EvalSymlinks(ancestor)
	if err != nil {
		return "", fmt.Errorf("invalid path: %w", err)
	}
	// Reconstruct the full path with the resolved ancestor prefix.
	remaining, err := filepath.Rel(ancestor, absPath)
	if err != nil {
		return "", fmt.Errorf("cannot compute relative path: %w", err)
	}
	// Defense-in-depth: reject if remaining somehow escapes (should not happen
	// since absPath is always deeper than ancestor, but guard explicitly).
	if strings.HasPrefix(remaining, "..") {
		return "", fmt.Errorf("path escapes ancestor: %s", path)
	}
	return filepath.Join(realAncestor, remaining), nil
}

// validateNewPath checks that a path that doesn't exist yet is inside allowedRoot
// by resolving symlinks on the nearest existing ancestor directory.
func validateNewPath(path, allowedRoot string) error {
	realPath, err := resolveViaAncestor(path)
	if err != nil {
		return err
	}
	realRoot, err := filepath.EvalSymlinks(allowedRoot)
	if err != nil {
		return fmt.Errorf("invalid root: %w", err)
	}
	return checkStrictlyInside(realPath, realRoot)
}

// ValidatePathOrAncestorInsideOrEqual checks that a path is inside or equal to
// allowedRoot without requiring the path itself to exist. Unlike
// ValidateInsideOrEqual, it resolves symlinks on the nearest existing ancestor,
// so it accepts files that were deleted from the working tree but still exist in
// a git commit. Used by git_get_head_file, which reads HEAD content for exactly
// that case.
func ValidatePathOrAncestorInsideOrEqual(path, allowedRoot string) error {
	realPath, err := resolveViaAncestor(path)
	if err != nil {
		return err
	}
	realRoot, err := filepath.EvalSymlinks(allowedRoot)
	if err != nil {
		return fmt.Errorf("invalid root: %w", err)
	}
	return checkInsideOrEqual(realPath, realRoot)
}

// ValidateInsideOrEqual checks that an existing path is inside or equal to
// allowedRoot, resolving symlinks. Used for read-only operations like Reveal
// and MCP workspace tool sandboxing.
func ValidateInsideOrEqual(path, allowedRoot string) error {
	return validateInsideOrEqual(path, allowedRoot)
}

// validateInsideOrEqual is the unexported implementation of ValidateInsideOrEqual.
func validateInsideOrEqual(path, allowedRoot string) error {
	realPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return fmt.Errorf("invalid path: %w", err)
	}
	realRoot, err := filepath.EvalSymlinks(allowedRoot)
	if err != nil {
		return fmt.Errorf("invalid root: %w", err)
	}
	return checkInsideOrEqual(realPath, realRoot)
}

// caseInsensitiveFS reports whether the current platform typically uses
// case-insensitive filesystem paths (macOS APFS default, Windows NTFS).
// Note: this is an OS-level heuristic, not filesystem-aware. macOS supports
// case-sensitive APFS volumes and Windows supports case-sensitive directories
// via fsutil. This is acceptable as a defense-in-depth layer (used alongside
// filepath.Rel which handles case correctly on all platforms). For operations
// where correctness is critical (e.g. case-only renames), use os.SameFile instead.
func caseInsensitiveFS() bool {
	return runtime.GOOS == "darwin" || runtime.GOOS == "windows"
}

// hasPathPrefix checks whether path starts with prefix, respecting platform
// case sensitivity. On macOS/Windows the comparison is case-folded.
// Note: the byte-length slice before EqualFold is safe for filesystem paths
// which are overwhelmingly ASCII. Unicode characters whose case-folded forms
// have different byte widths (e.g. ß/SS) are not valid in typical FS paths.
// Guard: if the slice point falls mid-rune the check returns false and the
// filepath.Rel defense-in-depth layer handles correctness.
func hasPathPrefix(path, prefix string) bool {
	if caseInsensitiveFS() {
		if len(path) < len(prefix) {
			return false
		}
		if !utf8.ValidString(path[:len(prefix)]) {
			return false
		}
		return strings.EqualFold(path[:len(prefix)], prefix)
	}
	return strings.HasPrefix(path, prefix)
}

// pathsEqual checks path equality, respecting platform case sensitivity.
func pathsEqual(a, b string) bool {
	if caseInsensitiveFS() {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// checkStrictlyInside verifies that resolvedPath is strictly inside resolvedRoot
// (not equal to it, not outside it). Uses both a string-prefix check and
// filepath.Rel as defense-in-depth.
func checkStrictlyInside(resolvedPath, resolvedRoot string) error {
	// Defense-in-depth: string-prefix check prevents prefix-collision edge cases.
	// Uses case-aware comparison for macOS/Windows.
	if !hasPathPrefix(resolvedPath, resolvedRoot+string(filepath.Separator)) {
		return fmt.Errorf("path is outside allowed directory: %s", resolvedRoot)
	}
	rel, err := filepath.Rel(resolvedRoot, resolvedPath)
	if err != nil {
		return fmt.Errorf("path is outside allowed directory")
	}
	if rel == "." || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("path is outside allowed directory: %s", resolvedRoot)
	}
	return nil
}

// uniqueCopyName generates a unique copy name for srcPath by appending _copy, _copy_2, etc.
// Returns an error if no unique name can be found within 999 attempts.
func uniqueCopyName(srcPath string) (string, error) {
	dir := filepath.Dir(srcPath)
	base := filepath.Base(srcPath)
	ext := filepath.Ext(base)
	stem := base[:len(base)-len(ext)]

	candidate := filepath.Join(dir, stem+"_copy"+ext)
	if _, err := os.Stat(candidate); os.IsNotExist(err) {
		return candidate, nil
	} else if err != nil {
		return "", err
	}
	for i := 2; i < 1000; i++ {
		candidate = filepath.Join(dir, fmt.Sprintf("%s_copy_%d%s", stem, i, ext))
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate, nil
		} else if err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("could not find a unique copy name for %s", filepath.Base(srcPath))
}

// DuplicateFile creates a copy of srcPath in the same directory with a unique name.
// The source path must be strictly inside allowedRoot. Returns the path of the new copy.
func DuplicateFile(srcPath, allowedRoot string) (string, error) {
	if err := validateExistingPath(srcPath, allowedRoot); err != nil {
		return "", err
	}
	info, err := os.Lstat(srcPath)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("cannot duplicate a directory")
	}

	dstPath, err := uniqueCopyName(srcPath)
	if err != nil {
		return "", err
	}
	if err := validateNewPath(dstPath, allowedRoot); err != nil {
		return "", err
	}

	src, err := os.Open(srcPath)
	if err != nil {
		return "", err
	}
	defer src.Close() //nolint:errcheck

	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return "", err
	}

	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()        //nolint:errcheck // close before remove (required on Windows)
		os.Remove(dstPath) //nolint:errcheck
		return "", err
	}
	if err := dst.Close(); err != nil {
		os.Remove(dstPath) //nolint:errcheck
		return "", err
	}
	return dstPath, nil
}

// CopyFile copies srcPath to dstPath. Both must be inside allowedRoot. srcPath
// may be a regular file or a directory (copied recursively). dstPath must not
// already exist — callers resolve name conflicts beforehand, and the O_EXCL /
// os.CopyFS semantics here guarantee no silent overwrite. Returns dstPath.
func CopyFile(srcPath, dstPath, allowedRoot string) (string, error) {
	if err := validateExistingPath(srcPath, allowedRoot); err != nil {
		return "", err
	}
	if err := validateNewPath(dstPath, allowedRoot); err != nil {
		return "", err
	}
	info, err := os.Lstat(srcPath)
	if err != nil {
		return "", err
	}
	// A symlink reports IsDir()==false, so it would fall through to the file branch
	// where os.Open follows it — copying the target's content for a link-to-file, or
	// failing with EISDIR for a link-to-dir. Neither is what "copy this entry" means,
	// and ListDir surfaces symlinks as browsable entries, so reject them explicitly.
	if info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("cannot copy a symbolic link: %s", filepath.Base(srcPath))
	}
	if info.IsDir() {
		// Refuse copying a directory into itself or a descendant — that would
		// recurse forever as the copy keeps finding its own freshly-written files.
		// Resolve symlinks first: a lexical filepath.Clean check is bypassed when
		// dstPath traverses a symlink that points back into srcPath.
		realSrc, err := filepath.EvalSymlinks(srcPath)
		if err != nil {
			return "", err
		}
		// dstPath does not exist yet, so resolve its parent and rejoin the leaf.
		realDstParent, err := filepath.EvalSymlinks(filepath.Dir(dstPath))
		if err != nil {
			return "", err
		}
		realDst := filepath.Join(realDstParent, filepath.Base(dstPath))
		if hasPathPrefix(realDst+string(filepath.Separator), realSrc+string(filepath.Separator)) {
			return "", fmt.Errorf("cannot copy a directory into itself")
		}
		// os.CopyFS would silently merge into a pre-existing dstPath (it only errors
		// on pre-existing *files*), so guard existence explicitly — both to honor the
		// "must not already exist" contract and so the RemoveAll cleanup below can
		// only ever delete a directory this call just created.
		if _, err := os.Lstat(dstPath); err == nil {
			return "", fmt.Errorf("destination already exists: %s", filepath.Base(dstPath))
		}
		if err := os.CopyFS(dstPath, os.DirFS(srcPath)); err != nil {
			os.RemoveAll(dstPath) //nolint:errcheck // drop the partial tree so retries don't pile up _copy_N orphans
			return "", err
		}
		return dstPath, nil
	}

	src, err := os.Open(srcPath)
	if err != nil {
		return "", err
	}
	defer src.Close() //nolint:errcheck

	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		if os.IsExist(err) {
			return "", fmt.Errorf("destination already exists: %s", filepath.Base(dstPath))
		}
		return "", err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()        //nolint:errcheck // close before remove (required on Windows)
		os.Remove(dstPath) //nolint:errcheck
		return "", err
	}
	if err := dst.Close(); err != nil {
		os.Remove(dstPath) //nolint:errcheck
		return "", err
	}
	return dstPath, nil
}

// checkInsideOrEqual verifies that resolvedPath is inside or equal to resolvedRoot.
// Uses both a string-prefix check and filepath.Rel as defense-in-depth.
func checkInsideOrEqual(resolvedPath, resolvedRoot string) error {
	// Defense-in-depth: string-prefix check prevents prefix-collision edge cases.
	// Uses case-aware comparison for macOS/Windows.
	if !pathsEqual(resolvedPath, resolvedRoot) && !hasPathPrefix(resolvedPath, resolvedRoot+string(filepath.Separator)) {
		return fmt.Errorf("path is outside allowed directory: %s", resolvedRoot)
	}
	rel, err := filepath.Rel(resolvedRoot, resolvedPath)
	if err != nil {
		return fmt.Errorf("path is outside allowed directory")
	}
	if strings.HasPrefix(rel, "..") {
		return fmt.Errorf("path is outside allowed directory: %s", resolvedRoot)
	}
	return nil
}
