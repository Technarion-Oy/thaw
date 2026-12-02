// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !mas

package updater

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"
	wailsgithub "github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

type fakeFileInfo struct {
	name string
	mode fs.FileMode
}

func (f fakeFileInfo) Name() string       { return f.name }
func (f fakeFileInfo) Size() int64        { return 123 }
func (f fakeFileInfo) Mode() fs.FileMode  { return f.mode }
func (f fakeFileInfo) ModTime() time.Time { return time.Time{} }
func (f fakeFileInfo) IsDir() bool        { return f.mode.IsDir() }
func (f fakeFileInfo) Sys() any           { return nil }

func TestPinnedPublicKeyParses(t *testing.T) {
	pub, err := PinnedPublicKey()
	if err != nil {
		t.Fatalf("PinnedPublicKey() failed: %v", err)
	}
	if len(pub) != ed25519.PublicKeySize {
		t.Fatalf("PinnedPublicKey() len = %d, want %d", len(pub), ed25519.PublicKeySize)
	}
}

func TestParseEd25519PublicKeyErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  []byte
	}{
		{"empty", nil},
		{"garbage", []byte("not-a-key")},
		{"wrong-pem-type", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("abc")})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseEd25519PublicKey(tc.raw); err == nil {
				t.Errorf("ParseEd25519PublicKey(%s) succeeded, want error", tc.name)
			}
		})
	}
}

