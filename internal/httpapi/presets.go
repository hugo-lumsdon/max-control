package httpapi

import (
	"net/http"

	"maxcontrol/internal/planner"
)

// Preset routes only edit saved drafts; applying a programme uses /api/apply.
func registerPresets(mux *http.ServeMux, plan *planner.Planner) {
	mux.HandleFunc("POST /api/presets", func(w http.ResponseWriter, r *http.Request) {
		var preset planner.Preset
		if err := decode(w, r, &preset); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		saved, err := plan.SavePreset(preset)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		respond(w, saved)
	})
	mux.HandleFunc("DELETE /api/presets/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := plan.DeletePreset(r.PathValue("id")); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		respond(w, map[string]bool{"ok": true})
	})
}
