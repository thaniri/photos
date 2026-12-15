// Package web holds the site's HTML templates and static assets.
package web

import "embed"

// FS contains templates/*.html and static/* (served under /static/).
// Site-specific files served at the root, such as favicons, are not here:
// they come from site.toml's root_dir.
//
//go:embed templates static
var FS embed.FS
