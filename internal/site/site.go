// Package site assembles the in-memory site model from albums, EXIF and variants.
package site

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/thaniri/photos/internal/album"
	"github.com/thaniri/photos/internal/config"
	"github.com/thaniri/photos/internal/meta"
	"github.com/thaniri/photos/internal/pipeline"
)

// Photo is one published photograph.
type Photo struct {
	Slug, File, Title, Caption, Alt, ExifLine string
	Taken                                     time.Time
	pipeline.Variants
}

// Album is one published album.
type Album struct {
	Slug, Title, Description string
	Date                     time.Time // calendar date, UTC midnight
	Cover                    *Photo
	Photos                   []*Photo // by Taken ascending
}

// Site is the whole portfolio.
type Site struct {
	Config config.Site
	Albums []*Album // newest Date first; tie -> Slug
	Hero   *Photo
}

// SourcePhoto is everything Assemble needs per photo, gathered by the build command.
type SourcePhoto struct {
	File     string
	Exif     meta.Exif
	ModTime  time.Time
	Variants pipeline.Variants
}

// Assemble builds the site model. photos is keyed by album Slug. Warnings
// never fail the build; errors name the offending album file.
func Assemble(cfg config.Site, files []album.File, photos map[string][]SourcePhoto, warn func(string)) (*Site, error) {
	seen := map[string]bool{}
	warnOnce := func(msg string) {
		if !seen[msg] {
			seen[msg] = true
			warn(msg)
		}
	}
	s := &Site{Config: cfg}
	for _, f := range files {
		a, err := assembleAlbum(cfg, f, photos[f.Slug], warnOnce)
		if err != nil {
			return nil, err
		}
		s.Albums = append(s.Albums, a)
	}
	sort.SliceStable(s.Albums, func(i, j int) bool {
		a, b := s.Albums[i], s.Albums[j]
		if !a.Date.Equal(b.Date) {
			return a.Date.After(b.Date)
		}
		return a.Slug < b.Slug
	})
	if cfg.Hero != "" {
		hero, err := findHero(s, cfg.Hero)
		if err != nil {
			return nil, err
		}
		s.Hero = hero
	} else if len(s.Albums) > 0 {
		s.Hero = s.Albums[0].Cover
	}
	return s, nil
}

// findHero resolves site.toml's "<album-slug>/<FILE.jpg>".
func findHero(s *Site, ref string) (*Photo, error) {
	slug, file, ok := strings.Cut(ref, "/")
	if !ok {
		return nil, fmt.Errorf("site.toml: hero %q must look like \"<album-slug>/<FILE.jpg>\"", ref)
	}
	for _, a := range s.Albums {
		if a.Slug == slug {
			if p := byFile(a, file); p != nil {
				return p, nil
			}
			break
		}
	}
	return nil, fmt.Errorf("site.toml: hero %q matches no published photo", ref)
}

func assembleAlbum(cfg config.Site, f album.File, src []SourcePhoto, warn func(string)) (*Album, error) {
	name := f.Slug + ".toml"
	a := &Album{Slug: f.Slug, Title: f.Title, Description: f.Description}
	if a.Title == "" {
		a.Title = album.TitleFromFolder(f.Folder)
	}
	for _, sp := range src {
		if !album.IsJPEG(sp.File) {
			continue
		}
		p := &Photo{
			Slug:     album.PhotoSlug(sp.File),
			File:     sp.File,
			Taken:    sp.Exif.Taken,
			ExifLine: ExifLine(sp.Exif, cfg, warn),
			Variants: sp.Variants,
		}
		if sp.Exif.FNumber == 0 && sp.Exif.ExposureTime == 0 && sp.Exif.ISO == 0 {
			warn(fmt.Sprintf("%s: %s has no exposure fields (aperture, shutter, ISO); leaving out its shooting-details line", name, sp.File))
		}
		if p.Taken.IsZero() {
			warn(fmt.Sprintf("%s: %s has no capture date; using file modification time", name, sp.File))
			p.Taken = sp.ModTime
		}
		if t, ok := f.Photos[sp.File]; ok {
			p.Title, p.Caption, p.Alt = t.Title, t.Caption, t.Alt
		}
		a.Photos = append(a.Photos, p)
	}
	if len(a.Photos) == 0 {
		return nil, fmt.Errorf("%s: album has no photos in folder %q", name, f.Folder)
	}
	sort.SliceStable(a.Photos, func(i, j int) bool {
		p, q := a.Photos[i], a.Photos[j]
		if !p.Taken.Equal(q.Taken) {
			return p.Taken.Before(q.Taken)
		}
		return p.File < q.File
	})

	slugs := map[string]string{}
	for _, p := range a.Photos {
		if other, dup := slugs[p.Slug]; dup {
			return nil, fmt.Errorf("%s: %s and %s both become slug %q; rename one", name, other, p.File, p.Slug)
		}
		slugs[p.Slug] = p.File
	}

	var noAlt []string
	for _, p := range a.Photos {
		if p.Alt == "" {
			noAlt = append(noAlt, p.File)
		}
	}
	if len(noAlt) > 0 {
		what := fmt.Sprintf("%d photos have", len(noAlt))
		if len(noAlt) == 1 {
			what = "1 photo has"
		}
		warn(fmt.Sprintf("%s: %s no alt text (screen readers get a generic description): %s",
			name, what, strings.Join(noAlt, ", ")))
	}

	for key := range f.Photos {
		if byFile(a, key) == nil {
			warn(fmt.Sprintf("%s: [photos] entry %q matches no photo in the folder", name, key))
		}
	}

	a.Cover = a.Photos[0]
	if f.Cover != "" {
		if a.Cover = byFile(a, f.Cover); a.Cover == nil {
			return nil, fmt.Errorf("%s: cover %q matches no photo in the folder", name, f.Cover)
		}
	}

	switch {
	case !f.Date.IsZero():
		a.Date = calendarDate(f.Date)
	default:
		if d, ok := album.FolderDate(f.Folder); ok {
			a.Date = calendarDate(d)
		} else {
			a.Date = calendarDate(a.Photos[len(a.Photos)-1].Taken)
		}
	}
	return a, nil
}

func byFile(a *Album, file string) *Photo {
	for _, p := range a.Photos {
		if p.File == file {
			return p
		}
	}
	return nil
}

// calendarDate keeps t's wall-clock year, month and day at UTC midnight so
// folder dates (UTC), TOML dates (local) and EXIF times compare consistently.
func calendarDate(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
