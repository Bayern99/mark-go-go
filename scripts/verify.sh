#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

LOCAL_RACE_TIMEOUT=90m
STATICCHECK_VERSION=v0.8.2
STATICCHECK_PKG="honnef.co/go/tools/cmd/staticcheck@${STATICCHECK_VERSION}"
RACE_PACKAGES=(
  'nativegenui=./internal/nativegenui'
  'portrait=./internal/portrait'
  'feynman=./internal/agent/feynman ./internal/nativefeynman'
  'nativeeditor=./internal/nativeeditor'
)

TEST_CACHE_ARGS=()
if [ "${MGG_TEST_CACHE:-0}" != "1" ]; then
  TEST_CACHE_ARGS=(-count=1)
fi

usage() {
  cat >&2 <<'EOF'
usage: scripts/verify.sh [fast [pkg...] | checks | premerge | race <group> | race-groups | sync-mtimes | scenes [wuxing | readme | material | <set>] [--dir <dir>] [--prefix <prefix>]]

Without arguments, runs checks, premerge, and then every race test in one pass.
EOF
  exit 2
}

cpu_count() {
  if command -v nproc >/dev/null 2>&1; then
    nproc
    return
  fi
  if command -v sysctl >/dev/null 2>&1; then
    sysctl -n hw.ncpu
    return
  fi
  echo 2
}

sync_mtimes() {
  python3 - "$ROOT_DIR" <<'PY'
import os, subprocess, sys

repo = sys.argv[1]

def sha_ns(hex_sha):
    h = int(hex_sha[:16], 16)
    sec = 1600000000 + (h % 100000000)
    nsec = (h >> 32) % 1000000000
    return sec * 1_000_000_000 + nsec

files = subprocess.check_output(["git", "ls-files", "-s", "-z"], cwd=repo)
for entry in files.split(b"\x00"):
    if not entry:
        continue
    meta, rel = entry.split(b"\t", 1)
    sha_hex = meta.split()[1].decode()
    path = os.path.join(repo, rel.decode())
    if os.path.isfile(path) and not os.path.islink(path):
        ts = sha_ns(sha_hex)
        os.utime(path, ns=(ts, ts))

trees = subprocess.check_output(["git", "ls-tree", "-r", "-d", "-t", "-z", "HEAD"], cwd=repo)
dirs = []
for entry in trees.split(b"\x00"):
    if not entry:
        continue
    meta, rel = entry.split(b"\t", 1)
    dirs.append((rel.decode(), meta.split()[2].decode()))
dirs.sort(key=lambda item: item[0].count("/"), reverse=True)
for rel, sha_hex in dirs:
    path = os.path.join(repo, rel)
    if os.path.isdir(path):
        ts = sha_ns(sha_hex)
        os.utime(path, ns=(ts, ts))

root_sha = subprocess.check_output(["git", "rev-parse", "HEAD^{tree}"], cwd=repo, text=True).strip()
ts = sha_ns(root_sha)
os.utime(repo, ns=(ts, ts))
PY
}

ensure_staticcheck() {
  if [ -n "${MGG_STATICCHECK_BIN:-}" ] && [ -x "$MGG_STATICCHECK_BIN" ]; then
    return
  fi
  if [ "${MGG_CACHE_TOOLS:-0}" = "1" ]; then
    local gopath bin_dir stamp bin
    gopath="$(go env GOPATH)"
    bin_dir="${gopath}/bin"
    bin="${bin_dir}/staticcheck"
    stamp="${bin_dir}/.staticcheck-version"
    if [ ! -x "$bin" ] || [ ! -f "$stamp" ] || [ "$(cat "$stamp")" != "$STATICCHECK_VERSION" ]; then
      mkdir -p "$bin_dir"
      GOBIN="$bin_dir" go install "$STATICCHECK_PKG"
      printf '%s\n' "$STATICCHECK_VERSION" > "$stamp"
    fi
    MGG_STATICCHECK_BIN="$bin"
    export MGG_STATICCHECK_BIN
  fi
}

