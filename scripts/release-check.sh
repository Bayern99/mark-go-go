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
trap 'exit 1' INT TERM HUP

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

  step "Check symlinks in $archive"
  /usr/bin/python3 - "$EXTRACT_DIR" <<'PY' || fail "unsafe symlink in $archive"
import os
import sys

root = os.path.realpath(sys.argv[1])
for dirpath, dirnames, filenames in os.walk(root, followlinks=False):
    for name in list(dirnames) + list(filenames):
        full = os.path.join(dirpath, name)
        if not os.path.islink(full):
            continue
        target = os.readlink(full)
        if os.path.isabs(target):
            print(f"absolute symlink target: {full} -> {target}", file=sys.stderr)
            sys.exit(1)
        resolved = os.path.realpath(os.path.join(dirpath, target))
        if os.path.commonpath([root, resolved]) != root:
            print(f"symlink escapes archive root: {full} -> {target}", file=sys.stderr)
            sys.exit(1)
PY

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
  local manifest="$1"
  step "Validate manifest JSON $manifest"
  /usr/bin/python3 - "$manifest" "${MARKGOGO_EXPECTED_VERSION:-}" "${MARKGOGO_EXPECTED_ARCHIVE:-}" <<'PY' || fail "invalid update manifest: $manifest"
import base64
import datetime
import json
import os
import re
import sys

manifest_path, expected_version, expected_archive = sys.argv[1], sys.argv[2], sys.argv[3]
try:
    with open(manifest_path, "r", encoding="utf-8") as handle:
        data = json.load(handle)
except Exception as exc:
    print(f"invalid JSON manifest: {exc}", file=sys.stderr)
    sys.exit(1)

if not isinstance(data, dict):
    print("manifest JSON must be an object", file=sys.stderr)
    sys.exit(1)

version = data.get("version")
if not isinstance(version, str):
    print("missing version", file=sys.stderr)
    sys.exit(1)
match = re.fullmatch(r"([0-9]{2})\.((?:0[1-9]|1[0-2])(?:0[1-9]|[12][0-9]|3[01]))\.([1-9][0-9]*)", version)
if not match:
    print(f"invalid CalVer version: {version}", file=sys.stderr)
    sys.exit(1)
try:
    datetime.datetime.strptime(match.group(1) + match.group(2), "%y%m%d")
except ValueError:
    print(f"invalid CalVer calendar date: {version}", file=sys.stderr)
    sys.exit(1)
if expected_version and version != expected_version:
    print(f"manifest version {version} does not match MARKGOGO_EXPECTED_VERSION {expected_version}", file=sys.stderr)
    sys.exit(1)

url = data.get("url")
if not isinstance(url, str) or not url.startswith("https://") or not url.endswith(".tar.gz"):
    print(f"invalid update archive URL: {url}", file=sys.stderr)
    sys.exit(1)

size = data.get("size")
if type(size) is not int or size <= 0:
    print(f"invalid update archive size: {size}", file=sys.stderr)
    sys.exit(1)

for key in ("signature", "signature2"):
    sig = data.get(key)
    if not isinstance(sig, str) or not sig.strip():
        print(f"empty {key}", file=sys.stderr)
        sys.exit(1)
    try:
        raw = base64.b64decode(sig.strip(), validate=True)
    except Exception as exc:
        print(f"invalid base64 in {key}: {exc}", file=sys.stderr)
        sys.exit(1)
    if len(raw) != 64:
        print(f"invalid Ed25519 signature length in {key}: {len(raw)}", file=sys.stderr)
        sys.exit(1)

if expected_archive:
    if not os.path.isfile(expected_archive):
        print(f"expected archive not found: {expected_archive}", file=sys.stderr)
        sys.exit(1)
    actual_size = os.path.getsize(expected_archive)
    if size != actual_size:
        print(f"manifest size {size} does not match archive size {actual_size}", file=sys.stderr)
        sys.exit(1)
    base = os.path.basename(expected_archive)
    if not url.endswith("/" + base):
        print(f"manifest URL {url} does not match archive filename {base}", file=sys.stderr)
        sys.exit(1)
PY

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
