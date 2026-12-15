package render

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/thaniri/photos/internal/config"
	"github.com/thaniri/photos/internal/pipeline"
	"github.com/thaniri/photos/internal/site"
)

const fontStack = `-apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, Oxygen-Sans, Ubuntu, Cantarell, 'Open Sans', 'Helvetica Neue', sans-serif`

func variants(name string, tw, th, mw, mh, fw, fh int) pipeline.Variants {
	return pipeline.Variants{
		Thumb:  pipeline.Variant{URL: "/img/" + name + "-thumb.jpg", W: tw, H: th},
		Mobile: pipeline.Variant{URL: "/img/" + name + "-mobile.jpg", W: mw, H: mh},
		Full:   pipeline.Variant{URL: "/img/" + name + "-full.jpg", W: fw, H: fh},
	}
}

// testSite has album "a" (landscape, portrait, small source) and album "b".
func testSite() *site.Site {
	p1 := &site.Photo{Slug: "p1", File: "P1.jpg", Title: "Lake", Alt: "A frozen lake below dark peaks.", ExifLine: "Sony α7 III · 17mm",
		Variants: variants("p1", 600, 338, 1280, 720, 2560, 1440)}
	p2 := &site.Photo{Slug: "p2", File: "P2.jpg", Caption: "<script>alert(1)</script>",
		Variants: variants("p2", 338, 600, 720, 1280, 1440, 2560)}
	p3 := &site.Photo{Slug: "p3", File: "P3.jpg",
		Variants: variants("h", 600, 400, 1000, 667, 1000, 667)}
	q1 := &site.Photo{Slug: "q1", File: "Q1.jpg", ExifLine: "Sony α7 III",
		Variants: variants("q1", 600, 400, 1280, 853, 2560, 1707)}
	a := &site.Album{Slug: "a", Title: "Nelson", Description: "Snow.",
		Date: time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC), Cover: p1, Photos: []*site.Photo{p1, p2, p3}}
	b := &site.Album{Slug: "b", Title: "Older",
		Date: time.Date(2025, 1, 5, 0, 0, 0, 0, time.UTC), Cover: q1, Photos: []*site.Photo{q1}}
	return &site.Site{
		Config: config.Site{Title: "Marek Slabicki", BlogURL: "https://thaniri.ca",
			Author: "Jane Doe", Links: []config.Link{{Label: "Mastodon", URL: "https://example.social/@jane"}}},
		Albums: []*site.Album{a, b},
		Hero:   p1,
	}
}

func write(t *testing.T) string {
	t.Helper()
	out := t.TempDir()
	if err := Write(out, testSite()); err != nil {
		t.Fatal(err)
	}
	return out
}

func read(t *testing.T, out, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(out, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func mustContain(t *testing.T, name, s string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			t.Errorf("%s: missing %q", name, sub)
		}
	}
}

func mustNotContain(t *testing.T, name, s string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			t.Errorf("%s: unexpectedly contains %q", name, sub)
		}
	}
}

func TestWriteFileTree(t *testing.T) {
	out := t.TempDir()
	// A previous build's output: marked, with stale pages and an image.
	for _, f := range []string{Marker, "old.html", "album/gone/index.html", "img/keep.jpg"} {
		p := filepath.Join(out, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := Write(out, testSite()); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"index.html", "404.html", "static/site.css",
		"album/a/index.html", "album/b/index.html",
		"album/a/p1/index.html", "album/a/p1/overlay.html",
		"album/a/p2/index.html", "album/a/p2/overlay.html",
		"album/a/p3/index.html", "album/a/p3/overlay.html",
		"album/b/q1/index.html", "album/b/q1/overlay.html",
		"robots.txt",
		"img/keep.jpg", Marker,
	}
	for _, f := range want {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Errorf("missing %s: %v", f, err)
		}
	}
	for _, f := range []string{"old.html", "album/gone"} {
		if _, err := os.Stat(filepath.Join(out, f)); !os.IsNotExist(err) {
			t.Errorf("stale %s survived Write (err=%v)", f, err)
		}
	}
}

