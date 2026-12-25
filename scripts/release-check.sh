#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat >&2 <<'USAGE'
usage: scripts/release-check.sh <app bundle or DMG path>

Checks a release candidate and prints the DMG size and SHA-256. It never
builds, signs or notarizes anything.

Build the candidate from a clean export of the tagged commit, in an
environment with no Node or npm on PATH, using the release tags:

  GOFLAGS=-tags=mygo_nodownload,mygo_noinspector go tool mygo build -skip-notarize

A DMG is verified with hdiutil, mounted read only and checked together with
the app bundle inside it. An app bundle argument runs the bundle checks only.
A release candidate must not be ad-hoc signed. Set MARKGOGO_ALLOW_ADHOC=1
to skip that check during local debugging.
USAGE
  exit 2
}

fail() {
  printf 'FAIL %s\n' "$*" >&2
  exit 1
}

step() {
  printf '==> %s\n' "$*"
}

[[ "$(uname -s)" == "Darwin" ]] || fail "release checks run on macOS only"

[[ "$#" -eq 1 ]] || usage

TARGET="$1"
[[ -e "$TARGET" ]] || fail "no such path: $TARGET"
TARGET="$(cd "$(dirname "$TARGET")" && pwd)/$(basename "$TARGET")"

MOUNT=""

cleanup() {
  if [[ -n "$MOUNT" ]]; then
    hdiutil detach -force "$MOUNT" >/dev/null 2>&1 || true
    rm -rf "$MOUNT"
  fi
}
trap cleanup EXIT

check_app() {
  local app="$1" binary description archs offending
  [[ -d "$app" ]] || fail "not an app bundle: $app"

  step "Strict code signature of $app"
  codesign --verify --strict --deep "$app" || fail "codesign --verify --strict --deep failed for $app"

  if [[ "${MARKGOGO_ALLOW_ADHOC:-}" == "1" ]]; then
    step "Ad-hoc signature allowed by MARKGOGO_ALLOW_ADHOC"
  else
    step "Release signature of $app"
    signature="$(codesign -dv --verbose=2 "$app" 2>&1)" || fail "codesign -dv failed for $app"
    if printf '%s\n' "$signature" | grep -Eq 'Signature=adhoc|flags=0x2\(adhoc\)'; then
      fail "release candidate is ad-hoc signed; distribute a build signed with the stable identity"
    fi
  fi

  step "Info.plist"
  [[ -f "$app/Contents/Info.plist" && -r "$app/Contents/Info.plist" ]] || fail "missing readable Info.plist in $app"

  step "Mach-O arm64 executable"
  binary="$(find "$app/Contents/MacOS" -type f -perm -111 -print -quit 2>/dev/null || true)"
  [[ -n "$binary" && -f "$binary" ]] || fail "no executable in $app/Contents/MacOS"
  description="$(file -b "$binary")"
  [[ "$description" == Mach-O* ]] || fail "$binary is not Mach-O: $description"
  archs="$(lipo -archs "$binary" | tr -s '[:space:]' ' ' | sed 's/^ //; s/ $//')"
  [[ "$archs" == "arm64" ]] || fail "$binary architectures are '$archs', want arm64"

  step "No web assets in $app"
  offending="$(find "$app" -type f \( -name '*.html' -o -name '*.css' -o -name '*.js' -o -name '*.mjs' -o -name '*.wasm' \) -print)"
  [[ -z "$offending" ]] || fail "web assets in $app:
$offending"
}

check_dmg() {
  local dmg="$1" apps app
  step "Verify DMG image $dmg"
  hdiutil verify "$dmg" >/dev/null || fail "hdiutil verify failed for $dmg"

  step "Mount $dmg read only"
  MOUNT="$(mktemp -d "${TMPDIR:-/tmp}/mgo-release-check.XXXXXX")"
  hdiutil attach -readonly -nobrowse -mountpoint "$MOUNT" "$dmg" >/dev/null || fail "hdiutil attach failed for $dmg"

  step "Applications shortcut in $dmg"
  [[ -L "$MOUNT/Applications" ]] || fail "no Applications shortcut in $dmg"

  apps="$(find "$MOUNT" -maxdepth 2 -type d -name '*.app' -print)"
  [[ -n "$apps" ]] || fail "no app bundle in $dmg"
  [[ "$(printf '%s\n' "$apps" | wc -l | tr -d ' ')" == "1" ]] || fail "more than one app bundle in $dmg:
$apps"
  app="$apps"
  check_app "$app"

  step "DMG size and SHA-256"
  printf '%s bytes\n' "$(stat -f %z "$dmg")"
  shasum -a 256 "$dmg" | awk '{print $1}'
}

case "$TARGET" in
  *.dmg) check_dmg "$TARGET" ;;
  *.app) check_app "$TARGET" ;;
  *) fail "expected a .app bundle or a .dmg image: $TARGET" ;;
esac

printf 'PASS %s\n' "$TARGET"