func TestDetectInstallInfo(t *testing.T) {
	alwaysWritable := func(string) bool { return true }
	neverWritable := func(string) bool { return false }
	regStat := func(name string) func(string) (os.FileInfo, error) {
		return func(p string) (os.FileInfo, error) {
			if p == name {
				return fakeFileInfo{name: name, mode: 0o755}, nil
			}
			return nil, os.ErrNotExist
		}
	}
	missingStat := func(string) (os.FileInfo, error) { return nil, os.ErrNotExist }

	cases := []struct {
		name       string
		in         installProbeInput
		wantMode   InstallMode
		wantUpdate bool
	}{
		{
			name: "darwin-app-writable",
			in: installProbeInput{
				goos:          "darwin",
				exePath:       "/Applications/Thaw.app/Contents/MacOS/thaw",
				isDirWritable: alwaysWritable,
			},
			wantMode:   InstallModeMacAppBundle,
			wantUpdate: true,
		},
		{
			name: "darwin-app-readonly",
			in: installProbeInput{
				goos:          "darwin",
				exePath:       "/Applications/Thaw.app/Contents/MacOS/thaw",
				isDirWritable: neverWritable,
			},
			wantMode:   InstallModeManual,
			wantUpdate: false,
		},
		{
			name: "darwin-unbundled-binary",
			in: installProbeInput{
				goos:          "darwin",
				exePath:       "/Users/alice/code/thaw/build/bin/thaw",
				isDirWritable: alwaysWritable,
			},
			wantMode:   InstallModeManual,
			wantUpdate: false,
		},
		{
			name: "darwin-app-translocation",
			in: installProbeInput{
				goos:          "darwin",
				exePath:       "/private/var/folders/xx/yy/T/AppTranslocation/UUID/d/Thaw.app/Contents/MacOS/thaw",
				isDirWritable: alwaysWritable,
			},
			wantMode:   InstallModeManual,
			wantUpdate: false,
		},
		{
			name: "darwin-dmg-volume",
			in: installProbeInput{
				goos:          "darwin",
				exePath:       "/Volumes/Thaw/Thaw.app/Contents/MacOS/thaw",
				isDirWritable: alwaysWritable,
			},
			wantMode:   InstallModeManual,
			wantUpdate: false,
		},
		{
			name: "darwin-homebrew-cask-symlink",
			in: installProbeInput{
				goos:          "darwin",
				exePath:       "/Applications/Thaw.app/Contents/MacOS/thaw",
				resolvedPath:  "/opt/homebrew/Caskroom/thaw/0.11.0/Thaw.app/Contents/MacOS/thaw",
				isDirWritable: alwaysWritable,
			},
			wantMode:   InstallModeManual,
			wantUpdate: false,
		},
		{
			name: "windows-portable-writable",
			in: installProbeInput{
				goos:          "windows",
				exePath:       `C:\Users\alice\Downloads\thaw.exe`,
				stat:          missingStat,
				isDirWritable: alwaysWritable,
			},
			wantMode:   InstallModeWindowsPortable,
			wantUpdate: true,
		},
		{
			name: "windows-nsis-per-user-writable",
			in: installProbeInput{
				goos:          "windows",
				exePath:       `C:\Users\alice\AppData\Local\Programs\Thaw\thaw.exe`,
				stat:          regStat(`C:\Users\alice\AppData\Local\Programs\Thaw\uninstall.exe`),
				isDirWritable: alwaysWritable,
			},
			wantMode:   InstallModeWindowsNSIS,
			wantUpdate: true,
		},
		{
			name: "windows-program-files-readonly",
			in: installProbeInput{
				goos:          "windows",
				exePath:       `C:\Program Files\Thaw\thaw.exe`,
				stat:          regStat(`C:\Program Files\Thaw\uninstall.exe`),
				isDirWritable: neverWritable,
			},
			wantMode:   InstallModeManual,
			wantUpdate: false,
		},
		{
			name: "windows-store-windowsapps",
			in: installProbeInput{
				goos:          "windows",
				exePath:       `C:\Program Files\WindowsApps\Technarion.Thaw\thaw.exe`,
				stat:          missingStat,
				isDirWritable: alwaysWritable,
			},
			wantMode:   InstallModeManual,
			wantUpdate: false,
		},
		{
			name: "linux-appimage-writable",
			in: installProbeInput{
				goos:    "linux",
				exePath: "/tmp/.mount_thaw123/usr/bin/thaw",
				getenv: func(k string) string {
					switch k {
					case "APPIMAGE":
						return "/home/alice/Applications/thaw-0.11.0-linux-amd64.AppImage"
					case "APPDIR":
						return "/tmp/.mount_thaw123"
					}
					return ""
				},
				stat:          regStat("/home/alice/Applications/thaw-0.11.0-linux-amd64.AppImage"),
				isDirWritable: alwaysWritable,
			},
			wantMode:   InstallModeLinuxAppImage,
			wantUpdate: true,
		},
		{
			name: "linux-appimage-readonly-dir",
			in: installProbeInput{
				goos:    "linux",
				exePath: "/tmp/.mount_thaw123/usr/bin/thaw",
				getenv: func(k string) string {
					switch k {
					case "APPIMAGE":
						return "/opt/thaw/thaw-0.11.0-linux-amd64.AppImage"
					case "APPDIR":
						return "/tmp/.mount_thaw123"
					}
					return ""
				},
				stat:          regStat("/opt/thaw/thaw-0.11.0-linux-amd64.AppImage"),
				isDirWritable: neverWritable,
			},
			wantMode:   InstallModeManual,
			wantUpdate: false,
		},
		{
			name: "linux-inherited-appimage-env-ignored-outside-appdir",
			in: installProbeInput{
				goos:    "linux",
				exePath: "/home/alice/bin/thaw",
				getenv: func(k string) string {
					switch k {
					case "APPIMAGE":
						return "/home/alice/Other.AppImage"
					case "APPDIR":
						return "/tmp/.mount_other"
					}
					return ""
				},
				stat:          regStat("/home/alice/Other.AppImage"),
				isDirWritable: alwaysWritable,
			},
			wantMode:   InstallModeLinuxBinary,
			wantUpdate: true,
		},
		{
			name: "linux-deb-rpm-usr-bin-blocked-even-as-root",
			in: installProbeInput{
				goos:          "linux",
				exePath:       "/usr/bin/thaw",
				isDirWritable: alwaysWritable,
			},
			wantMode:   InstallModeManual,
			wantUpdate: false,
		},
		{
			name: "linux-flatpak",
			in: installProbeInput{
				goos:          "linux",
				exePath:       "/app/bin/thaw",
				getenv:        func(k string) string { if k == "FLATPAK_ID" { return "com.technarion.thaw" }; return "" },
				isDirWritable: alwaysWritable,
			},
			wantMode:   InstallModeManual,
			wantUpdate: false,
		},
		{
			name: "linux-snap",
			in: installProbeInput{
				goos:          "linux",
				exePath:       "/snap/thaw/current/bin/thaw",
				getenv:        func(k string) string { if k == "SNAP" { return "/snap/thaw/current" }; return "" },
				isDirWritable: alwaysWritable,
			},
			wantMode:   InstallModeManual,
			wantUpdate: false,
		},
		{
			name: "linux-standalone-writable",
			in: installProbeInput{
				goos:          "linux",
				exePath:       "/home/alice/.local/bin/thaw",
				isDirWritable: alwaysWritable,
			},
			wantMode:   InstallModeLinuxBinary,
			wantUpdate: true,
		},
		{
			name: "linux-standalone-readonly",
			in: installProbeInput{
				goos:          "linux",
				exePath:       "/home/alice/.local/bin/thaw",
				isDirWritable: neverWritable,
			},
			wantMode:   InstallModeManual,
			wantUpdate: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := detectInstallInfo(tc.in)
			if got.Mode != tc.wantMode || got.CanSelfUpdate != tc.wantUpdate {
				t.Errorf("detectInstallInfo() = %+v, want Mode=%q CanSelfUpdate=%v", got, tc.wantMode, tc.wantUpdate)
			}
			if !got.CanSelfUpdate && got.ManualReason == "" {
				t.Errorf("manual install must provide non-empty ManualReason")
			}
		})
	}
}

