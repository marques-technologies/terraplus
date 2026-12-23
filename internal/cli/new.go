package cli

import (
	"fmt"
	"path/filepath"

	"github.com/marques-technologies/terraplus/internal/recipe"
	"github.com/marques-technologies/terraplus/internal/scaffold"
	"github.com/spf13/cobra"
)

func (a *app) new() *cobra.Command {
	var o scaffold.Options
	var write bool
	cmd := &cobra.Command{
		Use:   "new DIRECTORY",
		Short: "Preview the first files of a module, or create them with --write",
		Example: `  terraplus new infra --version 3.6.0 --context kind-dev
  terraplus new infra --version 3.6.0 --context kind-dev --write`,
		Args: exactArgs("DIRECTORY"),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := args[0]
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(a.dir, dir)
			}
			if err := scaffold.CheckDestination(dir); err != nil {
				return err
			}
			if _, err := a.ask(cmd,
				field{"version", "Exact version of the Kubernetes provider (tested: " + recipe.TestedVersions() + ")", &o.Version, scaffold.CheckVersion},
				field{"context", "Kubeconfig context (see kubectl config get-contexts)", &o.Context, scaffold.CheckContext},
			); err != nil {
				return err
			}
			if err := o.Validate(); err != nil {
				return err
			}

			for _, f := range o.Files() {
				fmt.Fprintf(a.out, "--- %s\n\n%s\n", filepath.Join(dir, f.Name), f.Content)
			}
			if !recipe.Tested(o.Version) {
				fmt.Fprintf(a.out, "Note: terraplus add only generates for version %s. search and explain work with any version.\n\n", recipe.TestedVersions())
			}
			if !write {
				fmt.Fprintln(a.out, "Nothing was written. Add --write to create these files.")
				return nil
			}
			if err := o.Write(dir); err != nil {
				return err
			}
			fmt.Fprintf(a.out, "Created 3 files in %s. Next: run terraform init there.\n", dir)
			return nil
		},
	}
	cmd.Flags().StringVar(&o.Provider, "provider", scaffold.KubernetesProvider, "provider source")
	cmd.Flags().StringVar(&o.Version, "version", "", "exact provider version")
	cmd.Flags().StringVar(&o.Kubeconfig, "kubeconfig", "~/.kube/config", "kubeconfig path; the file is not read")
	cmd.Flags().StringVar(&o.Context, "context", "", "kubeconfig context")
	cmd.Flags().BoolVar(&write, "write", false, "create the files")
	return cmd
}
