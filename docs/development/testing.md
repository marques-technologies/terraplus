# Tests and checks

| Check | Command | What it covers |
| --- | --- | --- |
| Check | `make check` | Format, tidy, vet, unit tests with the race detector, build. No Terraform or network |
| Integration | `make integration` | Real `init -backend=false`, every command, `fmt -check` and `validate` in temporary directories |

CI runs both on Linux, on every pull request and on `main`. On macOS they run only by hand, with `gh workflow run
macos.yml --ref BRANCH`, which gives up if no runner is free in 3 minutes. Unit tests use slices of the real schemas of
`hashicorp/kubernetes`, `hashicorp/aws` and `cloudflare/cloudflare`. No test needs a cloud account: `init` and
`validate` use no credentials.

The integration test keeps downloaded providers in `~/.cache/terraplus-test/plugins`. Set `PLUGIN_CACHE` to use another
directory.

## Kubernetes cluster

Local validation does not prove that the Kubernetes API accepts the resources. Before a release that changes the recipes,
check them by hand on a disposable [kind](https://kind.sigs.k8s.io/) cluster, which runs in Docker at no cost:

1. Create the cluster with its own kubeconfig: `kind create cluster --name terraplus-check --kubeconfig /tmp/tp-kubeconfig`.
2. Generate a module with every recipe, passing that `--kubeconfig` and `--context kind-terraplus-check`.
3. Run `terraform plan -out=check.tfplan` and `terraform apply check.tfplan`. Never do this against another cluster.
4. Check that the pods are ready, the Service answers, and a second plan has no changes.
5. Delete it: `kind delete cluster --name terraplus-check --kubeconfig /tmp/tp-kubeconfig`.

Last run on 2026-12-23 with provider 3.6.0: Namespace, ConfigMap, Deployment, Service, and an Ingress without a recipe were
created, the Service answered through its pods, and the second plan had no changes. The Ingress had no controller, so
traffic through it was not tested.