func TestAssetMatcherAllTargets(t *testing.T) {
	// Full 14-asset + 5 sidecar release list matching manual-release.yml (installer
	// intentionally placed BEFORE portable, and .deb/.rpm BEFORE raw binary, to
	// prove strict selection).
	assets := []wailsgithub.ReleaseAsset{
		{Name: "SHA256SUMS"},
		{Name: "SHA256SUMS.ed25519"},
		{Name: "SHA256SUMS.sig"},
		{Name: "checksums.txt"},
		{Name: "checksums.txt.sig"},
		{Name: "thaw-1.2.3-darwin-amd64.zip"},
		{Name: "thaw-1.2.3-darwin-arm64.zip"},
		{Name: "thaw-1.2.3-windows-amd64-installer.exe"},
		{Name: "thaw-1.2.3-windows-amd64-portable.exe"},
		{Name: "thaw-1.2.3-windows-arm64-installer.exe"},
		{Name: "thaw-1.2.3-windows-arm64-portable.exe"},
		{Name: "thaw-1.2.3-linux-amd64.deb"},
		{Name: "thaw-1.2.3-linux-amd64.rpm"},
		{Name: "thaw-1.2.3-linux-amd64.AppImage"},
		{Name: "thaw-1.2.3-linux-amd64"},
		{Name: "thaw-1.2.3-linux-arm64.deb"},
		{Name: "thaw-1.2.3-linux-arm64.rpm"},
		{Name: "thaw-1.2.3-linux-arm64.AppImage"},
		{Name: "thaw-1.2.3-linux-arm64"},
	}

	cases := []struct {
		mode     InstallMode
		platform string
		arch     string
		want     string
	}{
		{InstallModeMacAppBundle, "darwin", "arm64", "thaw-1.2.3-darwin-arm64.zip"},
		{InstallModeMacAppBundle, "darwin", "amd64", "thaw-1.2.3-darwin-amd64.zip"},
		{InstallModeWindowsPortable, "windows", "amd64", "thaw-1.2.3-windows-amd64-portable.exe"},
		{InstallModeWindowsNSIS, "windows", "amd64", "thaw-1.2.3-windows-amd64-portable.exe"},
		{InstallModeWindowsPortable, "windows", "arm64", "thaw-1.2.3-windows-arm64-portable.exe"},
		{InstallModeWindowsNSIS, "windows", "arm64", "thaw-1.2.3-windows-arm64-portable.exe"},
		{InstallModeLinuxAppImage, "linux", "amd64", "thaw-1.2.3-linux-amd64.AppImage"},
		{InstallModeLinuxAppImage, "linux", "arm64", "thaw-1.2.3-linux-arm64.AppImage"},
		{InstallModeLinuxBinary, "linux", "amd64", "thaw-1.2.3-linux-amd64"},
		{InstallModeLinuxBinary, "linux", "arm64", "thaw-1.2.3-linux-arm64"},
		{InstallModeManual, "linux", "amd64", "thaw-1.2.3-linux-amd64.AppImage"},
		{InstallModeManual, "linux", "arm64", "thaw-1.2.3-linux-arm64.AppImage"},
	}

	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s-%s-%s", tc.mode, tc.platform, tc.arch), func(t *testing.T) {
			idx := AssetMatcherFor(tc.mode)(wailsupdater.CheckRequest{
				Platform: tc.platform,
				Arch:     tc.arch,
			}, assets)
			if idx < 0 || idx >= len(assets) {
				t.Fatalf("matched index = %d, want asset %q", idx, tc.want)
			}
			if assets[idx].Name != tc.want {
				t.Errorf("matched %q, want %q", assets[idx].Name, tc.want)
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestProxyFallbackTransportFallsBackToDirect(t *testing.T) {
	var sawUA atomic.Value
	var proxyHits, directHits atomic.Int32

	deadProxy, _ := url.Parse("http://proxy.corp.invalid:8080")
	tr := &proxyFallbackTransport{
		systemProxyFn: func(*http.Request) (*url.URL, error) { return deadProxy, nil },
		envProxySetFn: func() bool { return false },
		systemTransport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			proxyHits.Add(1)
			return nil, errors.New("proxy dial failed")
		}),
		directTransport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			directHits.Add(1)
			sawUA.Store(r.Header.Get("User-Agent"))
			rec := httptest.NewRecorder()
			rec.WriteHeader(http.StatusOK)
			_, _ = rec.WriteString("ok")
			return rec.Result(), nil
		}),
	}
	client := &http.Client{Transport: tr}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.github.com/test", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("expected direct fallback to succeed, got %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if proxyHits.Load() != 1 || directHits.Load() != 1 {
		t.Errorf("hits: proxy=%d direct=%d, want 1 and 1", proxyHits.Load(), directHits.Load())
	}
	if ua, _ := sawUA.Load().(string); ua != userAgent {
		t.Errorf("User-Agent = %q, want %q", ua, userAgent)
	}
}