func TestAlbumPageCells(t *testing.T) {
	out := write(t)
	page := read(t, out, "album/a/index.html")
	mustContain(t, "album page", page,
		`href="/album/a/p1/"`, `style="--ar: 1.7778"`, `loading="lazy"`,
		`width="600" height="338"`,
		`style="--ar: 0.5625"`, `width="338" height="600"`, // portrait
		`<title>Nelson — Marek Slabicki</title>`,
		`alt="A frozen lake below dark peaks."`, `alt="Nelson photo 2"`, `alt="Nelson photo 3"`,
		`Snow.`, `3 photos`, `Oct 2026`,
	)
}

func TestSrcsetMatchesVariantWidths(t *testing.T) {
	out := write(t)
	frag := read(t, out, "album/a/p3/overlay.html")
	mustContain(t, "p3 overlay", frag,
		`srcset="/img/h-mobile.jpg 1000w, /img/h-full.jpg 1000w"`,
		`src="/img/h-mobile.jpg"`, `width="1000" height="667"`, `sizes="100vw"`)
}

func TestPermalinkHasOverlayOpen(t *testing.T) {
	out := write(t)
	page := read(t, out, "album/a/p1/index.html")
	mustContain(t, "permalink", page,
		`href="/album/a/p2/"`, `class="grid"`, `<title>Nelson — Marek Slabicki</title>`)
	i := strings.Index(page, `id="overlay"`)
	if i < 0 {
		t.Fatal("permalink: no #overlay")
	}
	if !strings.Contains(page[i:], `class="overlay"`) {
		t.Error(`permalink: class="overlay" not inside #overlay`)
	}
	// The plain album page has an empty overlay container.
	album := read(t, out, "album/a/index.html")
	mustContain(t, "album page", album, `<div id="overlay"></div>`)
	mustNotContain(t, "album page", album, `class="overlay"`)
}

func TestOverlayFragmentPrevNext(t *testing.T) {
	out := write(t)
	first := read(t, out, "album/a/p1/overlay.html")
	mid := read(t, out, "album/a/p2/overlay.html")
	last := read(t, out, "album/a/p3/overlay.html")
	only := read(t, out, "album/b/q1/overlay.html")

	mustContain(t, "first", first, `class="next" href="/album/a/p2/"`, `data-album="/album/a/"`,
		`data-preload="/img/p2-mobile.jpg 720w, /img/p2-full.jpg 1440w"`, `<a class="close" href="/album/a/"`, "✕")
	mustNotContain(t, "first", first, `class="prev"`, "<html")
	mustContain(t, "mid", mid, `class="prev" href="/album/a/p1/"`, `class="next" href="/album/a/p3/"`,
		`data-preload="/img/p1-mobile.jpg 1280w, /img/p1-full.jpg 2560w|/img/h-mobile.jpg 1000w, /img/h-full.jpg 1000w"`)
	mustContain(t, "last", last, `class="prev" href="/album/a/p2/"`)
	mustNotContain(t, "last", last, `class="next"`)
	mustNotContain(t, "only", only, `class="prev"`, `class="next"`)
	mustContain(t, "only", only, `data-preload=""`)
}

func TestOverlayOmitsEmptyText(t *testing.T) {
	out := write(t)
	// p3 has no title, caption or exif line: no empty text elements.
	frag := read(t, out, "album/a/p3/overlay.html")
	mustNotContain(t, "p3 overlay", frag, "<figcaption", `class="caption"`, `class="exif"`, `class="title"`)
	// q1 has an exif line only.
	frag = read(t, out, "album/b/q1/overlay.html")
	mustContain(t, "q1 overlay", frag, `<p class="exif">Sony α7 III</p>`)
	mustNotContain(t, "q1 overlay", frag, `class="caption"`, `class="title"`)
}

