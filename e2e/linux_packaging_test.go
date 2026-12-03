// SPDX-License-Identifier: GPL-3.0-or-later

package e2e_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestLinuxDesktopAndIcons validates the committed build/linux/thaw.desktop
// entry and hicolor PNG icons.
func TestLinuxDesktopAndIcons(t *testing.T) {
	root := repoRoot(t)

	desktopBytes, err := os.ReadFile(filepath.Join(root, "build", "linux", "thaw.desktop"))
	if err != nil {
		t.Fatalf("reading build/linux/thaw.desktop: %v", err)
	}
	desktop := string(desktopBytes)
	for _, want := range []string{
		"[Desktop Entry]\n",
		"Version=1.0\n",
		"Type=Application\n",
		"Name=Thaw\n",
		"Exec=thaw %U\n",
		"Icon=thaw\n",
		"Terminal=false\n",
		"Categories=Development;Database;\n",
		"MimeType=application/sql;text/x-sql;application/x-ipynb+json;x-scheme-handler/thaw;\n",
		"StartupWMClass=thaw\n",
	} {
		if !strings.Contains(desktop, want) {
			t.Errorf("build/linux/thaw.desktop missing %q:\n%s", want, desktop)
		}
	}

	for _, size := range []int{128, 256, 512} {
		iconPath := filepath.Join(root, "build", "linux", "icons", strconv.Itoa(size)+"x"+strconv.Itoa(size), "thaw.png")
		f, err := os.Open(iconPath)
		if err != nil {
			t.Fatalf("opening %dx%d icon: %v", size, size, err)
		}
		cfg, err := png.DecodeConfig(f)
		_ = f.Close()
		if err != nil {
			t.Fatalf("decoding %s: %v", iconPath, err)
		}
		if cfg.Width != size || cfg.Height != size {
			t.Errorf("%s dimensions = %dx%d, want %dx%d", iconPath, cfg.Width, cfg.Height, size, size)
		}
	}
}

// TestFileAssociationPackagingInvariants ensures .sql and .ipynb file
// associations remain consistently registered across build/config.yml, macOS
// Info plists, and the Windows NSIS installer script (including quoted
// executable paths safe for %LOCALAPPDATA% paths containing spaces).
func TestFileAssociationPackagingInvariants(t *testing.T) {
	root := repoRoot(t)

	cfgBytes, err := os.ReadFile(filepath.Join(root, "build", "config.yml"))
	if err != nil {
		t.Fatalf("reading build/config.yml: %v", err)
	}
	cfg := stripYAMLComments(string(cfgBytes))
	for _, want := range []string{
		"fileAssociations:",
		"ext: sql",
		"name: Thaw.SQL",
		"mimeType: application/sql",
		"ext: ipynb",
		"name: Thaw.Notebook",
		"mimeType: application/x-ipynb+json",
		"protocols:",
		"scheme: thaw",
	} {
		if !strings.Contains(cfg, want) {
			t.Errorf("build/config.yml missing %q", want)
		}
	}

	for _, plistName := range []string{"Info.plist", "Info.dev.plist"} {
		plistBytes, err := os.ReadFile(filepath.Join(root, "build", "darwin", plistName))
		if err != nil {
			t.Fatalf("reading build/darwin/%s: %v", plistName, err)
		}
		plist := string(plistBytes)
		for _, want := range []string{
			"<key>CFBundleDocumentTypes</key>",
			"<string>sql</string>",
			"<string>application/sql</string>",
			"<string>ipynb</string>",
			"<string>application/x-ipynb+json</string>",
			"<key>LSHandlerRank</key>",
			"<key>CFBundleURLTypes</key>",
			"<key>CFBundleURLSchemes</key>",
			"<string>thaw</string>",
		} {
			if !strings.Contains(plist, want) {
				t.Errorf("build/darwin/%s missing %q", plistName, want)
			}
		}
	}

	nsiBytes, err := os.ReadFile(filepath.Join(root, "build", "windows", "installer", "project.nsi"))
	if err != nil {
		t.Fatalf("reading build/windows/installer/project.nsi: %v", err)
	}
	nsi := string(nsiBytes)
	for _, want := range []string{
		`!macro THAW_ASSOCIATE_FILE`,
		`!macro THAW_UNASSOCIATE_FILE`,
		`!macro THAW_ASSOCIATE_PROTOCOL`,
		`!macro THAW_UNASSOCIATE_PROTOCOL`,
		`"URL Protocol"`,
		`'$\"$INSTDIR\${PRODUCT_EXECUTABLE}$\" $\"%1$\"'`,
		`OpenWithProgids`,
		`!insertmacro THAW_ASSOCIATE_FILE "sql"   "Thaw.SQL"`,
		`!insertmacro THAW_ASSOCIATE_FILE "ipynb" "Thaw.Notebook"`,
		`!insertmacro THAW_ASSOCIATE_PROTOCOL "thaw" "Thaw Deep Link"`,
		`!insertmacro THAW_UNASSOCIATE_FILE "sql"   "Thaw.SQL"`,
		`!insertmacro THAW_UNASSOCIATE_FILE "ipynb" "Thaw.Notebook"`,
		`!insertmacro THAW_UNASSOCIATE_PROTOCOL "thaw"`,
		`SHChangeNotify`,
	} {
		if !strings.Contains(nsi, want) {
			t.Errorf("build/windows/installer/project.nsi missing %q", want)
		}
	}
}

