#!/usr/bin/env bash
# CI: installs the package from ../out/package/pdx-designer after the
# per-user convention, checks the installed files and uninstalls again.
# macOS and Linux use a temporary HOME, Windows the profile of the runner.
set -euo pipefail
pkg="$(cd "$(dirname "$0")/../../out/package/pdx-designer" && pwd)"
fail() { echo "test-install: $*" >&2; exit 1; }

case "$(uname -s)" in
Darwin)
  home=$(mktemp -d)
  HOME="$home" "$pkg/install.sh"
  app="$home/Applications/pdx Designer.app"
  [ -x "$app/Contents/MacOS/pdx-designer" ] || fail "App is missing in ~/Applications"
  plutil -lint "$app/Contents/Info.plist" >/dev/null || fail "Info.plist is invalid"
  [ -f "$app/Contents/Resources/AppIcon.icns" ] || fail "AppIcon.icns is missing"
  HOME="$home" "$pkg/install.sh" --uninstall
  [ ! -e "$app" ] || fail "the app is still there after uninstalling"
  ;;
Linux)
  home=$(mktemp -d)
  HOME="$home" "$pkg/install.sh"
  [ -x "$home/.local/bin/pdx-designer" ] || fail "Binary is missing in ~/.local/bin"
  grep -q "^Exec=\"$home/.local/bin/pdx-designer\"" "$home/.local/share/applications/pdx-designer.desktop" || fail "the menu entry is wrong"
  [ -f "$home/.local/share/doc/pdx-designer/THIRD_PARTY_NOTICES.txt" ] || fail "Lizenzdateien fehlen"
  [ -f "$home/.local/share/icons/hicolor/256x256/apps/pdx-designer.png" ] || fail "Icon is missing"
  HOME="$home" "$pkg/install.sh" --uninstall
  [ ! -e "$home/.local/bin/pdx-designer" ] || fail "the binary is still there after uninstalling"
  ;;
MINGW*|MSYS*|CYGWIN*)
  ps1="$(cygpath -w "$pkg/install.ps1")"
  powershell -NoProfile -ExecutionPolicy Bypass -File "$ps1"
  exe="$(cygpath -u "$LOCALAPPDATA")/Programs/pdx/pdx-designer.exe"
  lnk="$(cygpath -u "$APPDATA")/Microsoft/Windows/Start Menu/Programs/pdx Designer.lnk"
  [ -f "$exe" ] || fail "pdx-designer.exe is missing in %LOCALAPPDATA%\\Programs\\pdx"
  [ -f "$lnk" ] || fail "the start menu entry is missing"
  powershell -NoProfile -ExecutionPolicy Bypass -File "$ps1" -Uninstall
  [ ! -e "$exe" ] && [ ! -e "$lnk" ] || fail "still there after uninstalling"
  ;;
*) fail "unbekanntes System $(uname -s)" ;;
esac
echo "test-install: ok"
