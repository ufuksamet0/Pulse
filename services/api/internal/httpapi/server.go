// Package httpapi: chi routes, guardrails, problem-details envelope.
package httpapi

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"

	"pulse/api/internal/auth"
	"pulse/api/internal/config"
	"pulse/api/internal/store"
)

// Server wires config + store to routes.
type Server struct {
	Cfg   config.Config
	Store *store.Memory
	Sims  *store.SimStore
	Sync  *store.Syncer
	Idem  map[string]string // simID\x00key -> order ID
	Locks map[string]*sync.Mutex

	ReadState func(func())
	rlMu      sync.Mutex
	rlBk      map[string]*bucket
}

type bucket struct {
	ts []time.Time
}

// New builds a Server.
func New(cfg config.Config, st *store.Memory) *Server {
	return &Server{Cfg: cfg, Store: st, Sims: store.NewSimStore(), Sync: &store.Syncer{}, Idem: map[string]string{}, Locks: map[string]*sync.Mutex{}, rlBk: map[string]*bucket{}}
}

var idCtr int64

// newID mints a prefixed unique ID (process-unique, monotonic).
func newID(prefix string) string {
	idCtr++
	return prefix + "_" + time.Now().Format("150405") + fmt.Sprintf("%06d", idCtr%1000000)
}

func isManagerKK(k store.APIKey, s *Server) bool {
	_ = s
	return auth.Allows(k, "manage")
}

type problem struct {
	Type     string `json:"type"`
	Title    string `json:"title"`
	Status   int    `json:"status"`
	Detail   string `json:"detail"`
	Instance string `json:"instance"`
}

func cid(r *http.Request) string {
	if v := r.Header.Get("X-Request-ID"); v != "" {
		return v
	}
	return "c" + strings.ReplaceAll(time.Now().Format("150405.000000"), ".", "")
}

func writeJSON(w http.ResponseWriter, code int, v any, c string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Request-ID", c)
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeProblem(w http.ResponseWriter, c string, code int, title, detail string) {
	writeJSON(w, code, problem{Type: "https://pulse.local/problems/" + strings.ReplaceAll(strings.ToLower(title), " ", "-"),
		Title: title, Status: code, Detail: detail, Instance: c}, c)
}

// Routes registers all endpoints.
func (s *Server) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"http://localhost:3000", "http://127.0.0.1:3000"},
		AllowedMethods:   []string{"GET", "POST", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"X-API-Key", "Authorization", "Content-Type", "X-Request-ID", "Idempotency-Key"},
		AllowCredentials: false,
		MaxAge:           600,
	}))
	r.Use(s.guardrails)
	r.Get("/healthz", func(w http.ResponseWriter, rq *http.Request) {
		writeJSON(w, 200, map[string]string{"status": "ok"}, cid(rq))
	})
	r.Get("/readyz", func(w http.ResponseWriter, rq *http.Request) {
		writeJSON(w, 200, map[string]any{"ready": true, "db": s.Store != nil,
			"engine": "go-int-matching (rust queued)"}, cid(rq))
	})
	r.Get("/metrics", s.require(s.handleMetrics, "read"))
	r.Post("/models", s.require(s.handleCreateModel, "manage"))
	r.Get("/models", s.require(s.handleListModels, "read"))
	r.Get("/models/{id}", s.require(s.handleGetModel, "read"))
	r.Post("/models/{id}/install", s.require(s.handleInstallModel, "manage"))
	r.Post("/keys", s.require(s.handleCreateKey, "manage"))
	r.Get("/keys", s.require(s.handleListKeys, "manage"))
	r.Delete("/keys/{id}", s.require(s.handleRevokeKey, "manage"))
	r.Post("/datasets", s.require(s.handleCreateDataset, "manage"))
	r.Get("/datasets", s.require(s.handleListDatasets, "read"))
	r.Get("/market/events", s.require(s.handleMarketEvents, "read"))
	r.Post("/risk/policies", s.require(s.handleCreatePolicy, "manage"))
	r.Get("/risk/policies", s.require(s.handleListPolicies, "read"))
	r.Post("/simulations", s.require(s.handleCreateSim, "write"))
	r.Get("/simulations", s.require(s.handleListSims, "read"))
	r.Get("/simulations/{id}", s.require(s.handleGetSim, "read"))
	r.Post("/simulations/{id}/control", s.require(s.handleSimControl, "write"))
	r.Get("/simulations/{id}/replay", s.require(s.handleReplay, "read"))
	r.Post("/sim/orders", s.require(s.handlePlaceOrder, "write"))
	r.Get("/sim/orders", s.require(s.handleListOrders, "read"))
	r.Get("/sim/orders/{id}", s.require(s.handleGetOrder, "read"))
	r.Delete("/sim/orders/{id}", s.require(s.handleCancelOrder, "write"))
	r.Post("/strategies", s.require(s.handleCreateStrategy, "write"))
	r.Get("/strategies", s.require(s.handleListStrategies, "read"))
	r.Post("/backtests", s.require(s.handleCreateBacktest, "write"))
	r.Get("/backtests/{id}", s.require(s.handleGetBacktest, "read"))
	r.Get("/backtests/{id}/metrics", s.require(s.handleBacktestMetrics, "read"))
	r.Post("/simulations/{id}/checkpoints", s.require(s.handleCreateCheckpoint, "write"))
	r.Get("/simulations/{id}/checkpoints", s.require(s.handleListCheckpoints, "read"))
	r.Get("/stream/snapshot", s.require(s.handleStreamSnapshot, "read"))
	r.Get("/stream", s.handleStreamWS)
	r.Get("/ledger", s.require(s.handleLedger, "read"))
	r.Get("/portfolio", s.require(s.handlePortfolio, "read"))
	r.Post("/research/assist", s.require(s.handleResearchAssist, "write"))
	return r
}

