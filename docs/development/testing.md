# Tests and checks

| Check | Command | What it covers |
| --- | --- | --- |
| Check | `make check` | Format, tidy, vet, unit tests with the race detector, build. No Terraform or network |
| Integration | `make integration` | Real `init -backend=false`, every command, `fmt -check` and `validate` in temporary directories |

CI runs both on every pull request. Unit tests use slices of the real schemas of `hashicorp/kubernetes`,
`hashicorp/aws` and `cloudflare/cloudflare`. No test needs a cloud account: `init` and `validate` use no credentials.

Local validation does not prove permissions, connectivity or acceptance by the Kubernetes API. The specification asks
for a separate manual plan on a disposable cluster, which has not been done yet.

The integration test keeps downloaded providers in `~/.cache/terraplus-test/plugins`. Set `PLUGIN_CACHE` to use another
directory.
