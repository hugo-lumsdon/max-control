package httpapi

import (
	"fmt"
	"net/http"

	"maxcontrol/internal/cube"
	"maxcontrol/internal/diagnostics"
	"maxcontrol/internal/planner"
)

// Configuration exports deliberately exclude live values, operations, history
// and exceptions: importing a file must never schedule or replay heating writes.
func registerConfiguration(mux *http.ServeMux, c *cube.Client, plan *planner.Planner, logs *diagnostics.Logger) {
	mux.HandleFunc("GET /api/backup", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Disposition", `attachment; filename="max-control-config.json"`)
		saved := plan.Snapshot()
		respond(w, configuration{Version: 1, Settings: c.Configuration(), Groups: saved.Groups, Presets: saved.Presets})
	})
	mux.HandleFunc("POST /api/backup", func(w http.ResponseWriter, r *http.Request) {
		var config configuration
		if err := decodeLimit(w, r, &config, 8*1024*1024); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if config.Version != 1 {
			http.Error(w, "unsupported configuration version", 400)
			return
		}
		current := c.Snapshot()
		serial := current.ExpectedSerial
		if serial == "" {
			serial = current.Serial
		}
		if serial != "" && config.Settings.CubeSerial != serial {
			http.Error(w, "configuration belongs to a different Cube", 400)
			return
		}
		if err := plan.RestoreConfiguration(config.Groups, config.Presets, func() error { return c.RestoreSettings(config.Settings) }); err != nil {
			logs.Add("ERROR", "configuration", fmt.Sprintf("Restore failed: %v", err), "", "")
			http.Error(w, err.Error(), 400)
			return
		}
		logs.Add("INFO", "configuration", "Restored app settings and room groups", "", "")
		respond(w, map[string]bool{"ok": true})
	})
}

// configuration is a versioned, intentionally narrow portable app configuration.
type configuration struct {
	Version  int              `json:"version"`
	Settings cube.Settings    `json:"settings"`
	Groups   []planner.Group  `json:"groups"`
	Presets  []planner.Preset `json:"presets"`
}
