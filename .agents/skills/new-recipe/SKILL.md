---
name: new-recipe
description: Add a terraplus recipe for a Terraform resource, or mark a new provider version as tested. Use when the user asks to support another resource type or provider version in `add`.
---

# Add a recipe or a tested version

Any resource already works from its schema. Add a recipe only when the generic form asks too much or when resources of a
module should be linked.

1. Extract the schema: in a temporary directory, `terraform init -backend=false`, then `terraform providers schema -json`.
2. Look for rules the schema omits. Run `terraform validate` with each required-looking field removed. For
   `kubernetes_namespace_v1`, this is how we found that `metadata` is required although the schema does not say so.
3. Recipe: add an entry to `definitions` in `internal/recipe/kubernetes.go`, with choices, HCL through `hclwrite`, a
   thematic file and notes for what step 2 found. Flags and forms come from the choices. Never accept secrets as values.
4. New version: add it to `testedVersions` only after the integration test passes with it.
5. Add the schema slice to `internal/testutil/testdata`, CLI cases, and an integration case.
6. `make check` and `make integration`. Update the README and `changelog/unreleased.md`.