run_staticcheck() {
  if [ -n "${MGG_STATICCHECK_BIN:-}" ] && [ -x "$MGG_STATICCHECK_BIN" ]; then
    "$MGG_STATICCHECK_BIN" "$@"
    return
  fi
  go run -mod=readonly "$STATICCHECK_PKG" "$@"
}

run_queue() {
  local queue_dir="$1" workers="$2"
  local tasks=() task
  while IFS= read -r -d '' task; do
    tasks+=("$task")
  done < <(find "$queue_dir" -maxdepth 1 -type f -name '*.task' -print0 | LC_ALL=C sort -z)
  if [ "${#tasks[@]}" -eq 0 ]; then
    return 0
  fi
  if [ "$workers" -lt 1 ]; then
    workers=1
  fi
  printf '%s\0' "${tasks[@]}" | xargs -0 -P "$workers" -n 1 bash -c '
    set -euo pipefail
    task="$1"
    log="${task%.task}.log"
    rc=0
    bash "$task" >"$log" 2>&1 || rc=$?
    cat "$log"
    exit "$rc"
  ' _
}

write_task() {
  local queue_dir="$1" name="$2"
  shift 2
  local file="${queue_dir}/${name}.task"
  {
    printf 'set -euo pipefail\n'
    printf '%s\n' "$@"
  } > "$file"
}

enqueue_pkg_shards() {
  local queue_dir="$1" prefix="$2" pkg="$3" shards="$4" mode="$5"
  local list_args=(-tags=premerge -list=. "$pkg")
  local test_args=(-tags=premerge)
  if [ "$mode" = "race" ]; then
    list_args=(-race "${list_args[@]}")
    test_args=(-race "${test_args[@]}" -timeout "$LOCAL_RACE_TIMEOUT")
  fi
  if [ "${MGG_TEST_CACHE:-0}" != "1" ]; then
    test_args+=(-count=1)
  fi
  local list_out tests shard shard_tests pattern
  list_out="$(go test "${list_args[@]}")"
  tests="$(printf '%s\n' "$list_out" | grep -E '^(Test|Example|Fuzz)' || true)"
  if [ -z "$tests" ]; then
    echo "No tests found for $pkg" >&2
    exit 1
  fi
  for ((shard = 1; shard <= shards; shard++)); do
    shard_tests="$(printf '%s\n' "$tests" | awk -v n="$shards" -v k="$shard" '(NR - 1) % n == k - 1')"
    if [ -z "$shard_tests" ]; then
      continue
    fi
    pattern="^($(printf '%s\n' "$shard_tests" | paste -sd '|' -))\$"
    local cmd
    printf -v cmd 'go test'
    local arg
    for arg in "${test_args[@]}"; do
      printf -v cmd '%s %q' "$cmd" "$arg"
    done
    printf -v cmd '%s -run %q %q' "$cmd" "$pattern" "$pkg"
    local label
    printf -v label '%s_%02d' "$prefix" "$shard"
    write_task "$queue_dir" "$label" \
      "printf '%s shard %d/%d runs %d tests\n' $(printf '%q' "$pkg") $shard $shards $(printf '%s\n' "$shard_tests" | grep -c . || true)" \
      "$cmd"
  done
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
  python3 -B -m unittest discover -s scripts/readbench
  check_gofmt

  echo "==> Checking modules, root invariants, vet, staticcheck, build and vendored mygo"
  go mod tidy -diff
  ensure_staticcheck
  go build ./...

  local queue_dir
  queue_dir="$(mktemp -d)"

  local sc_cmd
  if [ -n "${MGG_STATICCHECK_BIN:-}" ] && [ -x "$MGG_STATICCHECK_BIN" ]; then
    printf -v sc_cmd '%q' "$MGG_STATICCHECK_BIN"
  else
    printf -v sc_cmd 'go run -mod=readonly %q' "$STATICCHECK_PKG"
  fi

  local mygo_pkgs="./internal/rope ./ui/editor"
  if [ "$(go env GOOS)" = darwin ]; then
    mygo_pkgs="./internal/rope ./ui/editor ./internal/darwin"
  fi

  local cache_flag=""
  if [ "${MGG_TEST_CACHE:-0}" != "1" ]; then
    cache_flag="-count=1"
  fi

  write_task "$queue_dir" "01_root_and_build" \
    "cd $(printf '%q' "$ROOT_DIR")" \
    "echo '==> Checking root invariants and comment ratchet'" \
    "go test -tags=premerge . -count=1"

  write_task "$queue_dir" "02_vet_and_staticcheck" \
    "cd $(printf '%q' "$ROOT_DIR")" \
    "go vet -tags=premerge ./..." \
    "${sc_cmd} -tags=premerge ./..."

  write_task "$queue_dir" "03_mygo_vet" \
    "cd $(printf '%q' "$ROOT_DIR")" \
    "echo '==> Running go tool mygo vet'" \
    "go tool mygo vet"

  write_task "$queue_dir" "04_vendored_mygo" \
    "cd $(printf '%q' "$ROOT_DIR/third_party/mygo")" \
    "go vet ${mygo_pkgs}" \
    "${sc_cmd} -checks=inherit,-U1000,-SA4015 ${mygo_pkgs}" \
    "go build ${mygo_pkgs}" \
    "go test -race ${cache_flag} -timeout $(printf '%q' "$LOCAL_RACE_TIMEOUT") ${mygo_pkgs}" \
    "go test ${cache_flag} . ./ui ./ui/markdown"

  local rc=0
  run_queue "$queue_dir" "$(cpu_count)" || rc=$?
  rm -rf "$queue_dir"
  return "$rc"
}

