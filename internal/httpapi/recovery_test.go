package httpapi

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"maxcontrol/internal/cube"
	"maxcontrol/internal/diagnostics"
	"maxcontrol/internal/planner"
	"maxcontrol/internal/storage"
)

func TestRecoveryAPIRejectsUnprovenRestoresAndInvalidRequests(t *testing.T) {
	dir := t.TempDir()
	c := cube.New("unused", dir, true)
	plan, _ := planner.New(dir, c)
	handler := New(c, plan, diagnostics.New(dir), fstest.MapFS{"index.html": {Data: []byte("app")}})
	for _, body := range []string{`{"action":"pair","address":"000001"}`, `{"action":"programme","address":"000001"}`, `{"action":"reset"}`, `{"action":"pair","address":"000001","roomId":1}`, `{"action":"pair"} {}`} {
		r := httptest.NewRequest("POST", "http://localhost/api/recovery", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest {
			t.Fatal(body, w.Code, w.Body.String())
		}
	}
	r := httptest.NewRequest("POST", "http://localhost/api/recovery", strings.NewReader(`{"action":"pair","address":"000001"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://evil.example")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatal("cross-site repair allowed", w.Code)
	}
	if len(c.Snapshot().Operations) != 0 {
		t.Fatal("invalid recovery queued a write")
	}
}

func TestRecoveryAPIStartsOnlySelectedSavedValve(t *testing.T) {
	dir := t.TempDir()
	cfg := make([]byte, 18)
	copy(cfg[1:4], []byte{0xab, 0xcd, 0xef})
	cfg[4] = 4
	cfg[5] = 5
	copy(cfg[8:18], "TEST000001")
	b := cube.CubeBackup{Version: 1, Serial: "SIMULATOR", At: time.Now().UTC().Format(time.RFC3339Nano), Rooms: []cube.Room{{ID: 5, Name: "Recovered", Address: "abcdef"}}, Devices: []cube.BackupDevice{{Address: "abcdef", Serial: "TEST000001", Name: "Saved contact", Type: 4, RoomID: 5, Config: cfg}}}
	if e := storage.WriteJSON(filepath.Join(dir, "settings.json"), cube.Settings{ConnectionMode: "manual", Address: "127.0.0.1:1", CubeSerial: "SIMULATOR"}); e != nil {
		t.Fatal(e)
	}
	if e := storage.WriteJSON(filepath.Join(dir, "recovery", "healthy.json"), b); e != nil {
		t.Fatal(e)
	}
	c := cube.New("unused", dir, true)
	plan, _ := planner.New(dir, c)
	handler := New(c, plan, diagnostics.New(dir), fstest.MapFS{"index.html": {Data: []byte("app")}})
	r := httptest.NewRequest("POST", "http://localhost/api/recovery", strings.NewReader(`{"action":"pair","address":"abcdef"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 202 || !strings.Contains(w.Body.String(), `"recoveryAddress":"abcdef"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	until := time.Now().Add(8 * time.Second)
	for time.Now().Before(until) {
		s := c.Snapshot()
		if s.Pairing != nil && s.Pairing.Status == "simulated" {
			for _, d := range s.Devices {
				if d.Address == "abcdef" && d.Serial == "TEST000001" && d.RoomID == 5 {
					return
				}
			}
			t.Fatal("recovered different identity")
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("demo recovery did not finish")
}
