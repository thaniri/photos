// Package meta reads photo metadata and copies a strict whitelist of it onto
// generated files using exiftool.
package meta

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Exif holds the metadata the site displays. Zero values mean missing,
// except Orientation, which is 1 (upright) when missing.
type Exif struct {
	Make, Model, LensModel             string
	FocalLength, FNumber, ExposureTime float64
	ISO                                int
	Taken                              time.Time // DateTimeOriginal
	Orientation                        int
	Width, Height                      int // stored pixel dims, before orientation
}

const takenLayout = "2006:01:02 15:04:05"

// cameraTags is the complete list of tags copied onto mobile and full
// variants. Orientation is deliberately absent: pixels are rotated upright
// before encoding, so copying it would rotate the image twice.
var cameraTags = []string{
	"-EXIF:Make", "-EXIF:Model", "-EXIF:LensModel", "-EXIF:LensInfo",
	"-EXIF:FocalLength", "-EXIF:FocalLengthIn35mmFormat", "-EXIF:FNumber",
	"-EXIF:ExposureTime", "-EXIF:ISO", "-EXIF:ExposureProgram",
	"-EXIF:ExposureMode", "-EXIF:ExposureCompensation", "-EXIF:MeteringMode",
	"-EXIF:Flash", "-EXIF:WhiteBalance", "-EXIF:DateTimeOriginal",
	"-EXIF:CreateDate", "-EXIF:OffsetTimeOriginal", "-XMP-crs:all",
	"-ICC_Profile",
}

// run executes exiftool and returns stdout. Failures include stderr and the
// file paths involved.
func run(args []string, files ...string) ([]byte, error) {
	bin, err := exec.LookPath("exiftool")
	if err != nil {
		return nil, errors.New("exiftool not found; run inside `nix develop`")
	}
	cmd := exec.Command(bin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("exiftool %s: %w: %s",
			strings.Join(files, ", "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

// Read extracts metadata for all paths with a single exiftool call. The
// result is keyed by the exact input path.
func Read(paths []string) (map[string]Exif, error) {
	out := make(map[string]Exif, len(paths))
	if len(paths) == 0 {
		return out, nil
	}
	args := []string{"-json", "-n", "-q",
		"-Make", "-Model", "-LensModel", "-FocalLength", "-FNumber",
		"-ExposureTime", "-ISO", "-DateTimeOriginal", "-Orientation",
		"-ImageWidth", "-ImageHeight", "-Error", "-SourceFile"}
	args = append(args, paths...)
	data, err := run(args, paths...)
	if err != nil {
		return nil, err
	}
	var recs []map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber() // keep numeric-looking strings (Model=100) verbatim
	if err := dec.Decode(&recs); err != nil {
		return nil, fmt.Errorf("exiftool %s: parse output: %w", strings.Join(paths, ", "), err)
	}
	for _, r := range recs {
		src, _ := r["SourceFile"].(string)
		if msg := str(r["Error"]); msg != "" {
			return nil, fmt.Errorf("exiftool %s: %s", src, msg)
		}
		e := parse(r)
		if e.Width == 0 || e.Height == 0 {
			return nil, fmt.Errorf("exiftool %s: no image dimensions (not a valid image?)", src)
		}
		out[src] = e
	}
	for _, p := range paths {
		if _, ok := out[p]; !ok {
			return nil, fmt.Errorf("exiftool %s: no metadata returned", p)
		}
	}
	return out, nil
}

func parse(r map[string]any) Exif {
	e := Exif{
		Make:         str(r["Make"]),
		Model:        str(r["Model"]),
		LensModel:    str(r["LensModel"]),
		FocalLength:  num(r["FocalLength"]),
		FNumber:      num(r["FNumber"]),
		ExposureTime: num(r["ExposureTime"]),
		ISO:          int(num(r["ISO"])),
		Orientation:  int(num(r["Orientation"])),
		Width:        int(num(r["ImageWidth"])),
		Height:       int(num(r["ImageHeight"])),
	}
	if e.Orientation == 0 {
		e.Orientation = 1
	}
	if s := str(r["DateTimeOriginal"]); s != "" {
		if t, err := time.Parse(takenLayout, s); err == nil {
			e.Taken = t
		}
	}
	return e
}

func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	}
	return ""
}

func num(v any) float64 {
	if n, ok := v.(json.Number); ok {
		f, _ := n.Float64()
		return f
	}
	return 0
}

// CopyCamera copies the whitelisted camera EXIF, Camera Raw settings and ICC
// profile from src onto dst. dst must be freshly encoded (no metadata).
func CopyCamera(src, dst string) error {
	args := append([]string{"-overwrite_original", "-tagsFromFile", src}, cameraTags...)
	_, err := run(append(args, dst), src, dst)
	return err
}

// CopyICC copies only the ICC profile from src onto dst.
func CopyICC(src, dst string) error {
	_, err := run([]string{"-overwrite_original", "-tagsFromFile", src, "-ICC_Profile", dst}, src, dst)
	return err
}
