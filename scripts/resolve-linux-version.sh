#!/bin/sh
# Resolves a valid X.Y.Z Debian/RPM package version for Linux packaging.
# Usage: scripts/resolve-linux-version.sh <version> <strict:true|false> [config_path]
#
# - When <version> (after stripping an optional leading "v") matches X.Y.Z, it
#   is printed as-is.
# - When <strict> is "true" (tag / release builds), any non-X.Y.Z value fails
#   loudly instead of silently packaging a stale fallback version.
# - Otherwise (local builds or branch workflow_dispatch runs), falls back to
#   info.version from build/config.yml.
set -eu

VER="${1:-}"
STRICT="${2:-false}"
CONFIG="${3:-build/config.yml}"

VER="${VER#v}"
case "$VER" in
  ''|*[!0-9.]*)
    VALID=0
    ;;
  *)
    if printf '%s\n' "$VER" | grep -qE '^[0-9]+\.[0-9]+\.[0-9]+$'; then
      VALID=1
    else
      VALID=0
    fi
    ;;
esac

if [ "$VALID" -eq 1 ]; then
  printf '%s\n' "$VER"
  exit 0
fi

if [ "$STRICT" = "true" ]; then
  printf "resolve-linux-version: invalid release version '%s' (expected X.Y.Z)\n" "$1" >&2
  exit 1
fi

FALLBACK=$(sed -nE 's/^[[:space:]]+version:[[:space:]]*["'\'']([0-9]+\.[0-9]+\.[0-9]+)["'\''][[:space:]]*(#.*)?$/\1/p' "$CONFIG" | head -n 1)
if [ -z "$FALLBACK" ]; then
  printf 'resolve-linux-version: could not find X.Y.Z info.version in %s\n' "$CONFIG" >&2
  exit 1
fi

printf '%s\n' "$FALLBACK"
