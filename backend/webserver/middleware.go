package webserver

import (
	"net"
	"net/http"
)

const (
	coverOrigin  = "https://media.kitsu.app https://media.kitsu.io https://cdn.jkdesa.com/assets/images/animes/video/image_thumb/ https://cdn.jkdesa.com/assets/images/animes/image/ https://cdn.jkdesa.com/assets/images/animes/personajes/ https://img.3cat.cat/multimedia/"
	frameSources = "https://anime.fansubs.cat https://jkanime.net/jkplayer/um https://jkanime.net/jkplayer/umv https://jkanime.net/jkplayer/tengu https://www.3cat.cat/video/embed/ https://www.youtube.com/embed/"
)

func localRequests(next http.Handler, host, origin string) http.Handler {
	_, port, _ := net.SplitHostPort(host)
	activationHost := net.JoinHostPort("localhost", port)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Host == activationHost && r.URL.Path == "/activar" && r.Method == http.MethodGet {
			// Return the hidden WebView to the origin that owns the worker.
			w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
			w.Header().Set("Refresh", "1; url="+origin+"/video-init.html?ready=1")
			w.Header().Set(contentTypeHeader, "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html><meta charset="utf-8"><meta name="color-scheme" content="dark">`))
			return
		}
		requestOrigin := r.Header.Get("Origin")
		if r.Host != host || (requestOrigin != "" && requestOrigin != origin) {
			http.Error(w, "Origen no permitido", http.StatusForbidden)
			return
		}
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		policy := "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self' " + coverOrigin + "; connect-src 'self'; worker-src 'self'; media-src 'self'; frame-src " + frameSources + "; base-uri 'none'; frame-ancestors 'none'; form-action 'none'"
		if r.URL.Path == "/sw.js" {
			policy = "default-src 'none'; script-src 'self'; connect-src 'self' https://*.mega.co.nz https://*.mega.nz; base-uri 'none'; frame-ancestors 'none'"
		}
		w.Header().Set("Content-Security-Policy", policy)
		next.ServeHTTP(w, r)
	})
}
