// Package album loads albums/*.toml and provides naming helpers.
package album

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/BurntSushi/toml"
	"golang.org/x/text/unicode/norm"
)

// PhotoText is the hand-written text for one photo.
type PhotoText struct{ Title, Caption, Alt string }

// File is one albums/<slug>.toml.
type File struct {
	Slug        string               // from file name, set by Load
	Folder      string               `toml:"folder"`
	Title       string               `toml:"title"`
	Description string               `toml:"description"`
	Cover       string               `toml:"cover"`
	Date        time.Time            `toml:"date"`   // zero = unset; TOML local date
	Photos      map[string]PhotoText `toml:"photos"` // key: source filename
}

// Load reads one album file.
func Load(path string) (File, error) {
	var f File
	if _, err := toml.DecodeFile(path, &f); err != nil {
		return File{}, fmt.Errorf("%s: %w", path, err)
	}
	if f.Folder == "" {
		return File{}, fmt.Errorf("%s: missing required key \"folder\"", path)
	}
	f.Slug = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	return f, nil
}

// LoadDir loads every *.toml in dir, sorted by slug.
func LoadDir(dir string) ([]File, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.toml"))
	if err != nil {
		return nil, err
	}
	var out []File
	for _, p := range paths {
		f, err := Load(p)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out, nil
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// Slugify lowercases, folds accents to ASCII and joins alphanumeric runs with "-".
func Slugify(s string) string {
	return strings.Trim(nonSlug.ReplaceAllString(fold(s), "-"), "-")
}

var nonPhotoSlug = regexp.MustCompile(`[^a-z0-9_]+`)

// PhotoSlug turns a photo file name into its URL slug: extension stripped,
// lowercased, accents folded, runs of anything but [a-z0-9_] joined with "-",
// and "-" / "_" trimmed from the ends. Underscores survive (DSC_0412.jpg ->
// dsc_0412).
func PhotoSlug(name string) string {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	return strings.Trim(nonPhotoSlug.ReplaceAllString(fold(base), "-"), "-_")
}

// fold lowercases s and strips combining accents.
func fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	return strings.ToLower(b.String())
}

var trailingDate = regexp.MustCompile(`\s*(\d{4}-\d{2}-\d{2})$`)

// FolderDate returns the trailing YYYY-MM-DD of a folder name, if any.
func FolderDate(folder string) (time.Time, bool) {
	m := trailingDate.FindStringSubmatch(folder)
	if m == nil {
		return time.Time{}, false
	}
	d, err := time.Parse("2006-01-02", m[1])
	return d, err == nil
}

// TitleFromFolder derives a display title from a folder name.
func TitleFromFolder(folder string) string {
	folder = trailingDate.ReplaceAllString(folder, "")
	words := strings.FieldsFunc(folder, func(r rune) bool { return r == '-' || r == '_' || unicode.IsSpace(r) })
	for i, w := range words {
		r := []rune(w)
		r[0] = unicode.ToUpper(r[0])
		words[i] = string(r)
	}
	return strings.Join(words, " ")
}

// IsJPEG reports whether name has a .jpg or .jpeg extension in any case.
func IsJPEG(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg":
		return true
	}
	return false
}
