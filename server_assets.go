package main

import (
	"embed"
	"io"
	"net/http"
	"path"
	"strings"
)

//go:embed ui/dist/* ui/dist/assets/* ui/tool-icons/*
var uiAssets embed.FS

func handleUIPage(w http.ResponseWriter, r *http.Request) {
	setLocalUIContentPolicy(w)
	serveEmbeddedFile(w, r, "ui/dist/index.html", "text/html; charset=utf-8", false)
}

func setLocalUIContentPolicy(w http.ResponseWriter) {
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'none'; frame-src 'none'; form-action 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
}

func handleUIAsset(w http.ResponseWriter, r *http.Request) {
	cleaned := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if !strings.HasPrefix(cleaned, "assets/") || strings.Contains(strings.TrimPrefix(cleaned, "assets/"), "/") {
		http.NotFound(w, r)
		return
	}
	assetPath := "ui/dist/" + cleaned
	serveEmbeddedFile(w, r, assetPath, contentTypeFor(assetPath), false)
}

func serveEmbeddedFile(w http.ResponseWriter, r *http.Request, path, ctype string, icon bool) {
	f, err := uiAssets.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	if stat, err := f.Stat(); err != nil || stat.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", ctype)
	if !icon {
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")
	} else {
		w.Header().Set("Cache-Control", "private, max-age=3600")
	}
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, f)
	}
}

func contentTypeFor(path string) string {
	switch {
	case strings.HasSuffix(path, ".css"):
		return "text/css; charset=utf-8"
	case strings.HasSuffix(path, ".js"):
		return "application/javascript; charset=utf-8"
	case strings.HasSuffix(path, ".html"):
		return "text/html; charset=utf-8"
	case strings.HasSuffix(path, ".webp"):
		return "image/webp"
	case strings.HasSuffix(path, ".svg"):
		return "image/svg+xml; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}
