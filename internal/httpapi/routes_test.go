package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"maxcontrol/internal/cube"
	"maxcontrol/internal/diagnostics"
	"maxcontrol/internal/planner"
)

// Every test gets real handlers and fresh persistent state, without a worker or hardware.
func apiFixture(t *testing.T) (http.Handler, *cube.Client, string) {
	t.Helper()
	dir := t.TempDir()
	c := cube.New("192.0.2.1:62910", dir, true)
	p, e := planner.New(dir, c)
	if e != nil {
		t.Fatal(e)
	}
	l := diagnostics.New(dir)
	c.SetLogger(l)
	p.SetLogger(l)
	return New(c, p, l, fstest.MapFS{"index.html": {Data: []byte("<h1>MAX Control</h1>")}, "app.js": {Data: []byte("console.log('app')")}}, "heating.example"), c, dir
}
func call(t *testing.T, h http.Handler, method, path string, body any, want int) *httptest.ResponseRecorder {
	t.Helper()
	var content string
	if body != nil {
		b, e := json.Marshal(body)
		if e != nil {
			t.Fatal(e)
		}
		content = string(b)
	}
	r := httptest.NewRequest(method, "http://localhost"+path, strings.NewReader(content))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("%s %s: %d want %d: %s", method, path, w.Code, want, w.Body.String())
	}
	return w
}
func decodeResponse[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if e := json.Unmarshal(w.Body.Bytes(), &v); e != nil {
		t.Fatal(e)
	}
	return v
}
func TestReadRoutesAndExports(t *testing.T) {
	h, _, _ := apiFixture(t)
	for _, path := range []string{"/", "/app.js", "/api/state", "/api/planner", "/api/logs", "/api/logs/download", "/api/backup"} {
		t.Run(path, func(t *testing.T) {
			w := call(t, h, "GET", path, nil, 200)
			for _, header := range []string{"Content-Security-Policy", "X-Content-Type-Options", "Referrer-Policy"} {
				if w.Header().Get(header) == "" {
					t.Fatal("missing", header)
				}
			}
			if path == "/api/state" || path == "/api/planner" || path == "/api/logs" {
				if w.Header().Get("Cache-Control") != "no-store" {
					t.Fatal("cached private snapshot")
				}
			}
			if path == "/api/backup" {
				v := decodeResponse[map[string]json.RawMessage](t, w)
				if v["version"] == nil || v["settings"] == nil || v["groups"] == nil {
					t.Fatal("incomplete backup")
				}
			}
			if strings.Contains(path, "download") || path == "/api/backup" {
				if !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
					t.Fatal("missing download header")
				}
			}
		})
	}
	call(t, h, "GET", "/missing", nil, 404)
	call(t, h, "GET", "/api/refresh", nil, 404)
	call(t, h, "POST", "/api/refresh", nil, 200)
}
func TestGroupAndExceptionRoutesPersistAndCancel(t *testing.T) {
	h, c, dir := apiFixture(t)
	g := decodeResponse[planner.Group](t, call(t, h, "POST", "/api/groups", map[string]any{"name": "Downstairs", "rooms": []int{1, 2}}, 200))
	g.Name = "Ground floor"
	call(t, h, "POST", "/api/groups", g, 200)
	p, e := planner.New(dir, c)
	if e != nil || p.Snapshot().Groups[0].Name != "Ground floor" {
		t.Fatal("group edit not persisted", e)
	}
	call(t, h, "POST", "/api/groups", map[string]any{"name": "Bad", "rooms": []int{999}}, 400)
	call(t, h, "POST", "/api/groups", map[string]any{"name": "Bad", "rooms": []int{1, 1}}, 400)
	call(t, h, "POST", "/api/groups", map[string]any{"id": "unknown", "name": "Bad", "rooms": []int{1}}, 400)
	call(t, h, "DELETE", "/api/groups/"+g.ID, nil, 200)
	start := time.Now().UTC().Add(time.Hour).Truncate(time.Minute)
	ex := planner.Exception{Name: "Away", Rooms: []int{1, 2}, Start: start, End: start.Add(2 * time.Hour).Truncate(30 * time.Minute), Timezone: "UTC", Temperature: 16}
	saved := decodeResponse[planner.Exception](t, call(t, h, "POST", "/api/exceptions", ex, 200))
	call(t, h, "POST", "/api/exceptions", ex, 400)
	call(t, h, "DELETE", "/api/exceptions/"+saved.ID, nil, 200)
	call(t, h, "DELETE", "/api/exceptions/unknown", nil, 400)
	p, e = planner.New(dir, c)
	if e != nil || p.Snapshot().Exceptions[0].Status != "cancelled" {
		t.Fatal("cancel not persisted", e)
	}
}
func TestControlRoutesValidateAndReportPartialResults(t *testing.T) {
	h, c, _ := apiFixture(t)
	for _, body := range []any{
		map[string]any{"kind": "setpoint", "temperature": 31, "mode": "manual"},
		map[string]any{"kind": "setpoint", "temperature": 20, "mode": "wrong"},
		map[string]any{"kind": "schedule", "schedule": [][]cube.Period{}},
		map[string]any{"kind": "unknown"},
	} {
		call(t, h, "POST", "/api/devices/000001", body, 400)
	}
	call(t, h, "POST", "/api/devices/ffffff", map[string]any{"kind": "resume"}, 400)
	if len(c.Snapshot().Operations) != 0 {
		t.Fatal("invalid input queued hardware work")
	}
	op := decodeResponse[cube.Operation](t, call(t, h, "POST", "/api/devices/000001", map[string]any{"kind": "setpoint", "temperature": 21.5, "mode": "manual"}, 202))
	if op.ID == "" || op.Status != "queued" {
		t.Fatal("missing durable operation")
	}
	r := decodeResponse[[]planner.Result](t, call(t, h, "POST", "/api/apply", planner.Apply{Rooms: []int{2, 2, 999}, Kind: "resume"}, 200))
	if len(r) != 2 || r[0].Operation == "" || r[1].Error == "" {
		t.Fatalf("partial result hidden: %+v", r)
	}
	call(t, h, "POST", "/api/apply", planner.Apply{}, 400)
}
func TestSettingsValidationPersistenceAndBusyConnection(t *testing.T) {
	h, c, dir := apiFixture(t)
	for _, body := range []any{
		map[string]string{"action": "wrong"},
		map[string]string{"action": "connection", "mode": "wrong"},
		map[string]string{"action": "connection", "mode": "manual", "address": "http://bad"},
		map[string]string{"action": "timezone-override", "timezone": "Not/AZone"},
		map[string]string{"action": "cube-timezone", "timezone": "Not/AZone"},
	} {
		call(t, h, "POST", "/api/settings", body, 400)
	}
	call(t, h, "POST", "/api/settings", map[string]string{"action": "timezone-override", "timezone": "UTC"}, 200)
	call(t, h, "POST", "/api/settings", map[string]string{"action": "connection", "mode": "manual", "address": "192.0.2.2"}, 200)
	reloaded := cube.New("", dir, true).Snapshot()
	if reloaded.TimezoneOverride != "UTC" || reloaded.Address != "192.0.2.2:62910" {
		t.Fatalf("settings lost: %+v", reloaded)
	}
	h, c, _ = apiFixture(t)
	call(t, h, "POST", "/api/devices/000001", map[string]string{"kind": "resume"}, 202)
	call(t, h, "POST", "/api/settings", map[string]string{"action": "connection", "mode": "auto"}, 400)
	if c.Snapshot().Address != "192.0.2.1:62910" {
		t.Fatal("busy connection changed")
	}
}
func TestMalformedAndOversizedRequestsCannotMutateState(t *testing.T) {
	h, c, _ := apiFixture(t)
	for _, body := range []string{"", `{`, `null`, `{"kind":"resume","typo":1}`, `{"kind":"resume"}{}`, `{"kind":"` + strings.Repeat("x", 33000) + `"}`} {
		r := httptest.NewRequest("POST", "http://localhost/api/devices/000001", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 400 {
			t.Fatalf("invalid body accepted: %d", w.Code)
		}
	}
	if len(c.Snapshot().Operations) != 0 {
		t.Fatal("invalid request mutated queue")
	}
	logs := decodeResponse[struct {
		Entries []json.RawMessage `json:"entries"`
	}](t, call(t, h, "GET", "/api/logs", nil, 200))
	if len(logs.Entries) == 0 {
		t.Fatal("HTTP failures not logged")
	}
}
func TestAllowedProxyAndCrossOriginDelete(t *testing.T) {
	h, _, _ := apiFixture(t)
	for _, tc := range []struct {
		host, origin, method string
		want                 int
	}{
		{"heating.example", "", "GET", 200}, {"evil.example", "", "GET", 403},
		{"localhost", "https://evil.example", "DELETE", 403}, {"[::1]:8080", "", "GET", 200},
	} {
		r := httptest.NewRequest(tc.method, "http://"+tc.host+"/api/groups/unknown", nil)
		if tc.method == "GET" {
			r = httptest.NewRequest("GET", "http://"+tc.host+"/api/state", nil)
		}
		r.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatal(tc, w.Code)
		}
	}
}
func TestPersistenceErrorsReachAPIAndDoNotCreateGroups(t *testing.T) {
	h, _, dir := apiFixture(t)
	if e := os.Mkdir(filepath.Join(dir, "planner.json"), 0700); e != nil {
		t.Fatal(e)
	}
	call(t, h, "POST", "/api/groups", map[string]any{"name": "Unsaveable", "rooms": []int{1}}, 400)
	p := decodeResponse[planner.Data](t, call(t, h, "GET", "/api/planner", nil, 200))
	if len(p.Groups) != 0 {
		t.Fatal("failed group retained")
	}
}

func TestDiscoveryRouteUsesSimulatorAndJSON(t *testing.T) {
	h, _, _ := apiFixture(t)
	found := decodeResponse[[]cube.DiscoveredCube](t, call(t, h, "POST", "/api/discovery", map[string]any{}, 200))
	if len(found) != 1 || found[0].Serial != "SIMULATOR" {
		t.Fatal("unexpected discovery", found)
	}
}
