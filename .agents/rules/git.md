# Git and GitHub

- `main` only changes through pull requests. Run `make setup` once so the hooks block direct and force pushes.
- Branches: `<type>/<issue>-<short-slug>`, type in `feat`, `fix`, `chore`, `docs`. One issue per branch.
- Commits: `feat: ...`, `fix: ...`, `chore: ...`, `docs: ...`, lowercase and imperative. Stage explicit paths and check
  `git diff --staged`.
- Update a pushed branch with `git merge origin/main`, not a rebase.
- `make check` passes before a PR opens. Fill in the template and link the issue with `Closes #N`.
- The owner merges. If CI fails, fix it with new commits on the branch.
- User-visible changes get an entry in `changelog/unreleased.md`.
