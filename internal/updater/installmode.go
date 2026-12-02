// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !mas

package updater

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type installProbeInput struct {
	goos          string
	exePath       string
	resolvedPath  string
	getenv        func(string) string
	stat          func(string) (os.FileInfo, error)
	isDirWritable func(string) bool
}

// DetectInstallInfo inspects the running executable and host environment to
// classify the installation mode and determine whether Wails v3 in-app
// self-update (atomic swap + restart) is safe and writable.
func DetectInstallInfo() InstallInfo {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return InstallInfo{
			Mode:          InstallModeManual,
			CanSelfUpdate: false,
			ManualReason:  "Could not locate the running executable; download the update from GitHub.",
		}
	}
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		resolved = exe
	}
	return detectInstallInfo(installProbeInput{
		goos:          runtime.GOOS,
		exePath:       exe,
		resolvedPath:  resolved,
		getenv:        os.Getenv,
		stat:          os.Stat,
		isDirWritable: checkDirWritable,
	})
}

func detectInstallInfo(in installProbeInput) InstallInfo {
	if in.getenv == nil {
		in.getenv = func(string) string { return "" }
	}
	if in.stat == nil {
		in.stat = os.Stat
	}
	if in.isDirWritable == nil {
		in.isDirWritable = func(string) bool { return false }
	}
	if in.resolvedPath == "" {
		in.resolvedPath = in.exePath
	}

	switch in.goos {
	case "darwin":
		return detectDarwinInstall(in)
	case "windows":
		return detectWindowsInstall(in)
	case "linux":
		return detectLinuxInstall(in)
	default:
		return InstallInfo{
			Mode:          InstallModeManual,
			CanSelfUpdate: false,
			ManualReason:  "Automatic updates are not supported on this platform; download the update from GitHub.",
		}
	}
}

func detectDarwinInstall(in installProbeInput) InstallInfo {
	// Reject Homebrew Cask installations (whether symlinked or direct).
	if containsDarwinCaskroom(in.exePath) || containsDarwinCaskroom(in.resolvedPath) {
		return InstallInfo{
			Mode:          InstallModeManual,
			CanSelfUpdate: false,
			ManualReason:  "Thaw appears to be managed by Homebrew. Update with Homebrew or download the release from GitHub.",
		}
	}

	// Reject macOS App Translocation (read-only Gatekeeper mount) and mounted
	// read-only disk images (/Volumes/...).
	if strings.Contains(in.exePath, "/AppTranslocation/") || strings.Contains(in.resolvedPath, "/AppTranslocation/") {
		return InstallInfo{
			Mode:          InstallModeManual,
			CanSelfUpdate: false,
			ManualReason:  "Thaw is running from a temporary App Translocation path. Move Thaw.app to Applications to enable automatic updates.",
		}
	}
	if strings.HasPrefix(in.exePath, "/Volumes/") || strings.HasPrefix(in.resolvedPath, "/Volumes/") {
		return InstallInfo{
			Mode:          InstallModeManual,
			CanSelfUpdate: false,
			ManualReason:  "Thaw is running from a mounted volume. Copy Thaw.app to Applications to enable automatic updates.",
		}
	}

	bundle := enclosingAppBundle(in.exePath)
	if bundle == "" {
		return InstallInfo{
			Mode:          InstallModeManual,
			CanSelfUpdate: false,
			ManualReason:  "Running as an unbundled macOS binary; download the .app release from GitHub.",
		}
	}

	if !in.isDirWritable(filepath.Dir(bundle)) {
		return InstallInfo{
			Mode:          InstallModeManual,
			CanSelfUpdate: false,
			TargetPath:    bundle,
			ManualReason:  "Installation directory is not writable by the current user; download the update from GitHub.",
		}
	}

	return InstallInfo{
		Mode:          InstallModeMacAppBundle,
		CanSelfUpdate: true,
		TargetPath:    bundle,
	}
}

