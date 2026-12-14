package album

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpsertCreates(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nelson.toml")
	added, err := Upsert(p, "Nelson 2026-10-02", []string{"B.jpg", "A.jpg"})
	if err != nil || added != 2 {
		t.Fatalf("added=%d err=%v", added, err)
	}
	b, _ := os.ReadFile(p)
	want := "folder = \"Nelson 2026-10-02\"\n\n[photos.\"A.jpg\"]\ntitle = \"\"\ncaption = \"\"\nalt = \"\"\n\n[photos.\"B.jpg\"]\ntitle = \"\"\ncaption = \"\"\nalt = \"\"\n"
	if string(b) != want {
		t.Errorf("got:\n%s\nwant:\n%s", b, want)
	}
	f, err := Load(p)
	if err != nil || len(f.Photos) != 2 || f.Folder != "Nelson 2026-10-02" {
		t.Errorf("load: %v %v", f, err)
	}
}

func TestUpsertQuotesAwkwardNames(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.toml")
	name := `DSC 01434 (2) "q" \b.JPG`
	if _, err := Upsert(p, `We "ird"`, []string{name}); err != nil {
		t.Fatal(err)
	}
	f, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := f.Photos[name]; !ok || f.Folder != `We "ird"` {
		t.Errorf("round trip failed: %+v", f)
	}
}

func TestUpsertPreservesExistingText(t *testing.T) {
	p := filepath.Join(t.TempDir(), "n.toml")
	orig := "# my comment\nfolder = \"N\"\ndescription = \"Lake\"\n\n[photos.\"A.jpg\"]\ntitle = \"Dawn\"   # keep\ncaption = \"\"\n"
	os.WriteFile(p, []byte(orig), 0o644)
	added, err := Upsert(p, "N", []string{"A.jpg", "B.jpg"})
	if err != nil || added != 1 {
		t.Fatalf("added=%d err=%v", added, err)
	}
	b, _ := os.ReadFile(p)
	if !bytes.HasPrefix(b, []byte(orig)) {
		t.Errorf("original not a prefix:\n%s", b)
	}
	if rest := string(b[len(orig):]); !strings.Contains(rest, `[photos."B.jpg"]`) || strings.Contains(rest, "A.jpg") {
		t.Errorf("bad appendix: %q", rest)
	}
}

func TestUpsertNoChange(t *testing.T) {
	p := filepath.Join(t.TempDir(), "n.toml")
	orig := "folder = \"N\"\n\n[photos.\"A.jpg\"]\ntitle = \"x\"\n"
	os.WriteFile(p, []byte(orig), 0o644)
	added, err := Upsert(p, "N", []string{"A.jpg"})
	b, _ := os.ReadFile(p)
	if err != nil || added != 0 || string(b) != orig {
		t.Errorf("added=%d err=%v bytes=%q", added, err, b)
	}
}
