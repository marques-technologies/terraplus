# Roadmap

The scope comes from the [specification](docs/product/spec.md).

## Stage 1: look up and preview (done)

- [x] `search`, `explain`
- [x] `add kubernetes_namespace_v1`, with conflict and destination rules
- [x] Tests against Terraform 1.17.3 and `hashicorp/kubernetes` 3.6.0

## Stage 2: write and reuse (done)

- [x] `--write` with exclusive creation and a second inventory check right before writing
- [x] `add kubernetes_config_map_v1` with `--namespace-ref` and `--entry`
- [x] `new`

## Before the first release

- [ ] Manual plan check on a disposable cluster
- [ ] Binaries for download

## Optional

- [ ] Usability test with six people, following
  [section 6 of the specification](docs/product/spec.md#6-deciding-whether-to-continue)

## Out of scope for the first version

Other providers for generation, state migration, import, credentials, automatic updates, cluster creation, telemetry.