func (s *Server) guardrails(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > s.Cfg.BodyLimitBytes {
			writeProblem(w, cid(r), 413, "Payload Too Large", "body exceeds limit")
			return
		}
		id := r.Header.Get("X-API-Key")
		if id == "" {
			id = "ip:" + r.RemoteAddr
		}
		now := time.Now()
		s.rlMu.Lock()
		b := s.rlBk[id]
		if b == nil {
			b = &bucket{}
			s.rlBk[id] = b
		}
		keep := b.ts[:0]
		for _, t := range b.ts {
			if now.Sub(t) < time.Minute {
				keep = append(keep, t)
			}
		}
		b.ts = keep
		if len(b.ts) >= s.Cfg.RateLimitRPM {
			s.rlMu.Unlock()
			w.Header().Set("Retry-After", "60")
			writeProblem(w, cid(r), 429, "Rate Limited", "per-identity rate limit (single replica)")
			return
		}
		b.ts = append(b.ts, now)
		s.rlMu.Unlock()
		rw := &secWriter{ResponseWriter: w}
		next.ServeHTTP(rw, r)
		rw.Header().Set("X-Content-Type-Options", "nosniff")
		rw.Header().Set("X-Frame-Options", "DENY")
	})
}

type secWriter struct{ http.ResponseWriter }

// Hijack forwards hijacking (WebSocket upgrades) through the wrapper.
func (s secWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := s.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, fmt.Errorf("hijack not supported")
}

// Flush forwards streaming flushes through the wrapper.
func (s secWriter) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *Server) key(r *http.Request) (store.APIKey, bool) {
	raw := r.Header.Get("X-API-Key")
	if raw == "" {
		if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
			raw = strings.TrimPrefix(h, "Bearer ")
		}
	}
	if raw == "" {
		return store.APIKey{}, false
	}
	return auth.Lookup(s.Store, raw)
}

func (s *Server) require(next http.HandlerFunc, scopes ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := cid(r)
		if len(s.Store.Keys) == 0 && r.URL.Path == "/keys" && r.Method == "POST" {
			next(w, r)
			return
		}
		k, ok := s.key(r)
		if !ok {
			writeProblem(w, c, 401, "Unauthorized", "valid X-API-Key required")
			return
		}
		for _, sc := range scopes {
			if !auth.Allows(k, sc) {
				writeProblem(w, c, 403, "Forbidden", "scope '"+sc+"' required (role: "+k.Role+")")
				return
			}
		}
		next(w, r)
	}
}

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"keys": len(s.Store.Keys), "audit": len(s.Store.Audit)}, cid(r))
}

func (s *Server) handleCreateKey(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	var in struct {
		Role string `json:"role"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	if in.Role == "" {
		in.Role = "member"
	}
	sc, ok := auth.Roles[in.Role]
	if !ok {
		writeProblem(w, c, 422, "Unprocessable", "unknown role '"+in.Role+"'")
		return
	}
	if k, raw, bootstrapped := auth.BootstrapOwner(s.Store); bootstrapped {
		s.Store.Log("bootstrap", "key.create", k.Prefix)
		writeJSON(w, 201, map[string]any{"id": k.ID, "api_key": raw, "prefix": k.Prefix,
			"role": k.Role, "scopes": k.Scopes, "note": "first key bootstraps owner"}, c)
		return
	}
	k, raw := s.newKey(in.Role, sc)
	s.Store.Log(k.ID, "key.create", k.ID)
	writeJSON(w, 201, map[string]any{"id": k.ID, "api_key": raw, "prefix": k.Prefix,
		"role": k.Role, "scopes": k.Scopes}, c)
}

func (s *Server) newKey(role string, sc []string) (store.APIKey, string) {
	raw := auth.NewRaw()
	k := store.APIKey{ID: "key_" + raw[3:9], Prefix: raw[:9], KeyHash: auth.Hash(raw),
		Role: role, Scopes: sc, CreatedAt: time.Now().UTC()}
	s.Store.Mu.Lock()
	s.Store.Keys = append(s.Store.Keys, k)
	s.Store.Mu.Unlock()
	return k, raw
}

func (s *Server) handleListKeys(w http.ResponseWriter, r *http.Request) {
	type row struct {
		ID        string    `json:"id"`
		Prefix    string    `json:"prefix"`
		Role      string    `json:"role"`
		Revoked   bool      `json:"revoked"`
		CreatedAt time.Time `json:"created_at"`
	}
	s.Store.Mu.RLock()
	out := make([]row, 0, len(s.Store.Keys))
	for _, k := range s.Store.Keys {
		out = append(out, row{k.ID, k.Prefix, k.Role, k.Revoked, k.CreatedAt})
	}
	s.Store.Mu.RUnlock()
	writeJSON(w, 200, map[string]any{"data": out}, cid(r))
}

func (s *Server) handleRevokeKey(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	id := chi.URLParam(r, "id")
	s.Store.Mu.Lock()
	defer s.Store.Mu.Unlock()
	active := 0
	for _, k := range s.Store.Keys {
		if !k.Revoked {
			active++
		}
	}
	for i, k := range s.Store.Keys {
		if k.ID == id {
			if active <= 1 && !k.Revoked {
				writeProblem(w, c, 409, "Conflict", "cannot revoke the last active key")
				return
			}
			s.Store.Keys[i].Revoked = true
			writeJSON(w, 200, map[string]any{"id": id, "revoked": true}, c)
			return
		}
	}
	writeProblem(w, c, 404, "Not Found", "key")
}