premerge() {
  echo "==> Running pre-merge tests (non-race)"
  local module queue_dir workers
  module="$(go list -m)"
  workers="$(cpu_count)"
  queue_dir="$(mktemp -d)"

  go test -tags=premerge -exec=true \
    ./internal/nativeui \
    ./internal/portrait \
    ./internal/nativegenui \
    ./internal/nativefeynman \
    ./internal/nativeeditor >/dev/null

  local nativeui_shards=4
  if [ "$(go env GOOS)" = darwin ]; then
    nativeui_shards=3
  fi
  enqueue_pkg_shards "$queue_dir" "01_nativeui" "./internal/nativeui" "$nativeui_shards" nonrace
  enqueue_pkg_shards "$queue_dir" "02_portrait" "./internal/portrait" 4 nonrace
  enqueue_pkg_shards "$queue_dir" "03_nativegenui" "./internal/nativegenui" 2 nonrace
  enqueue_pkg_shards "$queue_dir" "04_nativefeynman" "./internal/nativefeynman" 2 nonrace
  enqueue_pkg_shards "$queue_dir" "05_nativeeditor" "./internal/nativeeditor" 2 nonrace

  write_task "$queue_dir" "06_uncached" \
    "cd $(printf '%q' "$ROOT_DIR")" \
    "go test -tags=premerge -count=1 $(printf '%q' "$module") $(printf '%q' "$module/internal/export/pandoc")"

  local remaining=() pkg_path
  while IFS= read -r pkg_path; do
    remaining+=("$pkg_path")
  done < <(
    go list ./... | grep -Fxv \
      -e "$module" \
      -e "$module/internal/export/pandoc" \
      -e "$module/internal/nativeui" \
      -e "$module/internal/portrait" \
      -e "$module/internal/nativegenui" \
      -e "$module/internal/nativefeynman" \
      -e "$module/internal/nativeeditor"
  )
  if [ "${#remaining[@]}" -gt 0 ]; then
    local cmd="go test -tags=premerge"
    local arg
    for arg in ${TEST_CACHE_ARGS[@]+"${TEST_CACHE_ARGS[@]}"}; do
      printf -v cmd '%s %q' "$cmd" "$arg"
    done
    for arg in "${remaining[@]}"; do
      printf -v cmd '%s %q' "$cmd" "$arg"
    done
    write_task "$queue_dir" "07_remaining" \
      "cd $(printf '%q' "$ROOT_DIR")" \
      "$cmd"
  fi

  local rc=0
  run_queue "$queue_dir" "$workers" || rc=$?
  rm -rf "$queue_dir"
  return "$rc"
}

race_groups() {
  local entry
  for entry in "${RACE_PACKAGES[@]}"; do
    echo "${entry%%=*}"
  done
  echo remaining
  echo nativeui
  echo darwin
}

