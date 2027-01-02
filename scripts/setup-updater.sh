#!/usr/bin/env bash
set -euo pipefail
umask 077

EXPORT_DIR=${MARKGOGO_UPDATER_EXPORT_DIR:-${HOME}/.cache/markgogo-updater}
USAGE="usage: scripts/setup-updater.sh [--yes] [--import <mygo-update.key>]"
YES=0
IMPORT_KEY=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --yes) YES=1 ;;
    --import)
      if [[ $# -lt 2 ]]; then
        echo "$USAGE" >&2
        exit 2
      fi
      IMPORT_KEY=$2
      shift
      ;;
    *)
      echo "$USAGE" >&2
      exit 2
      ;;
  esac
  shift
done

if [[ -e "$EXPORT_DIR/mygo-update.key" || -e "$EXPORT_DIR/mygo-update.pub" ]]; then
  echo "Updater keys already exist in ${EXPORT_DIR}." >&2
  echo "Replacing the update signing key strands installed copies of Mark Go Go: they can only verify updates signed by their configured public key, so they will no longer accept in-app updates." >&2
  echo "Back up and remove the existing keys yourself only if you intend to strand those installs." >&2
  exit 1
fi

if [[ -n "$IMPORT_KEY" && ! -f "$IMPORT_KEY" ]]; then
  echo "Updater private key file not found: ${IMPORT_KEY}" >&2
  exit 1
fi

if [[ "$YES" != "1" ]]; then
  if [[ ! -t 0 ]]; then
    echo "Refusing to write updater keys without confirmation; pass --yes to continue." >&2
    exit 1
  fi
  if ! read -r -p "Continue? [y/N] " reply; then
    exit 1
  fi
  if [[ "$reply" != "y" && "$reply" != "Y" ]]; then
    echo "Cancelled."
    exit 1
  fi
fi

mkdir -p "$EXPORT_DIR"
chmod 700 "$EXPORT_DIR"

WORKDIR=$(mktemp -d "${TMPDIR:-/tmp}/mgg-setup-updater.XXXXXX")
chmod 700 "$WORKDIR"

cleanup() {
  rm -rf "$WORKDIR"
}
trap cleanup EXIT

if [[ -n "$IMPORT_KEY" ]]; then
  if ! python3 - "$IMPORT_KEY" "$WORKDIR/mygo-update.key" "$WORKDIR/mygo-update.pub" <<'PY'
import base64
import sys

src, key_path, pub_path = sys.argv[1], sys.argv[2], sys.argv[3]
try:
    with open(src, "r", encoding="utf-8") as handle:
        text = handle.read().strip()
    raw = base64.b64decode(text, validate=True)
except Exception as exc:
    print(f"Invalid updater private key encoding: {exc}", file=sys.stderr)
    sys.exit(1)
if len(raw) != 64:
    print(f"Invalid updater private key length: expected 64 bytes, got {len(raw)}", file=sys.stderr)
    sys.exit(1)
pub = base64.b64encode(raw[32:]).decode("ascii")
with open(key_path, "w", encoding="utf-8") as handle:
    handle.write(text + "\n")
with open(pub_path, "w", encoding="utf-8") as handle:
    handle.write(pub + "\n")
PY
  then
    echo "Failed to import updater private key from ${IMPORT_KEY}." >&2
    exit 1
  fi
else
  if ! go tool mygo keygen -o "$WORKDIR/keys" >/dev/null; then
    echo "go tool mygo keygen failed." >&2
    exit 1
  fi
  if [[ ! -s "$WORKDIR/keys/mygo-update.key" || ! -s "$WORKDIR/keys/mygo-update.pub" ]]; then
    echo "go tool mygo keygen did not produce non-empty key files." >&2
    exit 1
  fi
  cp "$WORKDIR/keys/mygo-update.key" "$WORKDIR/mygo-update.key"
  cp "$WORKDIR/keys/mygo-update.pub" "$WORKDIR/mygo-update.pub"
fi

cp "$WORKDIR/mygo-update.key" "$EXPORT_DIR/mygo-update.key"
chmod 600 "$EXPORT_DIR/mygo-update.key"
cp "$WORKDIR/mygo-update.pub" "$EXPORT_DIR/mygo-update.pub"
chmod 644 "$EXPORT_DIR/mygo-update.pub"

PUB=$(cat "$EXPORT_DIR/mygo-update.pub")

echo "MARKGOGO_UPDATER_PUBLIC_KEY=${PUB}"
echo "MARKGOGO_UPDATER_PRIVATE_KEY_FILE=${EXPORT_DIR}/mygo-update.key"
echo "MARKGOGO_UPDATER_PUBLIC_KEY_FILE=${EXPORT_DIR}/mygo-update.pub"
echo
echo "Add to mygo.json:"
echo "\"updates\": { \"publicKey\": \"${PUB}\", \"github\": \"Bayern99/mark-go-go\" }"
echo
echo "gh secret set MYGO_UPDATER_PRIVATE_KEY < ${EXPORT_DIR}/mygo-update.key"
echo
echo "Back up ${EXPORT_DIR}/mygo-update.key outside the repository and keep it secret. Losing or replacing this key strands installed copies of Mark Go Go, which only accept updates signed by it."
