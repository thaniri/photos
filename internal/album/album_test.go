package album

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"Nelson 2026-10-02": "nelson-2026-10-02",
		"DSC01434":          "dsc01434",
		"DSC 01434 (2)":     "dsc-01434-2",
		"  Ünïcode__Trip  ": "unicode-trip",
	}
	for in, want := range cases {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPhotoSlug(t *testing.T) {
	cases := map[string]string{
		"DSC_0412.jpg":      "dsc_0412",
		"DSC 01434 (2).JPG": "dsc-01434-2",
		"DSC01434.jpeg":     "dsc01434",
		"_Ünï__x_.jpg":      "uni__x",
	}
	for in, want := range cases {
		if got := PhotoSlug(in); got != want {
			t.Errorf("PhotoSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFolderDate(t *testing.T) {
	d, ok := FolderDate("Nelson 2026-10-02")
	if !ok || !d.Equal(time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("got %v, %v", d, ok)
	}
	if _, ok := FolderDate("Nelson"); ok {
		t.Error("Nelson should have no date")
	}
}

func TestTitleFromFolder(t *testing.T) {
	cases := map[string]string{
		"Nelson 2026-10-02": "Nelson",
		"iceland-2026":      "Iceland 2026",
		"toronto_streets":   "Toronto Streets",
	}
	for in, want := range cases {
		if got := TitleFromFolder(in); got != want {
			t.Errorf("TitleFromFolder(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsJPEG(t *testing.T) {
	for name, want := range map[string]bool{
		"a.jpg": true, "a.JPG": true, "a.jpeg": true, "a.png": false, "a.jpg_original": false,
	} {
		if got := IsJPEG(name); got != want {
			t.Errorf("IsJPEG(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestLoadSetsSlugAndParsesDate(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nelson.toml")
	src := "folder = \"Nelson 2026-10-02\"\ndate = 2026-10-02\n\n[photos.\"DSC01434.jpg\"]\ntitle = \"Lake\"\nalt = \"A frozen lake below dark peaks.\"\n"
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if f.Slug != "nelson" {
		t.Errorf("slug = %q", f.Slug)
	}
	if f.Date.Year() != 2026 || f.Date.Month() != 10 || f.Date.Day() != 2 {
		t.Errorf("date = %v", f.Date)
	}
	if pt := f.Photos["DSC01434.jpg"]; pt.Title != "Lake" || pt.Alt != "A frozen lake below dark peaks." {
		t.Errorf("photos = %v", f.Photos)
	}
}

func TestLoadRequiresFolder(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.toml")
	if err := os.WriteFile(p, []byte("title = \"X\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(p)
	if err == nil || !strings.Contains(err.Error(), p) {
		t.Errorf("want error naming %s, got %v", p, err)
	}
}

func TestLoadDirSortedBySlug(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"b", "a"} {
		if err := os.WriteFile(filepath.Join(dir, n+".toml"), []byte("folder = \""+n+"\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fs, err := LoadDir(dir)
	if err != nil || len(fs) != 2 || fs[0].Slug != "a" || fs[1].Slug != "b" {
		t.Errorf("got %v, %v", fs, err)
	}
}
