package httpapi

import (
	"github.com/gorilla/websocket"
	"net/http"
	"net/url"
	"os"
	"pulse/api/internal/auth"
	"pulse/api/internal/store"
	"strconv"
	"strings"
	"time"
)

var wsUpgrader = websocket.Upgrader{CheckOrigin: func(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if parsed.Host == r.Host {
		return true
	}
	for _, allowed := range strings.Split(os.Getenv("ALLOWED_ORIGINS"), ",") {
		if origin == strings.TrimSpace(allowed) {
			return true
		}
	}
	return false
}}

func (s *Server) readSnapshot(fn func()) {
	if s.ReadState != nil {
		s.ReadState(fn)
	} else {
		fn()
	}
}
func (s *Server) handleStreamWS(w http.ResponseWriter, r *http.Request) {
	raw := r.URL.Query().Get("key")
	if raw == "" {
		raw = r.Header.Get("X-API-Key")
	}
	if raw == "" {
		raw = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	}
	simID := r.URL.Query().Get("sim_id")
	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	read := func(after int64) ([]store.FeedEvent, bool) {
		var events []store.FeedEvent
		allowed := false
		s.readSnapshot(func() {
			key, ok := auth.Lookup(s.Store, raw)
			if !ok || !auth.Allows(key, "read") {
				return
			}
			s.Sims.Mu.RLock()
			defer s.Sims.Mu.RUnlock()
			sim := s.Sims.Sims[simID]
			if sim == nil {
				return
			}
			allowed = true
			for _, event := range sim.Feed {
				if event.Seq > after {
					events = append(events, event)
				}
			}
		})
		return events, allowed
	}
	initial, ok := read(since)
	if !ok {
		writeProblem(w, cid(r), 401, "Unauthorized", "Valid read access and simulation required")
		return
	}
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetReadLimit(1024)
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()
	send := func(events []store.FeedEvent) bool {
		for _, event := range events {
			conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if conn.WriteJSON(event) != nil {
				return false
			}
			since = event.Seq
		}
		return true
	}
	if !send(initial) {
		return
	}
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-closed:
			return
		case <-r.Context().Done():
			return
		case <-ticker.C:
			events, allowed := read(since)
			if !allowed {
				conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "Access revoked"), time.Now().Add(time.Second))
				return
			}
			if !send(events) {
				return
			}
		}
	}
}
func authLookup(s *Server, raw string) (store.APIKey, bool) { return auth.Lookup(s.Store, raw) }
