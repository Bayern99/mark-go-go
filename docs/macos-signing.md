# macOS signing

Mark Go Go does not use an Apple Developer ID. A local self-signed code-signing certificate keeps the designated requirement stable, so macOS can remember folder permissions across rebuilds and upgrades.

## One-time setup

On the Mac that builds the app:

```sh
scripts/setup-signing.sh
```

The script shows the identity name and target keychain, then asks for confirmation. Pass `--yes` to skip the prompt. It creates a certificate named `Mark Go Go Local Signing`, imports it into the login keychain unless `MARKGOGO_SIGN_KEYCHAIN` points at another file, and writes the PKCS#12 blob and password to `0600` files. It prints those paths and:

```sh
gh secret set MARKGOGO_SIGN_P12 < ~/.cache/markgogo-signing/markgogo-sign.p12.b64
gh secret set MARKGOGO_SIGN_P12_PASSWORD < ~/.cache/markgogo-signing/markgogo-sign.p12.password
```

Store `MARKGOGO_SIGN_IDENTITY` as well if the identity is not the default name. Do not commit the certificate, private key, or PKCS#12 file. Delete the export files after the secrets are stored.

Then build with the identity:

```sh
export MARKGOGO_SIGN_IDENTITY="Mark Go Go Local Signing"
go tool mygo build
```

`MARKGOGO_SIGN_KEYCHAIN` may point at a keychain file when the identity is not in the default search list.

If `MARKGOGO_SIGN_IDENTITY` is unset, the build stays ad-hoc and prints that ad-hoc signatures make macOS ask for folder permission again after every upgrade.

Private experiment bundles should still be launched from a shell by running the executable, not with Finder or `open -a`.

## Release builds

The release workflow builds a signed candidate, runs `scripts/release-check.sh`, and uploads the DMG as a workflow artifact. It does not create a GitHub Release. When `MARKGOGO_SIGN_P12` is present, the workflow imports it into a temporary keychain and deletes the keychain and PKCS#12 file afterwards. If the secret is missing, including on fork pull requests, the workflow falls back to ad-hoc signing and prints a warning.
