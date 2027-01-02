# macOS signing

Mark Go Go does not use an Apple Developer ID. A local self-signed code-signing certificate keeps the designated requirement stable, so macOS can remember folder permissions across rebuilds and upgrades.

## One-time setup

On the Mac that builds the app:

```sh
scripts/setup-signing.sh
```

The script shows the identity name and target keychain, then asks for confirmation. Pass `--yes` to skip the prompt. It creates a certificate named `Mark Go Go Local Signing`, imports it into the login keychain unless `MARKGOGO_SIGN_KEYCHAIN` points at another file, and writes the PKCS#12 blob and password to `0600` files. The imported private key is not extractable. Creating a custom keychain requires `MARKGOGO_SIGN_KEYCHAIN_PASSWORD`. A custom keychain is added to the user keychain search list so `codesign` can resolve the certificate chain. If an identity with the same name already exists, the script refuses to add another. To reuse the certificate on another Mac or in CI, import the backup. The setup script writes `markgogo-sign.p12.b64`; `--import` accepts that file or a decoded `.p12`:

```sh
MARKGOGO_SIGN_P12_PASSWORD=... scripts/setup-signing.sh --import ~/.cache/markgogo-signing/markgogo-sign.p12.b64
```

To replace the certificate, delete the existing identity first. A new certificate changes the designated requirement, and every installed copy of Mark Go Go will ask for folder permission again. The script prints the SHA-1 of the certificate it just imported, plus:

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

`MARKGOGO_SIGN_KEYCHAIN` may point at a keychain file. `codesign --keychain` still needs that file on the user search list to resolve the signing identity's certificate chain; `scripts/setup-signing.sh` adds a custom keychain to that list.

If `MARKGOGO_SIGN_IDENTITY` is unset, the build stays ad-hoc and prints that ad-hoc signatures make macOS ask for folder permission again after every upgrade.

Private experiment bundles should still be launched from a shell by running the executable, not with Finder or `open -a`.

## In-app update signing

In-app updates use a separate Ed25519 key pair, not the macOS code-signing PKCS#12 certificate. The code-signing certificate proves app identity to macOS and keeps folder permissions stable; the Ed25519 update key proves to installed copies that an update archive came from this project. Keep the two keys, backups, and GitHub secrets separate.

Generate the key pair once on the release Mac:

```sh
scripts/setup-updater.sh
```

Pass `--yes` to skip the confirmation prompt. The script writes `mygo-update.key` (`0600`) and `mygo-update.pub` (`0644`) to `~/.cache/markgogo-updater` (override with `MARKGOGO_UPDATER_EXPORT_DIR`). It refuses to overwrite existing files there. It prints `MARKGOGO_UPDATER_PUBLIC_KEY`, the `"updates"` block for `mygo.json`, and the `gh secret set` command; it never prints the private key.

To restore the same key on another Mac from a backup copy of `mygo-update.key`:

```sh
scripts/setup-updater.sh --import /path/to/backup/mygo-update.key
```

`--import` validates the strict base64-encoded 64-byte Ed25519 private key and derives `mygo-update.pub` from it.

Configure `mygo.json` with the public key and GitHub repository:

```json
"updates": { "publicKey": "<base64-public-key>", "github": "Bayern99/mark-go-go" }
```

Store the private key file contents as the `MYGO_UPDATER_PRIVATE_KEY` GitHub Actions secret:

```sh
gh secret set MYGO_UPDATER_PRIVATE_KEY -R Bayern99/mark-go-go < ~/.cache/markgogo-updater/mygo-update.key
```

Back up `mygo-update.key` somewhere safe outside the repository and never commit it. Installed copies verify updates against the `publicKey` compiled into them. Losing or replacing the private key — or changing `updates.publicKey` in `mygo.json` — strands installed copies, because they cannot verify updates signed by a different key and therefore stop receiving in-app updates. Only the public key belongs in `mygo.json` and release artifacts.

## Release builds

The release workflow builds a signed candidate, runs `scripts/release-check.sh` on the DMG, update `.tar.gz` archive, and `update-darwin-arm64.json` manifest, and uploads the DMG together with the signed update archive, any `*.delta` patches, and `update-darwin-arm64.json` as a workflow artifact. It does not create a GitHub Release. When `MARKGOGO_SIGN_P12` is present, the workflow imports it into a temporary keychain, adds that keychain to the user search list, then deletes the keychain and PKCS#12 file and restores the original search list afterwards. A tag push fails if either `MARKGOGO_SIGN_P12` or `MYGO_UPDATER_PRIVATE_KEY` is missing. `workflow_dispatch` may fall back to ad-hoc signing (or skip update artifacts when `MYGO_UPDATER_PRIVATE_KEY` is unset) and prints a warning. `scripts/release-check.sh` rejects an ad-hoc candidate unless `MARKGOGO_ALLOW_ADHOC=1` is set for local debugging.

## Maintainer checklist before a release

1. Create the certificate once with `scripts/setup-signing.sh`. Keep the same identity for every later build.
2. Store `MARKGOGO_SIGN_P12` and `MARKGOGO_SIGN_P12_PASSWORD` as GitHub Actions secrets. Store `MARKGOGO_SIGN_IDENTITY` too if the name is not the default.
3. Back up the PKCS#12 file and its password somewhere other than the build Mac. The setup script writes `~/.cache/markgogo-signing/markgogo-sign.p12.b64` and `markgogo-sign.p12.password`. The repository does not keep them.
4. Do not replace the certificate unless you must. A new certificate changes the designated requirement, and every installed copy of Mark Go Go will be asked for folder permission again.
5. The setup script issues the certificate for 3650 days. Before it expires, create a replacement only when the current one can no longer sign, tell users they will need to allow Documents and Downloads again, then update the GitHub secrets and the backup.
6. Create the separate Ed25519 update key once with `scripts/setup-updater.sh`, set `updates.publicKey` in `mygo.json`, store `MYGO_UPDATER_PRIVATE_KEY` as a GitHub Actions secret, and back up `mygo-update.key` off the build Mac. Never rotate it casually: a new update key strands installed copies.
