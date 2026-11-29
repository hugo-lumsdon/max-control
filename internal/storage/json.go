// Package storage writes private application state atomically.
package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// WriteJSON commits a complete file before replacing the previous version.
// The caller must serialize concurrent writes to the same path.
func WriteJSON(path string, value any) error {
	dir := filepath.Dir(path)
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	data, e := json.MarshalIndent(value, "", "  ")
	if e != nil {
		return e
	}
	file, e := os.CreateTemp(dir, "."+filepath.Base(path)+"-*.tmp")
	if e != nil {
		return e
	}
	name := file.Name()
	defer os.Remove(name)
	if e = file.Chmod(0600); e == nil {
		_, e = file.Write(data)
	}
	if e == nil {
		e = file.Sync()
	}
	closed := file.Close()
	if e != nil {
		return e
	}
	if closed != nil {
		return closed
	}
	if e = os.Rename(name, path); e != nil {
		return e
	}
	return syncDirectory(dir)
}
