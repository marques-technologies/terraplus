<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/banner-dark.svg">
    <img src="docs/assets/banner-light.svg" alt="Terra+: Infrastructure as Code, simplified." width="760">
  </picture>
</p>

<p align="center">
  <a href="#quick-start">Quick start</a>&nbsp;·&nbsp;
  <a href="#commands">Commands</a>&nbsp;·&nbsp;
  <a href="#documentation">Documentation</a>&nbsp;·&nbsp;
  <a href="ROADMAP.md">Roadmap</a>&nbsp;·&nbsp;
  <a href="CONTRIBUTING.md">Contributing</a>
</p>

<p align="center">
  <a href="https://github.com/marques-technologies/terraplus/actions/workflows/ci.yml"><img src="https://github.com/marques-technologies/terraplus/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/marques-technologies/terraplus?logo=go&logoColor=white&label=Go&color=00ADD8" alt="Go version"></a>
  <img src="https://img.shields.io/badge/Terraform-1.17.3%20tested-844FBA?logo=terraform&logoColor=white" alt="Tested with Terraform 1.17.3">
  <img src="https://img.shields.io/badge/providers-any%20in%20the%20Registry-326CE5" alt="Works with any provider in the Registry">
  <img src="https://img.shields.io/badge/HCL-v2-1450D2" alt="HCL v2">
  <img src="https://img.shields.io/badge/platform-Linux-FCC624?logo=linux&logoColor=black" alt="Tested on Linux">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-0284C7" alt="License: Apache 2.0"></a>
</p>

Create Terraform modules and resources from the terminal, for **any provider in the Terraform Registry**.

`terraplus` guides you through the choices, shows the documentation of each field from the provider version you use, writes
plain HCL and checks it with `terraform validate`. It never changes your existing files, runs a plan or applies anything.

> **Status:** early version. Commands can still change. See the [roadmap](ROADMAP.md).

## Quick start

You need [Terraform](https://developer.hashicorp.com/terraform/install). Download the archive for your system from
[Releases](https://github.com/marques-technologies/terraplus/releases), or on Linux with an x86-64 processor:

```sh
curl -fsSLO https://github.com/marques-technologies/terraplus/releases/latest/download/terraplus_linux_amd64.tar.gz
tar xzf terraplus_linux_amd64.tar.gz
sudo install terraplus_linux_amd64/terraplus /usr/local/bin/
```

The other archives are `linux_arm64`, `darwin_arm64` (Apple silicon) and `darwin_amd64`. With [Go](https://go.dev/dl/)
1.26 or later, you can instead run `go install github.com/marques-technologies/terraplus/cmd/terraplus@latest`.

Then:

```sh
terraplus new infra
```

```text
Select your providers

  Search: kube

  ❯ [x] hashicorp/kubernetes  official

    1 selected

  Type to search   ↑↓ Navigate   Space Select   Enter Continue   Esc Cancel
```

Then pick the version and the resources and fill in the fields. `Ctrl+O` shows the documentation of the current field. You
see every file before confirming:

```text
✓ Providers installed
✓ Schema loaded
✓ Configuration generated
✓ Terraform validation passed

Generated files in infra

  + terraform.tf
  + providers.tf
  + .gitignore
  + namespaces.tf
  + deployments.tf
  + services.tf
  + .terraform.lock.hcl
```

## Commands

| Command | What it does |
| --- | --- |
| `new DIRECTORY` | Guided creation of a module, or from arguments with `--provider SOURCE@VERSION` |
| `add [TYPE]` | Adds a resource of any installed provider to a module. Asks for what is missing |
| `search FRAGMENT` | Finds resources and data sources by type, with provider and version |
| `explain TYPE [PATH]` | Shows fields, required ones first. `PATH` opens nested blocks, such as `spec.template`; `--data` picks the data source |

`--chdir DIR` uses another module.

### Scripts

With complete arguments nothing is asked, and files are created only with `--write`:

```sh
terraplus new infra --provider hashicorp/aws@6.75.0 --write
cd infra && terraform init

terraplus add aws_vpc --label main --set cidr_block=10.0.0.0/16 --write
terraplus add aws_subnet --label a --set cidr_block=10.0.1.0/24 --expr vpc_id=aws_vpc.main.id --write
```

- `--set FIELD=VALUE` gives a value. Use dots for blocks and maps, and `[n]` for repeated ones: `tags.Team=web`,
  `ingress[1].from_port=443`. Lists and maps can be whole HCL values: `subnet_ids=["a", "b"]`.
- `--expr FIELD=EXPRESSION` gives a reference or another expression, such as `aws_vpc.main.id` or `var.password`.

In the guided forms, start an answer with `=` for an expression.

### Kubernetes recipes

Namespace, ConfigMap, Deployment and Service of `hashicorp/kubernetes` 3.6.0 also have a recipe: fewer questions, defaults,
and links between the resources of the module.

```sh
terraplus add kubernetes_deployment_v1 --label api --name custor-api --image custor/api:1.0.0 \
  --replicas 3 --container-port 8080 --namespace-ref app
terraplus add kubernetes_service_v1 --label api --name custor-api --deployment-ref api --target-port 8080
```

### Conflicts and exit codes

If the module already declares the same address, `add` points at the file and line. If the destination file exists, it
prints the snippet and suggests another name. Exit codes are 0 for success, 1 for execution failures, 2 for invalid
arguments and 3 for conflicts.

## Limits

- Provider schemas can omit rules. `new` runs `terraform validate` for you; after `add`, run it yourself.
- `add` stops on override files, JSON configuration, and providers that only have aliased configurations.
- Data sources, `count`, `for_each`, `lifecycle` and blocks with labels are not generated yet.
- Sensitive fields take only expressions, so their values stay out of the code. `new` declares the variables for you.
- Large providers are slow to read: each command takes about 6 seconds with `hashicorp/aws`.
- It does not write through symbolic links.
- Runs on Linux and macOS. On Windows, use WSL.

## Privacy and safety

- It does not read state, kubeconfig or `.tfvars`, and has no telemetry.
- `new` reads provider names and versions from registry.terraform.io, and runs `terraform init` only after you agree.
- Lookups start the plugins installed in `.terraform`. Use it only in directories you trust.

## Documentation

| Topic | Where |
| --- | --- |
| Product specification | [docs/product/spec.md](docs/product/spec.md) |
| Code organization | [docs/architecture/overview.md](docs/architecture/overview.md) |
| Decisions | [docs/decisions/](docs/decisions/) |
| Local environment, tests, workflow | [docs/development/](docs/development/) |
| GitHub setup | [docs/operations/github.md](docs/operations/github.md) |
| Releases | [docs/operations/releases.md](docs/operations/releases.md) |
| Instructions for AI agents | [AGENTS.md](AGENTS.md), [.agents/](.agents/) |

## Contributing

Anyone can use terra+ and help improve it. Start with [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[Apache License 2.0](LICENSE)
