# Release Signing

Server updates verify an Ed25519 signature before extracting a downloaded release.
Signing protects users against a compromised release account or tampered update
assets: an attacker who can replace a release archive cannot produce a valid
signature without the private key.

## How verification works

- Each release asset `X` has a detached signature asset `X.sig` containing the
  base64 Ed25519 signature over the SHA-256 digest of `X`.
- `internal/updater/signature.go` verifies the signature when a public key is
  embedded in the binary (`updatePublicKey`).
- If a public key is embedded and `X.sig` is missing or invalid, the update is
  rejected (`ErrUnsignedRelease`).
- GitHub's per-asset `digest` (sha256) is also verified when present.
- If no public key is embedded, signature verification is skipped (digest
  verification still applies) and the updater logs a warning.

## 1. Generate a key pair

```sh
go run ./codegen/sign_release -genkey -key update-signing-key.pem
```

This writes the PKCS#8 PEM private key (mode 0600) and prints the base64 public key.
Keep the private key secret - never commit it, never paste it into an issue.

## 2. Embed the public key

The public key is not a secret. Either:

- edit `internal/updater/signature.go` and set `updatePublicKey` to the printed
  value, or
- pass it at build time:

  ```sh
  go build -ldflags "-X seanime/internal/updater.updatePublicKey=<base64 public key>" .
  ```

Release workflows must embed the key for shipped binaries to verify signatures.

## 3. Store the private key in CI

Add the PEM contents as the repository secret `UPDATE_SIGNING_KEY`:

```sh
gh secret set UPDATE_SIGNING_KEY < update-signing-key.pem
```

`.github/workflows/release-sign.yml` runs when a release is published (or manually
with a tag), downloads the release assets, signs each one, and uploads the `.sig`
assets. It fails if the secret is missing.

## 4. Sign locally

```sh
go run ./codegen/sign_release -key update-signing-key.pem dist/seanime-*.tar.gz
# writes dist/seanime-*.tar.gz.sig
gh release upload <tag> dist/*.sig --clobber
```

## Key rotation

1. Generate a new key pair.
2. Embed the new public key and ship a release (the old binary still verifies with
   the old key, so this release must be signed with the old key).
3. After users are on the new version, replace `UPDATE_SIGNING_KEY` with the new
   private key and destroy the old one.

## What this does and does not protect

- Protects: tampered or replaced release archives, including from a compromised
  GitHub release account, as long as the private key is not leaked.
- Does not protect: a compromised build pipeline that runs before signing, or a
  leaked private key. The signature also does not cover the release metadata
  channel itself, only the downloaded assets.

## Troubleshooting

- `release asset is not signed`: the release has no `X.sig` asset - run the
  Sign Release Assets workflow.
- `release signature verification failed`: the asset changed after signing or was
  signed with a different key.
- `invalid embedded update public key`: `updatePublicKey` is not a base64 Ed25519
  public key (32 bytes).
