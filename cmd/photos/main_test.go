package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestHelpExitsZero(t *testing.T) {
	// Flag usage is printed to os.Stderr; keep test output quiet.
	devnull, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer devnull.Close()
	saved := os.Stderr
	os.Stderr = devnull
	t.Cleanup(func() { os.Stderr = saved })

	for _, cmd := range []string{"build", "serve", "new-album"} {
		for _, flag := range []string{"-h", "-help", "--help"} {
			var stderr bytes.Buffer
			if code := dispatch([]string{cmd, flag}, &stderr); code != 0 {
				t.Errorf("photos %s %s: exit %d, stderr %q", cmd, flag, code, stderr.String())
			}
			if strings.Contains(stderr.String(), "help requested") {
				t.Errorf("photos %s %s printed %q", cmd, flag, stderr.String())
			}
		}
	}
	var stderr bytes.Buffer
	if code := dispatch([]string{"build", "-nope"}, &stderr); code == 0 {
		t.Error("photos build -nope: exit 0, want non-zero")
	}
}
