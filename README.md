# terra+

Look up Terraform resources and preview new ones from the terminal, using the provider version your module actually has.

`terraplus` answers three questions without leaving the module's directory: which resource do I need, which choices does
it ask for, and what would the code look like next to what I already have. It never changes your files, runs a plan or
applies anything.

> **Status:** first experiment, not released. Lookup works for any installed provider. Generation covers only
> `kubernetes_namespace_v1` with `hashicorp/kubernetes` 3.6.0, and only as a preview. See the [roadmap](ROADMAP.md).

## Quick start

You need [Go](https://go.dev/dl/) 1.26+, [Terraform](https://developer.hashicorp.com/terraform/install) and a module where
you already ran `terraform init`.

```sh
git clone https://github.com/marques-technologies/terraplus.git
cd terraplus && make build
export PATH="$PWD/bin:$PATH"

cd ~/path/to/module
terraplus search namespace
terraplus explain kubernetes_namespace_v1
terraplus add kubernetes_namespace_v1 --label app --name custor-dev
```

The last command prints:

```hcl
resource "kubernetes_namespace_v1" "app" {
  metadata {
    name = "custor-dev"
  }
}
```

`app` identifies the block in the module. `custor-dev` is the name in the cluster.

## Commands

| Command | What it does |
| --- | --- |
| `search FRAGMENT` | Finds resources and data sources by type, with provider and version |
| `explain TYPE [PATH]` | Shows fields, required ones first. `PATH` opens nested blocks, such as `spec.template`; `--data` picks the data source |
| `add kubernetes_namespace_v1` | Previews the block and the file it belongs in. Asks for `--label` and `--name` if they are missing |

`--chdir DIR` uses another module. `add --out name.tf` picks the file name.

If the module already declares the same address, `add` says so and points at the file and line. Exit codes are 0 for
success, 1 for execution failures, 2 for invalid arguments and 3 for conflicts.

## Limits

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
