package wizard_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/terra-plus/terraplus/internal/exit"
	"github.com/terra-plus/terraplus/internal/registry"
	"github.com/terra-plus/terraplus/internal/testutil"
	"github.com/terra-plus/terraplus/internal/ui/uitest"
	"github.com/terra-plus/terraplus/internal/wizard"
)

type fakeRegistry struct{ err error }

func (f fakeRegistry) Providers(context.Context) ([]registry.Provider, error) {
	if f.err != nil {
		return nil, f.err
	}
	return []registry.Provider{{Source: "hashicorp/aws"}, {Source: "hashicorp/kubernetes"}, {Source: "cloudflare/cloudflare"}}, nil
}

func (f fakeRegistry) Versions(_ context.Context, source string) ([]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	return map[string][]string{
		"hashicorp/aws":         {"6.75.0", "6.74.0"},
		"hashicorp/kubernetes":  {"3.6.0", "3.5.0"},
		"cloudflare/cloudflare": {"5.30.0"},
	}[source], nil
}

// setup returns a wizard with a fake Terraform that locks the given providers.
func setup(script uitest.Script, lock string) (*wizard.New, *bytes.Buffer) {
	out := &bytes.Buffer{}
	return &wizard.New{
		UI: &uitest.UI{Script: script, Log: out}, Out: out, Registry: fakeRegistry{},
		Available: func() error { return nil },
		Install: func(_ context.Context, dir string) error {
			return errors.Join(
				os.WriteFile(filepath.Join(dir, ".terraform.lock.hcl"), []byte(lock), 0o600),
				os.MkdirAll(filepath.Join(dir, ".terraform", "providers"), 0o700))
		},
		Validate: func(context.Context, string) error { return nil },
		Schema:   testutil.Runner,
	}, out
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Error(err)
	}
	return string(b)
}

func onlyEntry(t *testing.T, parent, want string) {
	t.Helper()
	entries, _ := os.ReadDir(parent)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if strings.Join(names, ",") != want {
		t.Errorf("%s contains %v, want %q", parent, names, want)
	}
}

func TestNewKubernetes(t *testing.T) {
	w, out := setup(uitest.Script{
		"Select your providers":               "hashicorp/kubernetes",
		"Version of":                          "3.6.0",
		"provider kubernetes: config_path":    "~/.kube/config",
		"provider kubernetes: config_context": "kind-dev",
		"Select resources":                    "kubernetes_config_map_v1,kubernetes_deployment_v1,kubernetes_namespace_v1,kubernetes_service_v1",
		"kubernetes_namespace_v1: Block":      "app", "kubernetes_namespace_v1: Name in": "custor-dev",
		"kubernetes_config_map_v1: Block": "config", "kubernetes_config_map_v1: Name in": "app-config",
		"kubernetes_deployment_v1: Block": "api", "kubernetes_deployment_v1: Name in": "custor-api",
		"kubernetes_deployment_v1: Container image": "custor/api:1.0.0", "kubernetes_deployment_v1: Container port": "8080",
		"kubernetes_service_v1: Block": "api", "kubernetes_service_v1: Name in": "custor-api",
	}, testutil.Lock("3.6.0"))
	parent := testutil.Dir(t)
	dir := filepath.Join(parent, "infra")
	if err := w.Run(context.Background(), dir, nil); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	onlyEntry(t, parent, "infra")
	if got := read(t, dir, "providers.tf"); got != strings.Replace(testutil.Provider, "config_path    = \"~/.kube/config\"\n  config_context = \"kind-dev\"", "config_context = \"kind-dev\"\n  config_path    = \"~/.kube/config\"", 1) {
		t.Errorf("providers.tf:\n%s", got)
	}
	if got := read(t, dir, "deployments.tf"); !strings.Contains(got, "kubernetes_namespace_v1.app.") || !strings.Contains(got, "kubernetes_config_map_v1.config.") {
		t.Errorf("the resources are not linked:\n%s", got)
	}
	read(t, dir, "services.tf")
	if read(t, dir, ".terraform.lock.hcl") != testutil.Lock("3.6.0") {
		t.Error("the lock file was not kept")
	}
	if _, err := os.Stat(filepath.Join(dir, ".terraform", "providers")); err != nil {
		t.Error("the installed providers were not kept")
	}
	for _, want := range []string{"✓ Terraform validation passed", "+ deployments.tf", "terraform plan"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output has no %q", want)
		}
	}
}

