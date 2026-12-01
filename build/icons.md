# Application Icons

`build/appicon.png` (currently **1024 × 1024 px**) is the single source of truth
for the application icon. `build/Taskfile.yml`'s `generate:icons` task runs
`wails3 generate icons` to derive the macOS and Windows icon files from it. To
change the icon, replace `appicon.png` and rebuild.

| Platform | What the build produces | Regenerated when? |
|---|---|---|
| macOS | `build/darwin/icons.icns`, copied into `build/bin/thaw.app/Contents/Resources/` | Automatically by `common:generate:icons` whenever `appicon.png` changes (git-ignored) |
| Windows | `build/windows/icon.ico`, compiled into `thaw.exe` via `wails3 generate syso` | Automatically by `common:generate:icons` whenever `appicon.png` changes (git-ignored) |
| Linux | `build/linux/icons/{128x128,256x256,512x512}/thaw.png` installed into `hicolor` (`.deb`/`.rpm`) and AppImage `.DirIcon` | Committed; re-export from `appicon.png` if the icon artwork is replaced |

Neither `build/darwin/icons.icns` nor `build/windows/icon.ico` is committed to git; the resized Linux `hicolor` PNGs are committed under `build/linux/icons/`.

## System Tray Icons

The opt-in system tray / menu-bar icon embeds three monochrome PNGs derived from the `build/appicon.png` emblem (embedded by `main.go` and passed to `app.Run`):

| File | Size | Platform & usage |
|---|---|---|
| `build/tray_template.png` | 44 × 44 px (`@2x`) | macOS menu bar template icon (black + alpha; AppKit automatically adapts to light/dark menu bars and vibrancy) |
| `build/tray_light.png` | 32 × 32 px | Windows light taskbar & Linux light panels (dark charcoal glyph on transparent background) |
| `build/tray_dark.png` | 32 × 32 px | Windows dark taskbar & Linux dark panels (white glyph on transparent background) |

## Credit

The source artwork (`build/appicon.png`) was generated with
[AppLaunchFlow](https://applaunchflow.com). The credit is surfaced to users in
**Help → About Thaw…** (an *App icon* row linking to the site) and in the intro
of the generated `THIRD_PARTY_NOTICES.md`, which the **Acknowledgements** viewer
renders. If the icon is ever replaced, update both places — the notices intro
lives in `scripts/gen_third_party_notices.go` (regenerate afterwards), not in
the Markdown file.