// TestResolveLinuxVersion verifies scripts/resolve-linux-version.sh handles
// semver values, branch fallbacks when non-strict, and fail-closed errors on
// non-X.Y.Z tags when strict=true.
func TestResolveLinuxVersion(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not found on PATH")
	}
	root := repoRoot(t)
	script := filepath.Join(root, "scripts", "resolve-linux-version.sh")

	cfgPath := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(cfgPath, []byte("version: '3'\ninfo:\n  version: \"1.4.2\"\n"), 0o600); err != nil {
		t.Fatalf("writing temp config.yml: %v", err)
	}

	for _, tc := range []struct {
		ver     string
		strict  string
		want    string
		wantErr bool
	}{
		{ver: "2.3.4", strict: "false", want: "2.3.4"},
		{ver: "v2.3.4", strict: "true", want: "2.3.4"},
		{ver: "feat-linux-packages-arm64", strict: "false", want: "1.4.2"},
		{ver: "", strict: "false", want: "1.4.2"},
		{ver: "1.2.0-rc.1", strict: "true", wantErr: true},
		{ver: "feat-linux-packages-arm64", strict: "true", wantErr: true},
		{ver: "", strict: "true", wantErr: true},
	} {
		cmd := exec.Command("sh", script, tc.ver, tc.strict, cfgPath)
		out, err := cmd.CombinedOutput()
		if tc.wantErr {
			if err == nil {
				t.Errorf("resolve-linux-version(%q, strict=%s) succeeded with %q, want error", tc.ver, tc.strict, strings.TrimSpace(string(out)))
			}
			continue
		}
		if err != nil {
			t.Errorf("resolve-linux-version(%q, strict=%s) failed: %v\n%s", tc.ver, tc.strict, err, out)
			continue
		}
		if got := strings.TrimSpace(string(out)); got != tc.want {
			t.Errorf("resolve-linux-version(%q, strict=%s) = %q, want %q", tc.ver, tc.strict, got, tc.want)
		}
	}
}

// TestLinuxNFPMConfigAndTaskfileInvariants validates build/linux/nfpm/nfpm.yaml,
// its lifecycle scripts, and pinned SHA-256 linuxdeploy usage in
// build/linux/Taskfile.yml.
func TestLinuxNFPMConfigAndTaskfileInvariants(t *testing.T) {
	root := repoRoot(t)
	nfpmBytes, err := os.ReadFile(filepath.Join(root, "build", "linux", "nfpm", "nfpm.yaml"))
	if err != nil {
		t.Fatalf("reading nfpm.yaml: %v", err)
	}
	nfpm := stripYAMLComments(string(nfpmBytes))

	for _, want := range []string{
		`name: "thaw"`,
		`arch: "${GOARCH}"`,
		`version: "${PKG_VERSION}"`,
		`license: "GPL-3.0-or-later"`,
		`dst: "/usr/bin/thaw"`,
		`dst: "/usr/share/applications/thaw.desktop"`,
		`dst: "/usr/share/icons/hicolor/128x128/apps/thaw.png"`,
		`dst: "/usr/share/icons/hicolor/256x256/apps/thaw.png"`,
		`dst: "/usr/share/icons/hicolor/512x512/apps/thaw.png"`,
		`dst: "/usr/share/doc/thaw/LICENSE"`,
		`- libgtk-4-1`,
		`- libwebkitgtk-6.0-4`,
		`- libx11-6`,
		`- gtk4`,
		`- webkitgtk6.0`,
		`- libX11`,
	} {
		if !strings.Contains(nfpm, want) {
			t.Errorf("build/linux/nfpm/nfpm.yaml missing required entry %q", want)
		}
	}

	taskBytes, err := os.ReadFile(filepath.Join(root, "build", "linux", "Taskfile.yml"))
	if err != nil {
		t.Fatalf("reading build/linux/Taskfile.yml: %v", err)
	}
	task := stripYAMLComments(string(taskBytes))
	for _, want := range []string{
		"LINUXDEPLOY_VERSION:",
		"LINUXDEPLOY_SHA256_X86_64:",
		"LINUXDEPLOY_SHA256_AARCH64:",
		"sha256sum -c -",
	} {
		if !strings.Contains(task, want) {
			t.Errorf("build/linux/Taskfile.yml missing pinned linuxdeploy verification %q", want)
		}
	}
	if strings.Contains(task, "/download/continuous/") {
		t.Errorf("build/linux/Taskfile.yml must not download unpinned continuous linuxdeploy")
	}

	for _, script := range []string{"postinstall.sh", "postremove.sh"} {
		path := filepath.Join(root, "build", "linux", "nfpm", "scripts", script)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat %s: %v", script, err)
		}
		if info.Mode()&0o111 == 0 {
			t.Errorf("%s must be executable (mode %v)", script, info.Mode())
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("reading %s: %v", script, err)
		}
		if !strings.HasPrefix(string(data), "#!/bin/sh\n") {
			t.Errorf("%s must start with #!/bin/sh", script)
		}
	}
}

