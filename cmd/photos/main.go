// Command photos builds the photo portfolio site.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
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
	fs := flag.NewFlagSet("new-album", flag.ExitOnError)
	fs.Parse(args)
	return errNotImplemented
}
