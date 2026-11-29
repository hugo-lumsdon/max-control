package httpapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"maxcontrol/internal/cube"
	"maxcontrol/internal/diagnostics"
	"maxcontrol/internal/planner"
)

func TestLocalBoundaryRejectsForeignOriginsAndRebinding(t *testing.T) {
	for _, test := range []struct {
		host, origin, kind string
		want               int
	}{
		{"127.0.0.1:8080", "http://evil.example", "application/json", 403},
		{"evil.example:8080", "http://evil.example:8080", "application/json", 403},
		{"localhost:8080", "http://localhost:8080", "application/jsonp", 415},
		{"localhost:8080", "http://localhost:8080", "application/json; charset=utf-8", 204},
	} {
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
		request := httptest.NewRequest("POST", "http://"+test.host+"/api/refresh", strings.NewReader("{}"))
		request.Header.Set("Origin", test.origin)
		request.Header.Set("Content-Type", test.kind)
		response := httptest.NewRecorder()
		protect(next).ServeHTTP(response, request)
		if response.Code != test.want {
			t.Fatalf("%s: %d, want %d", test.host, response.Code, test.want)
		}
	}
}
func TestJSONRejectsTrailingValuesAndUnknownFields(t *testing.T) {
	for _, body := range []string{`{"value":1}{"value":2}`, `{"wrong":1}`, `{"value":1} trailing`} {
		var value struct {
			Value int `json:"value"`
		}
		request := httptest.NewRequest("POST", "http://localhost/", strings.NewReader(body))
		if e := decode(httptest.NewRecorder(), request, &value); e == nil {
			t.Fatal("accepted invalid JSON", body)
		}
	}
}
func TestSettingsAPIAndJSONContentType(t *testing.T) {
	dir := t.TempDir()
	client := cube.New("192.0.2.1:62910", dir, true)
	plan, _ := planner.New(dir, client)
	logs := diagnostics.New(dir)
	handler := New(client, plan, logs, fstest.MapFS{"index.html": {Data: []byte("MAX Control")}})
	server := httptest.NewServer(handler)
	defer server.Close()
	response, e := http.Post(server.URL+"/api/settings", "application/json", strings.NewReader(`{"action":"cube-timezone","timezone":"UTC"}`))
	if e != nil {
		t.Fatal(e)
	}
	defer response.Body.Close()
	if response.StatusCode != 202 || response.Header.Get("Content-Type") != "application/json" {
		data, _ := io.ReadAll(response.Body)
		t.Fatal(response.Status, response.Header, string(data))
	}
}
