package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewAlbumCleansFolder(t *testing.T) {
	cfgPath, albumsDir, _, _ := buildFixture(t)
	if err := os.Remove(filepath.Join(albumsDir, "trip-2026-10-02.toml")); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := newAlbum(cfgPath, albumsDir, "Trip 2026-10-02/", &out); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(albumsDir, "trip-2026-10-02.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b), "folder = \"Trip 2026-10-02\"\n") {
		t.Errorf("file starts %q, want a clean folder value", string(b))
	}
}

func TestNewAlbumRejectsEscapingFolders(t *testing.T) {
	cfgPath, albumsDir, _, _ := buildFixture(t)
	for _, arg := range []string{"/etc", "../x", "a/../../x", "Trip 2026-10-02/.."} {
		err := newAlbum(cfgPath, albumsDir, arg, &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), arg) {
			t.Errorf("newAlbum(%q) err = %v, want an error naming the argument", arg, err)
		}
	}
}

func TestNewAlbumReusesRenamedFile(t *testing.T) {
	cfgPath, albumsDir, _, sources := buildFixture(t)
	renamed := filepath.Join(albumsDir, "trip.toml")
	if err := os.Rename(filepath.Join(albumsDir, "trip-2026-10-02.toml"), renamed); err != nil {
		t.Fatal(err)
	}
	// A new export appears in the folder.
	extra := filepath.Join(filepath.Dir(sources[0]), "D.jpg")
	if err := os.WriteFile(extra, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := newAlbum(cfgPath, albumsDir, "Trip 2026-10-02/", &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(albumsDir, "trip-2026-10-02.toml")); !os.IsNotExist(err) {
		t.Errorf("a second album file was created (stat err = %v)", err)
	}
	if !strings.Contains(out.String(), "trip.toml: 4 photos added") {
		t.Errorf("output = %q, want it to name trip.toml with 4 photos added", out.String())
	}
	if !strings.Contains(out.String(), "run photos build to update the pages and sitemap.xml") {
		t.Errorf("output = %q, want a reminder to build", out.String())
	}
	b, err := os.ReadFile(renamed)
	if err != nil || !strings.Contains(string(b), `[photos."D.jpg"]`) {
		t.Errorf("renamed file not updated: %v\n%s", err, b)
	}
}
