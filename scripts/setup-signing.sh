#!/usr/bin/env bash
set -euo pipefail

CN=${MARKGOGO_SIGN_CN:-Mark Go Go Local Signing}
DAYS=${MARKGOGO_SIGN_DAYS:-3650}
KEYCHAIN=${MARKGOGO_SIGN_KEYCHAIN:-}
WORKDIR=${MARKGOGO_SIGN_WORKDIR:-}
P12_PASSWORD=${MARKGOGO_SIGN_P12_PASSWORD:-}
KEEP_WORKDIR=${MARKGOGO_SIGN_KEEP_WORKDIR:-0}

if [[ -z "$WORKDIR" ]]; then
  WORKDIR=$(mktemp -d "${TMPDIR:-${HOME}/.cache}/mgg-setup-signing.XXXXXX")
fi
mkdir -p "$WORKDIR"

cleanup() {
  if [[ "$KEEP_WORKDIR" != "1" ]]; then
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

openssl req -x509 -newkey rsa:4096 -sha256 -days "$DAYS" -nodes \
  -keyout "$KEY" -out "$CERT" -config "$CONF"

openssl pkcs12 -export -legacy -inkey "$KEY" -in "$CERT" -out "$P12" \
  -passout "pass:${P12_PASSWORD}"

if [[ -z "$KEYCHAIN" ]]; then
  KEYCHAIN=$(security login-keychain | sed 's/"//g' | awk '{$1=$1};1')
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
fi

security import "$P12" -k "$KEYCHAIN" -P "$P12_PASSWORD" -T /usr/bin/codesign -T /usr/bin/security

if [[ -n "${MARKGOGO_SIGN_KEYCHAIN_PASSWORD:-}" ]]; then
  security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$MARKGOGO_SIGN_KEYCHAIN_PASSWORD" "$KEYCHAIN"
fi

HASH=$(security find-identity -p codesigning "$KEYCHAIN" | awk -v cn="$CN" 'index($0, cn) {print $2; exit}')
echo "Created a local code-signing identity named ${CN}."
echo "Keep the PKCS#12 export and its password; they are not stored in the repository."
echo "If codesign cannot use the name, set MARKGOGO_SIGN_IDENTITY to the SHA-1 hash."
echo "MARKGOGO_SIGN_IDENTITY=${CN}"
if [[ -n "$HASH" ]]; then
  echo "MARKGOGO_SIGN_IDENTITY_SHA1=${HASH}"
fi
echo "MARKGOGO_SIGN_P12_PASSWORD=${P12_PASSWORD}"
echo "MARKGOGO_SIGN_P12<<EOF"
base64 < "$P12" | tr -d '\n'
echo
echo "EOF"
