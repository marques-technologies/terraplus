# Releases

1. In a pull request, rename `changelog/unreleased.md` to `changelog/X.Y.Z.md`, following `changelog/template.md`, and
   start a new empty `unreleased.md`. If recipes changed, repeat the
   [cluster check](../development/testing.md#kubernetes-cluster).
2. After the merge, wait for CI on `main` to pass, and run `gh workflow run macos.yml --ref main`. If macOS fails, fix it
   before the tag. If it is cancelled because no runner was free in 3 minutes, go on, and add "Not tested on macOS." to
   the release notes on GitHub after publishing.
3. The owner tags `main`: `git tag vX.Y.Z origin/main && git push origin vX.Y.Z`.
4. The `Release` workflow checks the tag, builds the archives and publishes them with checksums and build provenance.

Published versions are never replaced. Fix a bad release with a new version.

To verify a download: `gh attestation verify FILE --repo terra-plus/terraplus`.
