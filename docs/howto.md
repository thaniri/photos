# How to…

Everyday tasks for the photo site. All commands run from the repo root inside
`nix develop` (see the [README](../README.md)). After any change, rebuild and
refresh the browser:

```sh
go run ./cmd/photos build
go run ./cmd/photos serve        # if it isn't already running: http://localhost:8080/
```

- [Add a new album](#add-a-new-album)
- [Write titles, captions and alt text](#write-titles-captions-and-alt-text)
- [Set the album title, description, cover and date](#set-the-album-title-description-cover-and-date)
- [Choose the front-page photo](#choose-the-front-page-photo)
- [Add more photos to an album](#add-more-photos-to-an-album)
- [Replace a re-edited photo](#replace-a-re-edited-photo)
- [Remove a photo](#remove-a-photo)
- [Rename an album or change its URL](#rename-an-album-or-change-its-url)
- [Remove an album](#remove-an-album)
- [Show a friendly camera or lens name](#show-a-friendly-camera-or-lens-name)
- [Fix wrong capture dates](#fix-wrong-capture-dates)
- [Change the site title](#change-the-site-title)
- [Change the footer](#change-the-footer)
- [Change how shared links look](#change-how-shared-links-look)
- [Change the favicon](#change-the-favicon)
- [Block or allow a crawler](#block-or-allow-a-crawler)
- [What the build warnings mean](#what-the-build-warnings-mean)

---

## Add a new album

1. **Export the photos** from your editor as JPEGs into a new folder inside
   the `source` folder set in `site.toml`:
   - Keep the metadata: camera, lens, exposure and capture time come from it.
     GPS, location, keywords and serial numbers are always left out of the
     site's images.
   - Export in sRGB, which is what browsers assume.
   - The site never adds a watermark, so if you want one, add it in the export.
   - Name the folder ending in a date, e.g. `Coast Trip 2026-08-15`. The site
     uses that date as the album date.
2. **Create the album file:**
   ```sh
   go run ./cmd/photos new-album "Coast Trip 2026-08-15"
   ```
   This writes `albums/coast-trip-2026-08-15.toml`, listing every photo with
   blank `title`, `caption` and `alt` lines.
3. **Fill in what you want.** Everything is optional; see the next two sections.
4. **Build and check** at http://localhost:8080/. `new-album` only writes the
   album file; the build is what adds the album's pages and puts them in
   `sitemap.xml`.
5. **Commit the album file:**
   ```sh
   git add albums/coast-trip-2026-08-15.toml
   git commit -m "content: Coast Trip album"
   ```

Only folders that have an album file are published. Other folders in
`source` stay private.

## Write titles, captions and alt text

Each photo has its own section in the album file:

```toml
[photos."IMG_0042.jpg"]
title = "Headland at dawn"
caption = "The trail ends on a headland above the bay."
alt = "A hiker on a grassy headland looking over a calm bay at sunrise."
```

| Field | Where it shows |
|---|---|
| `title` | Its own line under the photo when it's open |
| `caption` | Under the title when the photo is open |
| `alt` | Read aloud by screen readers. Not shown on the page. |

- None of these appear on the album grid or the front page.
- Write `alt` as a plain description of what's in the picture. It's never
  filled in from the title or caption. Without it, screen readers hear
  "<album title> photo 3", and the build warns.
- The filename inside `[photos."…"]` must match the export exactly, including
  capitals and `.jpg`.

## Set the album title, description, cover and date

These go at the **top** of the album file, before the first `[photos…]`
section. A line placed lower down would belong to a photo instead.

```toml
folder = "Coast Trip 2026-08-15"
title = "Along the coast"
cover = "IMG_0017.jpg"
date = 2026-08-15
description = """
A week of sea fog, tide pools and long beaches.

We camped above the bay most nights.
The fog only lifted twice.
"""
```

| Field | Default when left out |
|---|---|
| `title` | The folder name without its date: "Coast Trip" |
| `cover` | The album's first photo by capture time. This is the photo on the album's card on the front page. |
| `date` | The date at the end of the folder name, otherwise the latest capture date |
| `description` | No description |

**Description:**
- It shows below the photos.
- In a `"""…"""` description, a blank line starts a new paragraph and a single
  line break stays a line break.
- A one-line `description = "…"` works too.

**Order:**
- Albums are shown newest first, by `date`.
- Photos within an album are shown by capture time.

## Choose the front-page photo

In `site.toml`, write the album file's name without `.toml`, a slash, then the
photo's filename:

```toml
hero = "coast-trip-2026-08-15/IMG_0042.jpg"
```

If it's left empty (`hero = ""`), the newest album's cover is used. A wrong
name stops the build with an error that mentions `hero`.

## Add more photos to an album

1. Export the new photos into the same folder.
2. Run `new-album` again with the same folder name:
   ```sh
   go run ./cmd/photos new-album "Coast Trip 2026-08-15"
   ```
   It finds the album's file, even if you've renamed it. It adds blank entries
   for the new photos only, and never changes text you've already written.
3. Build. Only the new photos are processed.

## Replace a re-edited photo

Re-export it from your editor under the same filename, overwriting the old one,
and build. The build notices the new contents, makes fresh image files and
removes the old ones. Titles, captions and alt text stay, because they're
keyed by filename.

## Remove a photo

Every JPEG in an album's folder is published, so the photo has to leave the
folder:

1. Move it out, for example into a `Coast Trip 2026-08-15 (unpublished)` folder
   next to the album's folder.
   That folder has no album file, so it's never published.
2. Delete its `[photos."…"]` section from the album file. If you forget, the
   build warns about an entry that matches no photo.
3. If it was the album's `cover` or the `hero`, pick another photo.
4. Build. Its images are removed from `public/`.

To bring it back, move it back into the folder, run `new-album` again and
build.

## Rename an album or change its URL

- **Shown name only:** change `title` in the album file.
- **URL:** rename the album file. `albums/coast.toml` is shown at
  `/album/coast/`. Then update `hero` in `site.toml` if it points into this
  album.
- **Export folder:** rename the folder, then update the album file's
  `folder` line to match. Keep the date at the end so the album keeps its date.

Then build: the pages and `sitemap.xml` move to the new URL. Photos aren't
reprocessed after any rename.

## Remove an album

Delete its file from `albums/` and build. Its pages and images are removed
from `public/`, and its pages from `sitemap.xml`. Your exports aren't touched. If `hero` pointed into that
album, change it first.

## Show a friendly camera or lens name

Camera and lens appear in the shooting-details line under each open photo. A
camera or lens without a friendly name shows as the raw EXIF text, like
`Canon Canon EOS R6` (the make and model, which often repeat the brand).
The build warns about unnamed cameras, but not lenses. Add
names in `site.toml`:

```toml
[cameras]
"Canon Canon EOS R6" = "Canon EOS R6"     # key: EXIF Make + " " + Model

[lenses]
"RF24-105mm F4 L IS USM" = "Canon RF 24-105mm f/4L"   # key: EXIF LensModel
```

To see the raw values for a photo:

```sh
exiftool -Make -Model -LensModel "<source>/<album folder>/<file>.jpg"
```

## Fix wrong capture dates

If the camera clock was off, photos may be in a strange order. Shift the
capture date on the exported files. This example moves 2018-02-18 to
2026-10-02 and keeps each photo's time of day:

```sh
cd "<source>/<album folder>"
exiftool "-EXIF:DateTimeOriginal+=8:7:14 0" "-EXIF:CreateDate+=8:7:14 0" \
  "-XMP-photoshop:DateCreated+=8:7:14 0" "-XMP-xmp:CreateDate+=8:7:14 0" \
  "-IPTC:DateCreated+=8:7:14" "-IPTC:DigitalCreationDate+=8:7:14" *.jpg
```

- The shift is years:months:days, followed by hours.
- exiftool keeps backups named `*.jpg_original`. The site ignores them.
  Delete them with `exiftool -delete_original .` once you're happy.
- This only fixes the exports. Fix the date in your photo editor too, or a
  future re-export brings the wrong date back.

The album's own `date` comes from its folder name or the `date` field, not
from capture dates.

## Change the site title

`title` in `site.toml` sets the header (shown in capitals) and the browser tab
titles.

## Change the footer

The footer shows a copyright line and links, both set in `site.toml`:

```toml
author = "Jane Doe"          # "© <year> Jane Doe"; leave out for no copyright line

[[links]]                    # one [[links]] block per link, shown in this order
label = "Mastodon"
url   = "https://example.social/@jane"
```

Put the `[[links]]` blocks after the top-level settings and before
`[cameras]`. With neither `author` nor links, there's no footer.

## Change how shared links look

When someone pastes a link to the site into a chat or social media, the
preview shows a photo, a title and a short text:

| Link to | Photo | Title | Text |
|---|---|---|---|
| Front page | the front-page photo (`hero`) | `title` | `description` in `site.toml` |
| An album | its cover | album title | first paragraph of the album description, else the site `description` |
| A photo | that photo | its `title`, else the album title | its caption, else the album's text |

Long text is shortened to about 200 characters. The same text is the page's
summary in search results. Previews need `base_url` in `site.toml`: without
it, the preview tags are left out.

Apps cache previews, so a change can take a while to show up for a link
that was already shared.

## Change the favicon

`root_dir` in `site.toml` names a folder (relative to `site.toml`) whose files
are copied, as they are, to the top of the site:

```toml
root_dir = "root"
```

- Files named `favicon.ico`, `favicon*.png`, `favicon*.svg` or
  `apple-touch-icon*.png` are linked from every page as icons. A size in the
  name, as in `favicon-32x32.png`, becomes the link's `sizes`.
- Anything else (`humans.txt`, `.well-known/…`) is copied but not linked.
- Hidden files such as `.DS_Store` are skipped.
- A file named like one the build writes (`index.html`, `robots.txt`, `img/`…)
  stops the build with an error.

Without `root_dir`, the site has no favicon.

## Block or allow a crawler

`web/templates/robots.txt` becomes the site's `/robots.txt`. It lets search
engines in and asks AI training and dataset crawlers to stay out. To block
another crawler, add a `User-agent: <name>` line to the first group, above
`Disallow: /`. Well-behaved crawlers obey it; it can't stop the ones that
don't.

The build also writes `/sitemap.xml`, listing the front page, every album and
every photo page with its full-size image, and points to it from
`robots.txt`. Both need `base_url` in `site.toml`; without it there is no
sitemap.

## What the build warnings mean

| Warning | What to do |
|---|---|
| `N photos have no alt text` | Add `alt = "…"` to those photos |
| `camera "…" is not in site.toml [cameras]` | Add a friendly name under `[cameras]` in `site.toml` |
| `[photos] entry "X" matches no photo` | Remove the section, or fix the filename typo |
| `has no capture date` | That photo is ordered by file date instead. Usually safe to ignore. |
| `has no exposure fields` | The shooting-details line is left out for that photo |
| `site.toml has no base_url` | Add `base_url = "https://photos.example.com"`, your site's URL; without it there's no sitemap and no link previews |
