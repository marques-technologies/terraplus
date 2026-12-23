# Terraform assistant for the terminal

> Decision [0004](../decisions/0004-any-provider-and-guided-interface.md) replaced parts of this document: generation works for
> any provider, and `new` is guided.

**Proposal v0.2 · December 22, 2026 · Under validation**

English translation of the original Portuguese proposal, with the placeholder name `tfkit` replaced by `terraplus`.
What is implemented so far is in the [roadmap](../../ROADMAP.md).

The project's first question is whether someone who uses Terraform now and then can add a resource to their own module
with fewer trips to the documentation, and still explain what the code will do.

## 1. What the research suggests

The research is qualitative. Public discussions show concrete situations but do not measure how many people face each
problem. There were no interviews, usability tests or hands-on comparisons of the programs.

| Evidence | Interpretation | Decision for the prototype |
| --- | --- | --- |
| A [beginner reports trouble with optional fields](https://www.reddit.com/r/Terraform/comments/1swy6bu/what_do_you_advise_to_a_beginner/). Experienced participants say they check the documentation. | Memorizing arguments is a poor goal. Knowing which decisions to make is more useful. | Show the necessary choices first and keep the other fields reachable. |
| [Users report search and version problems](https://www.reddit.com/r/Terraform/comments/1hhqd2j). | A correct example for another version can get in the way. | Show the source and the version selected in the project on every lookup. |
| There are reports of [repetitive work when starting modules](https://www.reddit.com/r/Terraform/comments/1of7yd6) and of [teams using their own templates](https://www.reddit.com/r/Terraform/comments/1nivnmx). | Generating initial files helps, but a template repository may be enough. | Create a minimal start and test the gain in recurring use separately. |

### Alternatives users already have

- The [official VS Code extension](https://github.com/hashicorp/vscode-terraform) offers contextual suggestions and
  information in the editor. It is the reference for measuring whether switching windows is worth it.
- [Terramate](https://terramate.io/docs/catalyst/concepts/scaffolding-and-generation) generates configurations from
  patterns the team defines. It is a good option when the organization knows exactly what it wants to replicate.
- [tfrefdoc](https://pkg.go.dev/github.com/adejoux/tfrefdoc) generates examples from the schema for provider authors. It
  shows that generating the structure is viable. Choosing the values still takes knowledge of the use case.

**Product hypothesis.** There is room to combine local search, questions about a specific task and an HCL preview in a
terminal, without asking the project to adopt a new format. The research shows neither exclusivity nor commercial demand.

## 2. For whom and in which situation

The first user is a developer who maintains their own infrastructure, uses a terminal and returns to Terraform after a
few weeks. They already have a lab cluster and want to isolate an application in a namespace. The Kubernetes provider
manages objects through the API of a reachable cluster. Creating the cluster is another task.

We chose a CLI with interactive questions and equivalent arguments. The terminal is already in the module's directory,
and the same command can be reused in scripts. A full-screen interface only comes in if tests show that people struggle
to navigate the results.

## 3. Proposed experience

Illustrative example for a new project, with Terraform installed and a local context the user has already checked.

```bash
terraplus new infra --provider hashicorp/kubernetes --version 3.6.0 --context kind-dev --write
cd infra
terraform init
terraplus search namespace
terraplus explain kubernetes_namespace_v1
terraplus add kubernetes_namespace_v1 --label app --name custor-dev
```

In an existing, initialized module, start at `search`. The search separates managed resources from data sources. To
create the namespace, pick the resource. To read one that already exists, use a data source, whose generation is left for
another version.

The assistant explains that `app` identifies the block inside the module and `custor-dev` is the name in the cluster. The
recipe asks for an explicit name as a product decision. The panel must distinguish that choice from a provider
requirement.

The preview of `main.tf` would have this content.

```hcl
resource "kubernetes_namespace_v1" "app" {
  metadata {
    name = "custor-dev"
  }
}
```

The user could write and review the file with these commands.

```bash
terraplus add kubernetes_namespace_v1 --label app --name custor-dev --write
terraform fmt -check
terraform validate
terraform plan
```

The user runs the plan on their own after checking the context. The file preview shows text. The plan shows the
infrastructure changes Terraform expects. The CLI never runs the plan or applies changes.

## 4. Contract of the first version

| Command | Expected behavior |
| --- | --- |
| `new` | Accept a new or empty destination. Show `terraform.tf`, `providers.tf` and `.gitignore`. Use the exact version given, the kubeconfig path and an explicit context. Ignore the local cache, state, `.tfplan` plans and local value files. Keep the lock file versionable. |
| `search` | Search by fragments of the type, ignoring case. Exact matches first, then prefix, then substring. Sort ties by name. Show kind, provider and version. |
| `explain` | Show types, nested blocks, whether fields are required, computed values and available descriptions. Say when a description is missing. Separate editorial text from schema content. |
| `add` | Generate only the namespace and ConfigMap recipes, without secrets. For the ConfigMap, allow picking a namespace declared in the module and generate the HCL reference. Show the complete new file before writing. |

The second usage test happens in the same directory.

```bash
terraplus add kubernetes_config_map_v1 --label config --name app-config --namespace-ref app --entry LOG_LEVEL=info
```

The output must contain `namespace = kubernetes_namespace_v1.app.metadata[0].name`. That expresses the dependency between
the resources. If the reference does not exist or uses multiple instances, stop with an explanation. Do not guess which
instance to use.

**Common rules**

- Without `--write`, do not change project files. In an interactive session, ask for missing data. Without an interactive
  terminal, list the missing arguments and exit without writing.
- A Terraform address already declared with equivalent content results in no change. If the content differs, show the
  conflict. Never overwrite the resource or duplicate it in another file.
- Refuse an occupied destination, symbolic links in the output path, invalid labels and paths outside the chosen
  directory. Use exclusive creation. If an operation fails, report which new files were created and do not delete
  anything automatically.
- Return 0 for success, 1 for execution failure, 2 for invalid parameters and 3 for conflicts. Send error messages to
  stderr.

### 4.1. File organization

The layout follows the [HashiCorp style guide](https://developer.hashicorp.com/terraform/language/style) and the
[Google Cloud guide](https://docs.cloud.google.com/docs/terraform/best-practices/general-style-structure). The names
guide whoever reads the project. Terraform interprets the files of one directory together. Subdirectories are separate
modules.

| File | Responsibility |
| --- | --- |
| `terraform.tf` | `terraform` block with `required_providers` and, if given, the CLI's `required_version` constraint |
| `providers.tf` | `provider` blocks, including the Kubernetes path and context |
| `main.tf` | Main resources and module calls |
| `variables.tf` and `outputs.tf` | Inputs and outputs in alphabetical order inside each file |
| `locals.tf` | Shared local values |
| `backend.tf` | Explicit state storage configuration, outside the MVP |
| `namespaces.tf`, `configmaps.tf`, `network.tf` | Groups of resources by purpose as the module grows |

Create only files with content. In the MVP, `new` generates the first two and `.gitignore`. The first addition to a module
without resources and without module calls uses `main.tf` if it is free. The others use the recipe's thematic file. In the
Custor example, the namespace goes to `main.tf` and the following ConfigMap to `configmaps.tf`. The table also guides
future recipes.

### 4.2. Preserving existing projects

1. Index declarations in every file of the module, without walking subdirectories. On invalid syntax or unsupported
   structures, block writing and point at the location of the problem.
2. Reuse the requirements found, including in `versions.tf` or `main.tf`. Never rename files, duplicate
   `required_providers`, create another default provider or change versions. If the necessary requirement is missing, show a
   suggestion for manual review.
3. Compare the resource address across the module before choosing the destination. Only a block that is identical after
   in-memory formatting counts as equivalent. When in doubt, report the conflict with file and line. If `network.tf`
   already declares `kubernetes_namespace_v1.app` with another namespace name, return code 3 even if `namespaces.tf` is
   free.
4. If the destination is occupied, show the snippet for manual incorporation or accept `--out name.tf` for a new file in
   the same directory. Refuse override files, hidden names and paths with directories. An alternative destination does not
   solve a duplicate address. Do not append text to existing files, even with `--write`.
5. Check the module's inventory and content again right before writing. Cancel if anything changed since the preview. Use
   exclusive creation, without following symbolic links. Do not offer a forced overwrite.
6. Format only the new content, in memory. Preserve state, lock, value files, comments and local changes, including
   without Git. Do not run formatting that writes to the directory.

## 5. Technical viability

**Language: Go.** Separate commands, module reading, HCL generation and writing into internal packages. The CLI and a
future MCP server must use the same conflict rules. Use HashiCorp's HCL libraries: `hcl/v2/hclsyntax` to read and
`hcl/v2/hclwrite` to generate. Treat literal values as data, including when they contain quotes or interpolation
sequences. Do not concatenate input into shell commands.

1. Read files at the module's current level and identify requirements and addresses. For generation, limit the first
   version to simple HCL modules with one default Kubernetes provider. On override files, JSON configuration or ambiguous
   aliases, explain the limitation and block writing.
2. Read the version selection in `.terraform.lock.hcl`. A version constraint does not necessarily identify the installed
   version. If the module is not initialized, explain how to run `terraform init` and stop. Never update dependencies
   automatically.
3. In a trusted directory, run `terraform providers schema -json`. This command may start installed plugins. Check the
   format, address and presence of the requested type. Do not confuse the resource schema's internal version with the
   package version.
4. Build the lookup index. The schema provides structure but may omit rules between fields, API requirements and
   operational consequences. A computed and optional field may accept configuration. A computed-only field must stay out of
   the input.
5. Combine the schema with two reviewed recipes, to be tested against `hashicorp/kubernetes 3.6.0` before publishing. Other
   versions can be looked up. Block generation without a tested combination of recipe and version.
6. Format and parse the proposed text again. Show destination and content. For writing, check conflicts again. The code
   must remain editable with plain Terraform.

Do not read the content of kubeconfig, state or value files to compose suggestions. Do not collect telemetry by default.
Leave out of this stage credential management, state migration, import, automatic updates, AI, cluster provisioning and
write support for AWS and Azure.

## 6. Deciding whether to continue

**First experiment.** Implement only lookup and namespace preview in a test module that is already initialized. Compare
with the editor, documentation and templates the person normally uses. Only invest in project creation and the second
recipe after observing this flow.

Invite six people: three beginners and three occasional users. Alternate the order of the tools and use different names to
reduce the effect of repetition. Ask them to create a namespace, explain the two names and tell a preview from a plan.
Repeat later with a ConfigMap to test reuse.

Record time to a validated configuration, external lookups, errors and comprehension. As a proposed criterion, continue if
at least four of the six people are faster, the median individual reduction reaches 25% and at least five explain the
result. These numbers are exploratory targets, not results. If switching context cancels the gain, test an editor
integration. If only the start saves time, publish a simple template.

### Technical acceptance criteria

- Test new and existing projects, duplication across files, missing schema, invalid name, nonexistent reference, version
  conflict and cancellation.
- Compare outputs with reviewed examples. In a temporary test directory, run `terraform init -backend=false`,
  `terraform fmt -check` and `terraform validate`. Do not touch real infrastructure.
- Check that the preview keeps files intact, including the lock, and that a second run does not duplicate blocks. Preserve
  comments and existing files byte for byte.
- Simulate a destination created by another process between preview and writing, a module with `versions.tf`, an address
  collision in another file and symbolic links. Check the bytes of earlier files and the absence of deletions in each
  scenario.
- In a separate test, manually check a plan on a disposable cluster. Local validation does not guarantee permission,
  connectivity or acceptance by the API.

## Technical references

[File organization](https://developer.hashicorp.com/terraform/language/files) ·
[Provider requirements](https://developer.hashicorp.com/terraform/language/providers/requirements) ·
[Kubernetes 3.6.0](https://registry.terraform.io/providers/hashicorp/kubernetes/3.6.0/docs) ·
[JSON schema](https://developer.hashicorp.com/terraform/cli/commands/providers/schema) ·
[Dependency lock](https://developer.hashicorp.com/terraform/language/files/dependency-lock) ·
[Validation](https://developer.hashicorp.com/terraform/cli/commands/validate) ·
[Workflow](https://developer.hashicorp.com/terraform/intro/core-workflow)
