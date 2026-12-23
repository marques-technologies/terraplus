// Package write creates new files. It never overwrites, follows links or deletes.
package write

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/marques-technologies/terraplus/internal/exit"
)

// File is a file to create.
type File struct {
	Name    string // without directories
	Content []byte
}

// CheckPath refuses a directory path that goes through a symbolic link, looking
// only at the components the user typed. Missing components are fine.
func CheckPath(dir string) error {
	for p := filepath.Clean(dir); ; {
		info, err := os.Lstat(p)
		if err == nil && info.Mode()&fs.ModeSymlink != 0 {
			hint := ""
			if real, err := filepath.EvalSymlinks(p); err == nil {
				hint = "\nIf that is the place you want, use its real path: " + real
			}
			return exit.Usagef("%s is a symbolic link, and terraplus does not write through links.%s", p, hint)
		}
		parent := filepath.Dir(p)
		if parent == p {
			return nil
		}
		p = parent
	}
}

// Create creates the files in dir, in order, each one only if the name is free. On
// failure it says which files were created and leaves them in place.
func Create(dir string, files []File) error {
	if err := CheckPath(dir); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return exit.Failuref("could not open %s: %v", dir, err)
	}
	defer root.Close()

	var created []string
	for _, f := range files {
		made, err := create(root, f)
		if made {
			created = append(created, f.Name)
		}
		if err == nil {
			continue
		}
		note := "No file was created."
		if len(created) > 0 {
			note = "Created before the failure and not removed: " + strings.Join(created, ", ") + ". Review them before trying again."
		}
		if errors.Is(err, fs.ErrExist) {
			return exit.Conflictf("%s already exists and was not changed. %s", f.Name, note)
		}
		return exit.Failuref("could not write %s: %v\n%s", f.Name, err, note)
	}
	return nil
}

func create(root *os.Root, f File) (made bool, err error) {
	// O_EXCL also refuses a symbolic link with this name, even a broken one.
	h, err := root.OpenFile(f.Name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return false, err
	}
	_, err = h.Write(f.Content)
	return true, errors.Join(err, h.Sync(), h.Close())
}