func TestNewManyProvidersAndSecrets(t *testing.T) {
	w, out := setup(uitest.Script{
		"Select your providers":                         "hashicorp/aws,cloudflare/cloudflare",
		"provider aws: region":                          "sa-east-1",
		"Select resources":                              "aws_db_instance,cloudflare_dns_record",
		"Configure optional fields of aws_db_instance?": "yes",
		"Optional fields of aws_db_instance":            "password",
		"aws_db_instance: Block label":                  "db",
		"aws_db_instance: instance_class":               "db.t4g.micro",
		"cloudflare_dns_record: Block label":            "www",
		"cloudflare_dns_record: name":                   "www.example.com",
		"cloudflare_dns_record: ttl":                    "1",
		"cloudflare_dns_record: type":                   "A",
		"cloudflare_dns_record: zone_id":                "abc",
	}, testutil.Cloud[".terraform.lock.hcl"])
	dir := filepath.Join(testutil.Dir(t), "infra")
	if err := w.Run(context.Background(), dir, nil); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := read(t, dir, "providers.tf"); !strings.Contains(got, `region = "sa-east-1"`) || !strings.Contains(got, `provider "cloudflare"`) {
		t.Errorf("providers.tf:\n%s", got)
	}
	if got := read(t, dir, "db_instance.tf"); !strings.Contains(got, "= var.db_password") {
		t.Errorf("db_instance.tf:\n%s", got)
	}
	if got := read(t, dir, "variables.tf"); !strings.Contains(got, `variable "db_password"`) || !strings.Contains(got, "sensitive = true") {
		t.Errorf("variables.tf:\n%s", got)
	}
	read(t, dir, "dns_record.tf")
}

func TestNewSaysWhatItFilledWithNull(t *testing.T) {
	w, out := setup(uitest.Script{
		"Select your providers":                            "hashicorp/aws",
		"provider aws: region":                             "sa-east-1",
		"Select resources":                                 "aws_security_group",
		"Configure optional fields of aws_security_group?": "yes",
		"Optional fields of aws_security_group":            "ingress",
		"aws_security_group: Block label":                  "web",
		"aws_security_group: ingress":                      `[{from_port=443, to_port=443, protocol="tcp", cidr_blocks=["10.0.0.0/16"]}]`,
	}, testutil.Cloud[".terraform.lock.hcl"])
	dir := filepath.Join(testutil.Dir(t), "infra")
	if err := w.Run(context.Background(), dir, nil); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	read(t, dir, "security_group.tf")
	if !strings.Contains(out.String(), "aws_security_group.web: Filled with null") || !strings.Contains(out.String(), "ingress.self.") {
		t.Errorf("output:\n%s", out)
	}
}

func TestNewWritesNothingWhenRefusedOrInvalid(t *testing.T) {
	kubernetes := uitest.Script{"Select your providers": "hashicorp/kubernetes"}
	for name, change := range map[string]func(*wizard.New){
		"refused": func(w *wizard.New) {
			w.UI.(*uitest.UI).Script = uitest.Script{"Select your providers": "hashicorp/kubernetes", "Create 3 files": "no"}
		},
		"invalid": func(w *wizard.New) {
			w.Validate = func(context.Context, string) error { return exit.Failuref("bad field") }
		},
		"install fails": func(w *wizard.New) {
			w.Install = func(context.Context, string) error { return exit.Failuref("no network") }
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, out := setup(kubernetes, testutil.Lock("3.6.0"))
			change(w)
			parent := testutil.Dir(t)
			err := w.Run(context.Background(), filepath.Join(parent, "infra"), nil)
			if (err != nil) != (name == "install fails") {
				t.Errorf("err = %v\n%s", err, out)
			}
			onlyEntry(t, parent, "")
		})
	}
}

func TestNewWithoutRegistryOrTerraform(t *testing.T) {
	w, out := setup(uitest.Script{
		"Other provider":                           "hashicorp/kubernetes",
		"hashicorp/kubernetes: Exact":              "3.6.0",
		"hashicorp/kubernetes: Kubeconfig context": "kind-dev",
	}, "")
	w.Registry = fakeRegistry{exit.Failuref("offline")}
	w.Available = func() error { return exit.Failuref("terraform not found") }
	dir := filepath.Join(testutil.Dir(t), "infra")
	if err := w.Run(context.Background(), dir, nil); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := read(t, dir, "providers.tf"); got != testutil.Provider {
		t.Errorf("providers.tf:\n%s", got)
	}
	if !strings.Contains(out.String(), "terraform init") {
		t.Error("the output does not mention terraform init")
	}
}
