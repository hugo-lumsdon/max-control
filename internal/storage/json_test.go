package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestAtomicReplacementAndFailedEncoding(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if e := WriteJSON(path, map[string]int{"value": 1}); e != nil {
		t.Fatal(e)
	}
	if e := WriteJSON(path, map[string]int{"value": 2}); e != nil {
		t.Fatal(e)
	}
	if e := WriteJSON(path, make(chan int)); e == nil {
		t.Fatal("unsupported value encoded")
	}
	data, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var value map[string]int
	if e = json.Unmarshal(data, &value); e != nil || value["value"] != 2 {
		t.Fatal("previous file lost", string(data), e)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatal("temporary files leaked")
	}
}
