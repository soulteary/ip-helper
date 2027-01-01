package web

import (
	"compress/gzip"
	"io"
	"log"
	"net/http"
	"path"
	"runtime/debug"
	"strings"
	"time"
)

func acceptsGzip(r *http.Request) bool {
	if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") || strings.Contains(r.Header.Get("Connection"), "Upgrade") {
		return false
	}
	switch path.Ext(r.URL.Path) {
	case ".png", ".jpg", ".jpeg", ".gif":
		return false
	}
	return true
}

// Choose the encoding on the first write, when both the status and the
// presence of a body are known. Leave errors and pre-encoded content alone.
type wrappedResponse struct {
	http.ResponseWriter
	status         int
	compress, sent bool
	gz             *gzip.Writer
}

func (w *wrappedResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *wrappedResponse) WriteHeader(code int) {
	if w.status != 0 {
		return
	}
	if code < 200 {
		w.ResponseWriter.WriteHeader(code)
		return
	}
	w.status = code
}

func (w *wrappedResponse) send(body bool) {
	if w.sent {
		return
	}
	w.sent = true
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if body && w.compress && w.status < 300 && w.status != http.StatusNoContent && w.Header().Get("Content-Encoding") == "" {
		w.Header().Del("Content-Length")
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		w.gz, _ = gzip.NewWriterLevel(w.ResponseWriter, gzip.BestCompression)
	}
	w.ResponseWriter.WriteHeader(w.status)
}

func (w *wrappedResponse) Write(b []byte) (int, error) {
	w.send(true)
	if w.gz != nil {
		return w.gz.Write(b)
	}
	return w.ResponseWriter.Write(b)
}

func middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		out := &wrappedResponse{ResponseWriter: w, compress: acceptsGzip(r)}
		defer func() {
			if p := recover(); p != nil {
				if p == http.ErrAbortHandler {
					panic(p)
				}
				log.Printf("request panic: %v\n%s", p, debug.Stack())
				if !out.sent {
					out.status = http.StatusInternalServerError
				}
			}
			out.send(false)
			if out.gz != nil {
				_ = out.gz.Close()
			}
			log.Printf("%s %s %d %s", r.Method, r.URL.Path, out.status, time.Since(start))
		}()
		next.ServeHTTP(out, r)
	})
}

func notFound(w http.ResponseWriter, r *http.Request) {
	// Unmatched requests historically return an empty body with gzip enabled.
	if acceptsGzip(r) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusNotFound)
	io.WriteString(w, "404 page not found")
}

func redirectSlash(w http.ResponseWriter, r *http.Request, target string) {
	u := *r.URL
	u.Path = target
	if p := path.Clean(r.Header.Get("X-Forwarded-Prefix")); p != "." {
		p = strings.Map(func(c rune) rune {
			if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '/' || c == '-' {
				return c
			}
			return -1
		}, p)
		u.Path = strings.TrimSuffix(p, "/") + target
	}
	code := http.StatusTemporaryRedirect
	if r.Method == http.MethodGet {
		code = http.StatusMovedPermanently
	}
	http.Redirect(w, r, u.RequestURI(), code)
}
