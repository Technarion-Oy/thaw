Unicode true

####
## Thaw — modern one-click Windows installer (issue #825).
##
## This replaces the stock NSIS "wizard" that Wails generates when no
## build/windows/installer/project.nsi exists (the classic gray, multi-page,
## Program-Files, UAC-prompting wizard that looks nothing like Thaw).
##
## Instead this is an Electron/Squirrel-style one-click installer:
##   * per-user install to %LOCALAPPDATA%\Programs\Thaw — no UAC elevation,
##   * no Welcome / License / Directory / Finish pages — just a branded,
##     dark-themed progress page,
##   * bootstraps the WebView2 runtime if it is missing,
##   * launches Thaw automatically when the copy finishes.
##
## The output artifact name is unchanged (thaw-<arch>-installer.exe). The
## production release pipeline (manual-release.yml) runs `wails3 task
## windows:build` to compile thaw.exe, signs thaw.exe, then runs `wails3 task
## windows:create:nsis:installer` (which runs makensis over this script around
## the signed thaw.exe), then signs the installer (issue #820). Dry-run builds
## (build.yml) run the same build/package sequence unsigned.
##
## wails_tools.nsh is regenerated from build/config.yml by
## `wails3 task windows:build` / `windows:create:nsis:installer` — do NOT edit
## or commit it. This file, by contrast, is preserved and is the only place to
## customise the installer.
##
## Local development / debugging (from this directory, after one `wails3 task
## windows:build ARCH=amd64` to populate wails_tools.nsh):
##   > makensis -DARG_WAILS_AMD64_BINARY=..\..\bin\thaw.exe project.nsi
####

####
## Per-user install: request "user" execution level so Windows never shows a
## UAC prompt, and install under the user's profile. The uninstall entry
## therefore lives under HKCU (writing HKLM would require elevation).
####
!define REQUEST_EXECUTION_LEVEL "user"

####
## Include the Wails-generated tools (defines INFO_*, PRODUCT_EXECUTABLE,
## UNINST_KEY, the wails.* macros, and sets RequestExecutionLevel).
####
!include "wails_tools.nsh"

# The version information for this must consist of 4 parts.
VIProductVersion "${INFO_PRODUCTVERSION}.0"
VIFileVersion    "${INFO_PRODUCTVERSION}.0"

VIAddVersionKey "CompanyName"     "${INFO_COMPANYNAME}"
VIAddVersionKey "FileDescription" "${INFO_PRODUCTNAME} Installer"
VIAddVersionKey "ProductVersion"  "${INFO_PRODUCTVERSION}"
VIAddVersionKey "FileVersion"     "${INFO_PRODUCTVERSION}"
VIAddVersionKey "LegalCopyright"  "${INFO_COPYRIGHT}"
VIAddVersionKey "ProductName"     "${INFO_PRODUCTNAME}"

# Enable HiDPI support. https://nsis.sourceforge.io/Reference/ManifestDPIAware
ManifestDPIAware true

!include "MUI2.nsh"

!define MUI_ICON "..\icon.ico"
!define MUI_UNICON "..\icon.ico"

####
## Branding: a dark, Thaw-coloured header logo, and a dark-themed progress
## list so the installer reads as part of the app rather than a stock wizard.
####
!define MUI_HEADERIMAGE
!define MUI_HEADERIMAGE_RIGHT
!define MUI_HEADERIMAGE_BITMAP "resources\header.bmp"
!define MUI_HEADERIMAGE_UNBITMAP "resources\header.bmp"
!define MUI_INSTFILESPAGE_COLORS "c9d1d9 0d1117"    # log text / background (Thaw dark theme)

# One-click flow: only the install-progress page (no Welcome/License/Directory/
# Finish). The page auto-closes on success and Thaw is launched below.
!insertmacro MUI_PAGE_INSTFILES

# The uninstaller keeps a single progress page too.
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"

