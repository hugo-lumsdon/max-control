// The HTTP boundary handles JSON, browser isolation and failed-request diagnostics.
package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"

	"maxcontrol/internal/diagnostics"
)

func respond(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// decode accepts exactly one JSON value and rejects misspelled fields.
func decode(w http.ResponseWriter, r *http.Request, value any) error {
	return decodeLimit(w, r, value, 32768)
}

// Configuration imports can be larger than individual control requests.
func decodeLimit(w http.ResponseWriter, r *http.Request, value any, limit int64) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if e := decoder.Decode(value); e != nil {
		return e
	}
	if e := decoder.Decode(new(any)); e != io.EOF {
		return fmt.Errorf("request must contain exactly one JSON value")
	}
	return nil
}

func protect(next http.Handler, allowedHosts ...string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		host := r.Host
		if h, _, e := net.SplitHostPort(host); e == nil {
			host = h
		}
		host = strings.ToLower(strings.TrimSuffix(host, "."))
		allowed := host == "localhost" || net.ParseIP(host) != nil
		for _, name := range allowedHosts {
			if strings.EqualFold(name, host) {
				allowed = true
			}
		}
		if !allowed {
			http.Error(w, "Host rejected; configure --allowed-host for a reverse proxy", 403)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			origin := r.Header.Get("Origin")
			if origin != "" && origin != "http://"+r.Host && origin != "https://"+r.Host {
				http.Error(w, "Origin rejected", 403)
				return
			}
			if r.Method == "POST" {
				kind, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
				if e != nil || kind != "application/json" {
					http.Error(w, "JSON required", 415)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func respondStatus(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

type responseStatus struct {
	http.ResponseWriter
	status int
	detail string
}

func (w *responseStatus) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseStatus) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = 200
	}
	if w.status >= 400 && len(w.detail) < 512 {
		w.detail += string(b)
		if len(w.detail) > 512 {
			w.detail = w.detail[:512]
		}
	}
	return w.ResponseWriter.Write(b)
}

func requestLog(next http.Handler, l *diagnostics.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := &responseStatus{ResponseWriter: w}
		next.ServeHTTP(response, r)
		if response.status >= 400 {
			l.Add("WARN", "http", fmt.Sprintf("%s %s: HTTP %d %s", r.Method, r.URL.Path, response.status, strings.TrimSpace(response.detail)), r.PathValue("address"), "")
		}
	})
}
