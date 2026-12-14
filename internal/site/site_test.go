package site

import (
	"strings"
	"testing"
	"time"

	"github.com/thaniri/photos/internal/album"
	"github.com/thaniri/photos/internal/config"
	"github.com/thaniri/photos/internal/meta"
	"github.com/thaniri/photos/internal/pipeline"
)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 12, 0, 0, 0, time.UTC) }

func sp(file string, taken time.Time) SourcePhoto {
	return SourcePhoto{File: file, Exif: meta.Exif{Taken: taken, ISO: 100}, ModTime: day(2030, 1, 1),
		Variants: pipeline.Variants{Thumb: pipeline.Variant{URL: "/img/" + file}}}
}

type warnings []string

func (w *warnings) add(s string) { *w = append(*w, s) }

// except drops warnings containing sub, so a test can count only the
// warnings it is about.
func (w warnings) except(sub string) warnings {
	var out warnings
	for _, s := range w {
		if !strings.Contains(s, sub) {
			out = append(out, s)
		}
	}
	return out
}

func assemble(t *testing.T, files []album.File, photos map[string][]SourcePhoto) (*Site, warnings) {
	t.Helper()
	var w warnings
	s, err := Assemble(config.Site{}, files, photos, w.add)
	if err != nil {
		t.Fatal(err)
	}
	return s, w
}

func assembleErr(t *testing.T, cfg config.Site, files []album.File, photos map[string][]SourcePhoto) error {
	t.Helper()
	_, err := Assemble(cfg, files, photos, func(string) {})
	if err == nil {
		t.Fatal("expected error")
	}
	return err
}

func fileNames(a *Album) []string {
	var out []string
	for _, p := range a.Photos {
		out = append(out, p.File)
	}
	return out
}

func TestPhotoOrderByTaken(t *testing.T) {
	files := []album.File{{Slug: "a", Folder: "A"}}
	photos := map[string][]SourcePhoto{"a": {
		sp("c.jpg", day(2020, 1, 3)),
		sp("b.jpg", day(2020, 1, 2)),
		sp("a2.jpg", day(2020, 1, 2)), // tie with b.jpg -> File order
		sp("nodate.jpg", time.Time{}), // falls back to ModTime (2030)
	}}
	s, w := assemble(t, files, photos)
	got := strings.Join(fileNames(s.Albums[0]), ",")
	if got != "a2.jpg,b.jpg,c.jpg,nodate.jpg" {
		t.Errorf("order = %s", got)
	}
	w = w.except("alt text")
	if len(w) != 1 || !strings.Contains(w[0], "nodate.jpg") {
		t.Errorf("warnings = %q", w)
	}
}

