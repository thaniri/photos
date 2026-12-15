// Package render writes the site's HTML pages and static assets.
package render

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"html/template"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	texttemplate "text/template"
	"time"

	"github.com/thaniri/photos/internal/site"
	"github.com/thaniri/photos/web"
)

// Marker is the file that marks a directory as photos build output.
const Marker = ".photos-output"

// page is the data every full HTML page is rendered with.
type page struct {
	Site    *site.Site
	Title   string
	Year    int
	Path    string       // the page's own URL path; "" for the 404 page
	Share   string       // title in link previews, without the site-name suffix
	Desc    string       // meta description and link-preview text
	Preview *photoView   // link-preview image
	Hero    *photoView   // index
	Albums  []*albumView // index
	Album   *albumView   // album and permalink pages
	Overlay *photoView   // permalink pages: the overlay rendered open
	Icons   []icon       // <link> tags for the icons in root_dir
}

// icon is a <link rel="icon"> (or apple-touch-icon) for a file in root_dir.
type icon struct{ Rel, Href, Type, Sizes string }

type albumView struct {
	*site.Album
	URL    string
	Photos []*photoView
	Cover  *photoView
}

type photoView struct {
	*site.Photo
	Album      *albumView
	URL        string // permalink
	Alt        string
	Prev, Next *photoView
}

// Srcset lists the mobile and full variants with their real widths.
func (p *photoView) Srcset() template.Srcset {
	return template.Srcset(fmt.Sprintf("%s %dw, %s %dw", p.Mobile.URL, p.Mobile.W, p.Full.URL, p.Full.W))
}

// AR is the photo's aspect ratio (width / height) to 4 decimals.
func (p *photoView) AR() string {
	return fmt.Sprintf("%.4f", float64(p.Full.W)/float64(p.Full.H))
}

// Preload is the neighbouring photos' srcsets, separated by "|" (which
// never occurs in a srcset of /img/ URLs), so site.js can preload the same
// candidate the browser will pick when the overlay shows that photo.
func (p *photoView) Preload() string {
	var sets []string
	for _, n := range []*photoView{p.Prev, p.Next} {
		if n != nil {
			sets = append(sets, string(n.Srcset()))
		}
	}
	return strings.Join(sets, "|")
}

// Abs turns a site path into an absolute URL on base_url, or "" when
// base_url is unset: link previews need absolute URLs.
func (p page) Abs(rel string) string {
	base := strings.TrimRight(p.Site.Config.BaseURL, "/")
	if base == "" || rel == "" {
		return ""
	}
	return base + rel
}

// summary flattens text to one line and shortens it to about max runes at
// a word boundary, for meta descriptions.
func summary(text string, max int) string {
	var lines []string
	for _, para := range paragraphs(text) {
		lines = append(lines, para...)
	}
	s := strings.Join(lines, " ")
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	cut := string(r[:max])
	if i := strings.LastIndex(cut, " "); i > 0 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,.;:") + "…"
}

// firstParagraph is the first paragraph of text, lines joined.
func firstParagraph(text string) string {
	if p := paragraphs(text); len(p) > 0 {
		return strings.Join(p[0], " ")
	}
	return ""
}

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

const descMax = 200

var funcs = template.FuncMap{
	"upper": strings.ToUpper,
	"host": func(u string) string {
		if p, err := url.Parse(u); err == nil && p.Host != "" {
			return p.Host
		}
		return u
	},
	"count": func(n int) string {
		if n == 1 {
			return "1 photo"
		}
		return fmt.Sprintf("%d photos", n)
	},
	"paragraphs": paragraphs,
}

// paragraphs splits text into paragraphs at blank lines, and each paragraph
// into its lines, trimming whitespace and dropping empty paragraphs.
func paragraphs(text string) [][]string {
	var out [][]string
	var cur []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			cur = append(cur, line)
		} else if cur != nil {
			out, cur = append(out, cur), nil
		}
	}
	if cur != nil {
		out = append(out, cur)
	}
	return out
}

type templates struct{ index, album, notFound, overlay *template.Template }

func parse() (*templates, error) {
	base, err := template.New("").Funcs(funcs).ParseFS(web.FS, "templates/layout.html", "templates/overlay.html")
	if err != nil {
		return nil, err
	}
	pageSet := func(file string) (*template.Template, error) {
		t, err := base.Clone()
		if err != nil {
			return nil, err
		}
		return t.ParseFS(web.FS, "templates/"+file)
	}
	var t templates
	if t.index, err = pageSet("index.html"); err != nil {
		return nil, err
	}
	if t.album, err = pageSet("album.html"); err != nil {
		return nil, err
	}
	if t.notFound, err = pageSet("404.html"); err != nil {
		return nil, err
	}
	t.overlay = base
	return &t, nil
}