## The following two statements can be used to sign the installer and the
## uninstaller. In CI, signing is handled separately by Azure Trusted Signing.
#!uninstfinalize 'signtool --file "%1"'
#!finalize 'signtool --file "%1"'

Name "${INFO_PRODUCTNAME}"
BrandingText "${INFO_PRODUCTNAME} ${INFO_PRODUCTVERSION} — Snowflake Manager"
OutFile "..\..\bin\${INFO_PROJECTNAME}-${ARCH}-installer.exe"
# Modern per-user location (mirrors Electron apps): %LOCALAPPDATA%\Programs\Thaw
InstallDir "$LOCALAPPDATA\Programs\${INFO_PRODUCTNAME}"
ShowInstDetails show

Function .onInit
    !insertmacro wails.checkArchitecture
FunctionEnd

####
## Per-user HKCU file associations (.sql, .ipynb).
## Written explicitly instead of `wails.associateFiles` because upstream
## `wails_tools.nsh` leaves `$INSTDIR\${PRODUCT_EXECUTABLE}` unquoted (which
## breaks when %LOCALAPPDATA% contains spaces) and unconditionally overwrites
## existing default file handlers.
####
!macro THAW_ASSOCIATE_FILE EXT PROGID DESCRIPTION
    WriteRegStr HKCU "Software\Classes\${PROGID}" "" "${DESCRIPTION}"
    WriteRegStr HKCU "Software\Classes\${PROGID}\DefaultIcon" "" "$INSTDIR\${PRODUCT_EXECUTABLE},0"
    WriteRegStr HKCU "Software\Classes\${PROGID}\shell" "" "open"
    WriteRegStr HKCU "Software\Classes\${PROGID}\shell\open" "" "Open with ${INFO_PRODUCTNAME}"
    WriteRegStr HKCU "Software\Classes\${PROGID}\shell\open\command" "" '$\"$INSTDIR\${PRODUCT_EXECUTABLE}$\" $\"%1$\"'

    ; Always register under OpenWithProgids so Thaw appears in Windows'
    ; "Open with" menu without overriding another editor's default handler.
    WriteRegStr HKCU "Software\Classes\.${EXT}\OpenWithProgids" "${PROGID}" ""

    ; Claim the default per-user handler only when no handler is set yet.
    ReadRegStr $R0 HKCU "Software\Classes\.${EXT}" ""
    ${If} $R0 == ""
        WriteRegStr HKCU "Software\Classes\.${EXT}" "" "${PROGID}"
    ${EndIf}
!macroend

!macro THAW_UNASSOCIATE_FILE EXT PROGID
    DeleteRegValue HKCU "Software\Classes\.${EXT}\OpenWithProgids" "${PROGID}"
    ReadRegStr $R0 HKCU "Software\Classes\.${EXT}" ""
    ${If} $R0 == "${PROGID}"
        DeleteRegValue HKCU "Software\Classes\.${EXT}" ""
    ${EndIf}
    DeleteRegKey HKCU "Software\Classes\${PROGID}"
!macroend

####
## Per-user HKCU custom URL protocol (thaw://).
## Written explicitly instead of `wails.associateCustomProtocols` because
## upstream `wails_tools.nsh` leaves `$INSTDIR\${PRODUCT_EXECUTABLE}` unquoted
## (which breaks when %LOCALAPPDATA% contains spaces).
####
!macro THAW_ASSOCIATE_PROTOCOL SCHEME DESCRIPTION
    DeleteRegKey HKCU "Software\Classes\${SCHEME}"
    WriteRegStr HKCU "Software\Classes\${SCHEME}" "" "URL:${DESCRIPTION}"
    WriteRegStr HKCU "Software\Classes\${SCHEME}" "URL Protocol" ""
    WriteRegStr HKCU "Software\Classes\${SCHEME}\DefaultIcon" "" "$INSTDIR\${PRODUCT_EXECUTABLE},0"
    WriteRegStr HKCU "Software\Classes\${SCHEME}\shell" "" "open"
    WriteRegStr HKCU "Software\Classes\${SCHEME}\shell\open" "" "Open with ${INFO_PRODUCTNAME}"
    WriteRegStr HKCU "Software\Classes\${SCHEME}\shell\open\command" "" '$\"$INSTDIR\${PRODUCT_EXECUTABLE}$\" $\"%1$\"'
