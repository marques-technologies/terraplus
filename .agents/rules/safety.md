# Safety boundaries

## SAFE: do it yourself

- Read anything, run `make` targets, create a branch, edit files for the task, commit on that branch.
- Run `terraform init -backend=false`, `fmt -check` and `validate` in a temporary directory.

## REVIEW: allowed, but list it in the PR under "Needs review"

- The command contract: commands, flags, exit codes, output that scripts may read.
- Conflict, equivalence and destination rules (`internal/proposal`, `internal/module`).
- Anything that writes to a user's module, or reads a file terraplus does not read today.
- How Terraform is executed (`internal/terraform`, `internal/schema/terraform.go`).
- Dependencies, `.github/`, `.githooks/`, `.agents/`.

## FORBIDDEN unless the user asks for that exact action

- `terraform apply` or `destroy`, and `plan` against anything but a disposable cluster.
- Force push, pushing to `main`, `--no-verify`, merging pull requests, publishing releases.
- Committing state, kubeconfig, `.tfvars` or credentials, including in test data.
- Adding telemetry, or network calls other than reading registry.terraform.io.
- Anything that needs a paid cloud account. `init` and `validate` need no credentials and cover every provider.
