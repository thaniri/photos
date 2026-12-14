// Package testutil provides fixtures and helpers shared by tests.
package testutil

import (
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// WriteJPEG writes a solid-colour w x h JPEG to path, creating directories.
func WriteJPEG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	c := color.RGBA{R: 180, G: 90, B: 40, A: 255}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
}

// Exiftool runs exiftool with args and returns trimmed stdout. It fails the
// test if exiftool is not on PATH or exits non-zero.
func Exiftool(t *testing.T, args ...string) string {
	t.Helper()
	bin, err := exec.LookPath("exiftool")
	if err != nil {
		t.Fatal("exiftool not found on PATH: run tests inside `nix develop`")
	}
	out, err := exec.Command(bin, args...).Output()
	if err != nil {
		t.Fatalf("exiftool %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}
