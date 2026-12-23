package write_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/marques-technologies/terraplus/internal/testutil"
	"github.com/marques-technologies/terraplus/internal/write"
)

func TestCreateReportsPartialWork(t *testing.T) {
	dir := testutil.Dir(t)
	path := func(name string) string { return filepath.Join(dir, name) }
	if err := os.WriteFile(path("b.tf"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := write.Create(dir, []write.File{{Name: "a.tf", Content: []byte("a")}, {Name: "b.tf", Content: []byte("new")}, {Name: "c.tf"}})
	if exit.Code(err) != exit.Conflict || !strings.Contains(err.Error(), "not removed: a.tf") {
		t.Errorf("err = %v", err)
	}
	a, _ := os.ReadFile(path("a.tf"))
	b, _ := os.ReadFile(path("b.tf"))
	if string(a) != "a" || string(b) != "old" {
		t.Errorf("a.tf = %q, b.tf = %q", a, b)
	}
	if _, err := os.Stat(path("c.tf")); err == nil {
		t.Error("c.tf was created after the failure")
	}
}

func TestCreateDoesNotFollowLinks(t *testing.T) {
	dir, target := testutil.Dir(t), filepath.Join(testutil.Dir(t), "target")
	if err := os.Symlink(target, filepath.Join(dir, "main.tf")); err != nil {
		t.Skip(err)
	}
	if err := write.Create(dir, []write.File{{Name: "main.tf"}}); exit.Code(err) != exit.Conflict {
		t.Errorf("err = %v", err)
	}
	if _, err := os.Lstat(target); err == nil {
		t.Error("the link was followed")
	}
}
