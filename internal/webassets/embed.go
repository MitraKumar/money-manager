package webassets

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed dist/index.html dist/assets/*
var frontend embed.FS

func Register(mux *http.ServeMux) error {
	assets, err := fs.Sub(frontend, "dist")
	if err != nil {
		return err
	}
	files := http.FileServerFS(assets)
	mux.HandleFunc("GET /assets/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		files.ServeHTTP(w, r)
	})
	// Match only the front-end routes. Unknown API paths and missing assets
	// must still return 404 rather than being masked by the React entry point.
	for _, pattern := range []string{
		"GET /{$}",
		"GET /overview", "GET /overview/{$}",
		"GET /transactions", "GET /transactions/{$}",
		"GET /transactions/{id}", "GET /transactions/{id}/{$}",
		"GET /accounts", "GET /accounts/{$}",
		"GET /accounts/{id}", "GET /accounts/{id}/{$}",
		"GET /settings", "GET /settings/{$}",
		"GET /sign-in", "GET /sign-in/{$}",
		"GET /sign-up", "GET /sign-up/{$}",
		"GET /onboarding", "GET /onboarding/{$}",
	} {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFileFS(w, r, assets, "index.html")
		})
	}
	return nil
}
