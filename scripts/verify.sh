#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

HOME_CONTRAST_TEST='TestHomeWorkspaceEntryRealPlateFileContrast'
SETTINGS_CONTRAST_TEST='TestSettingsContrastOnPaintedSurfaces'
NATIVEUI_SHARDS=4
HOME_SHARDS=4
LOCAL_RACE_TIMEOUT=90m
RACE_PACKAGES=(
  'nativegenui=./internal/nativegenui'
  'portrait=./internal/portrait'
  'feynman=./internal/agent/feynman ./internal/nativefeynman'
  'nativeeditor=./internal/nativeeditor'
)

usage() {
  cat >&2 <<'EOF'
usage: scripts/verify.sh [fast [pkg...] | checks | race <group> | race-groups | scenes [wuxing | readme | material | <set>] [--dir <dir>] [--prefix <prefix>]]

Without arguments, runs checks and then every race test in one pass.
EOF
  exit 2
}

check_gofmt() {
  echo "==> Checking Go formatting"
  local unformatted
  unformatted="$(
    find . third_party/mygo/internal/{rope,darwin} third_party/mygo/ui/editor \
      \( -name .git -o -name .mygo -o -name build -o -name node_modules -o -name third_party \
         -o -path ./docs/research -o -path ./web/dist -o -path ./web/.vitest \) -prune \
      -o -name '*.go' -print0 | xargs -0 gofmt -l
  )"
  if [ -n "$unformatted" ]; then
    printf 'Go files need gofmt:\n%s\n' "$unformatted" >&2
    exit 1
  fi
}

fast() {
  check_gofmt

  if [[ "$#" != 1 || "$1" != ./... ]]; then
    echo "==> Checking root invariants and comment ratchet"
    go test . -count=1
  fi

  if [ "$#" -gt 0 ]; then
    echo "==> Running go vet on target packages"
    go vet "$@"

    echo "==> Running targeted package tests"
    go test -count=1 "$@"
  fi
}

checks() {
  check_gofmt

  echo "==> Checking root invariants and comment ratchet"
  go test . -count=1

  local staticcheck=honnef.co/go/tools/cmd/staticcheck@v0.8.2
  echo "==> Checking modules, vet, staticcheck and build"
  go mod tidy -diff
  go vet -tags=premerge ./...
  go run -mod=readonly "$staticcheck" -tags=premerge ./...
  go build ./...

  (
    cd third_party/mygo
    local packages=(./internal/rope ./ui/editor)
    if [ "$(go env GOOS)" = darwin ]; then
      packages+=(./internal/darwin)
    fi
    go vet "${packages[@]}"
    go run -mod=readonly "$staticcheck" -checks=inherit,-U1000,-SA4015 "${packages[@]}"
    go build "${packages[@]}"
    go test -race -count=1 "${packages[@]}"
    go test -count=1 . ./ui ./ui/markdown
  )

  echo "==> Running go tool mygo vet"
  go tool mygo vet
}

race_groups() {
  local entry
  for entry in "${RACE_PACKAGES[@]}"; do
    echo "${entry%%=*}"
  done
  echo remaining
  echo nativeui-contrast-light
  echo nativeui-contrast-dark
  echo darwin-packages
  local shard
  for ((shard = 1; shard <= NATIVEUI_SHARDS; shard++)); do
    echo "nativeui-${shard}-of-${NATIVEUI_SHARDS}"
    echo "darwin-nativeui-${shard}-of-${NATIVEUI_SHARDS}"
  done
  for ((shard = 1; shard <= HOME_SHARDS; shard++)); do
    echo "nativeui-home-${shard}"
  done
}

race_all() {
  echo "==> Running go test -race ./..."
  go test -race -tags=premerge -count=1 -timeout "$LOCAL_RACE_TIMEOUT" ./...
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
  go test -race -tags=premerge -count=1 -timeout "$LOCAL_RACE_TIMEOUT" "${packages[@]}"
}

nativeui_binary() {
  NATIVEUI_TEST="$(mktemp -d)/nativeui.test"
  trap 'rm -rf "$(dirname "$NATIVEUI_TEST")"' EXIT
  go test -race -tags=premerge -c -o "$NATIVEUI_TEST" ./internal/nativeui
}

run_nativeui_binary() {
  (cd ./internal/nativeui && "$NATIVEUI_TEST" "$@")
}

race_nativeui_contrast() {
  nativeui_binary
  run_nativeui_binary -test.run "$1" -test.count=1 -test.v | awk '
    { print }
    /--- PASS: .*\// { ran = 1 }
    END { if (!ran) { print "No contrast cases passed"; exit 1 } }
  '
}

race_nativeui_shard() {
  local shard="$1" shards="$2"
  nativeui_binary
  local tests shard_tests
  tests="$(run_nativeui_binary -test.list . | grep -E '^(Test|Example|Fuzz)' | grep -Ev "^(${HOME_CONTRAST_TEST}|${SETTINGS_CONTRAST_TEST})\$")"
  shard_tests="$(printf '%s\n' "$tests" | awk -v n="$shards" -v k="$shard" '(NR - 1) % n == k - 1')"
  if [[ -z "$shard_tests" ]]; then
    echo "No tests for shard $shard/$shards" >&2
    exit 1
  fi
  echo "shard $shard/$shards runs $(printf '%s\n' "$shard_tests" | grep -c . || true) tests"
  run_nativeui_binary -test.run "^($(printf '%s\n' "$shard_tests" | paste -sd '|' -))\$" -test.count=1
}

