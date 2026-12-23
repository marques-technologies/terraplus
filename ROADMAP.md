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

## Stage 3: any provider, guided (done)

- [x] `add` for any resource, from the provider schema
- [x] Guided `new`: Registry, versions, resources, forms, validation
- [x] Kubernetes Deployment and Service recipes
- [x] Checked with real schemas of `aws`, `cloudflare`, `helm`, `random` and `kubernetes`

## Before the first release

- [x] Manual check on a disposable Kubernetes cluster ([result](docs/development/testing.md#kubernetes-cluster))
- [x] Binaries for Linux and macOS
- [x] Tag 0.1.0

## Stage 4: coding agents (done)

- [x] Read-only MCP server with `search`, `explain` and a preview of `add`, with the same rules as the CLI

## Next

- [x] Data sources, with `add --data`
- [x] `count`, `for_each`
- [x] Schema cache, for large providers such as `hashicorp/aws`

## Optional

- [ ] Usability test with six people, following
  [section 6 of the specification](docs/product/spec.md#6-deciding-whether-to-continue)

## Out of scope for the first version

State migration, import, credentials, automatic updates, cluster creation, telemetry.