// Write renders s into outDir. It refuses an unmarked non-empty outDir (see
// Prepare), then removes everything in it except img/ and Marker, so pages of
// removed albums and photos disappear.
func Write(outDir string, s *site.Site) error {
	t, err := parse()
	if err != nil {
		return fmt.Errorf("templates: %w", err)
	}
	if err := Prepare(outDir); err != nil {
		return err
	}
	if err := clean(outDir); err != nil {
		return err
	}
	if err := copyStatic(outDir); err != nil {
		return err
	}
	icons, err := copyRoot(outDir, s.Config.RootDir)
	if err != nil {
		return err
	}

	albums, hero := views(s)
	sitemap := page{Site: s}.Abs("/sitemap.xml")
	if err := writeRobots(outDir, sitemap); err != nil {
		return err
	}
	if sitemap != "" {
		if err := writeSitemap(outDir, page{Site: s}, albums); err != nil {
			return err
		}
	}
	year := time.Now().Year()
	title := s.Config.Title
	suffix := " — " + title
	siteDesc := summary(s.Config.Description, descMax)

	preview := hero
	if preview == nil && len(albums) > 0 {
		preview = albums[0].Cover
	}
	if err := writeTemplate(outDir, "index.html", t.index, "layout",
		page{Site: s, Title: title, Year: year, Path: "/", Share: title, Desc: siteDesc,
			Preview: preview, Hero: hero, Albums: albums, Icons: icons}); err != nil {
		return err
	}
	if err := writeTemplate(outDir, "404.html", t.notFound, "layout",
		page{Site: s, Title: "Not found" + suffix, Year: year, Icons: icons}); err != nil {
		return err
	}
	for _, a := range albums {
		dir := path.Join("album", a.Slug)
		albumDesc := firstNonEmpty(summary(firstParagraph(a.Description), descMax), siteDesc)
		p := page{Site: s, Title: a.Title + suffix, Year: year, Path: a.URL, Share: a.Title,
			Desc: albumDesc, Preview: a.Cover, Album: a, Icons: icons}
		if err := writeTemplate(outDir, path.Join(dir, "index.html"), t.album, "layout", p); err != nil {
			return err
		}
		for _, ph := range a.Photos {
			p.Overlay = ph
			p.Path, p.Preview = ph.URL, ph
			p.Share = firstNonEmpty(ph.Title, a.Title)
			p.Desc = firstNonEmpty(summary(ph.Caption, descMax), albumDesc)
			if err := writeTemplate(outDir, path.Join(dir, ph.Slug, "index.html"), t.album, "layout", p); err != nil {
				return err
			}
			if err := writeTemplate(outDir, path.Join(dir, ph.Slug, "overlay.html"), t.overlay, "overlay", ph); err != nil {
				return err
			}
		}
	}
	return nil
}

// views wraps the site model with URLs, alt text and neighbours.
func views(s *site.Site) (albums []*albumView, hero *photoView) {
	for _, a := range s.Albums {
		av := &albumView{Album: a, URL: "/album/" + a.Slug + "/"}
		for i, p := range a.Photos {
			// Alt text is written separately; the visible title and caption
			// are never reused, so screen readers don't hear them twice.
			alt := p.Alt
			if alt == "" {
				alt = fmt.Sprintf("%s photo %d", a.Title, i+1)
			}
			pv := &photoView{Photo: p, Album: av, URL: av.URL + p.Slug + "/", Alt: alt}
			if i > 0 {
				pv.Prev = av.Photos[i-1]
				av.Photos[i-1].Next = pv
			}
			av.Photos = append(av.Photos, pv)
			if p == a.Cover {
				av.Cover = pv
			}
			if p == s.Hero {
				hero = pv
			}
		}
		if av.Cover == nil && len(av.Photos) > 0 {
			av.Cover = av.Photos[0]
		}
		albums = append(albums, av)
	}
	return albums, hero
}

// Prepare makes outDir safe to write and clean: a missing or empty dir is
// created and marked with Marker; a non-empty dir without Marker is refused,
// so a mistyped -out never deletes someone's files.
func Prepare(outDir string) error {
	entries, err := os.ReadDir(outDir)
	switch {
	case os.IsNotExist(err):
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
	case err != nil:
		return fmt.Errorf("output directory: %w", err)
	case len(entries) > 0:
		if _, err := os.Stat(filepath.Join(outDir, Marker)); err != nil {
			return fmt.Errorf("output directory %s is not empty and has no %s file, so it was not made by photos build; pick another -out or empty it", outDir, Marker)
		}
	}
	return os.WriteFile(filepath.Join(outDir, Marker), nil, 0o644)
}

