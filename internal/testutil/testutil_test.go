package testutil

import (
	"path/filepath"
	"testing"
)

func TestWriteJPEGAndExiftool(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "a.jpg")
	WriteJPEG(t, p, 40, 30)
	if got := Exiftool(t, "-s3", "-ImageSize", p); got != "40x30" {
		t.Errorf("ImageSize = %q, want 40x30", got)
	}
}
