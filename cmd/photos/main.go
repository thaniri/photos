// Command photos builds the photo portfolio site.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/thaniri/photos/internal/album"
	"github.com/thaniri/photos/internal/config"
	"github.com/thaniri/photos/internal/meta"
	"github.com/thaniri/photos/internal/pipeline"
	"github.com/thaniri/photos/internal/render"
	"github.com/thaniri/photos/internal/site"
)

const usage = `usage: photos <command> [flags]

commands:
  build       build the site into public/
  serve       serve public/ locally
  new-album   create or update an album file from an export folder
`

var commands = map[string]func(args []string) error{
	"build":     buildCmd,
	"serve":     runServe,
	"new-album": runNewAlbum,
}

func main() {
	os.Exit(dispatch(os.Args[1:], os.Stderr))
}

// dispatch runs the subcommand named by args[0] and returns the exit code.
func dispatch(args []string, stderr io.Writer) int {
	if len(args) < 1 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	run, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(stderr, "photos: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
	if err := run(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0 // the flag set already printed its usage
		}
		fmt.Fprintf(stderr, "photos %s: %v\n", args[0], err)
		return 1
	}
	return 0
}

func buildCmd(args []string) error {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	configPath := fs.String("config", "site.toml", "site config file")
	albumsDir := fs.String("albums", "albums", "albums directory")
	outDir := fs.String("out", "public", "output directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("usage: photos build [-config site.toml] [-albums albums] [-out public]")
	}
	return runBuild(*configPath, *albumsDir, *outDir, os.Stdout, os.Stderr)
}

// runBuild generates the whole site into outDir. The summary goes to stdout;
// warnings go to stderr and never fail the build.
func runBuild(cfgPath, albumsDir, outDir string, stdout, stderr io.Writer) error {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	if info, err := os.Stat(albumsDir); err != nil {
		return fmt.Errorf("albums directory: %w", err)
	} else if !info.IsDir() {
		return fmt.Errorf("albums directory %s is not a directory", albumsDir)
	}
	files, err := album.LoadDir(albumsDir)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("%s: no album files (*.toml); run photos new-album first", albumsDir)
	}
	if err := checkDuplicateFolders(files); err != nil {
		return err
	}
	// Guard the output dir before anything is written or deleted.
	if err := checkOutDir(outDir, cfgPath, albumsDir, cfg.Source); err != nil {
		return err
	}
	if err := render.Prepare(outDir); err != nil {
		return err
	}

	// Collect every source JPEG so EXIF is read with a single exiftool call.
	type source struct {
		slug, file, path string
		modTime          time.Time
	}
	var sources []source
	var paths []string
	for _, f := range files {
		dir := filepath.Join(cfg.Source, f.Folder)
		entries, err := os.ReadDir(dir)
		if err != nil {
			return fmt.Errorf("%s: folder: %w", filepath.Join(albumsDir, f.Slug+".toml"), err)
		}
		for _, e := range entries {
			if e.IsDir() || !album.IsJPEG(e.Name()) {
				continue
			}
			info, err := e.Info()
			if err != nil {
				return err
			}
			p := filepath.Join(dir, e.Name())
			sources = append(sources, source{f.Slug, e.Name(), p, info.ModTime()})
			paths = append(paths, p)
		}
	}
	exif, err := meta.Read(paths)
	if err != nil {
		return err
	}

	existing := map[string]bool{}
	if entries, err := os.ReadDir(filepath.Join(outDir, "img")); err == nil {
		for _, e := range entries {
			existing[e.Name()] = true
		}
	}
	photos := map[string][]site.SourcePhoto{}
	processed, cached := 0, 0
	for _, src := range sources {
		v, err := pipeline.Process(src.path, exif[src.path], outDir)
		if err != nil {
			return err
		}
		if existing[variantFile(v.Thumb)] && existing[variantFile(v.Mobile)] && existing[variantFile(v.Full)] {
			cached++
		} else {
			processed++
		}
		photos[src.slug] = append(photos[src.slug], site.SourcePhoto{
			File: src.file, Exif: exif[src.path], ModTime: src.modTime, Variants: v,
		})
	}

	s, err := site.Assemble(cfg, files, photos, func(msg string) {
		fmt.Fprintf(stderr, "warning: %s\n", msg)
	})
	if err != nil {
		return err
	}
	if cfg.BaseURL == "" {
		// sitemap.xml and link previews need absolute URLs.
		fmt.Fprintf(stderr, "warning: %s has no base_url, so there is no sitemap.xml and shared links have no preview\n", filepath.Base(cfgPath))
	}
	if err := render.Write(outDir, s); err != nil {
		return err
	}

	// Keep exactly the variants the site references; this also sweeps
	// stale re-exports and temp debris from interrupted runs.
	keep := map[string]bool{}
	count := 0
	for _, a := range s.Albums {
		for _, p := range a.Photos {
			count++
			for _, v := range []pipeline.Variant{p.Thumb, p.Mobile, p.Full} {
				keep[variantFile(v)] = true
			}
		}
	}
	pruned, err := pipeline.Prune(outDir, keep)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "built %d albums, %d photos (%d processed, %d cached, %d pruned)\n",
		len(s.Albums), count, processed, cached, pruned)
	return nil
}

