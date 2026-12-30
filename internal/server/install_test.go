package server

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
)

// Gambar pratinjau memakai alamat yang sedang dibuka, juga untuk tautan room.
func TestPreviewImageAddress(t *testing.T) {
	for _, c := range []struct {
		host  string
		proxy bool
		want  string
	}{
		{"mainjendral.com", true, "https://mainjendral.com/p.jpg"},
		{"localhost:8080", false, "http://localhost:8080/p.jpg"},
		{`x"><script>`, true, "/p.jpg"},
	} {
		e := newEnvWith(t, func(s *Server) {
			s.TrustProxy = c.proxy
			s.Static = fstest.MapFS{"index.html": {Data: []byte(`<meta property="og:image" content="/p.jpg" />`)}}
		})
		req, _ := http.NewRequest("GET", e.url+"/r/BREBO", nil)
		req.Host = c.host
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			continue // alamat yang rusak sudah ditolak sebelum sampai
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode == 200 && !strings.Contains(string(body), `content="`+c.want+`"`) {
			t.Errorf("%s: %s", c.host, body)
		}
	}
}

// Berkas pemasangan tidak boleh disimpan proxy, supaya tidak tertinggal versi.
func TestInstallFiles(t *testing.T) {
	e := newEnvWith(t, func(s *Server) {
		s.Static = fstest.MapFS{"index.html": {Data: []byte("x")}, "sw.js": {Data: []byte(strings.Repeat("// sw\n", 99))}, "manifest.webmanifest": {Data: []byte("{}")}}
	})
	for name, kind := range map[string]string{"/sw.js": "javascript", "/manifest.webmanifest": "application/manifest+json"} {
		res, err := http.Get(e.url + name)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.Header.Get("Cache-Control") != "no-cache" || !strings.Contains(res.Header.Get("Content-Type"), kind) {
			t.Errorf("%s: %v", name, res.Header)
		}
	}
}
