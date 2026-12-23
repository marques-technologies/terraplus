# 0002: Query the schema outside the module

Date: 2026-12-22. Status: accepted.

## Context

The specification forbids reading state to compose suggestions. With Terraform 1.17.3, `terraform providers schema -json`
fails inside a module whose `terraform.tfstate` is unreadable: the command loads the state, and therefore the backend.

## Decision

Run it in a temporary directory with three things: a copy of the lock file, a generated `required_providers` with the
locked versions, and a link to the installed plugins in `.terraform/providers`. The output was byte-for-byte the same as
inside the module.

## Consequences

- State and backend credentials are not touched, and lookups work even while the module has a syntax error.
- The built-in `terraform` provider (`terraform_data`) does not appear in `search`, because it is not in the lock file.
- It depends on the layout of `.terraform/providers`. The integration test covers it.
- Creating the link may need extra permission on Windows. It has not been tested there.
