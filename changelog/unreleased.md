# Changelog — Unreleased

### 🚀 Updates

- `search`: find resources and data sources by a fragment of the type.
- `explain`: fields of a type for the provider version locked in the module, required ones first, with a path to open
  deeper blocks and `--data` for data sources.
- `add kubernetes_namespace_v1` and `add kubernetes_config_map_v1`: preview with conflict detection across the module. A
  ConfigMap can refer to a namespace of the same module.
- `new`: first files of a module for `hashicorp/kubernetes`.
- `--write` on `add` and `new`: creates new files only, and cancels if the module changed since it was read.