func detectWindowsInstall(in installProbeInput) InstallInfo {
	lowerExe := strings.ToLower(strings.ReplaceAll(in.exePath, "/", `\`))
	lowerResolved := strings.ToLower(strings.ReplaceAll(in.resolvedPath, "/", `\`))
	if strings.Contains(lowerExe, `\windowsapps\`) || strings.Contains(lowerResolved, `\windowsapps\`) {
		return InstallInfo{
			Mode:          InstallModeManual,
			CanSelfUpdate: false,
			ManualReason:  "Store-managed installation; update through Microsoft Store or download from GitHub.",
		}
	}

	dir := windowsDir(in.exePath)
	if !in.isDirWritable(dir) {
		return InstallInfo{
			Mode:          InstallModeManual,
			CanSelfUpdate: false,
			TargetPath:    in.exePath,
			ManualReason:  "Installation directory is not writable without administrator permissions; download the installer from GitHub.",
		}
	}

	// Distinguish per-user NSIS installs (%LOCALAPPDATA%\Programs\Thaw, which
	// write a sibling uninstall.exe) from standalone portable .exe runs. Both
	// run the identical signed thaw.exe binary and self-update cleanly via the
	// signed -portable.exe artifact.
	mode := InstallModeWindowsPortable
	if hasWindowsSiblingUninstaller(dir, in.stat) {
		mode = InstallModeWindowsNSIS
	}

	return InstallInfo{
		Mode:          mode,
		CanSelfUpdate: true,
		TargetPath:    in.exePath,
	}
}

func detectLinuxInstall(in installProbeInput) InstallInfo {
	// AppImage detection matches Wails v3 pkg/updater/spawn.go (appImageOr):
	// APPIMAGE is inherited by child processes, so confirm exePath actually
	// lives under $APPDIR and $APPIMAGE is a regular file.
	appImage := in.getenv("APPIMAGE")
	appDir := in.getenv("APPDIR")
	if appImage != "" && appDir != "" {
		cleanMount := filepath.Clean(appDir) + "/"
		if strings.HasPrefix(in.exePath, cleanMount) {
			if info, err := in.stat(appImage); err == nil && info.Mode().IsRegular() {
				if !in.isDirWritable(filepath.Dir(appImage)) {
					return InstallInfo{
						Mode:          InstallModeManual,
						CanSelfUpdate: false,
						TargetPath:    appImage,
						ManualReason:  "AppImage directory is not writable; download the updated AppImage from GitHub.",
					}
				}
				return InstallInfo{
					Mode:          InstallModeLinuxAppImage,
					CanSelfUpdate: true,
					TargetPath:    appImage,
				}
			}
		}
	}

	// Sandboxed and package-manager installs (.deb, .rpm, Flatpak, Snap,
	// Linuxbrew) must fall back to manual download even if run as root.
	if in.getenv("FLATPAK_ID") != "" || strings.HasPrefix(in.exePath, "/app/") {
		return InstallInfo{
			Mode:          InstallModeManual,
			CanSelfUpdate: false,
			ManualReason:  "Thaw is running inside Flatpak; update through your package manager or download from GitHub.",
		}
	}
	if in.getenv("SNAP") != "" || strings.HasPrefix(in.exePath, "/snap/") {
		return InstallInfo{
			Mode:          InstallModeManual,
			CanSelfUpdate: false,
			ManualReason:  "Thaw is running inside Snap; update through Snap or download from GitHub.",
		}
	}
	if isLinuxSystemPackagePath(in.exePath) || isLinuxSystemPackagePath(in.resolvedPath) {
		return InstallInfo{
			Mode:          InstallModeManual,
			CanSelfUpdate: false,
			TargetPath:    in.exePath,
			ManualReason:  "Thaw is installed via a system package manager; update using your package manager (.deb/.rpm) or download from GitHub.",
		}
	}

	if !in.isDirWritable(filepath.Dir(in.exePath)) {
		return InstallInfo{
			Mode:          InstallModeManual,
			CanSelfUpdate: false,
			TargetPath:    in.exePath,
			ManualReason:  "Installation directory is not writable; download the update from GitHub.",
		}
	}

	return InstallInfo{
		Mode:          InstallModeLinuxBinary,
		CanSelfUpdate: true,
		TargetPath:    in.exePath,
	}
}

func enclosingAppBundle(exe string) string {
	clean := filepath.ToSlash(filepath.Clean(exe))
	parts := strings.Split(clean, "/")
	for i, p := range parts {
		if strings.HasSuffix(p, ".app") && p != ".app" {
			return "/" + strings.Join(parts[1:i+1], "/")
		}
	}
	return ""
}

func containsDarwinCaskroom(p string) bool {
	slash := filepath.ToSlash(p)
	return strings.Contains(slash, "/Caskroom/") || strings.Contains(slash, "/Cellar/")
}

func isLinuxSystemPackagePath(p string) bool {
	clean := filepath.ToSlash(filepath.Clean(p))
	for _, prefix := range []string{
		"/usr/bin/",
		"/usr/local/bin/",
		"/usr/sbin/",
		"/usr/lib/",
		"/usr/lib64/",
		"/usr/libexec/",
		"/bin/",
		"/sbin/",
		"/opt/",
	} {
		if strings.HasPrefix(clean, prefix) {
			return true
		}
	}
	return strings.Contains(clean, "/linuxbrew/") || strings.Contains(clean, "/Cellar/")
}

func windowsDir(p string) string {
	// Handle Windows backslash paths reliably even when unit tests run on
	// macOS or Linux.
	i := strings.LastIndexAny(p, `\/`)
	if i < 0 {
		return "."
	}
	if i == 0 {
		return p[:1]
	}
	return p[:i]
}

func hasWindowsSiblingUninstaller(dir string, statFn func(string) (os.FileInfo, error)) bool {
	sep := `\`
	if !strings.Contains(dir, `\`) && strings.Contains(dir, "/") {
		sep = "/"
	}
	for _, name := range []string{"uninstall.exe", "Uninstall.exe"} {
		info, err := statFn(dir + sep + name)
		if err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

// checkDirWritable tests whether dir accepts new files/directories — the exact
// precondition Wails v3's download staging (os.MkdirTemp beside target) needs.
func checkDirWritable(dir string) bool {
	if dir == "" {
		return false
	}
	f, err := os.CreateTemp(dir, ".thaw-update-probe-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}
