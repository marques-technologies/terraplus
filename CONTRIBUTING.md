# Contributing

Bug reports, ideas and pull requests are welcome, in English.

1. For anything larger than a small fix, open an issue first. The [roadmap](ROADMAP.md) says what is in scope now.
2. Fork the repository, set up the [local environment](docs/development/local-environment.md) and create a branch.
3. Run `make check`. If you touched recipes, schema loading or generated HCL, also run `make integration`.
4. Open a pull request and fill in the template.

Never include state, kubeconfig, `.tfvars` or credentials in issues, tests or commits.

Unless you say otherwise, contributions you submit are licensed under the [Apache License 2.0](LICENSE).
