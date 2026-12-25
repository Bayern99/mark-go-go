# macOS signing

Mark Go Go does not use an Apple Developer ID. A local self-signed code-signing certificate keeps the designated requirement stable, so macOS can remember folder permissions across rebuilds and upgrades.

## One-time setup

On the Mac that builds or releases the app:

```sh
scripts/setup-signing.sh
```

The script creates a certificate named `Mark Go Go Local Signing`, imports it into the login keychain, and prints a base64 PKCS#12 blob plus its password. Store both as GitHub Actions secrets:

- `MARKGOGO_SIGN_P12`
- `MARKGOGO_SIGN_P12_PASSWORD`
- `MARKGOGO_SIGN_IDENTITY` (optional; defaults to `Mark Go Go Local Signing`)

Do not commit the certificate, private key, or PKCS#12 file.

Then build with the identity:

```sh
export MARKGOGO_SIGN_IDENTITY="Mark Go Go Local Signing"
go tool mygo build
```

`MARKGOGO_SIGN_KEYCHAIN` may point at a keychain file when the identity is not in the default search list.

If `MARKGOGO_SIGN_IDENTITY` is unset, the build stays ad-hoc and prints that ad-hoc signatures make macOS ask for folder permission again after every upgrade.

Private experiment bundles should still be launched from a shell by running the executable, not with Finder or `open -a`.

## Release builds

The release workflow imports `MARKGOGO_SIGN_P12` into a temporary keychain when the secret is present, signs the app, and deletes the keychain afterwards. If the secret is missing, the workflow falls back to ad-hoc signing and prints a warning.
