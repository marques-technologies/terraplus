# GitHub setup

In the repository: CI (`Build and checks`, `Terraform integration`), Dependabot, CODEOWNERS and the issue and PR templates.

To configure once by the owner, in Settings → Rules → Rulesets, for `main`:

- require a pull request before merging;
- require both CI checks to pass;
- block force pushes and deletions.

The local hooks (`make setup`) block direct pushes to `main` and force pushes. The owner can bypass one push with
`TERRAPLUS_ALLOW_MAIN_PUSH=1 git push ...`, which the very first push needs.
