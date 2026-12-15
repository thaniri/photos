// Package web holds the site's HTML templates and static assets.
package web

import "embed"

// FS contains templates/*.html, static/* (served under /static/) and
// root/* (served at the site root, e.g. /favicon.ico).
//
//go:embed templates static root
var FS embed.FS
