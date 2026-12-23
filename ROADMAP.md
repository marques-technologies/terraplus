# Roadmap

The order follows section 6 of the [specification](docs/product/spec.md): learn from the namespace flow before building
the rest.

## Stage 1: look up and preview (implemented, not released)

- [x] `search`, `explain`
- [x] `add kubernetes_namespace_v1` as a preview, with conflict and destination rules
- [x] Tests against Terraform 1.17.3 and `hashicorp/kubernetes` 3.6.0

## Gate: usability test

- [ ] Six people, following [the experiment](docs/product/spec.md#6-deciding-whether-to-continue)
- [ ] Decide: continue, move to an editor integration, or publish a plain template

## Stage 2: write and reuse (after the gate)

- [ ] `--write` with exclusive creation and a second inventory check right before writing
- [ ] `add kubernetes_config_map_v1` with `--namespace-ref` and `--entry`
- [ ] `new`
- [ ] Manual plan check on a disposable cluster

## Out of scope for the first version

Other providers for generation, state migration, import, credentials, automatic updates, cluster creation, telemetry.