func TestCaptionEscaped(t *testing.T) {
	out := write(t)
	frag := read(t, out, "album/a/p2/overlay.html")
	mustContain(t, "p2 overlay", frag, "&lt;script&gt;")
	mustNotContain(t, "p2 overlay", frag, "<script>")
}

func TestIndexPage(t *testing.T) {
	out := write(t)
	page := read(t, out, "index.html")
	mustContain(t, "index", page,
		`<html lang="en">`, `<body hx-boost="true">`, `<title>Marek Slabicki</title>`,
		`MAREK SLABICKI`, `href="https://thaniri.ca"`,
		`loading="eager"`, `fetchpriority="high"`,
		`srcset="/img/p1-mobile.jpg 1280w, /img/p1-full.jpg 2560w"`,
		`href="/album/a/"`, `href="/album/b/"`, `3 photos`, `1 photo<`, `Oct 2026`, `Jan 2025`,
		`/img/q1-thumb.jpg`, `<div id="overlay"></div>`,
	)
	// Albums appear in model order (newest first).
	if strings.Index(page, `href="/album/a/"`) > strings.Index(page, `href="/album/b/"`) {
		t.Error("index: album order not preserved")
	}
}

func TestFooter(t *testing.T) {
	year := fmt.Sprint(time.Now().Year())
	cases := []struct {
		name   string
		author string
		links  []config.Link
		want   string // "" = no footer at all
	}{
		{"author and links", "Jane Doe",
			[]config.Link{{Label: "Mastodon", URL: "https://example.social/@jane"}, {Label: "Email", URL: "mailto:jane@example.com"}},
			`<footer class="site-footer">© ` + year + ` Jane Doe · <a href="https://example.social/@jane" rel="me">Mastodon</a> · <a href="mailto:jane@example.com" rel="me">Email</a></footer>`},
		{"author only", "Jane Doe", nil, `<footer class="site-footer">© ` + year + ` Jane Doe</footer>`},
		{"links only", "", []config.Link{{Label: "Mastodon", URL: "https://example.social/@jane"}},
			`<footer class="site-footer"><a href="https://example.social/@jane" rel="me">Mastodon</a></footer>`},
		{"neither", "", nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := testSite()
			s.Config.Author, s.Config.Links = c.author, c.links
			out := t.TempDir()
			if err := Write(out, s); err != nil {
				t.Fatal(err)
			}
			page := read(t, out, "index.html")
			if c.want == "" {
				mustNotContain(t, "index", page, "<footer")
				return
			}
			mustContain(t, "index", page, c.want)
		})
	}
}

