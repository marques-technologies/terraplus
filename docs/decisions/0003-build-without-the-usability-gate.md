# 0003: Build the first version without waiting for the usability test

Date: 2026-12-23. Status: accepted. Supersedes [0001](0001-start-with-lookup-and-preview.md).

## Context

The specification proposes a test with six people before building `new`, ConfigMap and `--write`. The owner considers that
part of planning, not a requirement.

## Decision

Build the whole contract of the first version now. The test stays in the [roadmap](../../ROADMAP.md) as optional.

## Consequences

- The product hypothesis is still unproven: we do not know yet whether terra+ is faster than an editor plus documentation.
- A later test covers the real flow, including `--write`, instead of a preview that people paste by hand.
