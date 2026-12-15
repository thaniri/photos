# photos.thaniri.ca

A small Go tool that turns Lightroom export folders into a static photo
portfolio: a front page, album pages, and a photo overlay powered by HTMX. No
server, no database. Everything is built on the laptop into `public/`.

- How to do everyday things (add an album, captions, covers…): [docs/howto.md](docs/howto.md)
- Why it's built this way: [the design](docs/superpowers/specs/2026-12-13-photo-portfolio-design.md)

Deploying to AWS (S3 + CloudFront) isn't built yet. For now the site runs on
localhost only.

## Dev environment

All tools come from a Nix flake, so nothing needs installing globally except Nix.

```sh
cd ~/Workspace/thaniri/photos
nix develop                      # opens a shell with the tools below
```

| Tool | Used for |
|---|---|
| `go` | building and running the `photos` tool, tests |
| `exiftool` | reading photo metadata, copying the allowed fields onto outputs |
| `awscli2`, `cfn-lint`, `shellcheck` | the future deploy step |

The exact versions are pinned in `flake.lock`. Run `nix flake update` to move
to newer versions; then run the tests.

Every command below assumes you are inside `nix develop`. To run one command
without entering the shell, use `nix develop --command <command>`. Go and
exiftool are not on your normal PATH.

### The `photos` command

There's no installed binary; run it with `go run`:

```sh
go run ./cmd/photos build        # build the site into public/
go run ./cmd/photos serve        # serve public/ at http://localhost:8080/
go run ./cmd/photos new-album "<export folder name>"
```

Each command accepts `-h`. The flags you might use:

| Command | Flag | Default |
|---|---|---|
| `build` | `-config`, `-albums`, `-out` | `site.toml`, `albums`, `public` |
| `serve` | `-addr`, `-dir` | `localhost:8080`, `public` |
| `new-album` | `-config`, `-albums` | `site.toml`, `albums` |

`serve` only serves what's already in `public/`. After changing anything, run
`build` again and refresh the browser. The server can keep running.

### What `build` does

1. Reads `site.toml` and every `albums/*.toml`.
2. Reads the metadata of every JPEG in those albums' export folders, using one
   exiftool call.
3. For each photo, makes three sizes in `public/img/`:
   - thumbnail: 600 px on the long edge
   - mobile: 1280 px
   - full: 2560 px

   It never upscales, and turns rotated photos upright. File names contain a
   hash of the photo's contents, so unchanged photos are skipped on later
   builds (`cached` in the summary).
4. Copies only the allowed metadata onto each output:
   - mobile and full get camera info, Lightroom's Camera Raw settings and the
     colour profile
   - thumbnails get only the colour profile
   - GPS, location, keywords, serial numbers and so on are never copied
5. Writes the HTML pages, `robots.txt` and `sitemap.xml`, then deletes images
   that are no longer used (`pruned`). Every page and the sitemap are written
   fresh from the album files on every build, so adding, renaming or removing
   an album only ever needs a build. Without `base_url` in `site.toml` there's
   no sitemap, and the build warns.

It ends with a summary like:

```
built 2 albums, 13 photos (0 processed, 13 cached, 0 pruned)
```

Lines starting with `warning:` mean something worth fixing, such as missing
alt text or a camera without a friendly name. They never stop the build.
Errors stop it, and name the file to fix.

Your original exports are only ever read, and never copied into `public/`.

### The output folder guard

`build` deletes old pages from its output folder before writing new ones. To
make sure it can never empty the wrong folder, it writes a `.photos-output`
marker file into `public/`, and refuses to build into:

- a folder that has files in it but no marker
- `/` or your home folder
- the repo itself, or any folder that contains it
- `albums/`
- your Lightroom export folder, or anywhere inside it

If you delete `public/`, the next build simply recreates it.

## Repo layout

```
site.toml              site settings: title, export folder, hero photo, camera/lens names
albums/<slug>.toml     one file per published album (titles, captions, alt text, cover…)
cmd/photos/            the CLI: build, serve, new-album, output-folder guard
internal/config/       loads site.toml
internal/album/        album files, slugs, new-album scaffolding
internal/meta/         exiftool: read metadata, copy only the allowed fields
internal/imaging/      resize, rotate, JPEG encode
internal/pipeline/     the three sizes, content-hash cache, pruning
internal/site/         assembles albums: order, dates, covers, warnings, shooting details
internal/render/       writes the HTML from the templates
web/templates/         page templates (layout, front page, album, overlay, 404) and robots.txt
web/static/            site.css, site.js, htmx.min.js (htmx 2.0.4, vendored)
web/root/              files served at the site root: favicons (copied from thaniri.ca)
docs/                  how-to guide, design and plan
public/                build output (git-ignored)
```

Templates and static files are compiled into the binary (`web/embed.go`).
After editing them, just rebuild.

What's in git: code, `site.toml` and `albums/*.toml`. What's not: photos and
`public/`.

## Tests

```sh
go test ./...                    # all tests
go test ./internal/render/ -v    # one package, verbose
go vet ./... && gofmt -l .       # gofmt prints nothing when formatting is clean
```

Several tests make real JPEGs and run real exiftool, so run them inside
`nix develop`. The metadata tests are the privacy safety net: they tag a
sample photo with GPS, location, serial numbers and keywords, and check that
none of it reaches the outputs. Keep them passing.

## Changing the site

- **Look and feel:** `web/static/site.css`. It uses the same font list as
  thaniri.ca. There are no web fonts and no CSS framework.
- **Page structure:** `web/templates/*.html`. They use Go's `html/template`,
  which escapes captions and titles automatically.
- **Overlay behaviour** (arrow keys, swipe, Esc, preloading, keyboard focus):
  `web/static/site.js`. It's about 120 lines of plain JavaScript on top of
  htmx.
- **Image sizes or quality:** `internal/pipeline` and `internal/imaging`.
  When you change how images are produced, bump `pipeline.Version` so every
  cached image is regenerated on the next build.
