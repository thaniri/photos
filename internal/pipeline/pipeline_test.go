package pipeline

import (
	"image"
	_ "image/jpeg"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/thaniri/photos/internal/imaging"
	"github.com/thaniri/photos/internal/meta"
	"github.com/thaniri/photos/internal/testutil"
)

func readEx(t *testing.T, path string) meta.Exif {
	t.Helper()
	m, err := meta.Read([]string{path})
	if err != nil {
		t.Fatal(err)
	}
	return m[path]
}

func decodeDims(t *testing.T, out, url string) (int, int) {
	t.Helper()
	f, err := os.Open(filepath.Join(out, filepath.FromSlash(url)))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c, _, err := image.DecodeConfig(f)
	if err != nil {
		t.Fatal(err)
	}
	return c.Width, c.Height
}

func checkVariant(t *testing.T, out string, v Variant, w, h int) {
	t.Helper()
	if v.W != w || v.H != h {
		t.Errorf("%s: variant %dx%d want %dx%d", v.URL, v.W, v.H, w, h)
	}
	dw, dh := decodeDims(t, out, v.URL)
	if dw != v.W || dh != v.H {
		t.Errorf("%s: decoded %dx%d != variant %dx%d", v.URL, dw, dh, v.W, v.H)
	}
}

func TestProcessSizes(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.jpg")
	testutil.WriteJPEG(t, src, 3000, 2000)
	out := filepath.Join(dir, "public")
	v, err := Process(src, readEx(t, src), out)
	if err != nil {
		t.Fatal(err)
	}
	checkVariant(t, out, v.Thumb, 600, 400)
	checkVariant(t, out, v.Mobile, 1280, 853)
	checkVariant(t, out, v.Full, 2560, 1707)
	re := regexp.MustCompile(`^/img/[0-9a-f]{16}-(thumb|mobile|full)\.jpg$`)
	for _, u := range []string{v.Thumb.URL, v.Mobile.URL, v.Full.URL} {
		if !re.MatchString(u) {
			t.Errorf("bad URL %q", u)
		}
	}
}

func TestProcessSmallSourceNoUpscale(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.jpg")
	testutil.WriteJPEG(t, src, 1000, 800)
	out := filepath.Join(dir, "public")
	v, err := Process(src, readEx(t, src), out)
	if err != nil {
		t.Fatal(err)
	}
	checkVariant(t, out, v.Full, 1000, 800)
	checkVariant(t, out, v.Mobile, 1000, 800)
	checkVariant(t, out, v.Thumb, 600, 480)
}

func TestProcessPortraitOrientation(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.jpg")
	testutil.WriteJPEG(t, src, 3000, 2000)
	testutil.Exiftool(t, "-overwrite_original", "-Orientation#=6", src)
	ex := readEx(t, src)
	if ex.Orientation != 6 {
		t.Fatalf("fixture orientation %d", ex.Orientation)
	}
	out := filepath.Join(dir, "public")
	v, err := Process(src, ex, out)
	if err != nil {
		t.Fatal(err)
	}
	checkVariant(t, out, v.Full, 1707, 2560)
	checkVariant(t, out, v.Thumb, 400, 600)
	for _, u := range []string{v.Thumb.URL, v.Mobile.URL, v.Full.URL} {
		p := filepath.Join(out, filepath.FromSlash(u))
		if got := testutil.Exiftool(t, "-s3", "-Orientation", p); got != "" {
			t.Errorf("%s has Orientation %q", u, got)
		}
	}

	// A cache hit must report the same swapped dimensions without decoding.
	v2, err := Process(src, ex, out)
	if err != nil {
		t.Fatal(err)
	}
	if v2 != v {
		t.Errorf("cache hit %+v != %+v", v2, v)
	}
}

func TestProcessCacheHit(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.jpg")
	testutil.WriteJPEG(t, src, 3000, 2000)
	ex := readEx(t, src)
	out := filepath.Join(dir, "public")
	v1, err := Process(src, ex, out)
	if err != nil {
		t.Fatal(err)
	}
	mt := map[string]int64{}
	for _, u := range []string{v1.Thumb.URL, v1.Mobile.URL, v1.Full.URL} {
		st, err := os.Stat(filepath.Join(out, filepath.FromSlash(u)))
		if err != nil {
			t.Fatal(err)
		}
		mt[u] = st.ModTime().UnixNano()
	}
	v2, err := Process(src, ex, out)
	if err != nil {
		t.Fatal(err)
	}
	if v1 != v2 {
		t.Errorf("variants differ: %+v vs %+v", v1, v2)
	}
	for u, want := range mt {
		st, _ := os.Stat(filepath.Join(out, filepath.FromSlash(u)))
		if st.ModTime().UnixNano() != want {
			t.Errorf("%s was rewritten", u)
		}
	}
}

func TestReexportNewHashAndPrune(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.jpg")
	testutil.WriteJPEG(t, src, 3000, 2000)
	out := filepath.Join(dir, "public")
	v1, err := Process(src, readEx(t, src), out)
	if err != nil {
		t.Fatal(err)
	}

	// Re-export under the same name with different pixels.
	img := image.NewRGBA(image.Rect(0, 0, 3000, 2000))
	for i := range img.Pix {
		img.Pix[i] = byte(i % 251)
	}
	if err := imaging.EncodeJPEG(src, img); err != nil {
		t.Fatal(err)
	}
	v2, err := Process(src, readEx(t, src), out)
	if err != nil {
		t.Fatal(err)
	}
	if v1.Full.URL == v2.Full.URL {
		t.Fatal("hash did not change after re-export")
	}

	keep := map[string]bool{}
	for _, u := range []string{v2.Thumb.URL, v2.Mobile.URL, v2.Full.URL} {
		keep[strings.TrimPrefix(u, "/img/")] = true
	}
	removed, err := Prune(out, keep)
	if err != nil {
		t.Fatal(err)
	}
	if removed != 3 {
		t.Errorf("removed %d, want 3", removed)
	}
	for _, u := range []string{v1.Thumb.URL, v1.Mobile.URL, v1.Full.URL} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(u))); !os.IsNotExist(err) {
			t.Errorf("%s still present", u)
		}
	}
	for _, u := range []string{v2.Thumb.URL, v2.Mobile.URL, v2.Full.URL} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(u))); err != nil {
			t.Errorf("%s missing: %v", u, err)
		}
	}
}

func TestPruneMissingImgDir(t *testing.T) {
	n, err := Prune(t.TempDir(), nil)
	if err != nil || n != 0 {
		t.Errorf("got %d, %v", n, err)
	}
}

func TestMetadataFailureLeavesNoFinalFiles(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.jpg")
	testutil.WriteJPEG(t, src, 3000, 2000)
	ex := readEx(t, src)
	out := filepath.Join(dir, "public")

	orig := copyCamera
	copyCamera = func(src, dst string) error { return os.ErrPermission }
	_, err := Process(src, ex, out)
	copyCamera = orig
	if err == nil {
		t.Fatal("expected error")
	}
	finals, _ := filepath.Glob(filepath.Join(out, "img", "*-*.jpg"))
	if len(finals) != 0 {
		t.Fatalf("final-named files left after failure: %v", finals)
	}

	// The next run regenerates everything, with metadata applied.
	v, err := Process(src, ex, out)
	if err != nil {
		t.Fatal(err)
	}
	checkVariant(t, out, v.Full, 2560, 1707)
}
