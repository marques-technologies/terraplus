// Package testutil builds temporary modules for tests, backed by slices of the real
// schemas of hashicorp/kubernetes 3.6.0, hashicorp/aws 6.75.0 and
// cloudflare/cloudflare 5.30.0.
package testutil

import (
	"context"
	_ "embed"
	"os"
	"path/filepath"
	"testing"

	"github.com/marques-technologies/terraplus/internal/schema"
)

//go:embed testdata/schemas.json
var schemas []byte

const Terraform = `terraform {
  required_providers {
    kubernetes = {
      source  = "hashicorp/kubernetes"
      version = "3.6.0"
    }
  }
}
`

const Provider = `provider "kubernetes" {
  config_path    = "~/.kube/config"
  config_context = "kind-dev"
}
`

// Files maps file names to contents.
type Files map[string]string

// Dir is a temporary directory without symbolic links in its path, as terraplus
// requires for writing. On macOS, t.TempDir goes through one.
func Dir(t testing.TB) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// Module writes an initialized module plus the given files and returns its
// directory. An empty content removes a default file.
func Module(t testing.TB, files Files) string {
	t.Helper()
	all := Files{
		"terraform.tf":        Terraform,
		"providers.tf":        Provider,
		".terraform.lock.hcl": Lock("3.6.0"),
	}
	for name, content := range files {
		all[name] = content
	}
	dir := Dir(t)
	for name, content := range all {
		if content == "" {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// Lock returns a lock file that selects a version of the Kubernetes provider.
func Lock(version string) string {
	return "provider \"registry.terraform.io/hashicorp/kubernetes\" {\n  version = \"" + version + "\"\n}\n"
}

// Cloud is a module with AWS and Cloudflare, and an existing VPC and variable.
var Cloud = Files{
	"terraform.tf": `terraform {
  required_providers {
    aws = {
      source = "hashicorp/aws"
    }
    cloudflare = {
      source = "cloudflare/cloudflare"
    }
  }
}
`,
	"providers.tf": "provider \"aws\" {}\n",
	"network.tf": `resource "aws_vpc" "main" {
  cidr_block = "10.0.0.0/16"
}

variable "db_password" {
  sensitive = true
}
`,
	".terraform.lock.hcl": `provider "registry.terraform.io/hashicorp/aws" {
  version = "6.75.0"
}
provider "registry.terraform.io/cloudflare/cloudflare" {
  version = "5.30.0"
}
`,
}

// Runner returns the recorded schema instead of running Terraform.
func Runner(context.Context, string, *schema.Lock) ([]byte, error) {
	return schemas, nil
}

// Snapshot returns every file under dir with its content.
func Snapshot(t testing.TB, dir string) Files {
	t.Helper()
	out := Files{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		b, err := os.ReadFile(path)
		out[path] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