// rootDir makes a root_dir with the given files ("dir/" makes a folder).
func rootDir(t *testing.T, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range files {
		p := filepath.Join(dir, filepath.FromSlash(f))
		if strings.HasSuffix(f, "/") {
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(f), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestRootDirCopiedAndIconsLinked(t *testing.T) {
	s := testSite()
	s.Config.RootDir = rootDir(t, "favicon.ico", "favicon-32x32.png", "favicon.svg",
		"apple-touch-icon.png", "humans.txt", ".DS_Store", ".git/config", ".well-known/security.txt", "extra/notes.txt")
	out := t.TempDir()
	if err := Write(out, s); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"favicon.ico", "favicon-32x32.png", "favicon.svg", "apple-touch-icon.png",
		"humans.txt", ".well-known/security.txt", "extra/notes.txt"} {
		if got := read(t, out, f); got != f {
			t.Errorf("%s = %q, want the root_dir file", f, got)
		}
	}
	for _, f := range []string{".DS_Store", ".git"} {
		if _, err := os.Stat(filepath.Join(out, f)); !os.IsNotExist(err) {
			t.Errorf("hidden %s was copied (err=%v)", f, err)
		}
	}
	links := []string{
		`<link rel="icon" href="/favicon-32x32.png" type="image/png" sizes="32x32">`,
		`<link rel="icon" href="/favicon.ico">`,
		`<link rel="icon" href="/favicon.svg" type="image/svg&#43;xml">`, // html/template escapes the +
		`<link rel="apple-touch-icon" href="/apple-touch-icon.png">`,
	}
	for _, f := range []string{"index.html", "404.html", "album/a/index.html", "album/a/p1/index.html"} {
		page := read(t, out, f)
		mustContain(t, f, page, links...)
		mustNotContain(t, f, page, `href="/humans.txt"`)
	}
}

func TestNoRootDirNoIcons(t *testing.T) {
	out := write(t)
	mustNotContain(t, "index", read(t, out, "index.html"), `rel="icon"`)
}

func TestRootDirErrors(t *testing.T) {
	cases := map[string]string{
		"missing":       filepath.Join(t.TempDir(), "nope"),
		"replaces page": rootDir(t, "index.html"),
		"replaces dir":  rootDir(t, "img/"),
	}
	for name, dir := range cases {
		t.Run(name, func(t *testing.T) {
			s := testSite()
			s.Config.RootDir = dir
			err := Write(t.TempDir(), s)
			if err == nil || !strings.Contains(err.Error(), "root_dir") {
				t.Fatalf("err = %v, want a root_dir error", err)
			}
		})
	}
}

func TestNotFoundPage(t *testing.T) {
	out := write(t)
	mustContain(t, "404", read(t, out, "404.html"), `<html lang="en">`, `href="/"`)
}

func TestFontStack(t *testing.T) {
	out := write(t)
	mustContain(t, "site.css", read(t, out, "static/site.css"), fontStack)
}

func TestWriteRefusesUnmarkedDir(t *testing.T) {
	out := t.TempDir()
	precious := filepath.Join(out, "precious.txt")
	if err := os.WriteFile(precious, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := Write(out, testSite())
	if err == nil || !strings.Contains(err.Error(), Marker) {
		t.Fatalf("err = %v, want refusal mentioning %s", err, Marker)
	}
	if _, err := os.Stat(precious); err != nil {
		t.Errorf("precious.txt was touched: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "index.html")); !os.IsNotExist(err) {
		t.Errorf("Write wrote into an unmarked dir (err=%v)", err)
	}
}

func TestWriteFreshDirGetsMarker(t *testing.T) {
	for name, out := range map[string]string{
		"missing": filepath.Join(t.TempDir(), "public"),
		"empty":   t.TempDir(),
	} {
		if err := Write(out, testSite()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := os.Stat(filepath.Join(out, Marker)); err != nil {
			t.Errorf("%s: no marker: %v", name, err)
		}
		// A second Write into the now-marked dir succeeds.
		if err := Write(out, testSite()); err != nil {
			t.Errorf("%s: rewrite: %v", name, err)
		}
	}
}

func TestHtmxAttributes(t *testing.T) {
	out := write(t)
	album := read(t, out, "album/a/index.html")
	mustContain(t, "album cells", album,
		`<a class="cell" href="/album/a/p1/" hx-get="/album/a/p1/overlay.html" hx-target="#overlay" hx-swap="innerHTML" hx-push-url="/album/a/p1/"`,
		`hx-get="/album/a/p3/overlay.html" hx-target="#overlay" hx-swap="innerHTML" hx-push-url="/album/a/p3/"`,
	)

	mid := read(t, out, "album/a/p2/overlay.html")
	mustContain(t, "mid overlay", mid,
		`<a class="prev" href="/album/a/p1/" hx-get="/album/a/p1/overlay.html" hx-target="#overlay" hx-swap="innerHTML" hx-replace-url="/album/a/p1/" data-nav="prev"`,
		`<a class="next" href="/album/a/p3/" hx-get="/album/a/p3/overlay.html" hx-target="#overlay" hx-swap="innerHTML" hx-replace-url="/album/a/p3/" data-nav="next"`,
	)
	// Prev/next replace the URL so Back closes the overlay; only cells push.
	mustNotContain(t, "mid overlay", mid, "hx-push-url")
	// The close link stays a plain link; site.js handles it.
	mustContain(t, "mid overlay", mid, `<a class="close" href="/album/a/" aria-label="Close">`)

	// Permalink pages carry the same overlay markup inside #overlay.
	mustContain(t, "permalink", read(t, out, "album/a/p2/index.html"),
		`hx-replace-url="/album/a/p3/" data-nav="next"`)

	scripts := []string{
		`<script src="/static/htmx.min.js" defer></script>`,
		`<script src="/static/site.js" defer></script>`,
	}
	for _, rel := range []string{"index.html", "404.html", "album/a/index.html", "album/a/p1/index.html"} {
		mustContain(t, rel, read(t, out, rel), scripts...)
	}

	htmx := read(t, out, "static/htmx.min.js")
	if len(htmx) <= 40*1024 {
		t.Errorf("static/htmx.min.js is %d bytes, want > 40 KB", len(htmx))
	}
	mustContain(t, "htmx.min.js", htmx, "htmx", `version:"2.0.4"`)
}

func TestSiteJS(t *testing.T) {
	out := write(t)
	js := read(t, out, "static/site.js")
	if n := strings.Count(js, "\n"); n >= 130 {
		t.Errorf("static/site.js is %d lines, want under 130", n)
	}
	mustContain(t, "site.js", js, "overlay-open", "htmx:pushedIntoHistory", "htmx:historyRestore", "data-preload",
		".inert = open", ".focus()")
}

// Alt text is its own field: the visible title and caption are never
// repeated to screen-reader users.
func TestAltNeverReusesTitleOrCaption(t *testing.T) {
	s := testSite()
	q1 := s.Albums[1].Photos[0]
	q1.Title, q1.Caption = "Old title", "Old caption" // visible text, no alt
	out := t.TempDir()
	if err := Write(out, s); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"album/a/index.html", "album/a/p1/overlay.html", "album/a/p2/overlay.html",
		"album/b/index.html", "album/b/q1/overlay.html", "index.html"} {
		page := read(t, out, rel)
		for _, bad := range []string{`alt="Lake"`, `alt="Old title"`, `alt="Old caption"`, `alt="&lt;script&gt;`} {
			if strings.Contains(page, bad) {
				t.Errorf("%s contains %s", rel, bad)
			}
		}
	}
	mustContain(t, "album b", read(t, out, "album/b/index.html"), `alt="Older photo 1"`)
	mustContain(t, "p1 overlay", read(t, out, "album/a/p1/overlay.html"), `alt="A frozen lake below dark peaks."`)
	mustContain(t, "q1 overlay", read(t, out, "album/b/q1/overlay.html"), `<p class="title">Old title</p>`, `<p class="caption">Old caption</p>`)
}

// The album description is a paragraph below the photo grid.
func TestAlbumDescriptionBelowGrid(t *testing.T) {
	out := write(t)
	page := read(t, out, "album/a/index.html")
	grid := strings.Index(page, `class="grid"`)
	desc := strings.Index(page, `<div class="description"><p>Snow.</p></div>`)
	if grid < 0 || desc < 0 {
		t.Fatalf("grid at %d, description at %d", grid, desc)
	}
	if desc < grid {
		t.Errorf("description (at %d) comes before the grid (at %d)", desc, grid)
	}
	if last := strings.LastIndex(page, `class="cell"`); desc < last {
		t.Errorf("description (at %d) comes before the last photo (at %d)", desc, last)
	}
	// Album b has no description: no empty paragraph.
	mustNotContain(t, "album b", read(t, out, "album/b/index.html"), `class="description"`)
}

func TestParagraphs(t *testing.T) {
	cases := []struct {
		in   string
		want [][]string
	}{
		{"", nil},
		{"   \n\n ", nil},
		{"One line.", [][]string{{"One line."}}},
		{"First.\n\nSecond.", [][]string{{"First."}, {"Second."}}},
		{"Line one\nline two", [][]string{{"Line one", "line two"}}},
		{"\nA\r\nB\r\n\r\n\n  \nC  \n", [][]string{{"A", "B"}, {"C"}}},
	}
	for _, c := range cases {
		if got := paragraphs(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("paragraphs(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// A blank line starts a new paragraph; a single newline is a line break.
func TestAlbumDescriptionMultiline(t *testing.T) {
	s := testSite()
	s.Albums[0].Description = "Three days in <Valhalla>.\n\nWe camped below Lucifer Peak.\nThe smoke cleared."
	out := t.TempDir()
	if err := Write(out, s); err != nil {
		t.Fatal(err)
	}
	mustContain(t, "album a", read(t, out, "album/a/index.html"),
		`<div class="description"><p>Three days in &lt;Valhalla&gt;.</p><p>We camped below Lucifer Peak.<br>The smoke cleared.</p></div>`)
}

func writeSite(t *testing.T, s *site.Site) string {
	t.Helper()
	out := t.TempDir()
	if err := Write(out, s); err != nil {
		t.Fatal(err)
	}
	return out
}

func sharedSite() *site.Site {
	s := testSite()
	s.Config.BaseURL = "https://photos.example/"
	s.Config.Description = "Photos by Marek."
	return s
}

func TestLinkPreviewIndex(t *testing.T) {
	out := writeSite(t, sharedSite())
	mustContain(t, "index.html", read(t, out, "index.html"),
		`<meta name="description" content="Photos by Marek.">`,
		`<link rel="canonical" href="https://photos.example/">`,
		`<meta property="og:title" content="Marek Slabicki">`,
		`<meta property="og:url" content="https://photos.example/">`,
		`<meta property="og:image" content="https://photos.example/img/p1-mobile.jpg">`,
		`<meta property="og:image:width" content="1280">`,
		`<meta property="og:image:height" content="720">`,
		`<meta property="og:image:alt" content="A frozen lake below dark peaks.">`,
		`<meta name="twitter:card" content="summary_large_image">`)
}

func TestLinkPreviewAlbumAndPhoto(t *testing.T) {
	out := writeSite(t, sharedSite())
	album := read(t, out, "album/a/index.html")
	mustContain(t, "album a", album,
		`<meta name="description" content="Snow.">`,
		`<meta property="og:title" content="Nelson">`,
		`<meta property="og:url" content="https://photos.example/album/a/">`,
		`<meta property="og:image" content="https://photos.example/img/p1-mobile.jpg">`)
	// No album description: falls back to the site's.
	mustContain(t, "album b", read(t, out, "album/b/index.html"),
		`<meta name="description" content="Photos by Marek.">`,
		`<meta property="og:image" content="https://photos.example/img/q1-mobile.jpg">`)
	// A photo with a title uses it; its preview image is the photo itself.
	mustContain(t, "p1", read(t, out, "album/a/p1/index.html"),
		`<meta property="og:title" content="Lake">`,
		`<meta property="og:url" content="https://photos.example/album/a/p1/">`,
		`<meta property="og:image" content="https://photos.example/img/p1-mobile.jpg">`,
		`<meta name="description" content="Snow.">`)
	// Untitled photo: album title; the caption is escaped.
	p2 := read(t, out, "album/a/p2/index.html")
	mustContain(t, "p2", p2,
		`<meta property="og:title" content="Nelson">`,
		`<meta property="og:image" content="https://photos.example/img/p2-mobile.jpg">`,
		`<meta property="og:image:width" content="720">`,
		`content="&lt;script&gt;alert(1)&lt;/script&gt;"`)
	mustNotContain(t, "p2", p2, "<script>alert(1)")
}

func TestLinkPreviewNeedsBaseURL(t *testing.T) {
	out := write(t) // testSite has no base_url
	for _, f := range []string{"index.html", "album/a/index.html", "album/a/p1/index.html"} {
		mustNotContain(t, f, read(t, out, f), "og:", "canonical")
	}
	out = writeSite(t, sharedSite())
	mustNotContain(t, "404.html", read(t, out, "404.html"), "og:", "canonical", `name="description"`)
}

func TestSummary(t *testing.T) {
	if got := summary("One line.\nTwo.\n\nThree.", 200); got != "One line. Two. Three." {
		t.Errorf("summary flattened = %q", got)
	}
	got := summary("alpha beta gamma, delta", 18)
	if got != "alpha beta gamma…" {
		t.Errorf("summary cut = %q", got)
	}
}

func TestRobots(t *testing.T) {
	robots := read(t, write(t), "robots.txt")
	mustContain(t, "robots.txt", robots,
		"User-agent: GPTBot\n", "User-agent: ClaudeBot\n", "User-agent: Google-Extended\n",
		"User-agent: CCBot\n", "User-agent: img2dataset\nUser-agent: PanguBot\nDisallow: /\n",
		"User-agent: *\nDisallow: /album/*/overlay.html\n")
	// Search engines stay allowed: no blanket Disallow for everyone.
	if i := strings.Index(robots, "User-agent: *"); strings.Contains(robots[i:], "Disallow: /\n") {
		t.Error("robots.txt disallows the whole site for every crawler")
	}
	for _, bot := range []string{"Googlebot", "Bingbot", "Applebot\n"} {
		mustNotContain(t, "robots.txt", robots, "User-agent: "+bot)
	}
}

func TestSitemap(t *testing.T) {
	out := writeSite(t, sharedSite())
	sm := read(t, out, "sitemap.xml")
	mustContain(t, "sitemap.xml", sm,
		`<?xml version="1.0" encoding="UTF-8"?>`,
		`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:image="http://www.google.com/schemas/sitemap-image/1.1">`,
		"<loc>https://photos.example/</loc>",
		"<loc>https://photos.example/album/a/</loc>",
		"<loc>https://photos.example/album/b/</loc>",
		"<loc>https://photos.example/album/a/p2/</loc>",
		"<image:image>\n      <image:loc>https://photos.example/img/p2-full.jpg</image:loc>\n    </image:image>",
		"<loc>https://photos.example/album/b/q1/</loc>")
	mustNotContain(t, "sitemap.xml", sm, "overlay.html", "404", "thumb", "mobile", "<image:image></image:image>")
	if n := strings.Count(sm, "<image:loc>"); n != 4 {
		t.Errorf("sitemap has %d images, want 4 (one per photo page)", n)
	}
	if n := strings.Count(sm, "<url>"); n != 7 { // index, 2 albums, 4 photos
		t.Errorf("sitemap has %d urls, want 7", n)
	}
	var doc struct {
		URLs []struct {
			Loc string `xml:"loc"`
		} `xml:"url"`
	}
	if err := xml.Unmarshal([]byte(sm), &doc); err != nil || len(doc.URLs) != 7 {
		t.Errorf("sitemap.xml does not parse to 7 urls: %v", err)
	}
	mustContain(t, "robots.txt", read(t, out, "robots.txt"), "\nSitemap: https://photos.example/sitemap.xml\n")
}

func TestSitemapNeedsBaseURL(t *testing.T) {
	out := write(t)
	if _, err := os.Stat(filepath.Join(out, "sitemap.xml")); !os.IsNotExist(err) {
		t.Errorf("sitemap.xml written without base_url (err=%v)", err)
	}
	mustNotContain(t, "robots.txt", read(t, out, "robots.txt"), "Sitemap:")
}

// The open photo is a modal dialog that can take focus, and knows its own
// URL so site.js can return focus to its grid cell on close.
func TestOverlayIsDialog(t *testing.T) {
	out := write(t)
	want := `<div class="overlay" role="dialog" aria-modal="true" aria-label="Photo" tabindex="-1" data-album="/album/a/" data-url="/album/a/p2/"`
	mustContain(t, "p2 overlay.html", read(t, out, "album/a/p2/overlay.html"), want)
	mustContain(t, "p2 index.html", read(t, out, "album/a/p2/index.html"), want)
}
