# 0004: Support any provider, with a guided interface

Date: 2026-12-23. Status: accepted.

## Context

The specification limits generation to two Kubernetes recipes, blocks versions that were not tested, and leaves a
full-screen interface for later. The owner decided that a tool for a single provider is not worth it, also as the base of a
future MCP server, and defined a guided flow for `new`.

## Decision

- Generate any resource of any provider from its schema. Reviewed recipes are an addition for common resources.
- `new` guides the user through providers, versions, resources and fields. A confirmation at the end replaces `--write`.
- Read provider names and versions from the public Registry, sending only the provider being looked up.
- Run `terraform init`, after the user agrees, and `terraform validate`, both in a temporary directory.
- Kubernetes stays as the platform for tests that need a real plan, because it runs locally at no cost.

## Consequences

- A schema can omit rules, so generic HCL can be structurally right and still be refused. `new` validates before writing,
  and `add` asks the user to validate.
- Values of sensitive fields are refused. They must be expressions, usually variables.
- The rule "only tested versions" now applies to recipes alone.
- Resources selected together go to thematic files, not to `main.tf`.