type mockReleaseOpts struct {
	tagName         string
	assetName       string
	assetPayload    []byte
	downloadPayload []byte // if non-nil, served on actual asset download (to test corruption)
	pubPEM          []byte
	privKey         ed25519.PrivateKey
	omitSig         bool
	omitEd25519     bool
	tamperSig       bool
	tamperSums      bool
	tamperEd25519   bool
}

type mockGitHubBackend struct {
	baseURL string
	client  *http.Client
	apiHits *atomic.Int32
}

func newTestEd25519Keypair(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey, []byte) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	pubPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	return pub, priv, pubPEM
}

func startMockGitHubReleaseServer(t *testing.T, opts mockReleaseOpts) *mockGitHubBackend {
	t.Helper()
	var apiHits atomic.Int32
	const baseURL = "https://mock.github.test"

	sum := sha256.Sum256(opts.assetPayload)
	sumsBytes := []byte(fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), opts.assetName))
	manifestSig := ed25519.Sign(opts.privKey, sumsBytes)
	artifactSig := ed25519.Sign(opts.privKey, sum[:])
	edBytes := []byte(fmt.Sprintf("%s  %s\n", base64.StdEncoding.EncodeToString(artifactSig), opts.assetName))

	if opts.tamperSig {
		manifestSig[0] ^= 0xff
	}
	if opts.tamperSums {
		sumsBytes = bytes.Replace(sumsBytes, []byte(opts.assetName), []byte(opts.assetName+" "), 1)
	}
	if opts.tamperEd25519 {
		badSig := append([]byte(nil), artifactSig...)
		badSig[0] ^= 0xff
		edBytes = []byte(fmt.Sprintf("%s  %s\n", base64.StdEncoding.EncodeToString(badSig), opts.assetName))
	}

	dlBytes := opts.assetPayload
	if opts.downloadPayload != nil {
		dlBytes = opts.downloadPayload
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/Technarion-Oy/thaw/releases/latest":
			apiHits.Add(1)
			assets := []map[string]any{
				{
					"id":           1,
					"name":         opts.assetName,
					"content_type": "application/octet-stream",
					"size":         len(dlBytes),
					"url":          baseURL + "/assets/bin",
				},
				{
					"id":           2,
					"name":         "SHA256SUMS",
					"content_type": "text/plain",
					"size":         len(sumsBytes),
					"url":          baseURL + "/assets/SHA256SUMS",
				},
			}
			if !opts.omitSig {
				assets = append(assets, map[string]any{
					"id":           3,
					"name":         "SHA256SUMS.sig",
					"content_type": "application/octet-stream",
					"size":         len(manifestSig),
					"url":          baseURL + "/assets/SHA256SUMS.sig",
				})
			}
			if !opts.omitEd25519 {
				assets = append(assets, map[string]any{
					"id":           4,
					"name":         "SHA256SUMS.ed25519",
					"content_type": "text/plain",
					"size":         len(edBytes),
					"url":          baseURL + "/assets/SHA256SUMS.ed25519",
				})
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": opts.tagName,
				"name":     "Thaw " + opts.tagName,
				"body":     "## Changes\n- Added self-update",
				"html_url": "https://github.com/Technarion-Oy/thaw/releases/tag/" + opts.tagName,
				"assets":   assets,
			})
		case "/assets/bin":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(dlBytes)
		case "/assets/SHA256SUMS":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(sumsBytes)
		case "/assets/SHA256SUMS.sig":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(manifestSig)
		case "/assets/SHA256SUMS.ed25519":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(edBytes)
		default:
			http.NotFound(w, r)
		}
	})

	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, r)
			return rec.Result(), nil
		}),
	}
	return &mockGitHubBackend{
		baseURL: baseURL,
		client:  client,
		apiHits: &apiHits,
	}
}