// TestLinuxPackageWorkflowInvariants verifies that both build.yml and
// manual-release.yml build linux/amd64 and linux/arm64 packages, enforce
// STRICT_VERSION on release/tag builds, and aggregate GPG-signed checksums in
// a dedicated post-build job that runs unless the workflow is canceled
// (using the production key only in manual-release.yml and an ephemeral key in
// build.yml dry runs).
func TestLinuxPackageWorkflowInvariants(t *testing.T) {
	root := repoRoot(t)
	for _, rel := range []string{
		".github/workflows/build.yml",
		".github/workflows/manual-release.yml",
	} {
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("reading %s: %v", rel, err)
		}
		wf := stripYAMLComments(string(data))
		for _, want := range []string{
			"ubuntu-24.04-arm",
			"wails3 task linux:package",
			"STRICT_VERSION=",
			"desktop-file-validate build/linux/thaw.desktop",
			"linux-checksums-${{ matrix.arch }}",
			"checksums:",
			"!cancelled()", //nolint:misspell // GitHub Actions status function uses British spelling
			"checksums-linux-amd64.txt",
			"checksums-linux-arm64.txt",
			"gpg --verify checksums.txt.sig checksums.txt",
		} {
			if !strings.Contains(wf, want) {
				t.Errorf("%s missing required Linux packaging/signing step %q", rel, want)
			}
		}

		if strings.HasSuffix(rel, "manual-release.yml") {
			want := "gpg --detach-sign --armor --local-user releases@technarion.com --output checksums.txt.sig checksums.txt"
			if !strings.Contains(wf, want) {
				t.Errorf("%s missing required production Linux GPG signing step %q", rel, want)
			}
		} else {
			for _, want := range []string{
				"--quick-generate-key",
				"checksums.ephemeral.gpg.pub",
			} {
				if !strings.Contains(wf, want) {
					t.Errorf("%s missing ephemeral dry-run GPG step %q", rel, want)
				}
			}
			for _, forbidden := range []string{
				"releases@technarion.com",
				"GPG_PRIVATE_KEY",
				"GPG_PASSPHRASE",
				"ghaction-import-gpg",
			} {
				if strings.Contains(wf, forbidden) {
					t.Errorf("%s must not use production GPG signing material %q on dry runs", rel, forbidden)
				}
			}
		}
	}
}

