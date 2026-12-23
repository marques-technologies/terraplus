---
name: new-recipe
description: Add a terraplus recipe for a Terraform resource, or mark a new provider version as tested. Use when the user asks to support another resource type or provider version in `add`.
---

# Add a recipe or a tested version

1. Confirm that `ROADMAP.md` includes it.
2. Extract the schema: in a temporary directory, `terraform init -backend=false`, then `terraform providers schema -json`.
3. Look for rules the schema omits. Run `terraform validate` with each required-looking field removed. For
   `kubernetes_namespace_v1`, this is how we found that `metadata` is required although the schema does not say so.
4. Recipe: implement `recipe.Recipe` in `internal/recipe`, with validation, HCL through `hclwrite`, a thematic file and
   editorial notes for what step 3 found. Add it to `Types`, `Notes` and `internal/cli/add.go`. Never accept secrets as values.
5. New version: add it to `testedVersions` only after the integration test passes with it.
6. Add the schema slice to `internal/testutil/testdata`, CLI cases, and an integration case.
7. `make check` and `make integration`. Update the README table and `changelog/unreleased.md`.
