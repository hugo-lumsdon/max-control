package diagnostics

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLogsPersistAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	l := New(dir)
	l.Add("ERROR", "connection", "dial tcp: timeout", "", "")
	next := New(dir)
	snapshot := next.Snapshot()
	entries := snapshot["entries"].([]Entry)
	if len(entries) != 1 || entries[0].Message != "dial tcp: timeout" {
		t.Fatal(snapshot)
	}
	if snapshot["fileError"] != "" {
		t.Fatal(snapshot)
	}
}
func TestLogFileFailureRemainsVisible(t *testing.T) {
	dir := t.TempDir()
	if e := os.WriteFile(filepath.Join(dir, "logs"), []byte("blocked"), 0600); e != nil {
		t.Fatal(e)
	}
	l := New(dir)
	l.Add("WARN", "test", "memory log entry", "", "")
	s := l.Snapshot()
	if s["fileError"] == "" || len(s["entries"].([]Entry)) != 1 {
		t.Fatal(s)
	}
}
