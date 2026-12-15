package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thaniri/photos/internal/render"
	"github.com/thaniri/photos/internal/testutil"
)

// buildFixture creates a source folder with three JPEGs (one carrying GPS),
// a site.toml and an album file. It returns cfgPath, albumsDir, outDir and
// the source file paths.
func buildFixture(t *testing.T) (cfgPath, albumsDir, outDir string, sources []string) {
	t.Helper()
	root := t.TempDir()
	src := filepath.Join(root, "src", "Trip 2026-10-02")
	dims := [][2]int{{800, 600}, {600, 800}, {700, 500}}
	for i, name := range []string{"A.jpg", "B (2).JPG", "c.jpeg"} {
		p := filepath.Join(src, name)
		testutil.WriteJPEG(t, p, dims[i][0], dims[i][1])
		sources = append(sources, p)
	}
	testutil.Exiftool(t, "-overwrite_original",
		"-EXIF:Make=SONY", "-EXIF:Model=ILCE-7M3",
		"-EXIF:DateTimeOriginal=2026:10:02 10:46:33",
		"-GPSLatitude=49.49", "-GPSLatitudeRef=N", sources[0])
	if !strings.Contains(testutil.Exiftool(t, "-a", "-G1", "-s", sources[0]), "GPS") {
		t.Fatal("fixture source lacks GPS")
	}

	cfgPath = filepath.Join(root, "site.toml")
	cfg := "source = " + quote(filepath.Join(root, "src")) + "\ntitle = \"Test Site\"\nblog_url = \"https://example.com\"\n" +
		"[cameras]\n\"SONY ILCE-7M3\" = \"Sony α7 III\"\n"
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	albumsDir = filepath.Join(root, "albums")
	if err := os.MkdirAll(albumsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(albumsDir, "trip-2026-10-02.toml"), []byte("folder = \"Trip 2026-10-02\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return cfgPath, albumsDir, filepath.Join(root, "public"), sources
}

func quote(s string) string { return `"` + strings.ReplaceAll(s, `\`, `\\`) + `"` }

func TestBuildEndToEnd(t *testing.T) {
	cfgPath, albumsDir, out, sources := buildFixture(t)
	// Debris from an interrupted earlier (marked) build must be pruned.
	if err := os.MkdirAll(filepath.Join(out, "img"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, render.Marker), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "img", "dead-full.jpg.part"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if err := runBuild(cfgPath, albumsDir, out, &stdout, &stderr); err != nil {
		t.Fatalf("build: %v\nstderr: %s", err, stderr.String())
	}
	if got, want := stdout.String(), "built 1 albums, 3 photos (3 processed, 0 cached, 1 pruned)\n"; got != want {
		t.Errorf("summary = %q, want %q", got, want)
	}
	// The fixture has no base_url: the build says what that costs.
	if !strings.Contains(stderr.String(), "warning: site.toml has no base_url, so there is no sitemap.xml") {
		t.Errorf("stderr = %q, want a base_url warning", stderr.String())
	}
	if _, err := os.Stat(filepath.Join(out, "sitemap.xml")); !os.IsNotExist(err) {
		t.Errorf("sitemap.xml written without base_url (err=%v)", err)
	}
	for _, f := range []string{"index.html", "404.html", "static/site.css",
		"album/trip-2026-10-02/index.html", "album/trip-2026-10-02/b-2/overlay.html"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Errorf("missing %s", f)
		}
	}

	imgs, err := filepath.Glob(filepath.Join(out, "img", "*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(imgs) != 9 {
		t.Fatalf("public/img has %d files, want 9: %v", len(imgs), imgs)
	}
	tags := testutil.Exiftool(t, append([]string{"-a", "-G1", "-s"}, imgs...)...)
	if strings.Contains(tags, "GPS") {
		t.Errorf("GPS leaked into outputs:\n%s", tags)
	}

	srcBytes := map[string]bool{}
	for _, s := range sources {
		b, err := os.ReadFile(s)
		if err != nil {
			t.Fatal(err)
		}
		srcBytes[string(b)] = true
	}
	err = filepath.WalkDir(out, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if srcBytes[string(b)] {
			t.Errorf("%s is byte-identical to a source", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// A second build reuses every variant.
	stdout.Reset()
	if err := runBuild(cfgPath, albumsDir, out, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if got, want := stdout.String(), "built 1 albums, 3 photos (0 processed, 3 cached, 0 pruned)\n"; got != want {
		t.Errorf("second summary = %q, want %q", got, want)
	}
}

func TestBuildMissingAlbumsDir(t *testing.T) {
	cfgPath, _, out, _ := buildFixture(t)
	missing := filepath.Join(t.TempDir(), "nope")
	err := runBuild(cfgPath, missing, out, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), missing) {
		t.Fatalf("err = %v, want error naming %s", err, missing)
	}
}

func TestBuildNoAlbumFiles(t *testing.T) {
	cfgPath, _, out, _ := buildFixture(t)
	empty := t.TempDir()
	err := runBuild(cfgPath, empty, out, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "no album files") {
		t.Fatalf("err = %v, want a no-album-files error", err)
	}
}

func TestBuildMissingFolderNamesAlbumFile(t *testing.T) {
	cfgPath, albumsDir, out, _ := buildFixture(t)
	if err := os.WriteFile(filepath.Join(albumsDir, "ghost.toml"), []byte("folder = \"Ghost\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := runBuild(cfgPath, albumsDir, out, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "ghost.toml") {
		t.Fatalf("err = %v, want error naming ghost.toml", err)
	}
}

func TestBuildRefusesUnmarkedOutDir(t *testing.T) {
	cfgPath, albumsDir, _, _ := buildFixture(t)
	out := t.TempDir()
	precious := filepath.Join(out, "precious.txt")
	if err := os.WriteFile(precious, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := runBuild(cfgPath, albumsDir, out, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), render.Marker) {
		t.Fatalf("err = %v, want refusal mentioning %s", err, render.Marker)
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "precious.txt" {
		t.Errorf("out dir changed: %v", entries)
	}
}

func TestBuildRefusesProtectedOutDir(t *testing.T) {
	cfgPath, albumsDir, _, sources := buildFixture(t)
	srcRoot := filepath.Dir(filepath.Dir(sources[0]))
	root := filepath.Dir(srcRoot)
	// Mark the candidates inside the fixture so only the path rules can
	// refuse them; the marker check never says "refusing".
	for _, d := range []string{albumsDir, srcRoot, filepath.Join(srcRoot, "Trip 2026-10-02"), root} {
		if err := os.WriteFile(filepath.Join(d, render.Marker), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, out := range map[string]string{
		"albums dir":       albumsDir,
		"source":           srcRoot,
		"inside source":    filepath.Join(srcRoot, "Trip 2026-10-02"),
		"new under source": filepath.Join(srcRoot, "public"),
		"config dir":       filepath.Dir(cfgPath),
		"ancestor":         filepath.Dir(root),
		"root":             "/",
		"home":             os.Getenv("HOME"),
		"cwd":              ".",
	} {
		before := snapshot(t, root)
		err := runBuild(cfgPath, albumsDir, out, &bytes.Buffer{}, &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), "refusing") {
			t.Errorf("%s (%s): err = %v, want refusal", name, out, err)
		}
		if after := snapshot(t, root); after != before {
			t.Errorf("%s: fixture tree changed:\n%s\n---\n%s", name, before, after)
		}
	}
}

// snapshot lists every path under root.
func snapshot(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		b.WriteString(p + "\n")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestBuildDuplicateFolderNamesBothFiles(t *testing.T) {
	cfgPath, albumsDir, out, _ := buildFixture(t)
	if err := os.WriteFile(filepath.Join(albumsDir, "copy.toml"), []byte("folder = \"Trip 2026-10-02/\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := runBuild(cfgPath, albumsDir, out, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"copy.toml", "trip-2026-10-02.toml"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err %q lacks %q", err, want)
		}
	}
}

// Every build rewrites sitemap.xml from the album files: a new album
// appears in it, a removed one disappears, with nothing else to run.
func TestBuildKeepsSitemapCurrent(t *testing.T) {
	cfgPath, albumsDir, out, _ := buildFixture(t)
	cfg, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	// A top-level key, so it must come before the [cameras] table.
	fixed := strings.Replace(string(cfg), "[cameras]", "base_url = \"https://photos.example\"\n[cameras]", 1)
	if err := os.WriteFile(cfgPath, []byte(fixed), 0o644); err != nil {
		t.Fatal(err)
	}
	build := func() string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if err := runBuild(cfgPath, albumsDir, out, &stdout, &stderr); err != nil {
			t.Fatalf("build: %v\nstderr: %s", err, stderr.String())
		}
		if strings.Contains(stderr.String(), "base_url") {
			t.Errorf("unexpected base_url warning: %s", stderr.String())
		}
		b, err := os.ReadFile(filepath.Join(out, "sitemap.xml"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	const trip = "<loc>https://photos.example/album/trip-2026-10-02/</loc>"
	const hike = "<loc>https://photos.example/album/hike-2026-11-01/</loc>"

	sm := build()
	mustHave(t, sm, trip, "<loc>https://photos.example/album/trip-2026-10-02/b-2/</loc>")
	if strings.Contains(sm, hike) {
		t.Fatal("hike album in the sitemap before it exists")
	}

	// Add an album the way new-album does, then build.
	src := filepath.Join(filepath.Dir(cfgPath), "src", "Hike 2026-11-01")
	testutil.WriteJPEG(t, filepath.Join(src, "H.jpg"), 800, 600)
	var nout bytes.Buffer
	if err := newAlbum(cfgPath, albumsDir, "Hike 2026-11-01", &nout); err != nil {
		t.Fatal(err)
	}
	sm = build()
	mustHave(t, sm, trip, hike, "<loc>https://photos.example/album/hike-2026-11-01/h/</loc>")

	// Remove the first album, then build.
	if err := os.Remove(filepath.Join(albumsDir, "trip-2026-10-02.toml")); err != nil {
		t.Fatal(err)
	}
	sm = build()
	mustHave(t, sm, hike)
	if strings.Contains(sm, "trip-2026-10-02") {
		t.Errorf("removed album still in the sitemap:\n%s", sm)
	}
}

func mustHave(t *testing.T, s string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			t.Errorf("sitemap.xml missing %q:\n%s", sub, s)
		}
	}
}
