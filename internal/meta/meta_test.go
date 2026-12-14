package meta

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/thaniri/photos/internal/testutil"
)

const iccDesc = "sRGB IEC61966-2.1"

// forbidden lists substrings that must never appear in a published file.
var forbidden = []string{"GPS", "IPTC", "City", "Title", "SerialNumber", "Keywords", "Orientation"}

// fixture writes a JPEG with camera, Camera Raw, ICC and private metadata.
// Orientation is set to 6 so tests can prove it is never copied.
func fixture(t *testing.T, path string, w, h int) string {
	t.Helper()
	testutil.WriteJPEG(t, path, w, h)
	thumb := filepath.Join(t.TempDir(), "thumb.jpg")
	testutil.WriteJPEG(t, thumb, 8, 6)
	testutil.Exiftool(t, "-overwrite_original",
		"-EXIF:Make=SONY", "-EXIF:Model=ILCE-7M3",
		"-EXIF:LensModel=E 17-28mm F2.8-2.8",
		"-EXIF:FocalLength=17", "-EXIF:FNumber=11",
		"-EXIF:ExposureTime=0.002", "-EXIF:ISO=50",
		"-EXIF:DateTimeOriginal=2026:10:02 10:46:33",
		"-EXIF:Orientation#=6",
		"-XMP-crs:Exposure2012=+3.69",
		"-GPSLatitude=49.49", "-GPSLatitudeRef=N",
		"-IPTC:City=Nelson", "-XMP-dc:Title=Secret",
		"-EXIF:SerialNumber=1234", "-XMP-aux:SerialNumber=5678",
		"-IPTC:Keywords=private",
		"-ThumbnailImage<="+thumb,
		"-XMP-xmpMM:DocumentID=x", "-XMP-photoshop:City=x",
		"-ICC_Profile<=testdata/srgb.icc",
		path)
	// Prove the forbidden fields really are in the source.
	all := testutil.Exiftool(t, "-a", "-G1", "-s", path)
	for _, f := range append([]string{"ThumbnailImage", "XMP-xmpMM", "XMP-photoshop"}, forbidden...) {
		if !strings.Contains(all, f) {
			t.Fatalf("fixture source lacks %q, tagging failed:\n%s", f, all)
		}
	}
	return path
}

func TestReadParsesFields(t *testing.T) {
	p := fixture(t, filepath.Join(t.TempDir(), "my photo (1).jpg"), 60, 40)
	got, err := Read([]string{p})
	if err != nil {
		t.Fatal(err)
	}
	e, ok := got[p]
	if !ok {
		t.Fatalf("no entry keyed by %q: %v", p, got)
	}
	if e.Make != "SONY" || e.Model != "ILCE-7M3" || e.LensModel != "E 17-28mm F2.8-2.8" {
		t.Errorf("strings = %+v", e)
	}
	if e.FocalLength != 17 || e.FNumber != 11 || e.ExposureTime != 0.002 || e.ISO != 50 {
		t.Errorf("numbers = %+v", e)
	}
	if want := time.Date(2026, 10, 2, 10, 46, 33, 0, time.UTC); !e.Taken.Equal(want) {
		t.Errorf("Taken = %v, want %v", e.Taken, want)
	}
	if e.Orientation != 6 {
		t.Errorf("Orientation = %d, want 6", e.Orientation)
	}
	if e.Width != 60 || e.Height != 40 {
		t.Errorf("dims = %dx%d, want 60x40", e.Width, e.Height)
	}
}

func TestReadMissingFieldsAreZero(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bare.jpg")
	testutil.WriteJPEG(t, p, 30, 20)
	got, err := Read([]string{p})
	if err != nil {
		t.Fatal(err)
	}
	e := got[p]
	want := Exif{Orientation: 1, Width: 30, Height: 20}
	if e != want {
		t.Errorf("got %+v, want %+v", e, want)
	}
}

func TestReadMultipleAndEmpty(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.jpg"), filepath.Join(dir, "b b.jpg")
	testutil.WriteJPEG(t, a, 10, 10)
	testutil.WriteJPEG(t, b, 20, 10)
	got, err := Read([]string{a, b})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[a].Width != 10 || got[b].Width != 20 {
		t.Errorf("got %+v", got)
	}
	if got, err := Read(nil); err != nil || len(got) != 0 {
		t.Errorf("Read(nil) = %v, %v", got, err)
	}
}

func TestReadErrorNamesFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "missing.jpg")
	_, err := Read([]string{p})
	if err == nil || !strings.Contains(err.Error(), p) {
		t.Errorf("err = %v, want it to name %s", err, p)
	}
}

func TestCopyCameraWhitelist(t *testing.T) {
	dir := t.TempDir()
	src := fixture(t, filepath.Join(dir, "src.jpg"), 60, 40)
	dst := filepath.Join(dir, "dst.jpg")
	testutil.WriteJPEG(t, dst, 60, 40)
	if err := CopyCamera(src, dst); err != nil {
		t.Fatal(err)
	}
	out := testutil.Exiftool(t, "-a", "-G1", "-s", dst)
	for _, want := range []string{"Model", "ExposureTime", "Exposure2012", "XMP-crs", "ProfileDescription", iccDesc, "DateTimeOriginal", "LensModel"} {
		if !strings.Contains(out, want) {
			t.Errorf("dst missing %q:\n%s", want, out)
		}
	}
	for _, bad := range forbidden {
		if strings.Contains(out, bad) {
			t.Errorf("dst leaks %q:\n%s", bad, out)
		}
	}
	for _, bad := range []string{"XMP-dc", "XMP-aux", "XMP-xmpMM", "XMP-photoshop", "ThumbnailImage", "PreviewImage"} {
		if strings.Contains(out, bad) {
			t.Errorf("dst contains %q:\n%s", bad, out)
		}
	}
}

func TestCopyICCOnly(t *testing.T) {
	dir := t.TempDir()
	src := fixture(t, filepath.Join(dir, "src.jpg"), 60, 40)
	dst := filepath.Join(dir, "dst.jpg")
	testutil.WriteJPEG(t, dst, 30, 20)
	if err := CopyICC(src, dst); err != nil {
		t.Fatal(err)
	}
	out := testutil.Exiftool(t, "-a", "-G1", "-s", dst)
	if !strings.Contains(out, iccDesc) {
		t.Errorf("dst missing ICC profile:\n%s", out)
	}
	for _, bad := range append([]string{"XMP", "Exposure2012", "DateTimeOriginal", "IFD0", "ExifIFD"}, forbidden...) {
		if strings.Contains(out, bad) {
			t.Errorf("dst contains %q:\n%s", bad, out)
		}
	}
	// ICC has its own DeviceModel tag, so match the EXIF tag names exactly.
	for _, tag := range []string{"Make", "Model", "LensModel", "ExposureTime"} {
		if regexp.MustCompile(`(?m)\]\s+` + tag + `\s+:`).MatchString(out) {
			t.Errorf("dst contains EXIF tag %q:\n%s", tag, out)
		}
	}
}

func TestCopyErrorsNameFile(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "dst.jpg")
	testutil.WriteJPEG(t, dst, 10, 10)
	src := filepath.Join(dir, "nope.jpg")
	for name, f := range map[string]func(string, string) error{"camera": CopyCamera, "icc": CopyICC} {
		err := f(src, dst)
		if err == nil || !strings.Contains(err.Error(), src) {
			t.Errorf("%s: err = %v, want it to name %s", name, err, src)
		}
	}
}

func TestReadNumericLookingStrings(t *testing.T) {
	p := filepath.Join(t.TempDir(), "n.jpg")
	testutil.WriteJPEG(t, p, 10, 10)
	testutil.Exiftool(t, "-overwrite_original", "-EXIF:Make=1", "-EXIF:Model=100", "-EXIF:LensModel=50", p)
	got, err := Read([]string{p})
	if err != nil {
		t.Fatal(err)
	}
	if e := got[p]; e.Make != "1" || e.Model != "100" || e.LensModel != "50" {
		t.Errorf("got %q %q %q, want 1 100 50", e.Make, e.Model, e.LensModel)
	}
}

func TestReadNonImageErrors(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.jpg")
	if err := os.WriteFile(p, []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Read([]string{p})
	if err == nil || !strings.Contains(err.Error(), p) {
		t.Errorf("err = %v, want it to name %s", err, p)
	}
}