race_all() {
  echo "==> Running go test -race ./..."
  go test -race -tags=premerge -count=1 -timeout "$LOCAL_RACE_TIMEOUT" ./...
}

race_sharded_single() {
  local pkg="$1" shards="$2"
  local queue_dir workers
  workers="$(cpu_count)"
  queue_dir="$(mktemp -d)"
  enqueue_pkg_shards "$queue_dir" "01_pkg" "$pkg" "$shards" race
  local rc=0
  run_queue "$queue_dir" "$workers" || rc=$?
  rm -rf "$queue_dir"
  return "$rc"
}

race_feynman() {
  local queue_dir workers
  workers="$(cpu_count)"
  queue_dir="$(mktemp -d)"
  go test -race -tags=premerge -exec=true ./internal/agent/feynman ./internal/nativefeynman >/dev/null
  local cmd="go test -race -tags=premerge -timeout $(printf '%q' "$LOCAL_RACE_TIMEOUT")"
  local arg
  for arg in ${TEST_CACHE_ARGS[@]+"${TEST_CACHE_ARGS[@]}"}; do
    printf -v cmd '%s %q' "$cmd" "$arg"
  done
  write_task "$queue_dir" "01_agent_feynman" \
    "cd $(printf '%q' "$ROOT_DIR")" \
    "${cmd} ./internal/agent/feynman"
  enqueue_pkg_shards "$queue_dir" "02_nativefeynman" "./internal/nativefeynman" 3 race
  local rc=0
  run_queue "$queue_dir" "$workers" || rc=$?
  rm -rf "$queue_dir"
  return "$rc"
}

race_remaining() {
  local module entry pkg queue_dir workers
  module="$(go list -m)"
  workers="$(cpu_count)"
  queue_dir="$(mktemp -d)"

  local excluded=(
    -e "$module"
    -e "$module/internal/export/pandoc"
    -e "$module/internal/acp"
    -e "$module/internal/pigenui"
    -e "$module/internal/nativeui"
  )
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

  go test -race -tags=premerge -exec=true ./internal/acp ./internal/pigenui >/dev/null

  enqueue_pkg_shards "$queue_dir" "01_acp" "./internal/acp" 2 race
  enqueue_pkg_shards "$queue_dir" "02_pigenui" "./internal/pigenui" 2 race

  write_task "$queue_dir" "03_uncached" \
    "cd $(printf '%q' "$ROOT_DIR")" \
    "go test -race -tags=premerge -count=1 -timeout $(printf '%q' "$LOCAL_RACE_TIMEOUT") $(printf '%q' "$module") $(printf '%q' "$module/internal/export/pandoc")"

  local cmd="go test -race -tags=premerge -timeout $(printf '%q' "$LOCAL_RACE_TIMEOUT")"
  local arg
  for arg in ${TEST_CACHE_ARGS[@]+"${TEST_CACHE_ARGS[@]}"}; do
    printf -v cmd '%s %q' "$cmd" "$arg"
  done
  for arg in "${packages[@]}"; do
    printf -v cmd '%s %q' "$cmd" "$arg"
  done
  write_task "$queue_dir" "04_packages" \
    "cd $(printf '%q' "$ROOT_DIR")" \
    "$cmd"

  local rc=0
  run_queue "$queue_dir" "$workers" || rc=$?
  rm -rf "$queue_dir"
  return "$rc"
}

