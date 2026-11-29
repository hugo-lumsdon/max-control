//go:build windows

package storage

// Windows does not expose POSIX directory fsync through os.File.Sync. The
// replacement file itself was flushed before the atomic rename.
func syncDirectory(string) error { return nil }
