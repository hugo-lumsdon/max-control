package httpapi

import (
	"net/http"

	"maxcontrol/internal/cube"
)

func registerPairing(mux *http.ServeMux, c *cube.Client) {
	mux.HandleFunc("POST /api/pairing", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Action   string `json:"action"`
			RoomID   int    `json:"roomId"`
			RoomName string `json:"roomName"`
			Name     string `json:"name"`
		}
		if err := decode(w, r, &req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		switch req.Action {
		case "start":
			status, err := c.StartPairing(req.RoomID, req.RoomName, req.Name)
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			respondStatus(w, 202, status)
		case "cancel":
			if err := c.CancelPairing(); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			respondStatus(w, 202, map[string]bool{"ok": true})
		case "retry":
			if err := c.RetryPairingSetup(req.RoomID, req.RoomName, req.Name); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			respondStatus(w, 202, map[string]bool{"ok": true})
		default:
			http.Error(w, "choose start, cancel or retry", 400)
		}
	})
}