race() {
  local group="$1" entry
  if [[ "$group" == darwin-* && "$(go env GOOS)" != darwin ]]; then
    echo "$group requires macOS" >&2
    exit 1
  fi
  for entry in "${RACE_PACKAGES[@]}"; do
    if [ "${entry%%=*}" = "$group" ]; then
      # shellcheck disable=SC2086
      go test -race -tags=premerge -count=1 -timeout "$LOCAL_RACE_TIMEOUT" ${entry#*=}
      return
    fi
  done
  case "$group" in
    remaining) race_remaining ;;
    darwin-packages)
      go test -race -tags=premerge -count=1 ./internal/nativegenui ./internal/portrait ./internal/agent/feynman ./internal/macos ./internal/export
      (cd third_party/mygo && go test -race -count=1 ./internal/darwin ./ui/editor)
      ;;
    nativeui-contrast-light) race_nativeui_contrast "^${SETTINGS_CONTRAST_TEST}\$/.*/^Light\$" ;;
    nativeui-contrast-dark) race_nativeui_contrast "^${SETTINGS_CONTRAST_TEST}\$/.*/^Dark\$" ;;
    nativeui-home-*) race_nativeui_contrast "^${HOME_CONTRAST_TEST}\$/^${group#nativeui-home-}\$" ;;
    nativeui-*-of-*|darwin-nativeui-*-of-*)
      local shard="${group#*nativeui-}"
      race_nativeui_shard "${shard%-of-*}" "${shard#*-of-}"
      ;;
    *)
      echo "unknown race group: $group" >&2
      exit 2
      ;;
  esac
}

scenes() {
  local target="wuxing"
  local dir=""
  local prefix=""
  local prefix_set=0

  if [ "$#" -gt 0 ] && [[ "$1" != -* ]]; then
    target="$1"
    shift
  fi

  while [ "$#" -gt 0 ]; do
    case "$1" in
      --dir)
        [ "$#" -ge 2 ] || usage
        dir="$2"
        shift 2
        ;;
      --dir=*)
        dir="${1#--dir=}"
        shift
        ;;
      --prefix)
        [ "$#" -ge 2 ] || usage
        prefix="$2"
        prefix_set=1
        shift 2
        ;;
      --prefix=*)
        prefix="${1#--prefix=}"
        prefix_set=1
        shift
        ;;
      *)
        usage
        ;;
    esac
  done

  if [ "$target" = "material" ]; then
    if [ "$prefix_set" -eq 1 ]; then
      usage
    fi
    if [ -z "$dir" ]; then
      dir="/tmp/mgg"
    fi
    mkdir -p "$dir"
    echo "==> Exporting material role scenes to ${dir}"
    env -u MGG_SCENES_DIR -u MGG_SCENES_PREFIX -u MGG_SCENES_SET \
      MGG_MATERIAL_SCENES_DIR="$dir" \
      go test ./internal/nativefeynman -run '^TestMaterialRoleScenes$' -count=1
    return
  fi

  case "$target" in
    wuxing)
      if [ -z "$dir" ]; then
        dir="/tmp/mgg"
      fi
      if [ "$prefix_set" -eq 0 ]; then
        prefix="v2_"
      fi
      ;;
    readme)
      if [ -z "$dir" ]; then
        dir="$ROOT_DIR/docs/images/readme"
      fi
      ;;
    *)
      if [ -z "$dir" ]; then
        dir="/tmp/mgg"
      fi
      ;;
  esac

  mkdir -p "$dir"
  echo "==> Exporting ${target} scenes to ${dir}"
  if [ "$target" = "readme" ]; then
    if [ "$prefix_set" -eq 1 ]; then
      env -u MGG_MATERIAL_SCENES_DIR \
        MGG_SCENES_DIR="$dir" \
        MGG_SCENES_PREFIX="$prefix" \
        MGG_SCENES_SET="$target" \
        go test ./internal/nativefeynman -run TestShellScenes -count=1
    else
      env -u MGG_MATERIAL_SCENES_DIR -u MGG_SCENES_PREFIX \
        MGG_SCENES_DIR="$dir" \
        MGG_SCENES_SET="$target" \
        go test ./internal/nativefeynman -run TestShellScenes -count=1
    fi
    return
  fi

  if [ -n "$prefix" ]; then
    env -u MGG_MATERIAL_SCENES_DIR \
      MGG_SCENES_DIR="$dir" \
      MGG_SCENES_PREFIX="$prefix" \
      MGG_SCENES_SET="$target" \
      go test ./internal/nativefeynman -run TestShellScenes -v
  else
    env -u MGG_MATERIAL_SCENES_DIR -u MGG_SCENES_PREFIX \
      MGG_SCENES_DIR="$dir" \
      MGG_SCENES_SET="$target" \
      go test ./internal/nativefeynman -run TestShellScenes -v
  fi
}

case "${1:-}" in
  "")
    checks
    race_all
    echo "==> All verification checks passed"
    ;;
  fast)
    shift
    fast "$@"
    ;;
  checks)
    [ "$#" -eq 1 ] || usage
    checks
    ;;
  race)
    [ "$#" -eq 2 ] || usage
    race "$2"
    ;;
  race-groups)
    [ "$#" -eq 1 ] || usage
    race_groups
    ;;
  scenes)
    shift
    scenes "$@"
    ;;
  *)
    usage
    ;;
esac
