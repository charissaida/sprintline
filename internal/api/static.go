package api

import (
	"bytes"
	"compress/gzip"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

type asset struct {
	raw, zip []byte
	ctype    string
	cache    string
}

// static menyajikan frontend dari memori, sudah dikompresi sekali saat aplikasi mulai.
func static(files fs.FS) http.Handler {
	assets := map[string]asset{}
	fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(path.Base(p), ".") {
			return err
		}
		raw, err := fs.ReadFile(files, p)
		if err != nil {
			return err
		}
		a := asset{raw: raw, ctype: contentType(p), cache: "no-cache"}
		if strings.HasPrefix(p, "assets/") { // nama berkas memuat hash isinya
			a.cache = "public, max-age=31536000, immutable"
		}
		if !strings.HasSuffix(p, ".png") && len(raw) > 1024 {
			var b bytes.Buffer
			z, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
			z.Write(raw)
			z.Close()
			a.zip = b.Bytes()
		}
		assets["/"+p] = a
		return nil
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Metode tidak didukung", http.StatusMethodNotAllowed)
			return
		}
		a, ok := assets[r.URL.Path]
		if !ok && path.Ext(r.URL.Path) == "" { // rute milik SPA
			a, ok = assets["/index.html"]
		}
		if !ok {
			http.NotFound(w, r)
			return
		}
		h := w.Header()
		h.Set("Content-Type", a.ctype)
		h.Set("Cache-Control", a.cache)
		body := a.raw
		if a.zip != nil {
			h.Set("Vary", "Accept-Encoding")
			if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
				h.Set("Content-Encoding", "gzip")
				body = a.zip
			}
		}
		w.Write(body)
	})
}

// contentType tidak bergantung pada registry Windows, yang kadang salah untuk .js.
func contentType(p string) string {
	switch path.Ext(p) {
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".html":
		return "text/html; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".webmanifest":
		return "application/manifest+json"
	}
	if t := mime.TypeByExtension(path.Ext(p)); t != "" {
		return t
	}
	return "application/octet-stream"
}
