package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func write(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "site.toml")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadExpandsHome(t *testing.T) {
	s, err := Load(write(t, `source = "~/x"`))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(os.Getenv("HOME"), "x"); s.Source != want {
		t.Errorf("Source = %q, want %q", s.Source, want)
	}
}

func TestLoadReadsCameraMap(t *testing.T) {
	s, err := Load(write(t, "source = \"/x\"\n[cameras]\n\"SONY ILCE-7M3\" = \"Sony α7 III\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Cameras["SONY ILCE-7M3"]; got != "Sony α7 III" {
		t.Errorf("camera = %q", got)
	}
}

func TestLoadReadsFooter(t *testing.T) {
	s, err := Load(write(t, "source = \"/x\"\nauthor = \"Jane Doe\"\n\n[[links]]\nlabel = \"Mastodon\"\nurl = \"https://example.social/@jane\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := []Link{{Label: "Mastodon", URL: "https://example.social/@jane"}}
	if s.Author != "Jane Doe" || !reflect.DeepEqual(s.Links, want) {
		t.Errorf("Author = %q, Links = %+v", s.Author, s.Links)
	}
}

func TestLoadResolvesRootDir(t *testing.T) {
	p := write(t, "source = \"/x\"\nroot_dir = \"root\"\n")
	s, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(filepath.Dir(p), "root"); s.RootDir != want {
		t.Errorf("RootDir = %q, want %q (relative to site.toml)", s.RootDir, want)
	}
	for in, want := range map[string]string{"/abs/root": "/abs/root", "~/root": filepath.Join(os.Getenv("HOME"), "root"), "": ""} {
		s, err := Load(write(t, "source = \"/x\"\nroot_dir = \""+in+"\"\n"))
		if err != nil {
			t.Fatal(err)
		}
		if s.RootDir != want {
			t.Errorf("root_dir %q: RootDir = %q, want %q", in, s.RootDir, want)
		}
	}
}

func TestLoadRequiresSource(t *testing.T) {
	_, err := Load(write(t, `title = "t"`))
	if err == nil || !strings.Contains(err.Error(), "source") {
		t.Fatalf("err = %v, want mention of source", err)
	}
}

func TestLoadRepoSiteToml(t *testing.T) {
	if _, err := Load("../../site.toml"); err != nil {
		t.Fatal(err)
	}
}
