package diagnostics

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Entry correlates a diagnostic message with an optional device or operation.
type Entry struct {
	At        string `json:"at"`
	Level     string `json:"level"`
	Component string `json:"component"`
	Message   string `json:"message"`
	Device    string `json:"device,omitempty"`
	Operation string `json:"operation,omitempty"`
}

// Logger owns a bounded recent log and reports disk failures without stopping heating.
type Logger struct {
	mu        sync.Mutex
	entries   []Entry
	path      string
	fileError string
}

// New reloads rotated logs, retaining only the most recent thousand entries.
func New(dir string) *Logger {
	l := &Logger{path: filepath.Join(dir, "logs", "max-control.jsonl"), entries: []Entry{}}
	for _, path := range []string{l.path + ".1", l.path} {
		f, e := os.Open(path)
		if e != nil {
			continue
		}
		s := bufio.NewScanner(f)
		for s.Scan() {
			var entry Entry
			if json.Unmarshal(s.Bytes(), &entry) == nil {
				l.append(entry)
			}
		}
		f.Close()
	}
	return l
}
func (l *Logger) append(e Entry) {
	l.entries = append(l.entries, e)
	if len(l.entries) > 1000 {
		l.entries = append([]Entry{}, l.entries[len(l.entries)-1000:]...)
	}
}

// Add appends to memory and disk while serializing rotation and error state.
func (l *Logger) Add(level, component, message, device, operation string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := Entry{time.Now().Format(time.RFC3339Nano), level, component, message, device, operation}
	l.append(e)
	b, _ := json.Marshal(e)
	fmt.Fprintln(os.Stderr, string(b))
	err := os.MkdirAll(filepath.Dir(l.path), 0700)
	if err == nil {
		if info, e := os.Stat(l.path); e == nil && info.Size() > 1024*1024 {
			_ = os.Remove(l.path + ".1")
			err = os.Rename(l.path, l.path+".1")
		}
	}
	if err == nil {
		var f *os.File
		f, err = os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		if err == nil {
			_, err = f.Write(append(b, '\n'))
			f.Close()
		}
	}
	if err != nil {
		l.fileError = err.Error()
	} else {
		l.fileError = ""
	}
}

// Snapshot copies recent entries and exposes file health to the diagnostics view.
func (l *Logger) Snapshot() map[string]any {
	l.mu.Lock()
	defer l.mu.Unlock()
	entries := append([]Entry{}, l.entries...)
	return map[string]any{"entries": entries, "fileError": l.fileError, "path": l.path}
}

// Export returns recent entries as newline-delimited JSON for local download.
func (l *Logger) Export() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out strings.Builder
	for _, e := range l.entries {
		b, _ := json.Marshal(e)
		out.Write(b)
		out.WriteByte('\n')
	}
	return out.String()
}
