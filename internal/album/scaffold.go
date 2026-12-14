package album

import (
	"bytes"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// Upsert creates the album file at path, or appends blocks for filenames not
// yet listed. Existing bytes are never rewritten. It returns how many photo
// blocks were added.
func Upsert(path, folder string, filenames []string) (added int, err error) {
	existing, err := os.ReadFile(path)
	missing := err != nil && os.IsNotExist(err)
	if err != nil && !missing {
		return 0, err
	}
	var have struct {
		Photos map[string]PhotoText `toml:"photos"`
	}
	if !missing {
		if _, err := toml.Decode(string(existing), &have); err != nil {
			return 0, fmt.Errorf("%s: %w", path, err)
		}
	}
	names := append([]string(nil), filenames...)
	sort.Strings(names)

	var out bytes.Buffer
	for _, n := range names {
		if _, ok := have.Photos[n]; ok {
			continue
		}
		if have.Photos == nil {
			have.Photos = map[string]PhotoText{}
		}
		have.Photos[n] = PhotoText{}
		fmt.Fprintf(&out, "\n[photos.%s]\ntitle = \"\"\ncaption = \"\"\nalt = \"\"\n", tomlQuote(n))
		added++
	}
	if added == 0 {
		return 0, nil
	}
	var buf bytes.Buffer
	if missing {
		fmt.Fprintf(&buf, "folder = %s\n", tomlQuote(folder))
	} else {
		buf.Write(existing)
		if !bytes.HasSuffix(existing, []byte("\n")) {
			buf.WriteByte('\n')
		}
	}
	buf.Write(out.Bytes())
	return added, os.WriteFile(path, buf.Bytes(), 0o644)
}

// tomlQuote returns s as a TOML basic string.
func tomlQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\r':
			b.WriteString(`\r`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
