# Security

## Report a vulnerability

Please do not open a public issue. Use
[**Report a vulnerability**](https://github.com/terra-plus/terraplus/security/advisories/new), which only the maintainers
can see. Include the version (`terraplus --version`), the steps to reproduce and the impact. Never send state,
kubeconfig, `.tfvars` or credentials.

Fixes go to the latest version.

## What terraplus reads

- The `.tf` files at the top level of the module and `.terraform.lock.hcl`. If you wrote a secret in a `.tf` file, it is
  read with the rest.
- Never the state, kubeconfig or `.tfvars` files.

## What it writes

- New files only, with `--write` or after you confirm. Existing files are never changed, and symbolic links are not
  followed.
- Values of sensitive fields are refused in the generated code. Use a variable or another reference.
  Fields count as sensitive when the provider marks them that way in its schema.
- Without asking, only a cache of provider schemas, outside the module: `terraplus/schemas` in your cache directory,
  readable only by you. It holds what Terraform says about the providers, nothing from your module. Remove it at any
  time, or set `TERRAPLUS_NO_CACHE=1`.

## What it runs

- `terraform providers schema`, in a temporary directory, for `add`, `search`, `explain` and `mcp`.
- `terraform init` and `terraform validate`, in a temporary directory, for the guided `new`. `init` runs only after you
  agree, and downloads the providers you chose.
- Never `terraform plan` or `terraform apply`.

Terraform gets the environment variables of your terminal, as when you run it yourself.

Provider plugins are executable code, and lookups start the ones installed in `.terraform`. Terraform checks them against
the lock file, but the lock file comes from the module too. **Use terraplus only in directories you trust.**

## What it sends

- The guided `new` reads provider names and versions from registry.terraform.io. The requests carry the name of the
  provider you chose and nothing about your module.
- `terraplus mcp` answers the agent that started it, on standard input and output, and opens no network connection. It
  sends what the provider schema says, the block it previews, and messages that can name files, resources and variables
  of the module. Your agent may pass that on to its model.
- There is no telemetry.

## Verify a download

Releases come with checksums and build provenance:

```sh
gh attestation verify terraplus_linux_amd64.tar.gz --repo terra-plus/terraplus
```
