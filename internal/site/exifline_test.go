package site

import (
	"strings"
	"testing"

	"github.com/thaniri/photos/internal/config"
	"github.com/thaniri/photos/internal/meta"
)

var testCfg = config.Site{
	Cameras: map[string]string{"SONY ILCE-7M3": "Sony α7 III"},
	Lenses:  map[string]string{"E 17-28mm F2.8-2.8": "Tamron 17-28mm f/2.8"},
}

func TestExifLineFull(t *testing.T) {
	e := meta.Exif{Make: "SONY", Model: "ILCE-7M3", LensModel: "E 17-28mm F2.8-2.8",
		FocalLength: 17, FNumber: 11, ExposureTime: 0.002, ISO: 50}
	cfg := config.Site{Cameras: testCfg.Cameras}
	want := "Sony α7 III · E 17-28mm F2.8-2.8 · 17mm · f/11 · 1/500s · ISO 50"
	if got := ExifLine(e, cfg, func(string) {}); got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

func TestExifLineShutter(t *testing.T) {
	cases := map[float64]string{0.002: "1/500s", 0.25: "1/4s", 0.5: "1/2s", 0.8: "0.8s", 0.4: "0.4s", 2: "2s", 30: "30s"}
	for in, want := range cases {
		got := ExifLine(meta.Exif{ExposureTime: in}, testCfg, func(string) {})
		if got != want {
			t.Errorf("%v: got %q want %q", in, got, want)
		}
	}
}

func TestExifLineAperture(t *testing.T) {
	for in, want := range map[float64]string{2.8: "f/2.8", 11: "f/11"} {
		if got := ExifLine(meta.Exif{FNumber: in}, testCfg, func(string) {}); got != want {
			t.Errorf("%v: got %q want %q", in, got, want)
		}
	}
}

func TestExifLineFocalLength(t *testing.T) {
	for in, want := range map[float64]string{17: "17mm", 23.5: "23.5mm", 23.04: "23mm"} {
		if got := ExifLine(meta.Exif{FocalLength: in}, testCfg, func(string) {}); got != want {
			t.Errorf("%v: got %q want %q", in, got, want)
		}
	}
}

func TestExifLineLensMap(t *testing.T) {
	got := ExifLine(meta.Exif{LensModel: "E 17-28mm F2.8-2.8"}, testCfg, func(string) {})
	if got != "Tamron 17-28mm f/2.8" {
		t.Errorf("got %q", got)
	}
}

func TestExifLineUnmappedCameraWarns(t *testing.T) {
	var warns []string
	e := meta.Exif{Make: "FUJIFILM", Model: "X-T5", ISO: 200}
	got := ExifLine(e, testCfg, func(s string) { warns = append(warns, s) })
	if got != "FUJIFILM X-T5 · ISO 200" {
		t.Errorf("got %q", got)
	}
	if len(warns) != 1 || !strings.Contains(warns[0], "FUJIFILM X-T5") {
		t.Errorf("warns = %q", warns)
	}
}

func TestExifLineUnmappedCameraNoDuplicateMake(t *testing.T) {
	e := meta.Exif{Make: "Canon", Model: "Canon EOS R5"}
	if got := ExifLine(e, testCfg, func(string) {}); got != "Canon EOS R5" {
		t.Errorf("got %q", got)
	}
}

func TestExifLineMissingParts(t *testing.T) {
	if got := ExifLine(meta.Exif{}, testCfg, func(string) {}); got != "" {
		t.Errorf("got %q", got)
	}
	if got := ExifLine(meta.Exif{FNumber: 4, ISO: 100}, testCfg, func(string) {}); got != "f/4 · ISO 100" {
		t.Errorf("got %q", got)
	}
}
