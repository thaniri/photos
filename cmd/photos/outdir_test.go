package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckOutDirRules(t *testing.T) {
	root := t.TempDir()
	cfgDir := filepath.Join(root, "repo")
	albums := filepath.Join(root, "albums")
	source := filepath.Join(root, "Lightroom")
	for _, d := range []string{cfgDir, albums, source} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(albums, link); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(cfgDir, "site.toml")
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct{ out, why string }{
		{"/", "filesystem root"},
		{os.Getenv("HOME"), "home directory"},
		{".", "working directory"},
		{filepath.Dir(cwd), "working directory"},
		{albums, "albums directory"},
		{link, "albums directory"}, // symlink resolved
		{cfgDir, "config file"},
		{source, "photo source"},
		{filepath.Join(source, "Trip"), "inside the photo source"},
		{filepath.Join(source, "new", "public"), "inside the photo source"},
	} {
		err := checkOutDir(tc.out, cfg, albums, source)
		if err == nil || !strings.Contains(err.Error(), "refusing") || !strings.Contains(err.Error(), tc.why) {
			t.Errorf("checkOutDir(%s) = %v, want refusal: %s", tc.out, err, tc.why)
		}
	}
	for _, ok := range []string{filepath.Join(cfgDir, "public"), filepath.Join(root, "out", "deep")} {
		if err := checkOutDir(ok, cfg, albums, source); err != nil {
			t.Errorf("checkOutDir(%s) = %v, want nil", ok, err)
		}
	}
}
