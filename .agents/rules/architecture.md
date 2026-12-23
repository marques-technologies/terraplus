# Architecture rules

Package map and flow: `docs/architecture/overview.md`.

- `internal/cli` parses arguments and prints. `internal/wizard` decides which questions to ask, and `internal/ui` how they
  look. None of them holds Terraform rules.
- `internal/proposal` decides what would be added to a module. Every interface (the CLI, a future MCP server) must go
  through it.
- `internal/build` generates HCL from any schema. Fix problems there before adding a recipe for one resource.
- `internal/recipe` has the generic recipe and the Kubernetes ones. A recipe is a table entry: choices, HCL and notes.
- Only `internal/write` creates files, `internal/terraform` runs Terraform and `internal/registry` uses the network.
- Return errors with a code from `internal/exit`. Say what is wrong, where, and what to do next.
- Text from providers or files goes through `text.Clean` or `text.Describe` before it reaches the terminal.
- Follow the stages in `ROADMAP.md`. Do not add recipes or flags ahead of them.
- A choice that is expensive to reverse gets a record in `docs/decisions/`.
