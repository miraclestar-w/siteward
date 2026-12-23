package api

import (
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
)

var gzipWriterPool = sync.Pool{
	New: func() any {
		w, _ := gzip.NewWriterLevel(io.Discard, gzip.DefaultCompression)
		return w
	},
}

// applySecurityHeaders sets baseline browser hardening headers on every HTTP response.
func applySecurityHeaders(w http.ResponseWriter) {
	h := w.Header()
	if h.Get("X-Content-Type-Options") == "" {
		h.Set("X-Content-Type-Options", "nosniff")
	}
	if h.Get("X-Frame-Options") == "" {
		h.Set("X-Frame-Options", "SAMEORIGIN")
	}
	if h.Get("Referrer-Policy") == "" {
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	}
	if h.Get("Permissions-Policy") == "" {
		h.Set("Permissions-Policy", "camera=(self), microphone=(), geolocation=()")
	}
}

const defaultMaxJSONBodyBytes int64 = 4 << 20 // 4 MiB cap for standard JSON/API payloads

func isLargeUploadRequest(r *http.Request) bool {
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "multipart/form-data") {
		return true
	}
	p := r.URL.Path
	return strings.HasPrefix(p, "/api/v1/system/backup/restore") ||
		strings.HasPrefix(p, "/api/v1/system/backup/verify") ||
		strings.HasPrefix(p, "/api/v1/import/excel") ||
		strings.HasPrefix(p, "/api/v1/attachments") ||
		strings.HasPrefix(p, "/api/v1/governance/circuits/import-csv")
}

// limitRequestBody bounds standard JSON/API request payloads to prevent memory exhaustion DoS.
// Multipart and backup/import endpoints enforce their own dedicated larger limits.
func limitRequestBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			if !isLargeUploadRequest(r) {
				if r.ContentLength > defaultMaxJSONBodyBytes {
					writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "request body too large"})
					return
				}
				if r.Body != nil {
					r.Body = http.MaxBytesReader(w, r.Body, defaultMaxJSONBodyBytes)
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// recoverPanic wraps an http.Handler so handler panics are logged cleanly and never drop connections abruptly.
func recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("http handler panic recovered",
					"component", "http",
					"request_id", w.Header().Get("X-Request-ID"),
					"method", r.Method,
					"path", r.URL.Path,
					"panic", rec,
					"stack", string(debug.Stack()),
				)
				if w.Header().Get("Content-Type") == "" {
					writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
				}
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func isCompressibleContentType(ct string) bool {
	ct = strings.ToLower(strings.TrimSpace(ct))
	if idx := strings.IndexByte(ct, ';'); idx >= 0 {
		ct = strings.TrimSpace(ct[:idx])
	}
	switch ct {
	case "application/json",
		"application/javascript",
		"text/plain",
		"text/csv",
		"text/html",
		"text/css",
		"image/svg+xml",
		"application/xml",
		"text/xml":
		return true
	default:
		return strings.HasSuffix(ct, "+json") || strings.HasSuffix(ct, "+xml")
	}
}

type gzipResponseWriter struct {
	http.ResponseWriter
	gz          *gzip.Writer
	decided     bool
	compressing bool
	statusCode  int
}

func (g *gzipResponseWriter) decide(statusCode int) {
	if g.decided {
		return
	}
	g.decided = true
	g.statusCode = statusCode
	if statusCode == http.StatusNoContent || statusCode == http.StatusNotModified || statusCode < 200 {
		g.ResponseWriter.WriteHeader(statusCode)
		return
	}
	h := g.Header()
	if h.Get("Content-Encoding") == "" && isCompressibleContentType(h.Get("Content-Type")) {
		g.compressing = true
		h.Del("Content-Length")
		h.Set("Content-Encoding", "gzip")
		h.Add("Vary", "Accept-Encoding")
		gw := gzipWriterPool.Get().(*gzip.Writer)
		gw.Reset(g.ResponseWriter)
		g.gz = gw
	}
	g.ResponseWriter.WriteHeader(statusCode)
}

func (g *gzipResponseWriter) WriteHeader(code int) {
	g.decide(code)
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) {
	if !g.decided {
		if g.Header().Get("Content-Type") == "" {
			g.Header().Set("Content-Type", http.DetectContentType(b))
		}
		g.decide(http.StatusOK)
	}
	if g.compressing && g.gz != nil {
		return g.gz.Write(b)
	}
	return g.ResponseWriter.Write(b)
}

func (g *gzipResponseWriter) Flush() {
	if g.compressing && g.gz != nil {
		_ = g.gz.Flush()
	}
	if fl, ok := g.ResponseWriter.(http.Flusher); ok {
		fl.Flush()
	}
}

func (g *gzipResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if hj, ok := g.ResponseWriter.(http.Hijacker); ok {
		return hj.Hijack()
	}
	return nil, nil, http.ErrNotSupported
}

func (g *gzipResponseWriter) Unwrap() http.ResponseWriter {
	return g.ResponseWriter
}

func (g *gzipResponseWriter) Close() {
	if g.gz != nil {
		_ = g.gz.Close()
		g.gz.Reset(io.Discard)
		gzipWriterPool.Put(g.gz)
		g.gz = nil
	}
}

// gzipMiddleware transparently gzips compressible API responses when the client advertises gzip support.
// WebSocket upgrades and binary/pre-compressed downloads (ZIP/PDF/XLSX/PNG/JPEG) pass through untouched.
func gzipMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead ||
			!strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") ||
			strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			next.ServeHTTP(w, r)
			return
		}
		grw := &gzipResponseWriter{ResponseWriter: w}
		defer grw.Close()
		next.ServeHTTP(grw, r)
	})
}

// writeETagJSON encodes payload as JSON with a deterministic weak ETag and responds 304 Not Modified when matched.
func writeETagJSON(w http.ResponseWriter, r *http.Request, cacheControl string, payload any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		writeInternalError(w, "etag.marshal", err)
		return
	}
	sum := sha256.Sum256(raw)
	etag := `W/"` + hex.EncodeToString(sum[:12]) + `"`
	w.Header().Set("ETag", etag)
	if cacheControl != "" {
		w.Header().Set("Cache-Control", cacheControl)
	}
	if inm := strings.TrimSpace(r.Header.Get("If-None-Match")); inm != "" && (inm == etag || strings.Contains(inm, etag)) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func withStaticCache(cacheControl string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", cacheControl)
		next.ServeHTTP(w, r)
	})
}
