package api

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"
)

var squeezable = map[string]string{".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".html": "text/html; charset=utf-8", ".svg": "image/svg+xml", ".json": "application/json", ".webmanifest": "application/manifest+json"}

type page struct {
	raw, small []byte
	tag        string
}

func takesGzip(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept-Encoding"), "gzip")
}

// static serves the web app. Text is compressed once and kept, which makes the first visit a third of the size.
func (s *Server) static() http.Handler {
	var kept sync.Map
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if st, err := fs.Stat(s.Static, p); p == "" || err != nil || st.IsDir() {
			p = "index.html"
		}
		b, err := fs.ReadFile(s.Static, p)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		kind := squeezable[path.Ext(p)]
		sum := sha256.Sum256(b)
		tag := hex.EncodeToString(sum[:8])
		v, ok := kept.Load(p)
		if !ok || v.(page).tag != tag {
			pg := page{raw: b, tag: tag}
			if kind != "" {
				var z bytes.Buffer
				g, _ := gzip.NewWriterLevel(&z, gzip.BestCompression)
				_, _ = g.Write(b)
				_ = g.Close()
				pg.small = z.Bytes()
			}
			kept.Store(p, pg)
			v = pg
		}
		pg := v.(page)
		// Always revalidate so a new release never mixes with old modules; the content-hash ETag makes unchanged files a cheap 304.
		w.Header().Set("Cache-Control", "no-cache")
		if kind != "" {
			w.Header().Set("Content-Type", kind)
			w.Header().Set("Vary", "Accept-Encoding")
			if takesGzip(r) {
				w.Header().Set("Content-Encoding", "gzip")
				w.Header().Set("ETag", `"`+tag+`-z"`)
				http.ServeContent(w, r, p, time.Time{}, bytes.NewReader(pg.small))
				return
			}
		}
		w.Header().Set("ETag", `"`+tag+`"`)
		http.ServeContent(w, r, p, time.Time{}, bytes.NewReader(pg.raw))
	})
}

const bigAnswer = 16 << 10

// squeeze compresses the farm's long lists. Everything else passes straight through.
func squeeze(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || !strings.HasPrefix(r.URL.Path, "/api/farms/") || !takesGzip(r) {
			next.ServeHTTP(w, r)
			return
		}
		q := &squeezer{ResponseWriter: w}
		next.ServeHTTP(q, r)
		q.done()
	})
}

// squeezer waits with the status until the first write: writeJSON writes its whole answer at once.
type squeezer struct {
	http.ResponseWriter
	status int
	gz     *gzip.Writer
	begun  bool
}

func (q *squeezer) WriteHeader(status int) {
	if q.status = status; status != http.StatusOK || !strings.HasPrefix(q.Header().Get("Content-Type"), "application/json") {
		q.begin(0)
	}
}

func (q *squeezer) begin(size int) {
	if q.begun {
		return
	}
	q.begun = true
	if size >= bigAnswer && strings.HasPrefix(q.Header().Get("Content-Type"), "application/json") && q.Header().Get("Content-Encoding") == "" && q.Header().Get("Content-Length") == "" {
		q.Header().Set("Content-Encoding", "gzip")
		q.Header().Add("Vary", "Accept-Encoding")
		q.gz, _ = gzip.NewWriterLevel(q.ResponseWriter, gzip.BestSpeed)
	}
	if q.status != 0 {
		q.ResponseWriter.WriteHeader(q.status)
	}
}

func (q *squeezer) Write(b []byte) (int, error) {
	q.begin(len(b))
	if q.gz == nil {
		return q.ResponseWriter.Write(b)
	}
	n, err := q.gz.Write(b)
	if err == nil {
		err = q.gz.Flush()
	}
	return n, err
}

func (q *squeezer) done() {
	q.begin(0)
	if q.gz != nil {
		_ = q.gz.Close()
	}
}

func (q *squeezer) Flush() {
	q.begin(0)
	if f, ok := q.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (q *squeezer) Unwrap() http.ResponseWriter { return q.ResponseWriter }