type noopUpdaterHost struct {
	events []string
}

func (h *noopUpdaterHost) Emit(name string, _ ...any) bool {
	h.events = append(h.events, name)
	return true
}
func (h *noopUpdaterHost) OnEvent(string, func(any)) func() { return func() {} }
func (h *noopUpdaterHost) OpenWindow(wailsupdater.WindowOptions) wailsupdater.WindowHandle {
	return nil
}
func (h *noopUpdaterHost) Quit() {}

func TestSignedGitHubProviderEndToEndWithWailsUpdater(t *testing.T) {
	_, priv, pubPEM := newTestEd25519Keypair(t)
	payload := []byte("signed-thaw-binary-v1.2.3")
	srv := startMockGitHubReleaseServer(t, mockReleaseOpts{
		tagName:      "v1.2.3",
		assetName:    "thaw-1.2.3-linux-amd64",
		assetPayload: payload,
		pubPEM:       pubPEM,
		privKey:      priv,
	})

	prov, err := NewSignedGitHubProvider(SignedProviderConfig{
		Repository:  Repository,
		BaseURL:     srv.baseURL,
		PublicKey:   pubPEM,
		InstallMode: InstallModeLinuxBinary,
		HTTPClient:  srv.client,
	})
	if err != nil {
		t.Fatalf("NewSignedGitHubProvider: %v", err)
	}

	host := &noopUpdaterHost{}
	u := wailsupdater.New(host)
	if err := u.Init(wailsupdater.Config{
		CurrentVersion: "1.0.0",
		Platform:       "linux",
		Arch:           "amd64",
		Providers:      []wailsupdater.Provider{prov},
		PublicKey:      pubPEM,
		Window:         wailsupdater.WindowNone,
	}); err != nil {
		t.Fatalf("Init: %v", err)
	}

	rel, err := u.Check(context.Background())
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if rel == nil {
		t.Fatal("expected release, got nil")
	}
	if rel.Version != "1.2.3" || rel.Artifact.Filename != "thaw-1.2.3-linux-amd64" {
		t.Fatalf("unexpected release: %+v", rel)
	}
	if rel.Verification == nil || rel.Verification.SignatureAlgo != "ed25519" || len(rel.Verification.Signature) != ed25519.SignatureSize {
		t.Fatalf("expected Ed25519 verification block, got %+v", rel.Verification)
	}

	// Verify Download streams the exact bytes and passes Wails v3's fail-closed
	// Ed25519 verification via DownloadAndInstall. Note DownloadAndInstall
	// stages beside os.Executable() (which is in go test's writable temp dir).
	if err := u.DownloadAndInstall(context.Background()); err != nil {
		t.Fatalf("DownloadAndInstall failed: %v", err)
	}
	if u.State() != wailsupdater.StateReady {
		t.Fatalf("State = %q, want %q", u.State(), wailsupdater.StateReady)
	}
	if gotPath := u.DownloadedPath(); gotPath == "" {
		t.Fatal("expected non-empty DownloadedPath")
	} else {
		gotBytes, err := os.ReadFile(gotPath)
		if err != nil {
			t.Fatalf("read staged artifact: %v", err)
		}
		if !bytes.Equal(gotBytes, payload) {
			t.Fatalf("staged payload mismatch")
		}
		// Clean up temp staging dir created beside test binary.
		_ = os.RemoveAll(gotPath)
	}
}

