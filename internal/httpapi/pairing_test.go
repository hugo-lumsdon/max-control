package httpapi

import (
	"testing"
	"time"
)

func TestPairingAPISimulatesNewAndExistingRooms(t *testing.T) {
	for _, room := range []int{0, 1} {
		t.Run(string(rune('0'+room)), func(t *testing.T) {
			h, c, _ := apiFixture(t)
			call(t, h, "POST", "/api/pairing", map[string]any{"action": "start", "roomId": room, "roomName": "New space", "name": "Extra radiator"}, 202)
			until := time.Now().Add(6 * time.Second)
			for time.Now().Before(until) {
				s := c.Snapshot()
				if s.Pairing.Status == "simulated" {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			s := c.Snapshot()
			if s.Pairing.Status != "simulated" || len(s.Devices) != 5 {
				t.Fatal("pairing did not complete", s.Pairing)
			}
			if room == 0 && len(s.Rooms) != 5 {
				t.Fatal("new room was not created")
			}
			if len(s.Operations) != 0 {
				t.Fatal("simulator pairing queued a live command")
			}
		})
	}
}
func TestPairingAPIRejectsInvalidActionsAndCancels(t *testing.T) {
	h, c, _ := apiFixture(t)
	call(t, h, "POST", "/api/pairing", map[string]any{"action": "unknown"}, 400)
	call(t, h, "POST", "/api/pairing", map[string]any{"action": "retry"}, 400)
	call(t, h, "POST", "/api/pairing", map[string]any{"action": "start", "roomId": 999, "name": "Extra"}, 400)
	call(t, h, "POST", "/api/pairing", map[string]any{"action": "start", "roomId": 1, "name": "Extra"}, 202)
	call(t, h, "POST", "/api/pairing", map[string]any{"action": "cancel"}, 202)
	until := time.Now().Add(6 * time.Second)
	for time.Now().Before(until) {
		if c.Snapshot().Pairing.Status == "cancelled" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if c.Snapshot().Pairing.Status != "cancelled" || len(c.Snapshot().Devices) != 4 {
		t.Fatal("cancel added a device")
	}
}
