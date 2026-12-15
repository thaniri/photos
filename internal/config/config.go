// Package config loads site.toml.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// Site is the contents of site.toml.
type Site struct {
	Source      string            `toml:"source"` // ~ expanded to $HOME on load
	Title       string            `toml:"title"`
	Description string            `toml:"description"` // front page's search/preview text; album fallback
	BaseURL     string            `toml:"base_url"`
	BlogURL     string            `toml:"blog_url"`
	Author      string            `toml:"author"`   // footer copyright holder; no copyright line when empty
	Links       []Link            `toml:"links"`    // footer links, e.g. social profiles
	RootDir     string            `toml:"root_dir"` // files copied to the site root, e.g. favicons; relative to site.toml
	Hero        string            `toml:"hero"`     // "<album-slug>/<FILE.jpg>" or ""
	Cameras     map[string]string `toml:"cameras"`  // "SONY ILCE-7M3" -> "Sony α7 III"
	Lenses      map[string]string `toml:"lenses"`   // LensModel -> display name
}

// Link is one footer link, from a [[links]] table.
type Link struct {
	Label string `toml:"label"`
	URL   string `toml:"url"`
}

// Load reads and validates the site config at path.
func Load(path string) (Site, error) {
	var s Site
	if _, err := toml.DecodeFile(path, &s); err != nil {
		return Site{}, fmt.Errorf("%s: %w", path, err)
	}
	if s.Source == "" {
		return Site{}, fmt.Errorf("%s: missing required key \"source\"", path)
	}
	s.Source = expandHome(s.Source)
	if s.RootDir != "" {
		s.RootDir = expandHome(s.RootDir)
		if !filepath.IsAbs(s.RootDir) {
			s.RootDir = filepath.Join(filepath.Dir(path), s.RootDir)
		}
	}
	return s, nil
}

// expandHome turns a leading ~ into $HOME.
func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		return filepath.Join(os.Getenv("HOME"), p[1:])
	}
	return p
}
