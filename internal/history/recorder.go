package history

import (
	"time"

	"maxcontrol/internal/cube"
	"maxcontrol/internal/diagnostics"
)

// Run samples observations once per minute. Capture deduplicates repeated ticks
// and restarts; the shorter tick merely picks up the first connection promptly.
func (s *Store) Run(snapshot func() cube.State, logs *diagnostics.Logger) {
	previousError := ""
	record := func() {
		e := s.Capture(snapshot(), time.Now())
		message := ""
		if e != nil {
			message = e.Error()
		}
		if message != previousError {
			if message != "" {
				logs.Add("ERROR", "history", "Cannot record temperature history: "+message, "", "")
			} else {
				logs.Add("INFO", "history", "Temperature history recording recovered", "", "")
			}
			previousError = message
		}
	}
	record()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		record()
	}
}
