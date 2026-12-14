package imaging

import (
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func TestFit(t *testing.T) {
	cases := []struct{ w, h, long, ew, eh int }{
		{6000, 3376, 2560, 2560, 1440},
		{3376, 6000, 600, 338, 600},
		{1000, 800, 2560, 1000, 800},
	}
	for _, c := range cases {
		w, h := Fit(c.w, c.h, c.long)
		if w != c.ew || h != c.eh {
			t.Errorf("Fit(%d,%d,%d) = %d,%d want %d,%d", c.w, c.h, c.long, w, h, c.ew, c.eh)
		}
	}
}

var red = color.RGBA{255, 0, 0, 255}

func marked(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{0, 0, 255, 255})
		}
	}
	img.SetRGBA(0, 0, red)
	return img
}

func TestOrient6(t *testing.T) {
	out := Orient(marked(4, 2), 6)
	if b := out.Bounds(); b.Dx() != 2 || b.Dy() != 4 {
		t.Fatalf("dims %v", b)
	}
	if got := color.RGBAModel.Convert(out.At(1, 0)); got != red {
		t.Errorf("pixel (1,0) = %v, want red", got)
	}
}

func TestOrient(t *testing.T) {
	// Where the source's top-left red pixel lands for a 4x2 source.
	cases := []struct{ o, w, h, x, y int }{
		{1, 4, 2, 0, 0},
		{2, 4, 2, 3, 0},
		{3, 4, 2, 3, 1},
		{4, 4, 2, 0, 1},
		{5, 2, 4, 0, 0},
		{6, 2, 4, 1, 0},
		{7, 2, 4, 1, 3},
		{8, 2, 4, 0, 3},
	}
	for _, c := range cases {
		out := Orient(marked(4, 2), c.o)
		if b := out.Bounds(); b.Dx() != c.w || b.Dy() != c.h {
			t.Errorf("o=%d dims %v want %dx%d", c.o, b, c.w, c.h)
			continue
		}
		if got := color.RGBAModel.Convert(out.At(c.x, c.y)); got != red {
			t.Errorf("o=%d pixel (%d,%d) = %v, want red", c.o, c.x, c.y, got)
		}
	}
}

func TestResizeNoUpscale(t *testing.T) {
	out := Resize(marked(100, 80), 600)
	if b := out.Bounds(); b.Dx() != 100 || b.Dy() != 80 {
		t.Errorf("upscaled to %v", b)
	}
	out = Resize(marked(400, 200), 100)
	if b := out.Bounds(); b.Dx() != 100 || b.Dy() != 50 {
		t.Errorf("got %v want 100x50", b)
	}
}

func TestEncodeJPEG(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "b", "x.jpg")
	if err := EncodeJPEG(path, marked(10, 10)); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := jpeg.Decode(f); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("leftover files: %v", entries)
	}
}
