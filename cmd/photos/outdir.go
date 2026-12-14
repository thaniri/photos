package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// checkOutDir refuses output directories that build must never clean: the
// filesystem root, $HOME, anything that is or contains the working directory,
// the albums dir, the config file's dir or the photo source, and anything
// inside the photo source. Paths are compared absolute and symlink-resolved.
func checkOutDir(outDir, cfgPath, albumsDir, source string) error {
	out, err := resolve(outDir)
	if err != nil {
		return err
	}
	refuse := func(what string) error {
		return fmt.Errorf("refusing to use %s as the output directory: it is %s", outDir, what)
	}
	if out == filepath.Dir(out) {
		return refuse("the filesystem root")
	}
	if home, err := os.UserHomeDir(); err == nil {
		if h, err := resolve(home); err == nil && h == out {
			return refuse("your home directory")
		}
	}
	protected := []struct{ what, path string }{
		{"or contains the working directory", "."},
		{"or contains the albums directory", albumsDir},
		{"or contains the config file's directory", filepath.Dir(cfgPath)},
		{"or contains the photo source", source},
	}
	for _, p := range protected {
		rp, err := resolve(p.path)
		if err != nil {
			return err
		}
		if within(rp, out) {
			return refuse(p.what)
		}
	}
	if src, err := resolve(source); err == nil && within(out, src) {
		return refuse("inside the photo source")
	}
	return nil
}

// within reports whether path equals dir or lies below it.
func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// resolve returns p as an absolute path with symlinks resolved. Missing
// trailing components are kept as they are, below their resolved parent.
func resolve(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err == nil {
		return real, nil
	}
	if !os.IsNotExist(err) {
		return "", err
	}
	parent := filepath.Dir(abs)
	if parent == abs {
		return abs, nil
	}
	rp, err := resolve(parent)
	if err != nil {
		return "", err
	}
	return filepath.Join(rp, filepath.Base(abs)), nil
}
