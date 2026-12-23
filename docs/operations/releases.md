# Releases

1. In a pull request, rename `changelog/unreleased.md` to `changelog/X.Y.Z.md`, following `changelog/template.md`, and
   start a new empty `unreleased.md`. If recipes changed, repeat the
   [cluster check](../development/testing.md#kubernetes-cluster).
2. After the merge, wait for CI on `main` to pass, including `macOS`, which does not run on pull requests. If no runner
   picked it up, run it again: `gh run rerun RUN_ID --failed`.
3. The owner tags `main`: `git tag vX.Y.Z origin/main && git push origin vX.Y.Z`.
4. The `Release` workflow checks the tag, builds the archives and publishes them with checksums and build provenance.

Published versions are never replaced. Fix a bad release with a new version.

To verify a download: `gh attestation verify FILE --repo terra-plus/terraplus`.
