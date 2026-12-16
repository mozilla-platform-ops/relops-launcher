# GitHub releases and launcher updates

GitHub Releases hosts public binaries. Signing and notarization remain local;
GitHub does not need the Apple private key or the update-signing private key.
Ordinary CI builds are previews and are never uploaded as official releases.

## One-time publisher setup

Generate an Ed25519 update-signing key pair. Choose a private key path outside
this checkout, in a protected directory that is backed up securely:

```sh
go run ./cmd/relops-release --keygen --private-key /secure/location/relops-update.key
```

This creates the private key with mode 0600 and `release-public-key.txt` in the
checkout. Existing files are never overwritten. Commit the public key before
building the first updater-enabled release. Keep that same public key in future
builds: replacing it makes existing installations unable to verify new releases.
Key rotation and revocation require a separate migration plan. A build without
a public key can check for updates but refuses to install them.

Enable release immutability in the GitHub repository settings. Prepare every
asset while the release is a draft, then publish after verification.

## Release preparation

1. Bump `VERSION`, run `just check`, and commit the reviewed source and public key.
   This commit must happen before building production binaries, including for a
   site-only deployment. Confirm `git status --short` is empty before running
   `just signed-site`: Go embeds the source commit and dirty
   status in each binary. Committing afterward does not fix existing binaries;
   rebuild, sign, and notarize them from the clean commit. Keep preview builds
   separate from retained production releases.
2. Create the matching `vVERSION` tag at that clean commit. Push the commit and tag
   through the normal reviewed release process.
3. On the signing Mac, run `just signed-site` to build, sign, notarize, and retain
   the approved bytes. Do not rebuild them before uploading.
4. Set `RELOPS_UPDATE_PRIVATE_KEY` to the private key's path and run
   `just github-release-draft`. This checks the retained notarization receipt,
   build commit, clean-source status, version, and embedded public key; generates
   `update.json` and its detached signature; and uploads a draft release using
   `gh`. It requires the version tag to exist remotely and never creates one.
5. Review the draft, download the assets, compare their checksums with the retained
   files, and verify the macOS signature/notarization. Publish the draft only
   after approval, marking the stable release as latest.
6. Confirm the published GitHub release is latest and `relops update --check`
   sees the new version. Then run `just publish-site` to deploy Quick using the
   same retained binaries in `dist/releases/vVERSION/`. Do not rebuild between
   GitHub publication and Quick deployment. Quick must not offer a new version
   before GitHub and the updater do. Website-only updates can use the already
   published release without repeating the binary release steps.

The uploaded assets are `relops-darwin-arm64`, `relops-linux-amd64`, `SHA256SUMS`,
`update.json`, `update.json.sig`, and `LICENSE`. Public downloads use
`https://github.com/mozilla-platform-ops/relops-launcher/releases/latest`.
Releases are published manually; rerunning the draft recipe does not overwrite
an existing release. If an upload partially fails, inspect and repair the draft
with `gh release upload` before publishing it.

## Updating installations

```sh
relops update --check
relops update
```

Checks query GitHub's latest stable release without downloading executable assets.
Installation authenticates the signed manifest with the embedded public key,
checks the selected binary's SHA-256, and on macOS verifies the expected Developer
ID Team ID and notarization. Only a strictly newer stable version is installed.
Development versions require a manual release installation.

The updater stages the verified executable in the installation directory and
atomically replaces the old file. Failed download or verification leaves the old
installation intact. Symlink installations update their resolved target. An
unwritable directory produces an error; the updater never invokes sudo. Other
running launcher processes continue using their existing executable.

During normal online use, release builds check for a newer stable launcher
in the background at most once every 24 hours per installation. They use the
same signature, checksum, and notarization checks as `relops update`.
The running command keeps its launcher if an update finishes while it runs.
The next invocation uses the replacement. Failed background updates preserve
the installed binary and can be retried immediately with `relops update`.

Public downloads use no GitHub token. Linux amd64 and macOS arm64 are supported.
Changing the macOS Developer ID Team ID requires a trust migration.

Versions predating the updater need a one-time manual installation. Existing
retained releases cannot be repackaged into updater-enabled releases: use a new
version and a clean tagged build with the public key embedded.
Launcher versions through 0.4.1 need one explicit `relops update` to start
receiving automatic binary updates.

### Controlling background updates

- CI skips both catalog and launcher refresh when the `CI` environment
  variable is set. For a local test or a deterministic script, set
  `RELOPS_NO_AUTO_UPDATE=1` or use `--offline`.
- For a fixed-version or package-managed installation, create an empty marker
  next to the actual executable with `.no-auto-update` appended to its name.
  For example, `touch ~/.local/bin/relops.no-auto-update` opts out a regular
  binary installed at `~/.local/bin/relops`. For a symlink, put the marker next
  to its target. The marker disables automatic binary replacement for that
  installation. Signed catalog refresh and explicit updates are still available.
- Development builds from `just build` can receive signed catalog updates.
  Automatic binary replacement is enabled in release builds.
- For source-based CI jobs, keep a dedicated launcher version and use
  `relops repo --ref FULL_COMMIT_SHA` with the same repository, path, runtime,
  and inputs. A checked-in `uv.lock` or `Pipfile.lock` fixes the corresponding
  Python dependencies. See [Python environments](python-environments.md).

## Catalog-only releases

Catalog releases use ML-DSA-65 signatures over the JSON assets in `catalog-YYYY-MM-DD.N` GitHub
prereleases. `relops update` can install launcher and catalog updates independently.
`relops update --check` reports available updates without changing the installation
or the cache. Each catalog download must pass signature, schema, and revision
checks. Failed downloads or verification preserve the previous usable catalog.
To revert a catalog change, publish the corrected contents with a higher revision.

Normal online catalog use also starts a background check at most once every
24 hours. Each command uses the catalog it started with. A verified update
becomes available to subsequent commands, and the explicit updater can check
again immediately.

### One-time setup

1. Generate a dedicated ML-DSA-65 catalog key pair.

   ```sh
   go run ./cmd/relops-catalog-release --keygen \
     --private-key /secure/location/relops-catalog.key \
     --public-key catalog-public-key.txt
   ```

2. Commit `catalog-public-key.txt`. `just build` and the release builds embed
   that public key when it is present.
3. Configure the GitHub Actions `catalog-release` environment with `master`
   as its deployment branch and a required RelOps reviewer. Store the contents
   of `/secure/location/relops-catalog.key` as the environment secret
   `CATALOG_SIGNING_KEY`.
4. Ship a full signed launcher release with the catalog public key so existing
   installations can start accepting catalog updates. A locally built launcher
   without the public key uses its bundled catalog.

### Publish a catalog revision

A push that changes `quick_site/tools.json` on `master` queues **Publish catalog**.
The workflow can also be run manually from `master`. It derives the tag from the
catalog revision and publishes the exact reviewed JSON and its signature after
environment approval. Use a higher revision for every changed catalog.

A catalog publish needs GitHub release access and the dedicated catalog signing
key. Apple signing and notarization apply to full launcher releases. Quick
continues to show the catalog from its last full release deployment.
