# Changelog — Unreleased

### 🚀 Updates

- `new`: guided creation of a module, with providers and versions from the Terraform Registry, resource selection, forms
  with field documentation, and `terraform validate` before writing. With arguments, it works in scripts.
- `add`: adds a resource of any installed provider, from its schema, guided or with `--set` and `--expr`. Detects
  conflicts and undeclared references, and never changes existing files.
- Recipes for Kubernetes Namespace, ConfigMap, Deployment and Service.
- `search` and `explain`: find resources and data sources, and read their fields for the version locked in the module.
