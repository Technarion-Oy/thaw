//go:build ignore

// SPDX-License-Identifier: GPL-3.0-or-later

// gen_linux_assets generates Linux desktop-integration assets from
// build/config.yml and build/appicon.png:
//
//   - build/linux/<binary>.desktop (Desktop Entry Specification 1.0), including
//     MimeType entries derived from fileAssociations[].mimeType and
//     protocols[].scheme (x-scheme-handler/<scheme>) so #1050 flows straight
//     into AppImage, .deb, and .rpm packages.
//   - build/linux/icons/{128x128,256x256,512x512}/<binary>.png resized from
//     build/appicon.png using premultiplied-alpha area averaging (zero external
//     dependencies).
//
// With -print-version it resolves a valid Debian/RPM semver string (preferring
// -version when it matches X.Y.Z, otherwise falling back to info.version in
// build/config.yml) so branch workflow_dispatch builds never pass a branch name
// as a package version.
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type linuxConfig struct {
	productName string
	description string
	version     string
	mimeTypes   []string
	protocols   []string
}

var semverRe = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

func main() {
	configPath := flag.String("config", "build/config.yml", "path to Wails build/config.yml")
	iconPath := flag.String("icon", "build/appicon.png", "path to source PNG icon")
	outDir := flag.String("out-dir", "build/linux", "output directory for generated Linux assets")
	binaryName := flag.String("binary", "thaw", "executable and icon basename")
	versionArg := flag.String("version", "", "optional override version (used if X.Y.Z)")
	printVersion := flag.Bool("print-version", false, "print resolved X.Y.Z package version and exit")
	flag.Parse()

	cfg, err := parseBuildConfig(*configPath)
	if err != nil {
		fatalf("reading %s: %v", *configPath, err)
	}

	if *printVersion {
		v := resolvePackageVersion(*versionArg, cfg.version)
		if v == "" {
			fatalf("could not determine a valid X.Y.Z version from -version=%q or %s", *versionArg, *configPath)
		}
		fmt.Println(v)
		return
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fatalf("creating %s: %v", *outDir, err)
	}

	desktopPath := filepath.Join(*outDir, *binaryName+".desktop")
	desktopBytes := renderDesktopEntry(cfg, *binaryName)
	if err := os.WriteFile(desktopPath, desktopBytes, 0o644); err != nil {
		fatalf("writing %s: %v", desktopPath, err)
	}

	if err := generateIcons(*iconPath, filepath.Join(*outDir, "icons"), *binaryName, []int{128, 256, 512}); err != nil {
		fatalf("generating icons from %s: %v", *iconPath, err)
	}
}

func resolvePackageVersion(override, fallback string) string {
	override = strings.TrimPrefix(strings.TrimSpace(override), "v")
	if semverRe.MatchString(override) {
		return override
	}
	fallback = strings.TrimPrefix(strings.TrimSpace(fallback), "v")
	if semverRe.MatchString(fallback) {
		return fallback
	}
	return ""
}

// parseBuildConfig parses the info, fileAssociations, and protocols sections of
// build/config.yml without requiring third-party YAML packages in go.mod.
func parseBuildConfig(path string) (linuxConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return linuxConfig{}, err
	}

	cfg := linuxConfig{
		productName: "Thaw",
		description: "Snowflake Manager — Free Software (GNU GPL v3)",
	}

	section := ""
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := stripYAMLComment(scanner.Text())
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		indent := len(line) - len(strings.TrimLeft(line, " "))
		if indent == 0 {
			key, val, ok := splitYAMLKeyValue(trimmed)
			if !ok {
				section = ""
				continue
			}
			section = key
			if val == "[]" {
				section = ""
			}
			continue
		}

		item := strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
		key, val, ok := splitYAMLKeyValue(item)
		if !ok {
			continue
		}
		val = unquoteYAML(val)
		if val == "" {
			continue
		}

		switch section {
		case "info":
			switch key {
			case "productName":
				cfg.productName = val
			case "description":
				cfg.description = val
			case "version":
				cfg.version = val
			}
		case "fileAssociations":
			if key == "mimeType" {
				cfg.mimeTypes = append(cfg.mimeTypes, val)
			}
		case "protocols":
			if key == "scheme" {
				cfg.protocols = append(cfg.protocols, val)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return linuxConfig{}, err
	}
	return cfg, nil
}

func stripYAMLComment(line string) string {
	var inSingle, inDouble bool
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle && (i == 0 || line[i-1] != '\\') {
				inDouble = !inDouble
			}
		case '#':
			if !inSingle && !inDouble {
				return line[:i]
			}
		}
	}
	return line
}

func splitYAMLKeyValue(s string) (key, val string, ok bool) {
	idx := strings.IndexByte(s, ':')
	if idx <= 0 {
		return "", "", false
	}
	return strings.TrimSpace(s[:idx]), strings.TrimSpace(s[idx+1:]), true
}

