# Agent guidelines

Rules and workflows for AI coding agents. `.claude/rules` and `.claude/skills` link here, so there is a single copy.

- `rules/`
  - [`safety.md`](rules/safety.md): what to do alone, what needs review, what is forbidden.
  - [`architecture.md`](rules/architecture.md): package boundaries and where a change belongs.
  - [`testing.md`](rules/testing.md): which tests each change needs.
  - [`git.md`](rules/git.md): branches, commits and pull requests.
- `skills/`
  - [`start-task`](skills/start-task/SKILL.md): start an issue on a clean branch.
  - [`new-recipe`](skills/new-recipe/SKILL.md): add a resource recipe or a tested provider version.
  - [`ship`](skills/ship/SKILL.md): verify, commit and open a pull request.

Project overview and invariants: [`AGENTS.md`](../AGENTS.md).
