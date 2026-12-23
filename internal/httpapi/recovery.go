package httpapi

import (
	"net/http"

	"maxcontrol/internal/cube"
)

// Recovery requests use the same origin/host checks and strict JSON boundary as
// other heating writes. The backend derives identities from its own backup.
func registerRecovery(mux *http.ServeMux, c *cube.Client) {
	mux.HandleFunc("POST /api/recovery", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Action  string `json:"action"`
			Address string `json:"address"`
		}
		if e := decode(w, r, &req); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		switch req.Action {
		case "pair":
			p, e := c.StartRecoveryPairing(req.Address)
			if e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			respondStatus(w, 202, p)
		case "programme":
			p, e := c.RestoreRecoveryProgramme(req.Address)
			if e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			respondStatus(w, 202, p)
		default:
			http.Error(w, "choose pair or programme", 400)
		}
	})
}
