# 0001: Start with lookup and preview

Date: 2026-12-22. Status: superseded by [0003](0003-build-without-the-usability-gate.md).

## Context

The specification describes `new`, `search`, `explain` and `add` with `--write`, and also asks for a first experiment
with only lookup and namespace preview. It says to invest in the rest after watching people use that flow.

## Decision

Build only the experiment. `--write` exists as a flag that explains it is not available. Conflict and destination rules
are complete, because the preview depends on them.

## Consequences

- People in the test paste the block themselves. That time counts in the measurement.
- `new`, ConfigMap and `--write` stay in stage 2 of the [roadmap](../../ROADMAP.md).
