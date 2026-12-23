# Architecture

```text
cmd/terraplus → cli ─┬→ mcp ─┬→ lookup → schema  the same lookups for coding agents
                     │       └→ proposal         and the preview of add
                     ├→ lookup               search and explain
                     ├→ wizard → ui          questions in the terminal
                     │     ├───→ registry    provider names and versions
                     │     └───→ scaffold    first files of a module
                     └→ proposal ─┬→ module  declarations and references in the module
                                  ├→ schema  lock file and provider schema → terraform
                                  ├→ recipe  choices of a resource → build  HCL from a schema
                                  └→ write   new files only
```

| Package (`internal/`) | Responsibility |
| --- | --- |
| `cli` | Commands, output and exit codes |
| `lookup` | Prints types and their fields, for `search` and `explain` in the terminal and over MCP |
| `mcp` | Read-only MCP server for one module, on standard input and output |
| `wizard` | Which questions to ask, for `new` and for the resource forms that `add` shares |
| `ui` | Lists with search and forms. `uitest` answers from a script, for tests |
| `proposal` | Joins the others and applies the conflict rules. Shared by any future interface |
| `module` | Reads the top-level `.tf` files, checks providers and references, picks the destination file |
| `schema` | Reads `.terraform.lock.hcl`, gets the provider schema, searches it, keeps it in memory for `mcp` and on disk between commands |
| `build` | Turns settings such as `tags.Env=dev` into HCL for any schema block, and lists what is missing |
| `recipe` | The generic recipe for any resource and the reviewed Kubernetes ones |
| `scaffold` | Files and destination rules of `new` |
| `registry` | Reads registry.terraform.io |
| `terraform` | Runs `init`, `validate` and `providers schema` in temporary directories |
| `write` | The only package that creates files: in a module, exclusive creation, no links, no deletion; it also replaces the cache files |
| `text`, `exit`, `testutil` | Safe text for the terminal, exit codes, test modules with slices of real schemas |

## What `add` does

1. Read the module. Stop on invalid syntax, override files, JSON, a missing requirement, or a provider with only aliases.
2. Read the locked version and the schema of the resource type.
3. Take the choices from arguments or forms, and generate the block.
4. Check that every reference in it is declared in the module.
5. Look for the address in every file. The same block after formatting means no change; anything else is a conflict.
6. Pick the file: `main.tf` for the first resource when it is free, otherwise the thematic file or `--out`. Show the result.
7. With `--write` or a confirmation, read the module again and cancel if any configuration file or the lock file changed
   since step 1. Then create the file exclusively, so a file that appears at the last moment is never overwritten.

Over MCP, `preview_add` can receive other new resources to create first. Steps 2 to 6 run for each one, and its block and
file then count as part of the module for the next ones. That happens only in memory, for one call.

## What guided `new` does

1. Choose providers and versions, and ask before downloading them.
2. Run `terraform init` in a temporary directory next to the destination, and load the schemas.
3. Ask the provider settings and the resources. Sensitive fields become variables.
4. Run `terraform validate` in the temporary directory, show the files and ask for confirmation.
5. Create the files and move the installed providers to the module, so it does not need another `init`.

## Files terraplus reads

The module's top-level `.tf` files, `.terraform.lock.hcl` and, through Terraform, the installed provider plugins. The
schema command runs in a temporary directory so that Terraform does not load the module's backend or state. See
[decision 0002](../decisions/0002-isolated-schema-query.md).

Lookups start the installed plugins, which are executable code. Terraform checks them against the lock file, but the
lock file comes from the module too: only use terraplus in directories you trust.
