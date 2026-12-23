package schema

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// fixture is a module with an installed plugin and a Terraform executable, both fake.
type fixture struct {
	dir, plugin, bin, cache string
	lock                    *Lock
	asked                   int
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	t.Setenv("TF_DATA_DIR", "")
	dir := t.TempDir()
	f := &fixture{dir: dir, cache: filepath.Join(t.TempDir(), "schemas"), bin: filepath.Join(t.TempDir(), "terraform"),
		plugin: filepath.Join(dir, ".terraform/providers/registry.terraform.io/hashicorp/random/3.9.1", runtime.GOOS+"_"+runtime.GOARCH, "plugin")}
	f.lock = &Lock{Providers: []Locked{{"registry.terraform.io/hashicorp/random", "3.9.1"}}, raw: []byte("lock")}
	put(t, f.plugin, "plugin")
	put(t, f.bin, "terraform")
	return f
}

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(content), 0o600)); err != nil {
		t.Fatal(err)
	}
}

// load reads the schema through the cache and checks how often Terraform was asked.
func (f *fixture) load(t *testing.T, asked int) {
	t.Helper()
	run := func(context.Context, string, *Lock) ([]byte, error) {
		f.asked++
		return []byte("schema"), nil
	}
	got, err := stored(run, f.cache, func() (string, error) { return f.bin, nil })(t.Context(), f.dir, f.lock)
	if err != nil || string(got) != "schema" || f.asked != asked {
		t.Errorf("got %q, %v; Terraform asked %d times, want %d", got, err, f.asked, asked)
	}
}

func (f *fixture) files(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(f.cache, "*"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestStoredAsksOnce(t *testing.T) {
	f := newFixture(t)
	f.load(t, 1)
	f.load(t, 1)
	files := f.files(t)
	if len(files) != 1 {
		t.Fatalf("files = %v", files)
	}
	for path, mode := range map[string]os.FileMode{files[0]: 0o600, f.cache: 0o700} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != mode {
			t.Errorf("%s: %v, %v", path, info.Mode(), err)
		}
	}
}

func TestStoredAsksAgainAfterAChange(t *testing.T) {
	f := newFixture(t)
	f.load(t, 1)
	f.lock.raw = []byte("other lock")
	f.load(t, 2)
	put(t, f.plugin, "rebuilt plugin")
	f.load(t, 3)
	if err := os.Chtimes(f.bin, time.Time{}, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	f.load(t, 4)
	f.load(t, 4)
	// Without the plugins nothing is answered from the cache.
	if err := os.RemoveAll(filepath.Join(f.dir, ".terraform")); err != nil {
		t.Fatal(err)
	}
	f.load(t, 5)
	f.load(t, 6)
}

func TestStoredSurvivesABadCache(t *testing.T) {
	f := newFixture(t)
	f.load(t, 1)
	file := f.files(t)[0]
	whole, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for i, damaged := range []string{"", "not gzip", string(whole[:len(whole)-4])} {
		put(t, file, damaged)
		f.load(t, 2+i)
		f.load(t, 2+i) // and it was repaired
	}

	blocked := newFixture(t)
	put(t, blocked.cache, "a file where the directory goes")
	blocked.load(t, 1)
	blocked.load(t, 2)
}

func TestStoredKeepsNoFailure(t *testing.T) {
	f := newFixture(t)
	failing := func(context.Context, string, *Lock) ([]byte, error) { return nil, errors.New("boom") }
	if _, err := stored(failing, f.cache, func() (string, error) { return f.bin, nil })(t.Context(), f.dir, f.lock); err == nil {
		t.Error("no error")
	}
	if files := f.files(t); len(files) != 0 {
		t.Errorf("files = %v", files)
	}
}

func TestStoredCanBeTurnedOff(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv(NoCacheVar, "1")
	f := newFixture(t)
	run := func(context.Context, string, *Lock) ([]byte, error) { return []byte("schema"), nil }
	if _, err := Stored(run)(t.Context(), f.dir, f.lock); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(home); len(entries) != 0 {
		t.Errorf("something was written: %v", entries)
	}
}
