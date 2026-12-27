package publish

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
)

type Dir struct {
	root string
}

func NewDir(root string) (Dir, error) {
	info, err := os.Stat(root)
	if err != nil {
		return Dir{}, fmt.Errorf("publish dir: %w", err)
	}
	if !info.IsDir() {
		return Dir{}, fmt.Errorf("publish dir %s is not a directory", root)
	}
	return Dir{root: root}, nil
}

func (d Dir) Publish(files map[string][]byte) error {
	names := slices.Sorted(maps.Keys(files))
	for _, name := range names {
		if !validName(name) {
			return fmt.Errorf("refusing to publish %q: names must be plain file names", name)
		}
	}
	var errs []error
	for _, name := range names {
		if err := d.write(name, files[name]); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (d Dir) write(name string, data []byte) error {
	if current, err := os.ReadFile(filepath.Join(d.root, name)); err == nil && bytes.Equal(current, data) {
		return nil
	}
	tmp, err := os.CreateTemp(d.root, "."+name+".*")
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(d.root, name)); err != nil {
		return fmt.Errorf("replace %s: %w", name, err)
	}
	committed = true
	return nil
}

func validName(name string) bool {
	return name != "" && name != "." && name != ".." && name[0] != '.' && filepath.Base(name) == name && !filepath.IsAbs(name)
}
