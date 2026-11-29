// Package httpapi exposes the local browser interface and JSON API.
package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"maxcontrol/internal/cube"
	"maxcontrol/internal/diagnostics"
	"maxcontrol/internal/history"
	"maxcontrol/internal/planner"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// New serves embedded assets. Host and Origin checks prevent cross-site writes;
// this is a local application, not an authenticated public internet service.
func New(c *cube.Client, plan *planner.Planner, logs *diagnostics.Logger, assets fs.FS, allowedHosts ...string) http.Handler {
	return NewWithHistory(c, plan, logs, assets, nil, allowedHosts...)
}

// NewWithHistory adds optional, independently failing observation storage.
func NewWithHistory(c *cube.Client, plan *planner.Planner, logs *diagnostics.Logger, assets fs.FS, temperatures *history.Store, allowedHosts ...string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/history", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if temperatures == nil {
			http.Error(w, "Temperature history storage unavailable; inspect Logs", 503)
			return
		}
		hours := 24
		if value := r.URL.Query().Get("hours"); value != "" {
			n, e := strconv.Atoi(value)
			if e != nil || n < 1 || n > 366*24 {
				http.Error(w, "hours must be between 1 and 8784", 400)
				return
			}
			hours = n
		}
		end := time.Now().Unix() + 1
		data, e := temperatures.Query(end-int64(hours)*3600, end, 1440)
		if e != nil {
			logs.Add("ERROR", "history", "Cannot read temperature history: "+e.Error(), "", "")
			http.Error(w, "Cannot read temperature history; inspect Logs", 500)
			return
		}
		respond(w, data)
	})
	mux.HandleFunc("POST /api/refresh", func(w http.ResponseWriter, r *http.Request) {
		c.RequestRefresh()
		respond(w, map[string]bool{"queued": true})
	})
	mux.HandleFunc("GET /api/logs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		respond(w, logs.Snapshot())
	})
	mux.HandleFunc("GET /api/logs/download", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.Header().Set("Content-Disposition", `attachment; filename="max-control-logs.jsonl"`)
		fmt.Fprint(w, logs.Export())
	})
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(c.Snapshot())
	})
	mux.HandleFunc("GET /api/backup", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="max-control-backup.json"`)
		json.NewEncoder(w).Encode(map[string]any{"cube": c.Snapshot(), "planner": plan.Snapshot()})
	})
	mux.HandleFunc("POST /api/devices/{address}", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Kind        string          `json:"kind"`
			Temperature float64         `json:"temperature"`
			Mode        string          `json:"mode"`
			Schedule    [][]cube.Period `json:"schedule"`
		}
		if e := decode(w, r, &req); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		op, e := c.Submit(r.PathValue("address"), req.Kind, req.Temperature, req.Mode, req.Schedule)
		if e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(202)
		json.NewEncoder(w).Encode(op)
	})
	mux.HandleFunc("POST /api/settings", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Action   string `json:"action"`
			Mode     string `json:"mode"`
			Address  string `json:"address"`
			Serial   string `json:"serial"`
			Timezone string `json:"timezone"`
		}
		if e := decode(w, r, &req); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		switch req.Action {
		case "connection":
			if e := c.SaveConnection(req.Mode, req.Address, req.Serial); e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			respond(w, c.Snapshot())

		case "timezone-override":
			if e := c.SaveTimezoneOverride(req.Timezone); e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			respond(w, c.Snapshot())
		case "cube-timezone":
			op, e := c.SubmitTimezone(req.Timezone)
			if e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			respondStatus(w, http.StatusAccepted, op)
		default:
			http.Error(w, "unknown settings action", 400)
		}
	})
	mux.HandleFunc("GET /api/planner", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		respond(w, plan.Snapshot())
	})
	mux.HandleFunc("POST /api/groups", func(w http.ResponseWriter, r *http.Request) {
		var g planner.Group
		if err := decode(w, r, &g); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		saved, err := plan.SaveGroup(g)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		respond(w, saved)
	})
	mux.HandleFunc("DELETE /api/groups/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := plan.DeleteGroup(r.PathValue("id")); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		respond(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/apply", func(w http.ResponseWriter, r *http.Request) {
		var a planner.Apply
		if err := decode(w, r, &a); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if len(a.Rooms) < 1 || len(a.Rooms) > 50 {
			http.Error(w, "choose 1–50 rooms", 400)
			return
		}
		respond(w, plan.Apply(a))
	})
	mux.HandleFunc("POST /api/exceptions", func(w http.ResponseWriter, r *http.Request) {
		var ex planner.Exception
		if err := decode(w, r, &ex); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		saved, err := plan.AddException(ex)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		respond(w, saved)
	})
	mux.HandleFunc("DELETE /api/exceptions/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := plan.Cancel(r.PathValue("id")); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		respond(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/discovery", func(w http.ResponseWriter, r *http.Request) {
		cubes, e := c.Discover(r.Context())
		if e != nil {
			http.Error(w, e.Error(), 502)
			return
		}
		respond(w, cubes)
	})
	mux.Handle("/", http.FileServer(http.FS(assets)))
	return requestLog(protect(mux, allowedHosts...), logs)
}

func respond(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// decode accepts exactly one JSON value and rejects misspelled fields.
func decode(w http.ResponseWriter, r *http.Request, value any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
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