func TestSignedGitHubProviderFailClosedSecurityGates(t *testing.T) {
	_, priv, pubPEM := newTestEd25519Keypair(t)
	_, _, wrongPubPEM := newTestEd25519Keypair(t)
	payload := []byte("thaw-release-payload")

	t.Run("missing-public-key-rejected-at-init", func(t *testing.T) {
		if _, err := NewSignedGitHubProvider(SignedProviderConfig{
			Repository:  Repository,
			PublicKey:   nil,
			InstallMode: InstallModeLinuxBinary,
		}); err == nil {
			t.Fatal("expected error with empty PublicKey")
		}
	})

	t.Run("dev-build-never-hits-network", func(t *testing.T) {
		srv := startMockGitHubReleaseServer(t, mockReleaseOpts{
			tagName:      "v1.2.3",
			assetName:    "thaw-1.2.3-linux-amd64",
			assetPayload: payload,
			pubPEM:       pubPEM,
			privKey:      priv,
		})
		prov, err := NewSignedGitHubProvider(SignedProviderConfig{
			BaseURL:     srv.baseURL,
			PublicKey:   pubPEM,
			InstallMode: InstallModeLinuxBinary,
			HTTPClient:  srv.client,
		})
		if err != nil {
			t.Fatal(err)
		}
		rel, err := prov.Check(context.Background(), wailsupdater.CheckRequest{
			CurrentVersion: "dev",
			Platform:       "linux",
			Arch:           "amd64",
		})
		if err != nil || rel != nil {
			t.Fatalf("dev check = (%v, %v), want (nil, nil)", rel, err)
		}
		if srv.apiHits.Load() != 0 {
			t.Fatalf("expected 0 network calls for dev build, got %d", srv.apiHits.Load())
		}
	})

	failCases := []struct {
		name    string
		opts    mockReleaseOpts
		pubKey  []byte
		wantErr string
	}{
		{
			name: "missing-SHA256SUMS.sig",
			opts: mockReleaseOpts{
				tagName: "v1.2.3", assetName: "thaw-1.2.3-linux-amd64",
				assetPayload: payload, pubPEM: pubPEM, privKey: priv, omitSig: true,
			},
			pubKey:  pubPEM,
			wantErr: "SHA256SUMS.sig",
		},
		{
			name: "missing-SHA256SUMS.ed25519",
			opts: mockReleaseOpts{
				tagName: "v1.2.3", assetName: "thaw-1.2.3-linux-amd64",
				assetPayload: payload, pubPEM: pubPEM, privKey: priv, omitEd25519: true,
			},
			pubKey:  pubPEM,
			wantErr: "SHA256SUMS.ed25519",
		},
		{
			name: "tampered-SHA256SUMS.sig",
			opts: mockReleaseOpts{
				tagName: "v1.2.3", assetName: "thaw-1.2.3-linux-amd64",
				assetPayload: payload, pubPEM: pubPEM, privKey: priv, tamperSig: true,
			},
			pubKey:  pubPEM,
			wantErr: "verification failed",
		},
		{
			name: "tampered-SHA256SUMS",
			opts: mockReleaseOpts{
				tagName: "v1.2.3", assetName: "thaw-1.2.3-linux-amd64",
				assetPayload: payload, pubPEM: pubPEM, privKey: priv, tamperSums: true,
			},
			pubKey:  pubPEM,
			wantErr: "verification failed",
		},
		{
			name: "wrong-pinned-public-key",
			opts: mockReleaseOpts{
				tagName: "v1.2.3", assetName: "thaw-1.2.3-linux-amd64",
				assetPayload: payload, pubPEM: pubPEM, privKey: priv,
			},
			pubKey:  wrongPubPEM,
			wantErr: "verification failed",
		},
		{
			name: "tampered-per-artifact-ed25519-sig",
			opts: mockReleaseOpts{
				tagName: "v1.2.3", assetName: "thaw-1.2.3-linux-amd64",
				assetPayload: payload, pubPEM: pubPEM, privKey: priv, tamperEd25519: true,
			},
			pubKey:  pubPEM,
			wantErr: "per-artifact Ed25519",
		},
		{
			name: "cross-version-replay-rejected",
			opts: mockReleaseOpts{
				tagName: "v2.0.0", assetName: "thaw-1.0.0-linux-amd64",
				assetPayload: payload, pubPEM: pubPEM, privKey: priv,
			},
			pubKey:  pubPEM,
			wantErr: "does not match release version",
		},
	}

	for _, tc := range failCases {
		t.Run(tc.name, func(t *testing.T) {
			srv := startMockGitHubReleaseServer(t, tc.opts)
			prov, err := NewSignedGitHubProvider(SignedProviderConfig{
				BaseURL:     srv.baseURL,
				PublicKey:   tc.pubKey,
				InstallMode: InstallModeLinuxBinary,
				HTTPClient:  srv.client,
			})
			if err != nil {
				t.Fatalf("NewSignedGitHubProvider: %v", err)
			}
			rel, err := prov.Check(context.Background(), wailsupdater.CheckRequest{
				CurrentVersion: "0.9.0",
				Platform:       "linux",
				Arch:           "amd64",
			})
			if err == nil {
				t.Fatalf("expected Check error containing %q, got rel=%+v", tc.wantErr, rel)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %q, want substring %q", err.Error(), tc.wantErr)
			}
		})
	}

	t.Run("corrupted-download-bytes-rejected-by-wails-verifier", func(t *testing.T) {
		srv := startMockGitHubReleaseServer(t, mockReleaseOpts{
			tagName:         "v1.2.3",
			assetName:       "thaw-1.2.3-linux-amd64",
			assetPayload:    payload,
			downloadPayload: []byte("MITM-corrupted-binary"),
			pubPEM:          pubPEM,
			privKey:         priv,
		})
		prov, err := NewSignedGitHubProvider(SignedProviderConfig{
			BaseURL:     srv.baseURL,
			PublicKey:   pubPEM,
			InstallMode: InstallModeLinuxBinary,
			HTTPClient:  srv.client,
		})
		if err != nil {
			t.Fatal(err)
		}
		host := &noopUpdaterHost{}
		u := wailsupdater.New(host)
		if err := u.Init(wailsupdater.Config{
			CurrentVersion: "1.0.0",
			Platform:       "linux",
			Arch:           "amd64",
			Providers:      []wailsupdater.Provider{prov},
			PublicKey:      pubPEM,
			Window:         wailsupdater.WindowNone,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := u.Check(context.Background()); err != nil {
			t.Fatalf("Check failed: %v", err)
		}
		err = u.DownloadAndInstall(context.Background())
		if err == nil {
			t.Fatal("expected DownloadAndInstall to reject corrupted bytes")
		}
		if errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected cancel error: %v", err)
		}
		if u.State() != wailsupdater.StateError {
			t.Errorf("State = %q, want %q", u.State(), wailsupdater.StateError)
		}
	})
}