// checkDuplicateFolders fails when two album files describe the same export
// folder, which would publish the album twice.
func checkDuplicateFolders(files []album.File) error {
	seen := map[string]string{}
	for _, f := range files {
		key := filepath.Clean(f.Folder)
		name := f.Slug + ".toml"
		if other, dup := seen[key]; dup {
			return fmt.Errorf("%s and %s both declare folder %q; keep one album file per folder", other, name, key)
		}
		seen[key] = name
	}
	return nil
}

// variantFile is the file name of v inside outDir/img.
func variantFile(v pipeline.Variant) string { return path.Base(v.URL) }

func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	dir := fs.String("dir", "public", "directory to serve")
	addr := fs.String("addr", "localhost:8080", "listen address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("usage: photos serve [-dir public] [-addr localhost:8080]")
	}
	if _, err := os.Stat(filepath.Join(*dir, "index.html")); err != nil {
		return fmt.Errorf("%w (run photos build first)", err)
	}
	fmt.Printf("serving %s at http://%s/\n", *dir, *addr)
	return http.ListenAndServe(*addr, serveHandler(*dir))
}

// serveHandler serves dir like an S3 website endpoint: "/path/" serves
// path/index.html, and anything missing gets 404.html with status 404.
func serveHandler(dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		target := filepath.Join(dir, filepath.FromSlash(path.Clean("/"+r.URL.Path)))
		info, err := os.Stat(target)
		if err == nil && info.IsDir() {
			_, err = os.Stat(filepath.Join(target, "index.html"))
		}
		if err != nil {
			body, err := os.ReadFile(filepath.Join(dir, "404.html"))
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			w.Write(body)
			return
		}
		files.ServeHTTP(w, r)
	})
}

func runNewAlbum(args []string) error {
	fs := flag.NewFlagSet("new-album", flag.ContinueOnError)
	configPath := fs.String("config", "site.toml", "site config file")
	albumsDir := fs.String("albums", "albums", "albums directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: photos new-album [-config site.toml] [-albums albums] <folder>")
	}
	return newAlbum(*configPath, *albumsDir, fs.Arg(0), os.Stdout)
}

// cleanFolder normalizes a folder argument and rejects anything that could
// point outside the source directory.
func cleanFolder(arg string) (string, error) {
	if filepath.IsAbs(arg) || strings.HasPrefix(arg, "/") {
		return "", fmt.Errorf("folder %q must be relative to the source directory, not absolute", arg)
	}
	for _, seg := range strings.FieldsFunc(arg, func(r rune) bool { return r == '/' || r == filepath.Separator }) {
		if seg == ".." {
			return "", fmt.Errorf("folder %q must not contain \"..\" segments", arg)
		}
	}
	return filepath.Clean(arg), nil
}

func newAlbum(configPath, albumsDir, arg string, stdout io.Writer) error {
	folder, err := cleanFolder(arg)
	if err != nil {
		return err
	}
	site, err := config.Load(configPath)
	if err != nil {
		return err
	}
	dir := filepath.Join(site.Source, folder)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("export folder: %w", err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && album.IsJPEG(e.Name()) {
			names = append(names, e.Name())
		}
	}
	if len(names) == 0 {
		return fmt.Errorf("%s: no JPEG files found", dir)
	}
	slug := album.Slugify(folder)
	if slug == "" {
		return fmt.Errorf("folder name %q has no usable characters for a slug", folder)
	}
	if err := os.MkdirAll(albumsDir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(albumsDir, slug+".toml")
	// A renamed album file keeps owning its folder; reuse it.
	existing, err := album.LoadDir(albumsDir)
	if err != nil {
		return err
	}
	for _, f := range existing {
		if filepath.Clean(f.Folder) == folder {
			path = filepath.Join(albumsDir, f.Slug+".toml")
			break
		}
	}
	added, err := album.Upsert(path, folder, names)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "%s: %d photos added\n", filepath.ToSlash(filepath.Join(filepath.Base(albumsDir), filepath.Base(path))), added)
	fmt.Fprintln(stdout, "Nothing is published yet: run photos build to update the pages and sitemap.xml.")
	return nil
}
