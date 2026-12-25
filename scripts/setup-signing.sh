#!/usr/bin/env bash
set -euo pipefail
umask 077

CN=${MARKGOGO_SIGN_CN:-Mark Go Go Local Signing}
DAYS=${MARKGOGO_SIGN_DAYS:-3650}
KEYCHAIN=${MARKGOGO_SIGN_KEYCHAIN:-}
WORKDIR=${MARKGOGO_SIGN_WORKDIR:-}
P12_PASSWORD=${MARKGOGO_SIGN_P12_PASSWORD:-}
KEEP_WORKDIR=${MARKGOGO_SIGN_KEEP_WORKDIR:-0}
EXPORT_DIR=${MARKGOGO_SIGN_EXPORT_DIR:-}
YES=0
FORCE=0
CREATED_WORKDIR=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --yes) YES=1 ;;
    --force) FORCE=1 ;;
    *)
      echo "usage: scripts/setup-signing.sh [--yes] [--force]" >&2
      exit 2
      ;;
  esac
  shift
done

if [[ -z "$WORKDIR" ]]; then
  WORKDIR=$(mktemp -d "${TMPDIR:-${HOME}/.cache}/mgg-setup-signing.XXXXXX")
  CREATED_WORKDIR=1
else
  mkdir -p "$WORKDIR"
  chmod 700 "$WORKDIR"
fi

if [[ -z "$EXPORT_DIR" ]]; then
  EXPORT_DIR="${HOME}/.cache/markgogo-signing"
fi
mkdir -p "$EXPORT_DIR"
chmod 700 "$EXPORT_DIR"

cleanup() {
  if [[ "$CREATED_WORKDIR" == "1" && "$KEEP_WORKDIR" != "1" ]]; then
    rm -rf "$WORKDIR"
  fi
}
trap cleanup EXIT

if [[ -z "$P12_PASSWORD" ]]; then
  P12_PASSWORD=$(openssl rand -hex 16)
fi

KEY="$WORKDIR/signing.key"
CERT="$WORKDIR/signing.crt"
P12="$WORKDIR/signing.p12"
CONF="$WORKDIR/openssl.cnf"

cat > "$CONF" <<EOF
[req]
distinguished_name = req_distinguished_name
x509_extensions = v3_codesign
prompt = no

[req_distinguished_name]
CN = ${CN}

[v3_codesign]
basicConstraints = critical,CA:FALSE
keyUsage = critical,digitalSignature
extendedKeyUsage = critical,codeSigning
EOF

if [[ -z "$KEYCHAIN" ]]; then
  KEYCHAIN=$(security login-keychain | sed 's/"//g' | awk '{$1=$1};1')
fi

echo "This will create a local code-signing identity named ${CN}."
echo "It will import that identity into ${KEYCHAIN}."
echo "PKCS#12 material will be written under ${EXPORT_DIR} with mode 0600."
if [[ "$YES" != "1" ]]; then
  if [[ ! -t 0 ]]; then
    echo "Refusing to change a keychain without confirmation; pass --yes to continue." >&2
    exit 1
  fi
  read -r -p "Continue? [y/N] " reply
  if [[ "$reply" != "y" && "$reply" != "Y" ]]; then
    echo "Cancelled."
    exit 1
  fi
fi

if [[ ! -f "$KEYCHAIN" && ! -f "${KEYCHAIN}-db" ]]; then
  if [[ "$KEYCHAIN" != *"login.keychain"* ]]; then
    KEYCHAIN_PASSWORD=${MARKGOGO_SIGN_KEYCHAIN_PASSWORD:-$(openssl rand -hex 16)}
    security create-keychain -p "$KEYCHAIN_PASSWORD" "$KEYCHAIN"
    security set-keychain-settings -lut 21600 "$KEYCHAIN"
    security unlock-keychain -p "$KEYCHAIN_PASSWORD" "$KEYCHAIN"
  fi
fi

if [[ -n "${MARKGOGO_SIGN_KEYCHAIN_PASSWORD:-}" ]]; then
  security unlock-keychain -p "$MARKGOGO_SIGN_KEYCHAIN_PASSWORD" "$KEYCHAIN"
elif [[ -n "${KEYCHAIN_PASSWORD:-}" ]]; then
  security unlock-keychain -p "$KEYCHAIN_PASSWORD" "$KEYCHAIN"
fi

if security find-identity -p codesigning "$KEYCHAIN" 2>/dev/null | grep -F "\"${CN}\"" >/dev/null; then
  if [[ "$FORCE" != "1" ]]; then
    echo "A code-signing identity named ${CN} already exists in ${KEYCHAIN}." >&2
    echo "Pass --force to create another identity with the same name." >&2
    exit 1
  fi
fi

openssl req -x509 -newkey rsa:4096 -sha256 -days "$DAYS" -nodes \
  -keyout "$KEY" -out "$CERT" -config "$CONF"

MARKGOGO_EXPORT_P12_PASS="$P12_PASSWORD"
export MARKGOGO_EXPORT_P12_PASS
openssl pkcs12 -export -certpbe PBE-SHA1-3DES -keypbe PBE-SHA1-3DES -macalg sha1 \
  -inkey "$KEY" -in "$CERT" -out "$P12" -passout "env:MARKGOGO_EXPORT_P12_PASS"
unset MARKGOGO_EXPORT_P12_PASS

security import "$P12" -k "$KEYCHAIN" -P "$P12_PASSWORD" -T /usr/bin/codesign -T /usr/bin/security

PARTITION_PASSWORD=${KEYCHAIN_PASSWORD:-${MARKGOGO_SIGN_KEYCHAIN_PASSWORD:-}}
if [[ -n "$PARTITION_PASSWORD" ]]; then
  security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$PARTITION_PASSWORD" "$KEYCHAIN"
fi

P12_B64="$EXPORT_DIR/markgogo-sign.p12.b64"
P12_PASS_FILE="$EXPORT_DIR/markgogo-sign.p12.password"
base64 < "$P12" | tr -d '\n' > "$P12_B64"
printf '%s\n' "$P12_PASSWORD" > "$P12_PASS_FILE"
chmod 600 "$P12_B64" "$P12_PASS_FILE"

HASH=$(security find-identity -p codesigning "$KEYCHAIN" | awk -v cn="$CN" 'index($0, "\"" cn "\"") {print $2; exit}')
echo "Created a local code-signing identity named ${CN}."
echo "Keep the PKCS#12 export and its password; they are not stored in the repository."
echo "If codesign cannot use the name, set MARKGOGO_SIGN_IDENTITY to the SHA-1 hash."
echo "MARKGOGO_SIGN_IDENTITY=${CN}"
if [[ -n "$HASH" ]]; then
  echo "MARKGOGO_SIGN_IDENTITY_SHA1=${HASH}"
fi
echo "MARKGOGO_SIGN_P12_FILE=${P12_B64}"
echo "MARKGOGO_SIGN_P12_PASSWORD_FILE=${P12_PASS_FILE}"
echo "gh secret set MARKGOGO_SIGN_P12 < ${P12_B64}"
echo "gh secret set MARKGOGO_SIGN_P12_PASSWORD < ${P12_PASS_FILE}"
echo "Delete those files after the secrets are stored."