// TestLinuxDebAndRpmPackaging runs `wails3 tool package` end-to-end against the
// repository's real build/linux/nfpm/nfpm.yaml for both amd64 and arm64 in an
// isolated temp directory, then inspects the generated .deb control metadata
// and payload paths in pure Go.
func TestLinuxDebAndRpmPackaging(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping wails3 package test in -short mode")
	}
	if _, err := exec.LookPath("wails3"); err != nil {
		t.Skip("wails3 CLI not found on PATH")
	}

	root := repoRoot(t)
	work := t.TempDir()

	// Stage a self-contained copy of the packaging inputs so the repo tree is
	// never modified during the test.
	for _, dir := range []string{
		filepath.Join(work, "build", "bin"),
		filepath.Join(work, "build", "linux", "nfpm", "scripts"),
		filepath.Join(work, "build", "linux", "icons", "128x128"),
		filepath.Join(work, "build", "linux", "icons", "256x256"),
		filepath.Join(work, "build", "linux", "icons", "512x512"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	copyTestFile(t, filepath.Join(root, "LICENSE"), filepath.Join(work, "LICENSE"), 0o644)
	copyTestFile(t, filepath.Join(root, "build", "linux", "thaw.desktop"), filepath.Join(work, "build", "linux", "thaw.desktop"), 0o644)
	copyTestFile(t, filepath.Join(root, "build", "linux", "nfpm", "nfpm.yaml"), filepath.Join(work, "build", "linux", "nfpm", "nfpm.yaml"), 0o644)
	copyTestFile(t, filepath.Join(root, "build", "linux", "nfpm", "scripts", "postinstall.sh"), filepath.Join(work, "build", "linux", "nfpm", "scripts", "postinstall.sh"), 0o755)
	copyTestFile(t, filepath.Join(root, "build", "linux", "nfpm", "scripts", "postremove.sh"), filepath.Join(work, "build", "linux", "nfpm", "scripts", "postremove.sh"), 0o755)
	for _, size := range []string{"128x128", "256x256", "512x512"} {
		copyTestFile(
			t,
			filepath.Join(root, "build", "linux", "icons", size, "thaw.png"),
			filepath.Join(work, "build", "linux", "icons", size, "thaw.png"),
			0o644,
		)
	}
	if err := os.WriteFile(filepath.Join(work, "build", "bin", "thaw"), []byte("#!/bin/sh\necho thaw\n"), 0o755); err != nil {
		t.Fatalf("writing dummy binary: %v", err)
	}

	for _, arch := range []string{"amd64", "arm64"} {
		for _, format := range []string{"deb", "rpm"} {
			pkgCmd := exec.Command(
				"wails3", "tool", "package",
				"-name", "thaw-"+arch,
				"-format", format,
				"-config", filepath.Join(work, "build", "linux", "nfpm", "nfpm.yaml"),
				"-out", filepath.Join(work, "build", "bin"),
			)
			pkgCmd.Dir = work
			pkgCmd.Env = append(os.Environ(), "GOARCH="+arch, "PKG_VERSION=1.2.3")
			if out, err := pkgCmd.CombinedOutput(); err != nil {
				t.Fatalf("wails3 tool package (%s/%s) failed: %v\n%s", format, arch, err, out)
			}
		}

		debData, err := os.ReadFile(filepath.Join(work, "build", "bin", "thaw-"+arch+".deb"))
		if err != nil {
			t.Fatalf("reading thaw-%s.deb: %v", arch, err)
		}
		control := readDebControlFile(t, debData)
		for _, want := range []string{
			"Package: thaw\n",
			"Version: 1.2.3-1\n",
			"Architecture: " + arch + "\n",
			"License: GPL-3.0-or-later\n",
			"Depends: libgtk-4-1, libwebkitgtk-6.0-4, libx11-6\n",
		} {
			if !strings.Contains(control, want) {
				t.Errorf("thaw-%s.deb control missing %q:\n%s", arch, want, control)
			}
		}

		// Verify RPM magic bytes (0xED 0xAB 0xEE 0xDB).
		rpmData, err := os.ReadFile(filepath.Join(work, "build", "bin", "thaw-"+arch+".rpm"))
		if err != nil {
			t.Fatalf("reading thaw-%s.rpm: %v", arch, err)
		}
		if len(rpmData) < 4 || !bytes.Equal(rpmData[:4], []byte{0xed, 0xab, 0xee, 0xdb}) {
			t.Errorf("thaw-%s.rpm does not begin with RPM magic header", arch)
		}
	}
}

func copyTestFile(t *testing.T, src, dst string, mode os.FileMode) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("reading %s: %v", src, err)
	}
	if err := os.WriteFile(dst, data, mode); err != nil {
		t.Fatalf("writing %s: %v", dst, err)
	}
}

// readDebControlFile extracts ./control from a Debian .deb ar archive without
// requiring external dpkg/ar binaries.
func readDebControlFile(t *testing.T, deb []byte) string {
	t.Helper()
	const arMagic = "!<arch>\n"
	if len(deb) < len(arMagic) || string(deb[:len(arMagic)]) != arMagic {
		t.Fatalf("invalid .deb ar header")
	}
	off := len(arMagic)
	for off+60 <= len(deb) {
		hdr := deb[off : off+60]
		name := strings.TrimSpace(strings.TrimSuffix(string(hdr[0:16]), "/"))
		sizeStr := strings.TrimSpace(string(hdr[48:58]))
		size, err := strconv.Atoi(sizeStr)
		if err != nil {
			t.Fatalf("parsing ar member size %q: %v", sizeStr, err)
		}
		off += 60
		if off+size > len(deb) {
			t.Fatalf("ar member %q truncated", name)
		}
		member := deb[off : off+size]
		off += size
		if size%2 == 1 {
			off++
		}
		if name == "control.tar.gz" {
			gz, err := gzip.NewReader(bytes.NewReader(member))
			if err != nil {
				t.Fatalf("gzip.NewReader(control.tar.gz): %v", err)
			}
			defer func() { _ = gz.Close() }()
			tr := tar.NewReader(gz)
			for {
				th, err := tr.Next()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatalf("tar.Next: %v", err)
				}
				if strings.TrimPrefix(th.Name, "./") == "control" {
					b, err := io.ReadAll(tr)
					if err != nil {
						t.Fatalf("reading control: %v", err)
					}
					return string(b)
				}
			}
		}
	}
	t.Fatalf("control.tar.gz/control not found in .deb archive")
	return ""
}
