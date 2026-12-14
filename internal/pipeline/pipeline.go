// Package pipeline turns source JPEGs into content-hashed output variants.
package pipeline

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/jpeg" // register JPEG decoder
	"io"
	"os"
	"path/filepath"

	"github.com/thaniri/photos/internal/imaging"
	"github.com/thaniri/photos/internal/meta"
)

// Version is mixed into every hash; bump it to invalidate all cached variants.
const Version = "1"

// Sizes maps variant name to long-edge pixels.
var Sizes = map[string]int{"thumb": 600, "mobile": 1280, "full": 2560}

// Variant is one generated image: its site URL and real pixel size.
type Variant struct {
	URL  string
	W, H int
}

// Variants holds the three outputs for one photo.
type Variants struct{ Thumb, Mobile, Full Variant }

// Hash returns the first 16 hex chars of sha256(Version + file bytes).
func Hash(srcPath string) (string, error) {
	f, err := os.Open(srcPath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	io.WriteString(h, Version)
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("%s: %w", srcPath, err)
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

// Process generates (or reuses cached) variants of srcPath under outDir/img.
func Process(srcPath string, ex meta.Exif, outDir string) (Variants, error) {
	hash, err := Hash(srcPath)
	if err != nil {
		return Variants{}, err
	}
	names := map[string]string{}
	paths := map[string]string{}
	cached := true
	for size := range Sizes {
		names[size] = hash + "-" + size + ".jpg"
		paths[size] = filepath.Join(outDir, "img", names[size])
		if _, err := os.Stat(paths[size]); err != nil {
			cached = false
		}
	}

	var dims map[string][2]int
	if cached {
		w, h := ex.Width, ex.Height
		if ex.Orientation >= 5 && ex.Orientation <= 8 {
			w, h = h, w
		}
		dims = map[string][2]int{}
		for size, long := range Sizes {
			fw, fh := imaging.Fit(w, h, long)
			dims[size] = [2]int{fw, fh}
		}
	} else {
		dims, err = generate(srcPath, ex, paths)
		if err != nil {
			return Variants{}, err
		}
	}

	v := func(size string) Variant {
		return Variant{URL: "/img/" + names[size], W: dims[size][0], H: dims[size][1]}
	}
	return Variants{Thumb: v("thumb"), Mobile: v("mobile"), Full: v("full")}, nil
}

func generate(srcPath string, ex meta.Exif, paths map[string]string) (map[string][2]int, error) {
	f, err := os.Open(srcPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: decode: %w", srcPath, err)
	}
	img = imaging.Orient(img, ex.Orientation)
	dims := map[string][2]int{}
	for size, long := range Sizes {
		out := imaging.Resize(img, long)
		if err := imaging.EncodeJPEG(paths[size], out); err != nil {
			return nil, fmt.Errorf("%s: encode %s: %w", srcPath, size, err)
		}
		if size == "thumb" {
			err = meta.CopyICC(srcPath, paths[size])
		} else {
			err = meta.CopyCamera(srcPath, paths[size])
		}
		if err != nil {
			os.Remove(paths[size])
			return nil, fmt.Errorf("%s: metadata %s: %w", srcPath, size, err)
		}
		b := out.Bounds()
		dims[size] = [2]int{b.Dx(), b.Dy()}
	}
	return dims, nil
}

// Prune removes regular files directly inside outDir/img whose names are not
// in keep, returning how many were removed. A missing img dir is not an error.
func Prune(outDir string, keep map[string]bool) (removed int, err error) {
	dir := filepath.Join(outDir, "img")
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	for _, e := range entries {
		if e.IsDir() || keep[e.Name()] {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}
