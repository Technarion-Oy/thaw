// SPDX-License-Identifier: GPL-3.0-or-later

// thaw:file-domain: Core IPC & App Lifecycle
package main

import (
	"embed"

	"thaw/internal/app"
)

//go:embed all:frontend/dist
var assets embed.FS

// thirdPartyNotices is the generated copyright-notice / license-text bundle for
// every third-party package Thaw redistributes, surfaced in the "About Thaw"
// dialog. Like the frontend assets it is embedded here in the root package
// because //go:embed cannot reference parent directories. Regenerate the file
// with `go run scripts/gen_third_party_notices.go` after changing dependencies.
//
//go:generate go run scripts/gen_third_party_notices.go
//go:embed THIRD_PARTY_NOTICES.md
var thirdPartyNotices string

// licenseText is the full GPL-3.0 license shown in the first-launch license
// agreement gate. Embedded here in the root package for the same reason as the
// assets and notices above — //go:embed paths cannot reference parent
// directories, and LICENSE lives at the repo root.
//
//go:embed LICENSE
var licenseText string

// System tray icon PNGs embedded here because //go:embed cannot reference
// parent directories from internal/app.
//
//go:embed build/tray_template.png
var trayTemplateIcon []byte

//go:embed build/tray_light.png
var trayLightIcon []byte

//go:embed build/tray_dark.png
var trayDarkIcon []byte

// main is the application entry point. The embedded frontend assets, third-party
// notices, license text, and tray icons are passed to app.Run, which wires up
// crash reporting, the native menu, and the Wails runtime. The //go:embed
// directives must live in the root package because their paths cannot reference
// parent directories.
func main() {
	trayIcons := app.TrayIcons{
		Template: trayTemplateIcon,
		Light:    trayLightIcon,
		Dark:     trayDarkIcon,
	}
	if err := app.Run(assets, thirdPartyNotices, licenseText, trayIcons); err != nil {
		panic(err)
	}
}
