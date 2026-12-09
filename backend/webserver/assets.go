package webserver

import (
	"io/fs"
	"net/http"
	"path"
)

const contentTypeHeader = "Content-Type"

func registerAssets(mux *http.ServeMux, assets fs.FS) {
	files := http.FileServerFS(assets)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		switch path.Ext(r.URL.Path) {
		case ".js", ".mjs":
			w.Header().Set(contentTypeHeader, "text/javascript; charset=utf-8")
		case ".css":
			w.Header().Set(contentTypeHeader, "text/css; charset=utf-8")
		}
		files.ServeHTTP(w, r)
	})
}