// clean removes every entry of a prepared outDir except img/ and Marker.
func clean(outDir string) error {
	entries, err := os.ReadDir(outDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if (e.Name() == "img" && e.IsDir()) || e.Name() == Marker {
			continue
		}
		if err := os.RemoveAll(filepath.Join(outDir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

func copyStatic(outDir string) error {
	return fs.WalkDir(web.FS, "static", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := web.FS.ReadFile(p)
		if err != nil {
			return err
		}
		return writeFile(outDir, p, b)
	})
}

// reservedRoot holds the top-level names the build writes itself, which
// root_dir must not overwrite.
var reservedRoot = map[string]bool{
	"index.html": true, "404.html": true, "robots.txt": true, "sitemap.xml": true,
	"album": true, "img": true, "static": true, Marker: true,
}

// copyRoot copies every file under dir (site.toml's root_dir) to the same
// path in outDir, for files served at fixed root paths such as
// /favicon.ico, and returns <link> tags for the icons at its top level.
// Hidden files such as .DS_Store are skipped, except under .well-known/.
// dir "" copies nothing.
func copyRoot(outDir, dir string) ([]icon, error) {
	if dir == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("root_dir: %w", err)
	}
	var icons []icon
	for _, e := range entries {
		if reservedRoot[e.Name()] {
			return nil, fmt.Errorf("root_dir: %s would replace a file the build writes; rename or remove it", filepath.Join(dir, e.Name()))
		}
		if ic, ok := iconFor(e.Name()); ok && !e.IsDir() {
			icons = append(icons, ic)
		}
	}
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		if strings.HasPrefix(d.Name(), ".") && d.Name() != ".well-known" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return fmt.Errorf("root_dir: %w", err)
		}
		return writeFile(outDir, filepath.ToSlash(rel), b)
	})
	return icons, err
}

var iconSizes = regexp.MustCompile(`\d+x\d+`)

// iconFor returns the <link> for a root_dir file that is an icon by its
// name: favicon.ico, favicon*.png, favicon*.svg or apple-touch-icon*.png.
// Sizes come from an "NxN" in the name, e.g. favicon-32x32.png.
func iconFor(name string) (icon, bool) {
	lower := strings.ToLower(name)
	ext := path.Ext(lower)
	ic := icon{Rel: "icon", Href: "/" + name, Sizes: iconSizes.FindString(lower)}
	switch {
	case strings.HasPrefix(lower, "apple-touch-icon") && ext == ".png":
		ic.Rel = "apple-touch-icon"
	case !strings.HasPrefix(lower, "favicon"):
		return icon{}, false
	case ext == ".ico":
	case ext == ".png":
		ic.Type = "image/png"
	case ext == ".svg":
		ic.Type = "image/svg+xml"
	default:
		return icon{}, false
	}
	return ic, true
}

// writeRobots renders templates/robots.txt, a plain-text template, with
// the sitemap's absolute URL ("" without base_url).
func writeRobots(outDir, sitemap string) error {
	t, err := texttemplate.ParseFS(web.FS, "templates/robots.txt")
	if err != nil {
		return fmt.Errorf("templates: %w", err)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, struct{ Sitemap string }{sitemap}); err != nil {
		return fmt.Errorf("render robots.txt: %w", err)
	}
	return writeFile(outDir, "robots.txt", buf.Bytes())
}

type sitemapURL struct {
	Loc   string        `xml:"loc"`
	Image *sitemapImage `xml:"image:image,omitempty"`
}

type sitemapImage struct {
	Loc string `xml:"image:loc"`
}

// writeSitemap lists the front page, every album and every photo page; a
// photo page also names its full-size image, for image search.
func writeSitemap(outDir string, p page, albums []*albumView) error {
	urls := []sitemapURL{{Loc: p.Abs("/")}}
	for _, a := range albums {
		urls = append(urls, sitemapURL{Loc: p.Abs(a.URL)})
		for _, ph := range a.Photos {
			urls = append(urls, sitemapURL{Loc: p.Abs(ph.URL), Image: &sitemapImage{p.Abs(ph.Full.URL)}})
		}
	}
	doc := struct {
		XMLName xml.Name     `xml:"urlset"`
		NS      string       `xml:"xmlns,attr"`
		ImageNS string       `xml:"xmlns:image,attr"`
		URLs    []sitemapURL `xml:"url"`
	}{NS: "http://www.sitemaps.org/schemas/sitemap/0.9", ImageNS: "http://www.google.com/schemas/sitemap-image/1.1", URLs: urls}
	b, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("render sitemap.xml: %w", err)
	}
	return writeFile(outDir, "sitemap.xml", append([]byte(xml.Header), append(b, '\n')...))
}

func writeTemplate(outDir, rel string, t *template.Template, name string, data any) error {
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, name, data); err != nil {
		return fmt.Errorf("render %s: %w", rel, err)
	}
	return writeFile(outDir, rel, buf.Bytes())
}

func writeFile(outDir, rel string, b []byte) error {
	dst := filepath.Join(outDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}
