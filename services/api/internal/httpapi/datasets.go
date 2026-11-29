package httpapi

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"pulse/api/internal/store"
)

// ---- datasets ----

func (s *Server) handleCreateDataset(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	var in struct {
		Name string `json:"name"`
		CSV  string `json:"csv"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" || in.CSV == "" {
		writeProblem(w, c, 400, "Bad Request", "name + csv required")
		return
	}
	rows, err := csv.NewReader(strings.NewReader(in.CSV)).ReadAll()
	if err != nil || len(rows) < 2 {
		writeProblem(w, c, 422, "Unprocessable", "csv must have a header + rows")
		return
	}
	if strings.Join(rows[0], ",") != "ts,symbol,price_ticks,qty_lots" {
		writeProblem(w, c, 422, "Unprocessable", "header must be ts,symbol,price_ticks,qty_lots")
		return
	}
	if len(rows)-1 > 100000 {
		writeProblem(w, c, 413, "Payload Too Large", "row cap is 100000")
		return
	}
	type ev struct {
		ts, price, qty int64
		sym            string
	}
	var evs []ev
	lastTS := map[string]int64{}
	gaps := 0
	for i, row := range rows[1:] {
		if len(row) != 4 {
			writeProblem(w, c, 422, "Unprocessable", fmt.Sprintf("row %d: 4 columns required", i+1))
			return
		}
		ts, e1 := strconv.ParseInt(strings.TrimSpace(row[0]), 10, 64)
		price, e2 := strconv.ParseInt(strings.TrimSpace(row[2]), 10, 64)
		qty, e3 := strconv.ParseInt(strings.TrimSpace(row[3]), 10, 64)
		sym := strings.TrimSpace(row[1])
		if e1 != nil || e2 != nil || e3 != nil || sym == "" || price <= 0 || qty <= 0 || ts < 0 {
			writeProblem(w, c, 422, "Unprocessable", fmt.Sprintf("row %d: bad ts/symbol/price/qty", i+1))
			return
		}
		if ts < lastTS[sym] {
			writeProblem(w, c, 422, "Unprocessable", fmt.Sprintf("row %d: timestamp went backwards for %s", i+1, sym))
			return
		}
		if last, ok := lastTS[sym]; ok && ts-last > 60000 {
			gaps++
		}
		lastTS[sym] = ts
		evs = append(evs, ev{ts, price, qty, sym})
	}
	h := sha256.Sum256([]byte(strings.Join([]string{in.Name, in.CSV}, "\x00")))
	id := "ds_" + hex.EncodeToString(h[:])[:12]
	s.Sims.Mu.Lock()
	if _, ok := s.Sims.Datasets[id]; !ok {
		s.Sims.Datasets[id] = &store.Dataset{ID: id, Name: in.Name, SHA: "sha256:" + hex.EncodeToString(h[:]),
			Rows: len(evs), Gaps: gaps, Status: "active", CreatedAt: time.Now().UTC()}
		var out []store.MarketEvent
		for i, e := range evs {
			out = append(out, store.MarketEvent{DatasetID: id, Seq: int64(i + 1), TS: e.ts, Symbol: e.sym, Price: e.price, Qty: e.qty})
		}
		s.Sims.Events[id] = out
	}
	s.Sims.Mu.Unlock()
	d := s.Sims.Datasets[id]
	s.Store.Log(s.actorOf(r), "dataset.import", id)
	writeJSON(w, 201, d, c)
}

func (s *Server) actorOf(r *http.Request) string {
	if k, ok := s.key(r); ok {
		return k.ID
	}
	return "anon"
}

func (s *Server) handleListDatasets(w http.ResponseWriter, r *http.Request) {
	s.Sims.Mu.RLock()
	out := make([]store.Dataset, 0, len(s.Sims.Datasets))
	for _, d := range s.Sims.Datasets {
		out = append(out, *d)
	}
	s.Sims.Mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	writeJSON(w, 200, map[string]any{"data": out}, cid(r))
}

func (s *Server) handleMarketEvents(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	id := r.URL.Query().Get("dataset_id")
	cursor, _ := strconv.ParseInt(r.URL.Query().Get("cursor"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	s.Sims.Mu.RLock()
	evs := s.Sims.Events[id]
	s.Sims.Mu.RUnlock()
	if evs == nil {
		writeProblem(w, c, 404, "Not Found", "dataset")
		return
	}
	var out []store.MarketEvent
	for _, e := range evs {
		if e.Seq > cursor {
			out = append(out, e)
			if len(out) >= limit {
				break
			}
		}
	}
	next := cursor
	if len(out) > 0 {
		next = out[len(out)-1].Seq
	}
	writeJSON(w, 200, map[string]any{"data": out, "next_cursor": next}, c)
}
