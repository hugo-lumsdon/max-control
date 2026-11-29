package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"time"

	"maxcontrol/internal/cube"
	"maxcontrol/internal/diagnostics"
	"maxcontrol/internal/history"
	"maxcontrol/internal/planner"
)

func TestHistoryAPIReportsBoundedObservationsAndValidatesRange(t *testing.T) {
	dir := t.TempDir()
	c := cube.New("unused", dir, true)
	p, _ := planner.New(dir, c)
	logs := diagnostics.New(dir)
	store, e := history.Open(dir, history.DefaultBytes)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	if e = store.Capture(c.Snapshot(), now); e != nil {
		t.Fatal(e)
	}
	h := NewWithHistory(c, p, logs, fstest.MapFS{"index.html": {Data: []byte("MAX Control")}}, store)
	w := call(t, h, "GET", "/api/history?hours=24", nil, http.StatusOK)
	data := decodeResponse[history.Result](t, w)
	if len(data.Series) != 4 || data.Bytes <= 0 || data.Bytes > data.Limit || len(data.Series[0].Points) != 1 {
		t.Fatalf("invalid history response: %+v", data)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("history cached by browser")
	}
	for _, hours := range []string{"0", "-1", "x", "8785", "1.5"} {
		call(t, h, "GET", "/api/history?hours="+hours, nil, 400)
	}
	call(t, h, "GET", "/api/history?hours=1", nil, 200)
	if len(c.Snapshot().Operations) != 0 {
		t.Fatal("history triggered a heating command")
	}
}
func TestHistoryUnavailableIsExplicitAndDoesNotBreakControlAPI(t *testing.T) {
	h, _, _ := apiFixture(t)
	call(t, h, "GET", "/api/history", nil, 503)
	call(t, h, "GET", "/api/state", nil, 200)
	r := httptest.NewRequest("GET", "http://evil.example/api/history", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("history bypassed local boundary")
	}
}
