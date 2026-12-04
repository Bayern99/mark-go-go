#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

NON_RACE_TESTS='TestHomeWorkspaceEntryRealPlateFileContrast'
APPEARANCE_SPLIT_RACE_TESTS='TestSettingsContrastOnPaintedSurfaces'
NATIVEUI_SHARDS=4
LOCAL_RACE_TIMEOUT=90m
RACE_PACKAGES=(
  'nativegenui=./internal/nativegenui'
  'portrait=./internal/portrait'
  'feynman=./internal/agent/feynman ./internal/nativefeynman'
  'nativeeditor=./internal/nativeeditor'
)

usage() {
  cat >&2 <<'EOF'
usage: scripts/verify.sh [checks | windows | race <group> | race-groups]

Without arguments, runs checks and then every race test in one pass.
EOF
  exit 2
}

checks() {
  echo "==> Checking Go formatting"
  local unformatted
  unformatted="$(find . -name '*.go' -not -path './third_party/*' -not -path './.git/*' -print0 | xargs -0 gofmt -l)"
  if [ -n "$unformatted" ]; then
    printf 'Go files need gofmt:\n%s\n' "$unformatted" >&2
    exit 1
  fi

  echo "==> Checking the comment ratchet"
  go test . -run '^TestCommentRatchet$' -count=1

  echo "==> Running tests kept out of the race detector"
  go test ./internal/nativeui -run "^(${NON_RACE_TESTS})\$" -count=1

  echo "==> Running go tool mygo vet"
  go tool mygo vet

  echo "==> Cross-compiling Windows host"
  local win_out
  win_out="$(mktemp -d)"
  if ! GOOS=windows GOARCH=amd64 go build -o "$win_out/" ./...; then
    rm -rf "$win_out"
    exit 1
  fi
  rm -rf "$win_out"
}

windows() {
  go test ./internal/fsutil ./internal/acp ./internal/agent/feynman -count=1
  go test github.com/egoist/mygo/internal/windows -count=1
}

race_groups() {
  local entry
  for entry in "${RACE_PACKAGES[@]}"; do
    echo "${entry%%=*}"
  done
  echo remaining
  echo nativeui-contrast-light
  echo nativeui-contrast-dark
  local shard
  for ((shard = 1; shard <= NATIVEUI_SHARDS; shard++)); do
    echo "nativeui-${shard}-of-${NATIVEUI_SHARDS}"
  done
}

race_all() {
  echo "==> Running go test -race ./... (without ${NON_RACE_TESTS})"
  go test -race -count=1 -timeout "$LOCAL_RACE_TIMEOUT" -skip "^(${NON_RACE_TESTS})\$" ./...
}

race_remaining() {
  local module entry pkg
  module="$(go list -m)"
  local excluded=(-e "$module/internal/nativeui")
  for entry in "${RACE_PACKAGES[@]}"; do
    for pkg in ${entry#*=}; do
      excluded+=(-e "$module/${pkg#./}")
    done
  done
  local packages=() pkg_path
  while IFS= read -r pkg_path; do
    packages+=("$pkg_path")
  done < <(go list ./... | grep -Fxv "${excluded[@]}")
  if [ "${#packages[@]}" -eq 0 ]; then
    echo "no packages left for the remaining race group" >&2
    exit 1
  fi
  go test -race -count=1 "${packages[@]}"
}

nativeui_binary() {
  NATIVEUI_TEST="$(mktemp -d)/nativeui.test"
  trap 'rm -rf "$(dirname "$NATIVEUI_TEST")"' EXIT
  go test -race -c -o "$NATIVEUI_TEST" ./internal/nativeui
}

run_nativeui_binary() {
  (cd ./internal/nativeui && "$NATIVEUI_TEST" "$@")
}

race_nativeui_contrast() {
  nativeui_binary
  run_nativeui_binary -test.run "^(${APPEARANCE_SPLIT_RACE_TESTS})\$/.*/$1\$" -test.count=1
}

race_nativeui_shard() {
  local shard="$1" shards="$2"
  nativeui_binary
  local tests shard_tests
  tests="$(run_nativeui_binary -test.list . | grep -E '^(Test|Example|Fuzz)' | grep -Ev "^(${NON_RACE_TESTS}|${APPEARANCE_SPLIT_RACE_TESTS})\$")"
  shard_tests="$(printf '%s\n' "$tests" | awk -v n="$shards" -v k="$shard" '(NR - 1) % n == k - 1')"
  echo "shard $shard/$shards runs $(printf '%s\n' "$shard_tests" | grep -c . || true) tests"
  run_nativeui_binary -test.run "^($(printf '%s\n' "$shard_tests" | paste -sd '|' -))\$" -test.count=1
}

race() {
  local group="$1" entry
  for entry in "${RACE_PACKAGES[@]}"; do
    if [ "${entry%%=*}" = "$group" ]; then
      # shellcheck disable=SC2086
      go test -race -count=1 ${entry#*=}
      return
    fi
  done
  case "$group" in
    remaining) race_remaining ;;
    nativeui-contrast-light) race_nativeui_contrast Light ;;
    nativeui-contrast-dark) race_nativeui_contrast Dark ;;
    nativeui-*-of-*)
      local shard="${group#nativeui-}"
      race_nativeui_shard "${shard%-of-*}" "${shard#*-of-}"
      ;;
    *)
      echo "unknown race group: $group" >&2
      exit 2
      ;;
  esac
}

case "${1:-}" in
  "")
    checks
    race_all
    echo "==> All verification checks passed"
    ;;
  checks)
    [ "$#" -eq 1 ] || usage
    checks
    ;;
  windows)
    [ "$#" -eq 1 ] || usage
    windows
    ;;
  race)
    [ "$#" -eq 2 ] || usage
    race "$2"
    ;;
  race-groups)
    [ "$#" -eq 1 ] || usage
    race_groups
    ;;
  *)
    usage
    ;;
esac
