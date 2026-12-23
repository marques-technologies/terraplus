---
name: ship
description: Finish a terraplus task and open a pull request. Use when the user says the work is done or asks to open the PR.
---

# Ship a task

Stop at the first failure and explain it.

1. The current branch is the task's branch, not `main`, and includes `origin/main`.
2. `make check` ends with "All checks passed". Run `make integration` if recipes, schema loading or HCL changed.
3. Review `git diff origin/main...`: only what the task needs, no private data in test files.
4. Update `changelog/unreleased.md` and any doc the change made wrong.
5. Commit explicit paths, push the branch, and open the PR with `.github/pull_request_template.md` filled in.
6. Give the user the link. Do not merge.
