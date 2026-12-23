# Architecture rules

Package map and flow: `docs/architecture/overview.md`.

- `internal/cli` parses arguments, asks questions and prints. It holds no Terraform rules.
- `internal/proposal` decides what would be added. Every interface (the CLI, a future MCP server) must go through it.
- `internal/module` reads declarations; `internal/schema` reads the lock and the provider schema; `internal/recipe`
  generates HCL; `internal/scaffold` prepares new modules. Only `internal/write` creates files. None of them prints or imports `cli`.
- Return errors with a code from `internal/exit`. Say what is wrong, where, and what to do next.
- Text from providers or files goes through `clean` or `describe` before it reaches the terminal.
- Follow the stages in `ROADMAP.md`. Do not add providers, recipes or flags ahead of them.
- A choice that is expensive to reverse gets a record in `docs/decisions/`.