func TestAlbumDateDefaults(t *testing.T) {
	taken := map[string][]SourcePhoto{"a": {sp("x.jpg", day(2018, 2, 18)), sp("y.jpg", day(2018, 3, 1))}}
	cases := []struct {
		name string
		f    album.File
		want time.Time
	}{
		{"explicit", album.File{Slug: "a", Folder: "Nelson 2026-10-02", Date: time.Date(2025, 5, 6, 0, 0, 0, 0, time.Local)}, time.Date(2025, 5, 6, 0, 0, 0, 0, time.UTC)},
		{"folder", album.File{Slug: "a", Folder: "Nelson 2026-10-02"}, time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)},
		{"taken", album.File{Slug: "a", Folder: "Nelson"}, time.Date(2018, 3, 1, 0, 0, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		s, _ := assemble(t, []album.File{c.f}, taken)
		if got := s.Albums[0].Date; !got.Equal(c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestAlbumTitleDefault(t *testing.T) {
	photos := map[string][]SourcePhoto{"a": {sp("x.jpg", day(2020, 1, 1))}, "b": {sp("x.jpg", day(2020, 1, 1))}}
	files := []album.File{
		{Slug: "a", Folder: "nelson-trip 2026-10-02"},
		{Slug: "b", Folder: "ignored", Title: "Explicit", Description: "desc"},
	}
	s, _ := assemble(t, files, photos)
	byslug := map[string]*Album{}
	for _, a := range s.Albums {
		byslug[a.Slug] = a
	}
	if byslug["a"].Title != "Nelson Trip" {
		t.Errorf("title = %q", byslug["a"].Title)
	}
	if byslug["b"].Title != "Explicit" || byslug["b"].Description != "desc" {
		t.Errorf("b = %+v", byslug["b"])
	}
}

func TestCoverDefaultAndExplicit(t *testing.T) {
	photos := map[string][]SourcePhoto{"a": {sp("A.jpg", day(2020, 1, 1)), sp("B.jpg", day(2020, 1, 2))}}
	s, _ := assemble(t, []album.File{{Slug: "a", Folder: "x"}}, photos)
	if s.Albums[0].Cover.File != "A.jpg" {
		t.Errorf("default cover = %s", s.Albums[0].Cover.File)
	}
	s, _ = assemble(t, []album.File{{Slug: "a", Folder: "x", Cover: "B.jpg"}}, photos)
	if s.Albums[0].Cover.File != "B.jpg" {
		t.Errorf("explicit cover = %s", s.Albums[0].Cover.File)
	}
	err := assembleErr(t, config.Site{}, []album.File{{Slug: "a", Folder: "x", Cover: "missing.jpg"}}, photos)
	if !strings.Contains(err.Error(), "a.toml") || !strings.Contains(err.Error(), "missing.jpg") {
		t.Errorf("err = %v", err)
	}
}

func TestCaptionsFromAlbumFile(t *testing.T) {
	photos := map[string][]SourcePhoto{"a": {sp("A.jpg", day(2020, 1, 1))}}
	f := album.File{Slug: "a", Folder: "x", Photos: map[string]album.PhotoText{
		"A.jpg":    {Title: "T", Caption: "C", Alt: "Al"},
		"Gone.jpg": {Title: "orphan"},
	}}
	s, w := assemble(t, []album.File{f}, photos)
	p := s.Albums[0].Photos[0]
	if p.Title != "T" || p.Caption != "C" || p.Alt != "Al" {
		t.Errorf("photo = %+v", p)
	}
	if len(w) != 1 || !strings.Contains(w[0], "Gone.jpg") {
		t.Errorf("warnings = %q", w)
	}
}

func TestAlbumsNewestFirst(t *testing.T) {
	photos := map[string][]SourcePhoto{}
	var files []album.File
	for slug, date := range map[string]string{"old": "2020-01-01", "new": "2026-01-01", "tie-b": "2022-02-02", "tie-a": "2022-02-02"} {
		files = append(files, album.File{Slug: slug, Folder: "F " + date})
		photos[slug] = []SourcePhoto{sp("x.jpg", day(2000, 1, 1))}
	}
	s, _ := assemble(t, files, photos)
	var got []string
	for _, a := range s.Albums {
		got = append(got, a.Slug)
	}
	if strings.Join(got, ",") != "new,tie-a,tie-b,old" {
		t.Errorf("order = %v", got)
	}
}

func TestEmptyAlbumErrors(t *testing.T) {
	err := assembleErr(t, config.Site{}, []album.File{{Slug: "empty", Folder: "x"}}, map[string][]SourcePhoto{"empty": {sp("notes.txt", day(2020, 1, 1))}})
	if !strings.Contains(err.Error(), "empty.toml") {
		t.Errorf("err = %v", err)
	}
}

func TestPhotoSlugCollision(t *testing.T) {
	photos := map[string][]SourcePhoto{"a": {sp("DSC_1.jpg", day(2020, 1, 1)), sp("dsc_1.JPG", day(2020, 1, 2))}}
	err := assembleErr(t, config.Site{}, []album.File{{Slug: "a", Folder: "x"}}, photos)
	for _, want := range []string{"a.toml", "DSC_1.jpg", "dsc_1.JPG"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err %q lacks %q", err, want)
		}
	}
}

func TestPhotoSlugOddName(t *testing.T) {
	photos := map[string][]SourcePhoto{"a": {sp("DSC 01434 (2).JPG", day(2020, 1, 1))}}
	s, _ := assemble(t, []album.File{{Slug: "a", Folder: "x"}}, photos)
	if got := s.Albums[0].Photos[0].Slug; got != "dsc-01434-2" {
		t.Errorf("slug = %q", got)
	}
}

func TestPhotoSlugKeepsUnderscore(t *testing.T) {
	photos := map[string][]SourcePhoto{"a": {sp("DSC_0412.jpg", day(2020, 1, 1))}}
	s, _ := assemble(t, []album.File{{Slug: "a", Folder: "x"}}, photos)
	if got := s.Albums[0].Photos[0].Slug; got != "dsc_0412" {
		t.Errorf("slug = %q, want dsc_0412", got)
	}
}

func TestHero(t *testing.T) {
	photos := map[string][]SourcePhoto{
		"nelson": {sp("DSC01433.jpg", day(2018, 1, 1)), sp("DSC01434.jpg", day(2018, 1, 2))},
		"newer":  {sp("N.jpg", day(2020, 1, 1))},
	}
	files := []album.File{{Slug: "nelson", Folder: "Nelson 2018-01-01"}, {Slug: "newer", Folder: "Newer 2026-01-01"}}

	s, _ := assemble(t, files, photos)
	if s.Hero.File != "N.jpg" {
		t.Errorf("default hero = %s", s.Hero.File)
	}

	var w warnings
	s, err := Assemble(config.Site{Hero: "nelson/DSC01434.jpg"}, files, photos, w.add)
	if err != nil {
		t.Fatal(err)
	}
	if s.Hero.File != "DSC01434.jpg" {
		t.Errorf("explicit hero = %s", s.Hero.File)
	}

	for _, bad := range []string{"nelson/missing.jpg", "nope/N.jpg", "noslash"} {
		err := assembleErr(t, config.Site{Hero: bad}, files, photos)
		if !strings.Contains(err.Error(), "hero") {
			t.Errorf("%s: err = %v", bad, err)
		}
	}
}

func TestWarnsWhenNoExposureFields(t *testing.T) {
	photos := map[string][]SourcePhoto{"a": {
		{File: "bare.jpg", Exif: meta.Exif{Taken: day(2020, 1, 1)}},
		{File: "full.jpg", Exif: meta.Exif{Taken: day(2020, 1, 2), ISO: 100}},
	}}
	_, w := assemble(t, []album.File{{Slug: "a", Folder: "x"}}, photos)
	var got []string
	for _, m := range w {
		if strings.Contains(m, "exposure") {
			got = append(got, m)
		}
	}
	if len(got) != 1 || !strings.Contains(got[0], "a.toml") || !strings.Contains(got[0], "bare.jpg") {
		t.Errorf("exposure warnings = %q, want exactly one naming a.toml and bare.jpg", got)
	}
}

func TestWarnsMissingAltOncePerAlbum(t *testing.T) {
	photos := map[string][]SourcePhoto{"a": {
		sp("A.jpg", day(2020, 1, 1)), sp("B.jpg", day(2020, 1, 2)), sp("C.jpg", day(2020, 1, 3)),
	}}
	f := album.File{Slug: "a", Folder: "x", Photos: map[string]album.PhotoText{
		"A.jpg": {Alt: "A described photo."},
		"B.jpg": {Title: "Has a title", Caption: "and a caption"}, // neither counts as alt text
	}}
	_, w := assemble(t, []album.File{f}, photos)
	var alt warnings
	for _, s := range w {
		if strings.Contains(s, "alt text") {
			alt = append(alt, s)
		}
	}
	if len(alt) != 1 {
		t.Fatalf("alt warnings = %q, want exactly one", alt)
	}
	for _, want := range []string{"a.toml", "2 photos", "B.jpg, C.jpg"} {
		if !strings.Contains(alt[0], want) {
			t.Errorf("alt warning %q missing %q", alt[0], want)
		}
	}
	if strings.Contains(alt[0], "A.jpg") {
		t.Errorf("alt warning names A.jpg, which has alt text: %q", alt[0])
	}
}
