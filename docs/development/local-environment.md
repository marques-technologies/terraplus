# Local environment

1. Install [Go](https://go.dev/dl/) 1.26 or later. For the integration test and real use, also install
   [Terraform](https://developer.hashicorp.com/terraform/install). No cluster is needed.
2. Prepare the clone:

```sh
git clone https://github.com/marques-technologies/terraplus.git
cd terraplus
make setup
make check
```

To try it on a module that is already initialized:

```sh
make build
./bin/terraplus --chdir ~/path/to/module search namespace
```
