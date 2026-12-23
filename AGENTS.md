# terra+

CLI in Go that creates Terraform modules and resources for any provider in the Registry, guided or from arguments, based on
the schema of the installed provider version.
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

- terraplus never runs `terraform plan` or `apply`, and never reads state, kubeconfig or `.tfvars` content. `init` and
  `validate` run only in temporary directories, and `init` only after the user agrees.
- Every feature must work for any provider. Recipes only add convenience on top of the schema.
- Files are created only with `--write` or after a confirmation. Existing ones are never changed, renamed or deleted. When unsure whether a block is equivalent, it is a conflict.
  The one exception is the schema cache of terraplus itself, in the user's cache directory and never in a module
  (`docs/decisions/0006-schema-cache-on-disk.md`).
- User values enter HCL through `hclwrite` as data. Never build HCL or shell commands by joining strings.
- A recipe only generates for provider versions it was tested with. Other versions use the schema.
- Values of sensitive fields never go into the generated code.
- Editorial text is always shown apart from what comes from the provider schema.
- Exit codes: 0 success, 1 execution failure, 2 invalid arguments, 3 conflict. Errors go to stderr.
- Code, docs, messages, commits and pull requests are in English.
