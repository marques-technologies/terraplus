# terra+

CLI in Go that looks up Terraform resources for the provider version a module uses and previews or creates the HCL of a new one.
Repository, module and binary are named `terraplus`; `terra+` is only the display name.

- What it must do: `docs/product/spec.md`. What exists and what is next: `ROADMAP.md`.
- How the code is organized: `docs/architecture/overview.md`. Why: `docs/decisions/`.

## Commands

```
make setup         enable the git hooks (once per clone)
make build         build bin/terraplus
make check         what CI runs: format, tidy, vet, tests, build
make integration   real Terraform and provider; needs terraform in PATH and network
```

## Rules

Rules are in `.agents/rules/`: `safety.md` always applies; `architecture.md`, `testing.md` and `git.md` cover code,
tests and pull requests. Workflows are in `.agents/skills/`: `start-task`, `new-recipe`, `ship`.
`.claude/rules` and `.claude/skills` are links to them, so edit only `.agents/`.

## Invariants

- terraplus never runs `terraform plan`, `apply` or `init`, and never reads state, kubeconfig or `.tfvars` content.
- Files are created only with `--write`. Existing ones are never changed, renamed or deleted. When unsure whether a block is equivalent, it is a conflict.
- User values enter HCL through `hclwrite` as data. Never build HCL or shell commands by joining strings.
- A recipe only generates for provider versions it was tested with.
- Editorial text is always shown apart from what comes from the provider schema.
- Exit codes: 0 success, 1 execution failure, 2 invalid arguments, 3 conflict. Errors go to stderr.
- Code, docs, messages, commits and pull requests are in English.
