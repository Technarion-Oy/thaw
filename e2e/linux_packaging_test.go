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

// TestGenLinuxAssetsDefaultAndMimeTypes verifies that scripts/gen_linux_assets.go
// produces a valid Desktop Entry Spec 1.0 file, resized hicolor PNG icons,
// automatic MimeType entries for #1050 file associations / URL protocols, and
// safe semver fallback for package versions.
func TestGenLinuxAssetsDefaultAndMimeTypes(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go binary not found on PATH")
	}
	root := repoRoot(t)
	outDir := t.TempDir()

	cmd := exec.Command(
		"go", "run", filepath.Join(root, "scripts", "gen_linux_assets.go"),
		"-config", filepath.Join(root, "build", "config.yml"),
		"-icon", filepath.Join(root, "build", "appicon.png"),
		"-out-dir", outDir,
		"-binary", "thaw",
	)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gen_linux_assets failed: %v\n%s", err, out)
	}

	desktopBytes, err := os.ReadFile(filepath.Join(outDir, "thaw.desktop"))
	if err != nil {
		t.Fatalf("reading generated thaw.desktop: %v", err)
	}
	desktop := string(desktopBytes)
	for _, want := range []string{
		"[Desktop Entry]\n",
		"Version=1.0\n",
		"Type=Application\n",
		"Name=Thaw\n",
		"Exec=thaw %u\n",
		"Icon=thaw\n",
		"Terminal=false\n",
		"Categories=Development;Database;\n",
		"StartupWMClass=thaw\n",
	} {
		if !strings.Contains(desktop, want) {
			t.Errorf("thaw.desktop missing %q:\n%s", want, desktop)
		}
	}
	if strings.Contains(desktop, "MimeType=") {
		t.Errorf("thaw.desktop should omit MimeType= when fileAssociations and protocols are empty:\n%s", desktop)
	}

	for _, size := range []int{128, 256, 512} {
		iconPath := filepath.Join(outDir, "icons", strconv.Itoa(size)+"x"+strconv.Itoa(size), "thaw.png")
		f, err := os.Open(iconPath)
		if err != nil {
			t.Fatalf("opening generated %dx%d icon: %v", size, size, err)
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

	// Verify #1050 readiness: fileAssociations + protocols flow into MimeType=.
	customDir := t.TempDir()
	customConfig := filepath.Join(customDir, "config.yml")
	customYAML := `version: '3'
info:
  productName: "Thaw"
  description: "Snowflake Manager"
  version: "1.4.2"
fileAssociations:
  - ext: sql
    name: SQL File
    mimeType: application/sql
  - ext: ipynb
    name: Notebook
    mimeType: application/x-ipynb+json
protocols:
  - scheme: thaw
    description: Thaw Deep Link
`
	if err := os.WriteFile(customConfig, []byte(customYAML), 0o600); err != nil {
		t.Fatalf("writing custom config.yml: %v", err)
	}
	mimeOut := filepath.Join(customDir, "out")
	cmd = exec.Command(
		"go", "run", filepath.Join(root, "scripts", "gen_linux_assets.go"),
		"-config", customConfig,
		"-icon", filepath.Join(root, "build", "appicon.png"),
		"-out-dir", mimeOut,
		"-binary", "thaw",
	)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gen_linux_assets (custom config) failed: %v\n%s", err, out)
	}
	mimeDesktop, err := os.ReadFile(filepath.Join(mimeOut, "thaw.desktop"))
	if err != nil {
		t.Fatalf("reading custom thaw.desktop: %v", err)
	}
	wantMime := "MimeType=application/sql;application/x-ipynb+json;x-scheme-handler/thaw;\n"
	if !strings.Contains(string(mimeDesktop), wantMime) {
		t.Errorf("custom thaw.desktop missing %q:\n%s", wantMime, mimeDesktop)
	}

	// Verify -print-version resolution (semver override vs branch-name fallback).
	for _, tc := range []struct {
		arg  string
		want string
	}{
		{arg: "2.3.4", want: "2.3.4"},
		{arg: "v2.3.4", want: "2.3.4"},
		{arg: "feat-linux-packages-arm64", want: "1.4.2"},
		{arg: "", want: "1.4.2"},
	} {
		vCmd := exec.Command(
			"go", "run", filepath.Join(root, "scripts", "gen_linux_assets.go"),
			"-config", customConfig,
			"-print-version",
			"-version", tc.arg,
		)
		vCmd.Dir = root
		out, err := vCmd.CombinedOutput()
		if err != nil {
			t.Fatalf("gen_linux_assets -print-version -version %q failed: %v\n%s", tc.arg, err, out)
		}
		if got := strings.TrimSpace(string(out)); got != tc.want {
			t.Errorf("-print-version -version %q = %q, want %q", tc.arg, got, tc.want)
		}
	}
}

// TestLinuxNFPMConfigAndScripts validates build/linux/nfpm/nfpm.yaml and its
// lifecycle scripts so package dependencies, license, and install paths cannot
// silently regress.
func TestLinuxNFPMConfigAndScripts(t *testing.T) {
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
// manual-release.yml build linux/amd64 and linux/arm64 packages and aggregate
// GPG-signed checksums in a single post-build job (preventing amd64/arm64 races
// on checksums.txt).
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
			"desktop-file-validate build/linux/thaw.desktop",
			"linux-checksums-${{ matrix.arch }}",
			"checksums:",
			"checksums-linux-amd64.txt",
			"checksums-linux-arm64.txt",
			"gpg --detach-sign --armor --local-user releases@technarion.com --output checksums.txt.sig checksums.txt",
			"gpg --verify checksums.txt.sig checksums.txt",
		} {
			if !strings.Contains(wf, want) {
				t.Errorf("%s missing required Linux packaging/signing step %q", rel, want)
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
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go binary not found on PATH")
	}

	root := repoRoot(t)
	work := t.TempDir()

	// Stage a self-contained copy of the packaging inputs so the repo tree is
	// never modified during the test.
	for _, dir := range []string{
		filepath.Join(work, "build", "bin"),
		filepath.Join(work, "build", "linux", "nfpm", "scripts"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	copyTestFile(t, filepath.Join(root, "LICENSE"), filepath.Join(work, "LICENSE"), 0o644)
	copyTestFile(t, filepath.Join(root, "build", "linux", "nfpm", "nfpm.yaml"), filepath.Join(work, "build", "linux", "nfpm", "nfpm.yaml"), 0o644)
	copyTestFile(t, filepath.Join(root, "build", "linux", "nfpm", "scripts", "postinstall.sh"), filepath.Join(work, "build", "linux", "nfpm", "scripts", "postinstall.sh"), 0o755)
	copyTestFile(t, filepath.Join(root, "build", "linux", "nfpm", "scripts", "postremove.sh"), filepath.Join(work, "build", "linux", "nfpm", "scripts", "postremove.sh"), 0o755)
	if err := os.WriteFile(filepath.Join(work, "build", "bin", "thaw"), []byte("#!/bin/sh\necho thaw\n"), 0o755); err != nil {
		t.Fatalf("writing dummy binary: %v", err)
	}

	genCmd := exec.Command(
		"go", "run", filepath.Join(root, "scripts", "gen_linux_assets.go"),
		"-config", filepath.Join(root, "build", "config.yml"),
		"-icon", filepath.Join(root, "build", "appicon.png"),
		"-out-dir", filepath.Join(work, "build", "linux"),
		"-binary", "thaw",
	)
	genCmd.Dir = root
	if out, err := genCmd.CombinedOutput(); err != nil {
		t.Fatalf("gen_linux_assets failed: %v\n%s", err, out)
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
