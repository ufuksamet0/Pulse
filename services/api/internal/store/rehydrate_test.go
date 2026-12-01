package store

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"pulse/api/internal/durable"
	"pulse/api/internal/engine"
	"testing"
)

func TestSnapshotRestartKeepsCanonicalOrderAndBookClock(t *testing.T) {
	first := NewSimStore()
	maker := &SimOrder{SimID: "sim", Symbol: "T", Order: engine.Order{ID: "maker", Side: engine.Sell, Type: engine.Limit, Price: 100, Qty: 3}}
	book := &engine.Book{}
	book.Submit(&maker.Order)
	first.Sims["sim"] = &Sim{ID: "sim", Orders: map[string]*SimOrder{"maker": maker}, Books: map[string]*engine.Book{"T": book}}
	path := filepath.Join(t.TempDir(), "state.gob")
	disk, err := durable.Open(path, durable.Fields("sims", first))
	if err != nil {
		t.Fatal(err)
	}
	handler := disk.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(201) }))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/", nil))
	restored := NewSimStore()
	if _, err = durable.Open(path, durable.Fields("sims", restored)); err != nil {
		t.Fatal(err)
	}
	RestoreRuntime(restored)
	candidate := &engine.Order{ID: "taker", Side: engine.Buy, Type: engine.Limit, Price: 100, Qty: 2}
	fills := restored.Sims["sim"].Books["T"].Submit(candidate)
	if len(fills) != 1 || restored.Sims["sim"].Orders["maker"].Filled != 2 {
		t.Fatal("restored book lost its canonical maker pointer")
	}
	if candidate.Seq <= maker.Seq {
		t.Fatal("book sequence reset across restart")
	}
}
