package schema

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/terra-plus/terraplus/internal/terraform"
	"github.com/terra-plus/terraplus/internal/write"
)

// NoCacheVar turns the schema cache off when it has any value.
const NoCacheVar = "TERRAPLUS_NO_CACHE"

// Stored keeps the output of run on disk, so the next command does not ask Terraform
// again. It is in the user's cache directory and never in the module. A missing,
// damaged or read-only cache only means asking run.
func Stored(run Runner) Runner {
	root, err := os.UserCacheDir()
	if err != nil || os.Getenv(NoCacheVar) != "" {
		return run
	}
	return stored(run, filepath.Join(root, "terraplus", "schemas"), terraform.Find)
}

func stored(run Runner, root string, find func() (string, error)) Runner {
	return func(ctx context.Context, dir string, lock *Lock) ([]byte, error) {
		key, ok := cacheKey(dir, lock, find)
		if !ok {
			return run(ctx, dir, lock) // it says what is missing
		}
		name := key + ".json.gz"
		if raw, err := unpack(filepath.Join(root, name)); err == nil {
			return raw, nil
		}
		raw, err := run(ctx, dir, lock)
		if err != nil {
			return nil, err
		}
		// The schema may have changed while Terraform read it.
		if after, ok := cacheKey(dir, lock, find); ok && after == key {
			var b bytes.Buffer
			z, _ := gzip.NewWriterLevel(&b, gzip.BestSpeed)
			_, _ = z.Write(raw) // a buffer does not fail
			if z.Close() == nil {
				_ = write.Replace(root, name, b.Bytes()) // without the cache, only slower
			}
		}
		return raw, nil
	}
}

func unpack(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(z) // fails on a truncated or changed file
}

// cacheKey identifies everything the schema comes from: the lock, the plugins installed
// for it and the Terraform executable. It fails when any of them is missing.
func cacheKey(dir string, lock *Lock, find func() (string, error)) (string, bool) {
	plugins, err := pluginDir(dir)
	if err != nil {
		return "", false
	}
	h := sha256.New()
	fmt.Fprintf(h, "v1 %d\n%s", len(lock.raw), lock.raw)
	file := func(path string) bool {
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			return false
		}
		info, err := os.Stat(real)
		if err != nil {
			return false
		}
		fmt.Fprintf(h, "%q %d %d\n", real, info.Size(), info.ModTime().UnixNano())
		return true
	}
	bin, err := find()
	if err != nil || !file(bin) {
		return "", false
	}
	for _, p := range lock.Providers {
		installed := filepath.Join(plugins, filepath.FromSlash(p.Source), p.Version, runtime.GOOS+"_"+runtime.GOARCH)
		entries, err := os.ReadDir(installed)
		if err != nil || len(entries) == 0 {
			return "", false
		}
		for _, e := range entries {
			if !file(filepath.Join(installed, e.Name())) {
				return "", false
			}
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), true
}