!macroend

!macro THAW_UNASSOCIATE_PROTOCOL SCHEME
    DeleteRegKey HKCU "Software\Classes\${SCHEME}"
!macroend

Section
    # Per-user shell context (Start Menu / Desktop under the current user).
    !insertmacro wails.setShellContext

    # Silently install the WebView2 runtime if it is not already present.
    !insertmacro wails.webview2runtime

    SetOutPath $INSTDIR

    # Copy the architecture-appropriate binary as ${PRODUCT_EXECUTABLE}.
    !insertmacro wails.files

    CreateShortcut "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"
    CreateShortcut "$DESKTOP\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"

    # ── Per-user uninstall registration (Add/Remove Programs) ──────────────
    # A per-user install cannot write HKLM, so we register under HKCU rather
    # than using wails.writeUninstaller (which targets HKLM).
    WriteUninstaller "$INSTDIR\uninstall.exe"

    SetRegView 64
    WriteRegStr   HKCU "${UNINST_KEY}" "Publisher"        "${INFO_COMPANYNAME}"
    WriteRegStr   HKCU "${UNINST_KEY}" "DisplayName"      "${INFO_PRODUCTNAME}"
    WriteRegStr   HKCU "${UNINST_KEY}" "DisplayVersion"   "${INFO_PRODUCTVERSION}"
    WriteRegStr   HKCU "${UNINST_KEY}" "DisplayIcon"      "$INSTDIR\${PRODUCT_EXECUTABLE}"
    WriteRegStr   HKCU "${UNINST_KEY}" "InstallLocation"  "$INSTDIR"
    WriteRegStr   HKCU "${UNINST_KEY}" "UninstallString"      "$\"$INSTDIR\uninstall.exe$\""
    WriteRegStr   HKCU "${UNINST_KEY}" "QuietUninstallString" "$\"$INSTDIR\uninstall.exe$\" /S"
    WriteRegDWORD HKCU "${UNINST_KEY}" "NoModify" 1
    WriteRegDWORD HKCU "${UNINST_KEY}" "NoRepair" 1

    ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
    IntFmt $0 "0x%08X" $0
    WriteRegDWORD HKCU "${UNINST_KEY}" "EstimatedSize" "$0"

    # ── Per-user file associations (.sql and .ipynb) and thaw:// protocol ──
    !insertmacro THAW_ASSOCIATE_FILE "sql"   "Thaw.SQL"      "SQL Query File"
    !insertmacro THAW_ASSOCIATE_FILE "ipynb" "Thaw.Notebook" "Jupyter Notebook"
    !insertmacro THAW_ASSOCIATE_PROTOCOL "thaw" "Thaw Deep Link"
    System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, i 0, i 0)'

    # One-click finish: close the progress window and launch Thaw.
    SetAutoClose true
    Exec '"$INSTDIR\${PRODUCT_EXECUTABLE}"'
SectionEnd

Section "uninstall"
    !insertmacro wails.setShellContext

    RMDir /r "$AppData\${PRODUCT_EXECUTABLE}" # Remove the WebView2 DataPath

    RMDir /r $INSTDIR

    Delete "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk"
    Delete "$DESKTOP\${INFO_PRODUCTNAME}.lnk"

    SetRegView 64
    !insertmacro THAW_UNASSOCIATE_FILE "sql"   "Thaw.SQL"
    !insertmacro THAW_UNASSOCIATE_FILE "ipynb" "Thaw.Notebook"
    !insertmacro THAW_UNASSOCIATE_PROTOCOL "thaw"
    System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, i 0, i 0)'
    DeleteRegKey HKCU "${UNINST_KEY}"
SectionEnd
