//go:build !windows

package storage

import "os"

func syncDirectory(path string) error {
	directory, e := os.Open(path)
	if e != nil {
		return e
	}
	defer directory.Close()
	return directory.Sync()
}
