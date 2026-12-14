// Command photos builds the photo portfolio site.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/thaniri/photos/internal/album"
	"github.com/thaniri/photos/internal/config"
)

const usage = `usage: photos <command> [flags]

commands:
  build       build the site into public/
  serve       serve public/ locally
  new-album   create or update an album file from an export folder
`

var errNotImplemented = errors.New("not implemented")

var commands = map[string]func(args []string) error{
	"build":     runBuild,
	"serve":     runServe,
	"new-album": runNewAlbum,
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	run, ok := commands[os.Args[1]]
	if !ok {
		fmt.Fprintf(os.Stderr, "photos: unknown command %q\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}
	if err := run(os.Args[2:]); err != nil {
		fmt.Fprintf(os.Stderr, "photos %s: %v\n", os.Args[1], err)
		os.Exit(1)
	}
}

func runBuild(args []string) error {
	fs := flag.NewFlagSet("build", flag.ExitOnError)
	fs.Parse(args)
	return errNotImplemented
}

func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	fs.Parse(args)
	return errNotImplemented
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
	folder := fs.Arg(0)
	site, err := config.Load(*configPath)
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
	if err := os.MkdirAll(*albumsDir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(*albumsDir, slug+".toml")
	added, err := album.Upsert(path, folder, names)
	if err != nil {
		return err
	}
	fmt.Printf("%s: %d photos added\n", filepath.ToSlash(filepath.Join(filepath.Base(*albumsDir), slug+".toml")), added)
	return nil
}
