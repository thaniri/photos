package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServeS3Semantics(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"index.html":         "home",
		"404.html":           "not found page",
		"album/a/index.html": "album a",
		"img/x.jpg":          "\xff\xd8\xff\xe0jpeg",
	} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	srv := httptest.NewServer(serveHandler(dir))
	defer srv.Close()

	for _, tc := range []struct {
		path, body, ctype string
		status            int
	}{
		{"/", "home", "text/html; charset=utf-8", 200},
		{"/album/a/", "album a", "text/html; charset=utf-8", 200},
		{"/img/x.jpg", "\xff\xd8\xff\xe0jpeg", "image/jpeg", 200},
		{"/nope/", "not found page", "text/html; charset=utf-8", 404},
		{"/nope.html", "not found page", "text/html; charset=utf-8", 404},
		{"/album/", "not found page", "text/html; charset=utf-8", 404}, // no index.html: no listing
	} {
		resp, err := http.Get(srv.URL + tc.path)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != tc.status || string(b) != tc.body || resp.Header.Get("Content-Type") != tc.ctype {
			t.Errorf("GET %s = %d %q %q, want %d %q %q", tc.path,
				resp.StatusCode, resp.Header.Get("Content-Type"), b, tc.status, tc.ctype, tc.body)
		}
	}
}

func TestServeNoTraversal(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "public")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "404.html"), []byte("not found page"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "secret.txt"), []byte("SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := serveHandler(dir)
	srv := httptest.NewServer(h)
	defer srv.Close()

	for _, raw := range []string{"/../secret.txt", "/%2e%2e/secret.txt", "/..%2fsecret.txt", "/a/../../secret.txt", "/%2e%2e%2fsecret.txt"} {
		// Straight into the handler, so no client or server cleans the path.
		req := httptest.NewRequest("GET", raw, nil)
		if !strings.Contains(req.URL.Path, "..") {
			t.Fatalf("request path %q lost its dot segments", req.URL.Path)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if strings.Contains(rec.Body.String(), "SECRET") {
			t.Errorf("handler %s (path %q) leaked the file outside dir", raw, req.URL.Path)
		}

		// Over a raw connection, byte for byte.
		conn, err := net.Dial("tcp", srv.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n", raw)
		b, err := io.ReadAll(conn)
		conn.Close()
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "SECRET") {
			t.Errorf("server %s leaked the file outside dir", raw)
		}
	}
}
