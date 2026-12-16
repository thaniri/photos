# photos

A small Go tool that turns folders of exported JPEGs into a static photo
portfolio: a front page, album pages, and a photo overlay powered by HTMX. No
server, no database. Everything is built on your computer into `public/`, and
can be served from any static host. [Deploying](#deploying) covers S3 +
CloudFront.

Any photo editor works (Lightroom, Capture One, darktable, Apple Photos…), as
long as it exports JPEGs into one folder per album.

- How to do everyday things (add an album, captions, covers…): [docs/howto.md](docs/howto.md)

## Make it your own

Everything specific to one site is in these config files. To start your own
site, replace them; the code, templates and tests don't need changing.

| File | Holds |
|---|---|
| `site.toml` | site settings (below) |
| `albums/*.toml` | one file per published album. Delete the existing ones, then add yours with `new-album`. |
| `root/` | files copied to the top of the site, such as favicons. Replace with your own, or remove `root_dir` from `site.toml`. |
| `deploy.env` | domain, hosted zone, region and stack names for [Deploying](#deploying) |

`site.toml` settings:

| Key | What it does | Required |
|---|---|---|
| `source` | the folder holding your album export folders. Absolute, or starting with `~`. | yes |
| `title` | header text (shown in capitals) and browser tab titles | |
| `description` | front page's search and link-preview text | |
| `base_url` | the site's public URL, e.g. `https://photos.example.com`. Needed for the sitemap and link previews. | |
| `blog_url` | a link in the header to another site of yours, shown as its host name | |
| `hero` | the front-page photo, as `<album>/<file.jpg>`; empty uses the newest album's cover | |
| `author` | footer copyright line, `© <year> <author>` | |
| `root_dir` | folder of files copied to the site root, relative to `site.toml` | |
| `[[links]]` | footer links, each with `label` and `url` | |
| `[cameras]`, `[lenses]` | friendly names for cameras and lenses in the shooting details | |

Top-level keys go first, then the `[[links]]` and `[cameras]`/`[lenses]`
tables. [docs/howto.md](docs/howto.md) has an example for each.

## Dev environment

All tools come from a Nix flake, so nothing needs installing globally except Nix.

```sh
cd photos                        # wherever you cloned the repo
nix develop                      # opens a shell with the tools below
```

| Tool | Used for |
|---|---|
| `go` | building and running the `photos` tool, tests |
| `exiftool` | reading photo metadata, copying the allowed fields onto outputs |
| `awscli2`, `cfn-lint`, `shellcheck` | deploying, checking the stacks and the deploy script |

The exact versions are pinned in `flake.lock`. Dependabot opens a weekly PR
when nixpkgs moves on, which merges itself once CI passes. To update by hand,
run `nix flake update`, then run the tests.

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
   - mobile and full get camera info, the editing settings that Lightroom and
     Camera Raw record (`XMP-crs` tags), and the colour profile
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
- the export folder (`source` in `site.toml`), or anywhere inside it

If you delete `public/`, the next build simply recreates it.

## Deploying

```sh
hack/deploy.sh --dry-run         # build, then show what would be uploaded or deleted
hack/deploy.sh                   # build, upload, invalidate CloudFront
```

The script builds, syncs `public/` to the bucket named after `DOMAIN` in
`deploy.env` (deleting files that are gone locally), then invalidates the
CloudFront cache. Images are uploaded with `Cache-Control: public, max-age=31536000, immutable` (their
names change when the photo does); everything else with `max-age=300`. AWS
credentials come from the usual AWS CLI sources, e.g. `AWS_PROFILE`.

### One-time AWS setup

Three CloudFormation stacks, configured by `deploy.env`:

| Stack | Region | Template | Creates |
|---|---|---|---|
| `EDGE_STACK_NAME` | `us-east-1` | `infra/edge.yaml` | TLS certificate; AWS WAF web ACL that rate-limits each IP address |
| `STACK_NAME` | `REGION` | `infra/site.yaml` | private S3 bucket that only CloudFront can read, CloudFront, DNS records, a $10/month budget alert |
| `PLAN_STACK_NAME` | `us-east-1` | `infra/plan.yaml` | subscribes the distribution to CloudFront's Free flat-rate plan |

`hack/deploy-infra.sh` creates or updates all three (`--dry-run` to check
first). [docs/deploying.md](docs/deploying.md) walks through creating them, the
first upload, checking the live site, changing the stacks later, and
removing everything. Check the templates with `cfn-lint infra/*.yaml`
before changing a stack.

## Repo layout

```
site.toml              site settings: title, export folder, hero photo, footer, camera/lens names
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
root/                  files copied to the site root: favicons (root_dir in site.toml)
docs/                  how-to guide, deployment guide
deploy.env             deployment settings: domain, hosted zone, region, stack names
infra/                 CloudFormation: edge and plan (us-east-1) and site stacks
hack/deploy.sh         build, upload to S3, invalidate CloudFront
hack/deploy-infra.sh   create or update the CloudFormation stacks
public/                build output (git-ignored)
.github/               CI workflow, Dependabot config and its auto-merge workflow
```

Templates and static files are compiled into the binary (`web/embed.go`).
After editing them, just rebuild.

What's in git: code and the config files (`site.toml`, `albums/*.toml`,
`root/`, `deploy.env`). What's not: photos and `public/`.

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

CI (`.github/workflows/ci.yml`) runs the same checks, plus `shellcheck
hack/*.sh` and `cfn-lint infra/*.yaml`, inside the Nix dev shell on every pull
request and every push to `master`.

## Changing the site

- **Look and feel:** `web/static/site.css`. It uses the system font stack.
  There are no web fonts and no CSS framework.
- **Page structure:** `web/templates/*.html`. They use Go's `html/template`,
  which escapes captions and titles automatically.
- **Overlay behaviour** (arrow keys, swipe, Esc, preloading, keyboard focus):
  `web/static/site.js`. It's about 120 lines of plain JavaScript on top of
  htmx.
- **Image sizes or quality:** `internal/pipeline` and `internal/imaging`.
  When you change how images are produced, bump `pipeline.Version` so every
  cached image is regenerated on the next build.

## License

The code, templates, scripts and infrastructure templates are under the
[MIT License](LICENSE). `web/static/htmx.min.js` is htmx, vendored under its
own license (0BSD).

The site's own content is not covered: the album text in `albums/`, the
settings in `site.toml`, the favicons in `root/`, and the photos themselves
are © Marek Slabicki, all rights reserved. Replace them with your own (see
[Make it your own](#make-it-your-own)).
