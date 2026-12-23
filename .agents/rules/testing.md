# Testing rules

Commands and layers: `docs/development/testing.md`.

- Test behavior through `internal/cli/cli_test.go`: arguments in, exit code and output out. Its `run` helper also fails
  if any module file changed, so keep using it for everything that must not write. Commands that write use `execute` and
  compare snapshots, as in `write_test.go`.
- A new refusal needs a case in `TestAddRefusals` with its exit code.
- A new recipe or tested version needs a case in `test/integration_test.go` that passes `fmt -check` and `validate`.
- `internal/testutil/testdata` holds slices of real schemas. Extract them from `terraform providers schema -json`;
  never write them by hand.
