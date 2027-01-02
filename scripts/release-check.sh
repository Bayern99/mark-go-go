#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat >&2 <<'USAGE'
usage: scripts/release-check.sh <app bundle, DMG, update .tar.gz, or update-*.json path>

Checks a release candidate and prints its size and SHA-256. It never
builds, signs or notarizes anything.

Build the candidate from a clean export of the tagged commit, in an
environment with no Node or npm on PATH, using the release tags:

  GOFLAGS=-tags=mygo_nodownload,mygo_noinspector go tool mygo build -skip-notarize

A DMG is verified with hdiutil, mounted read only and checked together with
the app bundle inside it. An app bundle argument runs the bundle checks only.
An update .tar.gz archive is checked for safe entry paths, extracted into a
temporary directory and its single app bundle is checked. An update-*.json
manifest is validated for CalVer version, https .tar.gz URL, positive size
and non-empty signatures, and checked against MARKGOGO_EXPECTED_VERSION
when set.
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
EXTRACT_DIR=""

cleanup() {
  if [[ -n "$MOUNT" ]]; then
    hdiutil detach -force "$MOUNT" >/dev/null 2>&1 || true
    rm -rf "$MOUNT"
  fi
  if [[ -n "$EXTRACT_DIR" ]]; then
    rm -rf "$EXTRACT_DIR"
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

check_archive() {
  local archive="$1" entries entry apps app
  step "Inspect archive entries of $archive"
  entries="$(tar -tzf "$archive")" || fail "tar -tzf failed for $archive"
  [[ -n "$entries" ]] || fail "empty archive: $archive"
  while IFS= read -r entry; do
    if [[ "$entry" =~ ^/ || "$entry" =~ (^|/)\.\.(/|$) ]]; then
      fail "unsafe archive entry in $archive: $entry"
    fi
  done <<< "$entries"

  step "Extract $archive"
  EXTRACT_DIR="$(mktemp -d "${TMPDIR:-/tmp}/mgo-release-tar.XXXXXX")"
  tar -xzf "$archive" -C "$EXTRACT_DIR" || fail "tar -xzf failed for $archive"

  apps="$(find "$EXTRACT_DIR" -maxdepth 2 -type d -name '*.app' -print)"
  [[ -n "$apps" ]] || fail "no app bundle in $archive"
  [[ "$(printf '%s\n' "$apps" | wc -l | tr -d ' ')" == "1" ]] || fail "expected exactly 1 app bundle in $archive:
$apps"
  app="$apps"
  check_app "$app"

  step "Archive size and SHA-256"
  printf '%s bytes\n' "$(stat -f %z "$archive")"
  shasum -a 256 "$archive" | awk '{print $1}'
}

check_manifest() {
  local manifest="$1" version url size signature signature2
  step "Validate manifest JSON $manifest"
  /usr/bin/plutil -lint "$manifest" >/dev/null 2>&1 || /usr/bin/plutil -convert json -o /dev/null "$manifest" >/dev/null 2>&1 || fail "invalid JSON manifest: $manifest"
  version="$(/usr/bin/plutil -extract version raw -o - "$manifest" 2>/dev/null)" || fail "missing version in $manifest"
  url="$(/usr/bin/plutil -extract url raw -o - "$manifest" 2>/dev/null)" || fail "missing url in $manifest"
  size="$(/usr/bin/plutil -extract size raw -o - "$manifest" 2>/dev/null)" || fail "missing size in $manifest"
  signature="$(/usr/bin/plutil -extract signature raw -o - "$manifest" 2>/dev/null)" || fail "missing signature in $manifest"
  signature2="$(/usr/bin/plutil -extract signature2 raw -o - "$manifest" 2>/dev/null)" || fail "missing signature2 in $manifest"

  [[ "$version" =~ ^[0-9]{2}\.(0[1-9]|1[0-2])(0[1-9]|[12][0-9]|3[01])\.[1-9][0-9]*$ ]] || fail "invalid CalVer version in $manifest: $version"
  if [[ -n "${MARKGOGO_EXPECTED_VERSION:-}" && "$version" != "$MARKGOGO_EXPECTED_VERSION" ]]; then
    fail "manifest version $version does not match MARKGOGO_EXPECTED_VERSION $MARKGOGO_EXPECTED_VERSION"
  fi
  [[ "$url" =~ ^https://.*\.tar\.gz$ ]] || fail "invalid update archive URL in $manifest: $url"
  [[ "$size" =~ ^[1-9][0-9]*$ ]] || fail "invalid update archive size in $manifest: $size"
  [[ -n "${signature//[[:space:]]/}" ]] || fail "empty signature in $manifest"
  [[ -n "${signature2//[[:space:]]/}" ]] || fail "empty signature2 in $manifest"

  step "Manifest size and SHA-256"
  printf '%s bytes\n' "$(stat -f %z "$manifest")"
  shasum -a 256 "$manifest" | awk '{print $1}'
}

case "$TARGET" in
  *.dmg) check_dmg "$TARGET" ;;
  *.app) check_app "$TARGET" ;;
  *.tar.gz) check_archive "$TARGET" ;;
  *.json) check_manifest "$TARGET" ;;
  *) fail "expected a .app bundle, .dmg image, .tar.gz archive, or .json manifest: $TARGET" ;;
esac

printf 'PASS %s\n' "$TARGET"
