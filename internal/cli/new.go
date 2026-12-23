package cli

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/marques-technologies/terraplus/internal/build"
	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/marques-technologies/terraplus/internal/scaffold"
	"github.com/marques-technologies/terraplus/internal/wizard"
	"github.com/spf13/cobra"
)

func (a *app) new() *cobra.Command {
	var providers []string
	var version, kubeconfig, kubeContext string
	var create bool
	cmd := &cobra.Command{
		Use:   "new DIRECTORY",
		Short: "Create a module: guided in a terminal, or from arguments",
		Long: `In a terminal, terraplus new DIRECTORY guides you: choose providers from the Terraform
Registry, their versions and the resources, and fill in their fields. It writes the
files after you confirm.

With --provider SOURCE@VERSION it asks nothing, previews the provider files, and
creates them with --write.`,
		Example: `  terraplus new infra
  terraplus new infra --provider hashicorp/aws@6.75.0 --provider hashicorp/random@3.9.1 --write
  terraplus new infra --provider hashicorp/kubernetes@3.6.0 --context kind-dev --write`,
		Args: exactArgs("DIRECTORY"),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := args[0]
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(a.dir, dir)
			}
			if err := scaffold.CheckDestination(dir); err != nil {
				return err
			}
			list, missing, err := parseProviders(cmd, providers, version, kubeconfig, kubeContext)
			if err != nil {
				return err
			}
			if len(missing) > 0 {
				if a.ui == nil {
					return exit.Usagef("missing arguments: %s", strings.Join(missing, ", "))
				}
				if create {
					return exit.Usagef("--write needs every argument. Missing: %s. Without --write, terraplus asks for them and confirms at the end", strings.Join(missing, ", "))
				}
				w := a.wizard
				w.UI, w.Out, w.Schema = a.ui, a.out, a.run
				return w.Run(cmd.Context(), dir, list)
			}

			files, err := scaffold.Files(list)
			if err != nil {
				return err
			}
			for _, f := range files {
				fmt.Fprintf(a.out, "--- %s\n\n%s\n", filepath.Join(dir, f.Name), f.Content)
			}
			for _, p := range list {
				if len(p.Settings) == 0 {
					fmt.Fprintf(a.out, "Provider %q has no settings yet. See https://registry.terraform.io/providers/%s/%s/docs\n", p.Name(), p.Source, p.Version)
				}
			}
			if !create {
				fmt.Fprintln(a.out, "Nothing was written. Add --write to create these files.")
				return nil
			}
			if err := scaffold.Write(dir, files); err != nil {
				return err
			}
			fmt.Fprintf(a.out, "Created %d files in %s. Next: run terraform init there.\n", len(files), dir)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringArrayVar(&providers, "provider", nil, "SOURCE@VERSION, such as hashicorp/aws@6.75.0; can be repeated")
	f.StringVar(&version, "version", "", "exact version, when there is one --provider without @VERSION")
	f.StringVar(&kubeconfig, "kubeconfig", "~/.kube/config", "Kubernetes: kubeconfig path; the file is not read")
	f.StringVar(&kubeContext, "context", "", "Kubernetes: kubeconfig context")
	f.BoolVar(&create, "write", false, "create the files")
	return cmd
}

// parseProviders reads the flags and lists the arguments still missing.
func parseProviders(cmd *cobra.Command, providers []string, version, kubeconfig, kubeContext string) ([]scaffold.Provider, []string, error) {
	changed := cmd.Flags().Changed
	var list []scaffold.Provider
	var sources []string
	for _, s := range providers {
		p, err := scaffold.ParseProvider(s)
		if err != nil {
			return nil, nil, err
		}
		list = append(list, p)
		sources = append(sources, p.Source)
	}
	if err := scaffold.CheckProviders(sources); err != nil {
		return nil, nil, err
	}
	if changed("version") {
		if len(list) != 1 || list[0].Version != "" {
			return nil, nil, exit.Usagef("--version goes with one --provider without a version. Otherwise use --provider SOURCE@VERSION")
		}
		if err := scaffold.CheckVersion(version); err != nil {
			return nil, nil, err
		}
		list[0].Version = version
	}
	if len(list) == 0 {
		return nil, []string{"--provider SOURCE@VERSION"}, nil
	}
	var missing []string
	kubernetes := false
	for i := range list {
		p := &list[i]
		if p.Version == "" {
			missing = append(missing, "a version for "+p.Source)
		}
		if !strings.EqualFold(p.Source, scaffold.Kubernetes) {
			continue
		}
		kubernetes = true
		if !changed("context") {
			missing = append(missing, "--context")
			continue
		}
		if err := wizard.CheckText("context")(kubeContext); err != nil {
			return nil, nil, err
		}
		if err := wizard.CheckText("kubeconfig path")(kubeconfig); err != nil {
			return nil, nil, err
		}
		p.Settings = []build.Setting{{Path: "config_path", Value: kubeconfig}, {Path: "config_context", Value: kubeContext}}
	}
	if !kubernetes && (changed("context") || changed("kubeconfig")) {
		return nil, nil, exit.Usagef("--context and --kubeconfig only apply to %s", scaffold.Kubernetes)
	}
	return list, missing, nil
}
