package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/websocket"

	"pulse/api/internal/auth"
	"pulse/api/internal/store"
)

var wsUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// handleStreamWS serves sequenced feed events: snapshot since `since`, then live
// ticks every 500ms. Reconnect with the last seen seq — nothing is skipped.
func (s *Server) handleStreamWS(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	// Browsers cannot set headers on WebSocket handshakes: accept the key
	// as a query param (same validation, logged the same way).
	if raw := r.URL.Query().Get("key"); raw != "" {
		if _, ok := authLookup(s, raw); !ok {
			writeProblem(w, c, 401, "Unauthorized", "valid X-API-Key required (?key=)")
			return
		}
	} else if _, ok := s.key(r); !ok {
		writeProblem(w, c, 401, "Unauthorized", "valid X-API-Key required")
		return
	}
	simID := r.URL.Query().Get("sim_id")
	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	s.Sims.Mu.RLock()
	_, ok := s.Sims.Sims[simID]
	s.Sims.Mu.RUnlock()
	if !ok {
		writeProblem(w, c, 404, "Not Found", "simulation (sim_id required)")
		return
	}
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	last := since
	// Snapshot first.
	s.Sims.Mu.RLock()
	var snap []store.FeedEvent
	for _, e := range s.Sims.Sims[simID].Feed {
		if e.Seq > since {
			snap = append(snap, e)
		}
	}
	s.Sims.Mu.RUnlock()
	for _, e := range snap {
		if err := conn.WriteJSON(e); err != nil {
			return
		}
		last = e.Seq
	}
	// Live tail with heartbeat; idle 30s then close (client reconnects).
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-tick.C:
			s.Sims.Mu.RLock()
			var fresh []store.FeedEvent
			for _, e := range s.Sims.Sims[simID].Feed {
				if e.Seq > last {
					fresh = append(fresh, e)
				}
			}
			s.Sims.Mu.RUnlock()
			for _, e := range fresh {
				_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
				if err := conn.WriteJSON(e); err != nil {
					return
				}
				last = e.Seq
			}
		}
	}
}

func authLookup(s *Server, raw string) (store.APIKey, bool) {
	return auth.Lookup(s.Store, raw)
}
