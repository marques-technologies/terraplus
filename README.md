<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/banner-dark.svg">
    <img src="docs/assets/banner-light.svg" alt="Terra+: Infrastructure as Code, simplified." width="760">
  </picture>
</p>

<p align="center">
  <b>Create Terraform modules and resources from the terminal, for any provider in the Registry.</b>
</p>

<p align="center">
  <a href="#quick-start">Get started</a>&nbsp;·&nbsp;
  <a href="docs/usage.md">Usage</a>&nbsp;·&nbsp;
  <a href="ROADMAP.md">Roadmap</a>&nbsp;·&nbsp;
  <a href="CONTRIBUTING.md">Contribute</a>
</p>

<p align="center">
  <a href="https://github.com/terra-plus/terraplus/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/terra-plus/terraplus/ci.yml?branch=main&style=for-the-badge&logo=github&logoColor=white&label=CI" alt="CI"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/terra-plus/terraplus?logo=go&logoColor=white&label=Go&color=00ADD8&style=for-the-badge" alt="Go version"></a>
  <img src="https://img.shields.io/badge/Terraform-1.17.3%20tested-844FBA?logo=terraform&logoColor=white&style=for-the-badge" alt="Tested with Terraform 1.17.3">
  <img src="https://img.shields.io/badge/platform-Linux%20%7C%20macOS-334155?style=for-the-badge" alt="Runs on Linux and macOS">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-0284C7?style=for-the-badge" alt="License: Apache 2.0"></a>
</p>

Pick a provider, pick the resources, fill in the fields. `terraplus` writes plain Terraform code and validates it before
creating a file.

<p align="center">
  <img src="docs/assets/terminal.svg" alt="terraplus new: search and select a provider, then get validated Terraform files" width="860">
</p>

- **Any provider.** Works from the schema of every provider in the Terraform Registry: AWS, Cloudflare, Kubernetes, Helm…
- **Docs where you type.** `Ctrl+O` shows the documentation of the current field, for the exact version you use.
- **Your code stays yours.** Plain HCL, no lock-in. Existing files are never changed.
- **Safe by design.** It never runs `plan` or `apply`, never reads your state, and has no telemetry.

> **Status:** early version. Commands can still change. See the [roadmap](ROADMAP.md).

## Quick start

You need [Terraform](https://developer.hashicorp.com/terraform/install). Download the archive for your system from
[Releases](https://github.com/terra-plus/terraplus/releases), or on Linux with an x86-64 processor:

```sh
curl -fsSLO https://github.com/terra-plus/terraplus/releases/latest/download/terraplus_linux_amd64.tar.gz
tar xzf terraplus_linux_amd64.tar.gz
sudo install terraplus_linux_amd64/terraplus /usr/local/bin/
```

The other archives are `linux_arm64`, `darwin_arm64` (Apple silicon) and `darwin_amd64`. With [Go](https://go.dev/dl/)
1.26 or later, you can instead run `go install github.com/terra-plus/terraplus/cmd/terraplus@latest`.

Then create a module and add to it:

```sh
terraplus new infra
cd infra
terraplus add
```

Both ask what they need and show every file before you confirm.

## Commands

| Command | What it does |
| --- | --- |
| `new DIRECTORY` | Creates a module |
| `add [TYPE]` | Adds a resource or, with `--data`, a data source of any installed provider to a module |
| `search FRAGMENT` | Finds resources and data sources by type |
| `explain TYPE [PATH]` | Shows the fields of a resource, required ones first |
| `mcp` | Gives a coding agent `search`, `explain` and a preview of `add` for a module, [over MCP](docs/usage.md#coding-agents) |

They also run without questions, in scripts and CI:

```sh
terraplus add aws_vpc --label main --set cidr_block=10.0.0.0/16 --write
```

The [usage guide](docs/usage.md) covers scripts, Kubernetes recipes, conflicts and exit codes.

## Limits

- Provider schemas can omit rules. `new` runs `terraform validate` for you; after `add`, run it yourself.
- `add` stops on override files, JSON configuration, and providers that only have aliased configurations.
- `lifecycle`, `dynamic` blocks and blocks with labels are not generated yet.
- Sensitive fields take only expressions, so their values stay out of the code. `new` declares the variables for you.
- Large providers are slow to read the first time: about 6 seconds with `hashicorp/aws`, and under 1 second after that.
- It does not write through symbolic links.
- Runs on Linux and macOS. On Windows, use WSL.

## Security

`terraplus` never reads your state, kubeconfig or `.tfvars`, and has no telemetry. Lookups start the provider plugins
installed in the module, so use it only in directories you trust.

[SECURITY.md](SECURITY.md) lists everything it reads, writes, runs and sends, and how to report a vulnerability.

## Documentation

| Topic | Where |
| --- | --- |
| Usage guide | [docs/usage.md](docs/usage.md) |
| Security | [SECURITY.md](SECURITY.md) |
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

<sub>Terra+ is an independent project, not affiliated with HashiCorp. Terraform is a trademark of HashiCorp.</sub>
