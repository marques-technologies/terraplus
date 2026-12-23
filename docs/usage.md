# Usage

`terraplus COMMAND --help` lists every argument. `--chdir DIR` uses a module in another directory.

In the guided forms, start an answer with `=` for an expression, such as `=var.region`, and with `==` for text that starts
with `=`.

## Looking up fields

```sh
terraplus search aws_vpc
terraplus explain kubernetes_deployment_v1 spec.template
```

The second argument of `explain` opens nested blocks. `--data` picks the data source when a resource has the same name.

## Schema cache

The first command in a module asks Terraform for the provider schema, which takes several seconds for large providers.
terraplus keeps the answer in `~/.cache/terraplus/schemas` (`~/Library/Caches` on macOS), so the next commands are fast.
It asks Terraform again when `.terraform.lock.hcl`, the installed plugins or Terraform change. Removing the directory is
safe. `TERRAPLUS_NO_CACHE=1` turns the cache off, which helps while you develop a provider.

## Data sources

A data source reads something that already exists, without managing it. Add one with `--data`, and refer to it as
`data.TYPE.LABEL`:

```sh
terraplus add --data aws_vpc --label shared --set tags.Name=shared --write
terraplus add aws_subnet --label a --set cidr_block=10.0.1.0/24 --expr vpc_id=data.aws_vpc.shared.id --write
```

It goes to `data_TYPE.tf`, without the provider in the name, or to `main.tf` when it is the first block of the module.
The schema rarely marks what is needed to find the object, so check it with `terraform validate` and `terraform plan`.
Guided `new` does not offer data sources yet.

## Several instances

`--count` and `--for-each` take an expression and give the block several instances. `--expr` can then use `count.index`,
or `each.key` and `each.value`:

```sh
terraplus add aws_subnet --label a --count 2 --expr vpc_id=aws_vpc.main.id --expr 'cidr_block="10.0.${count.index}.0/24"'
terraplus add aws_s3_bucket --label logs --for-each 'toset(["app", "db"])' --expr 'bucket="logs-${each.key}"'
```

To use one of them, say which: `aws_subnet.a[0].id` or `aws_s3_bucket.logs["app"].id`. `aws_subnet.a[*].id` lists them all
with `count`. The guided forms do not ask for either argument, and `dynamic` blocks are not generated.

## Coding agents

`terraplus mcp` is a [Model Context Protocol](https://modelcontextprotocol.io/) server, so an agent reads the
fields of the provider version you installed instead of recalling them. It serves only the module in `--chdir` and never
writes files. Its tools are:

- `search` and `explain`, as in the terminal.
- `preview_add`: the block, the file it belongs in and any conflict, with the rules of `add`. It takes `type`, `label`,
  `set`, `expr`, `out`, `data`, `count` and `for_each`, like the flags. The Kubernetes recipes are not available here. When the resource refers to
  others that are also new, `before` lists them in the order to create them, with the same arguments, and the answer
  previews all of them.

To create a file, run `terraplus add` with the same arguments and `--write`, once for each resource and in that order.

Most clients take a configuration like this:

```json
{
  "mcpServers": {
    "terraplus": { "command": "terraplus", "args": ["mcp", "--chdir", "infra"] }
  }
}
```

Run `terraform init` in the module first. For more than one module, add one server for each, with different names.

## Scripts

With complete arguments nothing is asked, and files are created only with `--write`:

```sh
terraplus new infra --provider hashicorp/aws@6.75.0 --write
cd infra && terraform init

terraplus add aws_vpc --label main --set cidr_block=10.0.0.0/16 --write
terraplus add aws_subnet --label a --set cidr_block=10.0.1.0/24 --expr vpc_id=aws_vpc.main.id --write
```

- `--set FIELD=VALUE` gives a value. Use dots for blocks and maps, and `[n]` for repeated ones: `tags.Team=web`,
  `ingress[1].from_port=443`. Lists and maps can be whole HCL values: `subnet_ids=["a", "b"]`.
- Some fields are lists of objects in which Terraform needs every attribute, such as `ingress` of `aws_security_group`. Give
  the ones you use, as `ingress[0].from_port=443` or as the whole list. The others are filled with `null`, which means not
  set, and the output names them. Check that list: the schema does not say which of them the provider requires.
- `--expr FIELD=EXPRESSION` gives a reference or another expression, such as `aws_vpc.main.id` or `var.password`.

## Kubernetes recipes

Namespace, ConfigMap, Deployment and Service of `hashicorp/kubernetes` 3.6.0 also have a recipe: fewer questions, defaults,
and links between the resources of the module.

```sh
terraplus add kubernetes_deployment_v1 --label api --name custor-api --image custor/api:1.0.0 \
  --replicas 3 --container-port 8080 --namespace-ref app
terraplus add kubernetes_service_v1 --label api --name custor-api --deployment-ref api --target-port 8080
```

## Conflicts and exit codes

If the module already declares the same address, `add` points at the file and line. If the destination file exists, it
prints the snippet and suggests another name. Exit codes are 0 for success, 1 for execution failures, 2 for invalid
arguments and 3 for conflicts.
