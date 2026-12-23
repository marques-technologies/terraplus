# Architecture

```text
cmd/terraplus → internal/cli → internal/proposal → internal/module   (declarations in the module)
                             │                   → internal/recipe   (HCL and editorial notes)
                             └───────────────────→ internal/schema   (lock file and provider schema)
```

| Package | Responsibility |
| --- | --- |
| `internal/cli` | Commands, questions, output and exit codes |
| `internal/proposal` | Joins the others and applies the conflict rules. Shared by any future interface |
| `internal/module` | Reads the top-level `.tf` files, keeps an inventory with file and line, picks the destination file |
| `internal/schema` | Reads `.terraform.lock.hcl`, runs `terraform providers schema -json`, searches the result |
| `internal/recipe` | Reviewed recipes: validation, HCL, tested versions and notes |
| `internal/exit` | Exit codes 0 to 3 and errors that carry them |
| `internal/testutil` | Temporary modules and a slice of the real schema, for tests |

## What `add` does

1. Validate the arguments, or ask for the missing ones in a terminal.
2. Read the module. Stop on invalid syntax, override files, JSON, aliased providers or a missing requirement.
3. Look for the address in every file. The same block after formatting means no change; anything else is a conflict.
4. Pick the file: `main.tf` for the first resource when it is free, otherwise the thematic file or `--out`.
5. Read the locked version and the schema, and check them against the versions the recipe was tested with.
6. Parse the generated text again and print it. Nothing is written.

## Files terraplus reads

The module's top-level `.tf` files, `.terraform.lock.hcl` and, through Terraform, the installed provider plugins. The
schema command runs in a temporary directory so that Terraform does not load the module's backend or state. See
[decision 0002](../decisions/0002-isolated-schema-query.md).

Lookups start the installed plugins, which are executable code. Terraform checks them against the lock file, but the
lock file comes from the module too: only use terraplus in directories you trust.
