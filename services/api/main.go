package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"pulse/api/internal/durable"

	"pulse/api/internal/config"
	"pulse/api/internal/httpapi"
	"pulse/api/internal/store"
)

func main() {
	cfg := config.Load()
	s := httpapi.New(cfg, store.NewMemory())
	if cfg.DatabaseURL != "" {
		ctx := context.Background()
		pool, err := store.Pool(ctx, cfg.DatabaseURL)
		if err != nil {
			log.Fatalf("pg: %v", err)
		}
		if err := store.EnsureSchema(ctx, pool); err != nil {
			log.Fatalf("pg schema: %v", err)
		}
		if err := store.Load(ctx, pool, s.Sims); err != nil {
			log.Fatalf("pg load: %v", err)
		}
		s.Sync = &store.Syncer{Pool: pool}
		log.Print("pg load ok")
	}
	log.Printf("pulse listening on %s (db=%v)", cfg.Addr, cfg.DatabaseURL != "")
	handler := s.Routes()
	if path := os.Getenv("STATE_PATH"); path != "" {
		fields := durable.Fields("store", s.Store)
		for k, v := range durable.Fields("sims", s.Sims) {
			fields[k] = v
		}
		fields["idempotency"] = &s.Idem
		disk, err := durable.Open(path, fields)
		if err != nil {
			log.Fatal(err)
		}
		disk.AfterRestore = func() { store.RestoreRuntime(s.Sims) }
		store.RestoreRuntime(s.Sims)
		s.ReadState = disk.Read
		handler = disk.Handler(handler)
	}
	if err := http.ListenAndServe(cfg.Addr, handler); err != nil {
		log.Fatal(err)
	}
}