race_darwin_packages() {
  local queue_dir workers
  workers="$(cpu_count)"
  queue_dir="$(mktemp -d)"

  go test -race -tags=premerge -exec=true \
    ./internal/nativegenui \
    ./internal/portrait \
    ./internal/agent/feynman \
    ./internal/macos \
    ./internal/export >/dev/null

  local cache_flag=""
  if [ "${MGG_TEST_CACHE:-0}" != "1" ]; then
    cache_flag="-count=1"
  fi

  write_task "$queue_dir" "01_agent_feynman" \
    "cd $(printf '%q' "$ROOT_DIR")" \
    "go test -race -tags=premerge ${cache_flag} -timeout $(printf '%q' "$LOCAL_RACE_TIMEOUT") ./internal/agent/feynman"
  enqueue_pkg_shards "$queue_dir" "02_nativegenui" "./internal/nativegenui" 3 race
  enqueue_pkg_shards "$queue_dir" "03_portrait" "./internal/portrait" 3 race
  write_task "$queue_dir" "04_macos_export" \
    "cd $(printf '%q' "$ROOT_DIR")" \
    "go test -race -tags=premerge ${cache_flag} -timeout $(printf '%q' "$LOCAL_RACE_TIMEOUT") ./internal/macos ./internal/export"
  write_task "$queue_dir" "05_mygo_darwin" \
    "cd $(printf '%q' "$ROOT_DIR/third_party/mygo")" \
    "go test -race ${cache_flag} -timeout $(printf '%q' "$LOCAL_RACE_TIMEOUT") ./internal/darwin ./ui/editor"

  local rc=0
  run_queue "$queue_dir" "$workers" || rc=$?
  rm -rf "$queue_dir"
  return "$rc"
}

race_darwin() {
  local queue_dir workers
  workers="$(cpu_count)"
  queue_dir="$(mktemp -d)"

  go test -race -tags=premerge -exec=true \
    ./internal/nativeui \
    ./internal/nativegenui \
    ./internal/portrait \
    ./internal/agent/feynman \
    ./internal/macos \
    ./internal/export >/dev/null

  local cache_flag=""
  if [ "${MGG_TEST_CACHE:-0}" != "1" ]; then
    cache_flag="-count=1"
  fi

  enqueue_pkg_shards "$queue_dir" "01_nativeui" "./internal/nativeui" 3 race
  write_task "$queue_dir" "02_agent_feynman" \
    "cd $(printf '%q' "$ROOT_DIR")" \
    "go test -race -tags=premerge ${cache_flag} -timeout $(printf '%q' "$LOCAL_RACE_TIMEOUT") ./internal/agent/feynman"
  enqueue_pkg_shards "$queue_dir" "03_nativegenui" "./internal/nativegenui" 3 race
  enqueue_pkg_shards "$queue_dir" "04_portrait" "./internal/portrait" 3 race
  write_task "$queue_dir" "05_macos_export" \
    "cd $(printf '%q' "$ROOT_DIR")" \
    "go test -race -tags=premerge ${cache_flag} -timeout $(printf '%q' "$LOCAL_RACE_TIMEOUT") ./internal/macos ./internal/export"
  write_task "$queue_dir" "06_mygo_darwin" \
    "cd $(printf '%q' "$ROOT_DIR/third_party/mygo")" \
    "go test -race ${cache_flag} -timeout $(printf '%q' "$LOCAL_RACE_TIMEOUT") ./internal/darwin ./ui/editor"

  local rc=0
  run_queue "$queue_dir" "$workers" || rc=$?
  rm -rf "$queue_dir"
  return "$rc"
}

race() {
  local group="$1"
  if [[ "$group" == darwin* && "$(go env GOOS)" != darwin ]]; then
    echo "$group requires macOS" >&2
    exit 1
  fi
  case "$group" in
    nativegenui) race_sharded_single ./internal/nativegenui 4 ;;
    portrait) race_sharded_single ./internal/portrait 4 ;;
    feynman) race_feynman ;;
    nativeeditor) race_sharded_single ./internal/nativeeditor 4 ;;
    remaining) race_remaining ;;
    nativeui) race_sharded_single ./internal/nativeui 4 ;;
    darwin) race_darwin ;;
    darwin-nativeui) race_sharded_single ./internal/nativeui 3 ;;
    darwin-packages) race_darwin_packages ;;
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
    premerge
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
  premerge)
    [ "$#" -eq 1 ] || usage
    premerge
    ;;
  race)
    [ "$#" -eq 2 ] || usage
    race "$2"
    ;;
  race-groups)
    [ "$#" -eq 1 ] || usage
    race_groups
    ;;
  sync-mtimes)
    [ "$#" -eq 1 ] || usage
    sync_mtimes
    ;;
  scenes)
    shift
    scenes "$@"
    ;;
  *)
    usage
    ;;
esac
