# 0005: Start the MCP server read-only, for one module

Date: 2026-12-23. Status: proposed.

## Context

Coding agents write Terraform from memory and use fields that the installed provider version does not have. terraplus can
answer from the real schema. An agent, unlike a person in the terminal, cannot be the one who confirms a new file: the rule
that files need `--write` or a confirmation assumes a person decides.

## Decision

- `terraplus mcp` serves over standard input and output. There is no network server.
- The first tools only read: `search` and `explain`, then a preview of `add` through `internal/proposal`. Writing needs
  another decision.
- One server serves one module, chosen with `--chdir` by whoever starts it. No tool takes a directory.
- The tools return the text that the CLI prints, from the shared package `internal/lookup`.
- The schema stays in memory until the lock file changes.
- Use the official SDK, `github.com/modelcontextprotocol/go-sdk`, instead of writing the protocol by hand.

## Consequences

- An agent can start the provider plugins of the module, as `search` already does. The warning about trusted directories
  applies to whoever configures the server.
- A project with several modules needs one server for each.
- Descriptions written by providers reach the agent. The server tells it to treat them as documentation.
- With `hashicorp/aws` 6.75.0, the first lookup takes about 6 seconds and the next ones a few milliseconds. The server then
  uses about 160 MB of memory.
- The SDK adds seven modules to the binary, which grows from 10.5 to 12.4 MB on Linux x86-64.
