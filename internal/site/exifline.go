package site

import (
	"fmt"
	"math"
	"strings"

	"github.com/thaniri/photos/internal/config"
	"github.com/thaniri/photos/internal/meta"
)

// ExifLine renders the shooting-details line, omitting missing parts. An
// unmapped camera is shown as "Make Model" and reported through warn.
func ExifLine(e meta.Exif, cfg config.Site, warn func(string)) string {
	var parts []string
	if c := cameraName(e, cfg, warn); c != "" {
		parts = append(parts, c)
	}
	if e.LensModel != "" {
		if name, ok := cfg.Lenses[e.LensModel]; ok {
			parts = append(parts, name)
		} else {
			parts = append(parts, e.LensModel)
		}
	}
	if e.FocalLength > 0 {
		parts = append(parts, fmt.Sprintf("%gmm", math.Round(e.FocalLength*10)/10))
	}
	if e.FNumber > 0 {
		parts = append(parts, fmt.Sprintf("f/%g", e.FNumber))
	}
	if e.ExposureTime > 0 {
		parts = append(parts, shutter(e.ExposureTime))
	}
	if e.ISO > 0 {
		parts = append(parts, fmt.Sprintf("ISO %d", e.ISO))
	}
	return strings.Join(parts, " · ")
}

func cameraName(e meta.Exif, cfg config.Site, warn func(string)) string {
	key := strings.TrimSpace(e.Make + " " + e.Model)
	if key == "" {
		return ""
	}
	if name, ok := cfg.Cameras[key]; ok {
		return name
	}
	display := key
	if e.Make != "" && strings.HasPrefix(e.Model, e.Make) {
		display = strings.TrimSpace(e.Model)
	}
	warn(fmt.Sprintf("camera %q is not in site.toml [cameras]; showing %q", key, display))
	return display
}

func shutter(t float64) string {
	if t < 1 {
		n := math.Round(1 / t)
		if n >= 1 && math.Abs(1/t-n)/n <= 0.01 {
			return fmt.Sprintf("1/%.0fs", n)
		}
	}
	return fmt.Sprintf("%gs", t)
}
