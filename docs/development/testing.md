# Tests and checks

| Check | Command | What it covers |
| --- | --- | --- |
| Check | `make check` | Format, tidy, vet, unit tests with the race detector, build. No Terraform or network |
| Integration | `make integration` | Real `init -backend=false`, lookup, preview, `fmt -check` and `validate` in a temporary directory |

CI runs both on every pull request. Unit tests use a slice of the real `hashicorp/kubernetes` 3.6.0 schema.

Local validation does not prove permissions, connectivity or acceptance by the Kubernetes API. The specification asks
for a separate manual plan on a disposable cluster, which has not been done yet.
