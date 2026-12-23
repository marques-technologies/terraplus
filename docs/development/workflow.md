# Workflow

```text
Issue → branch → change and tests → make check → pull request → CI → owner's review → merge
```

- One issue per branch, named `<type>/<issue>-<slug>`.
- A pull request says what changed, why, how it was tested and what needs careful review.
- User-visible changes get a line in `changelog/unreleased.md`. A release renames it to its version, using
  `changelog/template.md`.
- Choices that are expensive to reverse get a numbered record in `docs/decisions/`.

Details for agents: [`.agents/rules/git.md`](../../.agents/rules/git.md).