func unquoteYAML(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func renderDesktopEntry(cfg linuxConfig, binary string) []byte {
	var buf bytes.Buffer
	buf.WriteString("[Desktop Entry]\n")
	buf.WriteString("Version=1.0\n")
	buf.WriteString("Type=Application\n")
	fmt.Fprintf(&buf, "Name=%s\n", cfg.productName)
	buf.WriteString("GenericName=Snowflake Manager\n")
	fmt.Fprintf(&buf, "Comment=%s\n", cfg.description)
	fmt.Fprintf(&buf, "Exec=%s %%u\n", binary)
	fmt.Fprintf(&buf, "Icon=%s\n", binary)
	buf.WriteString("Terminal=false\n")
	buf.WriteString("Categories=Development;Database;\n")
	buf.WriteString("Keywords=Snowflake;SQL;Database;IDE;\n")
	buf.WriteString("StartupNotify=true\n")
	fmt.Fprintf(&buf, "StartupWMClass=%s\n", binary)

	mimes := collectMimeTypes(cfg)
	if len(mimes) > 0 {
		fmt.Fprintf(&buf, "MimeType=%s;\n", strings.Join(mimes, ";"))
	}
	return buf.Bytes()
}

func collectMimeTypes(cfg linuxConfig) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(m string) {
		m = strings.TrimSpace(strings.TrimSuffix(m, ";"))
		if m == "" || seen[m] {
			return
		}
		seen[m] = true
		out = append(out, m)
	}
	for _, m := range cfg.mimeTypes {
		add(m)
	}
	for _, scheme := range cfg.protocols {
		scheme = strings.TrimSpace(strings.TrimSuffix(scheme, "://"))
		if scheme != "" {
			add("x-scheme-handler/" + scheme)
		}
	}
	return out
}

func generateIcons(srcPath, iconsRoot, binary string, sizes []int) error {
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer f.Close()

	src, err := png.Decode(f)
	if err != nil {
		return fmt.Errorf("decoding PNG: %w", err)
	}

	for _, size := range sizes {
		dir := filepath.Join(iconsRoot, fmt.Sprintf("%dx%d", size, size))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		dst := downscaleSquare(src, size)
		outPath := filepath.Join(dir, binary+".png")
		out, err := os.Create(outPath)
		if err != nil {
			return err
		}
		encErr := png.Encode(out, dst)
		closeErr := out.Close()
		if encErr != nil {
			return encErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

// downscaleSquare resizes src into a size x size NRGBA image using exact area
// averaging in premultiplied RGBA space so transparent edges stay crisp.
func downscaleSquare(src image.Image, size int) *image.NRGBA {
	b := src.Bounds()
	srcW := b.Dx()
	srcH := b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))

	scaleX := float64(srcW) / float64(size)
	scaleY := float64(srcH) / float64(size)

	for dy := 0; dy < size; dy++ {
		sy0 := float64(dy) * scaleY
		sy1 := float64(dy+1) * scaleY
		iy0 := int(math.Floor(sy0))
		iy1 := int(math.Ceil(sy1))
		if iy1 > srcH {
			iy1 = srcH
		}

		for dx := 0; dx < size; dx++ {
			sx0 := float64(dx) * scaleX
			sx1 := float64(dx+1) * scaleX
			ix0 := int(math.Floor(sx0))
			ix1 := int(math.Ceil(sx1))
			if ix1 > srcW {
				ix1 = srcW
			}

			var sumR, sumG, sumB, sumA, weightSum float64
			for sy := iy0; sy < iy1; sy++ {
				wy := math.Min(float64(sy+1), sy1) - math.Max(float64(sy), sy0)
				if wy <= 0 {
					continue
				}
				for sx := ix0; sx < ix1; sx++ {
					wx := math.Min(float64(sx+1), sx1) - math.Max(float64(sx), sx0)
					if wx <= 0 {
						continue
					}
					w := wx * wy
					// RGBA() returns 16-bit alpha-premultiplied channels [0, 65535].
					r, g, bl, a := src.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
					sumR += float64(r) * w
					sumG += float64(g) * w
					sumB += float64(bl) * w
					sumA += float64(a) * w
					weightSum += w
				}
			}

			if weightSum == 0 || sumA == 0 {
				dst.SetNRGBA(dx, dy, color.NRGBA{})
				continue
			}

			avgA := sumA / weightSum
			// Un-premultiply back to 8-bit NRGBA.
			r8 := clampUint8(math.Round((sumR / sumA) * 255.0))
			g8 := clampUint8(math.Round((sumG / sumA) * 255.0))
			b8 := clampUint8(math.Round((sumB / sumA) * 255.0))
			a8 := clampUint8(math.Round((avgA / 65535.0) * 255.0))
			dst.SetNRGBA(dx, dy, color.NRGBA{R: r8, G: g8, B: b8, A: a8})
		}
	}
	return dst
}

func clampUint8(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "gen_linux_assets: "+format+"\n", args...)
	os.Exit(1)
}
