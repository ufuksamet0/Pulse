package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"pulse/api/internal/store"
)

// ---- model registry ----

var validModalities = map[string]bool{"image": true, "audio": true, "video": true, "model3d": true,
	"equity": true, "futures": true, "synthetic": true}

func (s *Server) handleCreateModel(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	var in struct {
		Name     string `json:"name"`
		Modality string `json:"modality"`
		License  string `json:"license"`
		VramMB   int64  `json:"vram_mb"`
		Checksum string `json:"checksum"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
		writeProblem(w, c, 400, "Bad Request", "name required")
		return
	}
	if !validModalities[in.Modality] {
		writeProblem(w, c, 422, "Unprocessable", fmt.Sprintf("unknown modality %q", in.Modality))
		return
	}
	if in.VramMB < 0 || in.VramMB > 1_000_000 {
		writeProblem(w, c, 422, "Unprocessable", "vram_mb must be 0..1000000")
		return
	}
	m := &store.Model{ID: newID("mdl"), Name: in.Name, Modality: in.Modality,
		License: in.License, VramMB: in.VramMB, Status: "available",
		Checksum: in.Checksum, CreatedAt: time.Now().UTC()}
	s.Sims.Mu.Lock()
	s.Sims.Models[m.ID] = m
	s.Sims.Mu.Unlock()
	s.Sync.Model(r.Context(), m)
	s.Store.Log(s.actorOf(r), "model.create", m.ID)
	writeJSON(w, 201, m, c)
}

func (s *Server) handleListModels(w http.ResponseWriter, r *http.Request) {
	out := []store.Model{}
	s.Sims.Mu.RLock()
	for _, m := range s.Sims.Models {
		out = append(out, *m)
	}
	s.Sims.Mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	writeJSON(w, 200, map[string]any{"data": out}, cid(r))
}

func (s *Server) handleGetModel(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	id := chi.URLParam(r, "id")
	s.Sims.Mu.RLock()
	m, ok := s.Sims.Models[id]
	s.Sims.Mu.RUnlock()
	if !ok {
		writeProblem(w, c, 404, "Not Found", "model")
		return
	}
	writeJSON(w, 200, m, c)
}

// downloadClient is overridable in tests (TLS test servers need custom roots).
var downloadClient = &http.Client{Timeout: 60 * time.Second}

// Install downloads ONLY from allowlisted https hosts (MODEL_ALLOW_HOSTS,
// comma-separated), caps at 256 MB, and verifies the sha256 checksum when the
// registry entry carries one. Nothing else is fetched, ever.
func (s *Server) handleInstallModel(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	id := chi.URLParam(r, "id")
	var in struct {
		SourceURL string `json:"source_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.SourceURL == "" {
		writeProblem(w, c, 400, "Bad Request", "source_url required")
		return
	}
	u, err := url.Parse(in.SourceURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		writeProblem(w, c, 422, "Unprocessable", "source_url must be https with a host")
		return
	}
	allowed := map[string]bool{}
	for _, h := range strings.Split(os.Getenv("MODEL_ALLOW_HOSTS"), ",") {
		if h = strings.TrimSpace(h); h != "" {
			allowed[strings.ToLower(h)] = true
		}
	}
	host := strings.ToLower(u.Hostname())
	if !allowed[host] {
		writeProblem(w, c, 422, "Unprocessable",
			fmt.Sprintf("host %q is not an approved download source (MODEL_ALLOW_HOSTS empty)", host))
		return
	}
	s.Sims.Mu.RLock()
	m, ok := s.Sims.Models[id]
	s.Sims.Mu.RUnlock()
	if !ok {
		writeProblem(w, c, 404, "Not Found", "model")
		return
	}
	req, _ := http.NewRequestWithContext(r.Context(), "GET", in.SourceURL, nil)
	resp, err := downloadClient.Do(req)
	if err != nil {
		writeProblem(w, c, 502, "Bad Gateway", "download failed: "+err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		writeProblem(w, c, 502, "Bad Gateway", fmt.Sprintf("source status %d", resp.StatusCode))
		return
	}
	h := sha256.New()
	n, err := io.CopyN(h, resp.Body, 257<<20)
	sum := "sha256:" + hex.EncodeToString(h.Sum(nil))
	if err != nil && n >= 257<<20 {
		writeProblem(w, c, 413, "Payload Too Large", "artifact exceeds 256 MB cap")
		return
	}
	if m.Checksum != "" && m.Checksum != sum {
		writeProblem(w, c, 422, "Unprocessable",
			fmt.Sprintf("checksum mismatch: want %s got %s", m.Checksum, sum))
		return
	}
	s.Sims.Mu.Lock()
	m.Source = in.SourceURL
	m.Checksum = sum
	m.Status = "installed"
	s.Sims.Mu.Unlock()
	s.Sync.Model(r.Context(), m)
	s.Store.Log(s.actorOf(r), "model.install", id)
	writeJSON(w, 200, m, c)
}
