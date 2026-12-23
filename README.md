# terra+

Look up Terraform resources and preview new ones from the terminal, using the provider version your module actually has.

`terraplus` answers three questions without leaving the module's directory: which resource do I need, which choices does
it ask for, and what would the code look like next to what I already have. It previews by default, creates files only with
`--write`, never changes existing ones, and never runs a plan or applies anything.

> **Status:** not released yet. Lookup works for any installed provider. Generation covers namespaces and ConfigMaps with
> `hashicorp/kubernetes` 3.6.0. See the [roadmap](ROADMAP.md).

## Quick start

You need [Go](https://go.dev/dl/) 1.26+ and [Terraform](https://developer.hashicorp.com/terraform/install).

```sh
git clone https://github.com/marques-technologies/terraplus.git
cd terraplus && make build
export PATH="$PWD/bin:$PATH"

terraplus new infra --version 3.6.0 --context kind-dev --write
cd infra && terraform init

terraplus search namespace
terraplus explain kubernetes_namespace_v1
terraplus add kubernetes_namespace_v1 --label app --name custor-dev
```

In a module you already have, run `terraform init` and start at `search`. The last command previews `main.tf`:

```hcl
resource "kubernetes_namespace_v1" "app" {
  metadata {
    name = "custor-dev"
  }
}
```

`app` identifies the block in the module. `custor-dev` is the name in the cluster. Add `--write` to create the file, then a
ConfigMap that refers to that namespace:

```sh
terraplus add kubernetes_namespace_v1 --label app --name custor-dev --write
terraplus add kubernetes_config_map_v1 --label config --name app-config \
  --namespace-ref app --entry LOG_LEVEL=info --write
terraform validate
terraform plan
```

## Commands

| Command | What it does |
| --- | --- |
| `new DIRECTORY` | Previews `terraform.tf`, `providers.tf` and `.gitignore` for a new or empty directory |
| `search FRAGMENT` | Finds resources and data sources by type, with provider and version |
| `explain TYPE [PATH]` | Shows fields, required ones first. `PATH` opens nested blocks, such as `spec.template`; `--data` picks the data source |
| `add kubernetes_namespace_v1` | Previews a namespace and the file it belongs in |
| `add kubernetes_config_map_v1` | Same for a ConfigMap, with `--namespace-ref` and repeated `--entry KEY=VALUE` |

`new` and `add` create files only with `--write`. In a terminal, they ask for missing arguments. `--chdir DIR` uses another
module, and `add --out name.tf` picks the file name.

If the module already declares the same address, `add` says so and points at the file and line. Exit codes are 0 for
success, 1 for execution failures, 2 for invalid arguments and 3 for conflicts.

## Limits

- It only creates new files. If the destination exists, it prints the snippet for you to add by hand.
- It does not write through symbolic links.
- ConfigMap values are plain text. Do not use them for secrets.
- Generation stops on override files, JSON configuration and aliased Kubernetes providers.
- The provider schema can omit rules. `terraform validate` and `terraform plan` remain the reference.
- Lookups start the plugins installed in `.terraform`. Use it only in directories you trust.
- It does not read state, kubeconfig or `.tfvars`, and has no telemetry.
- Tested on Linux only.

## Documentation

| Topic | Where |
| --- | --- |
| Product specification | [docs/product/spec.md](docs/product/spec.md) |
| Code organization | [docs/architecture/overview.md](docs/architecture/overview.md) |
| Decisions | [docs/decisions/](docs/decisions/) |
| Local environment, tests, workflow | [docs/development/](docs/development/) |
| GitHub setup | [docs/operations/github.md](docs/operations/github.md) |
| Instructions for AI agents | [AGENTS.md](AGENTS.md), [.agents/](.agents/) |

## Contributing

Anyone can use terra+ and help improve it. Start with [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[Apache License 2.0](LICENSE)
