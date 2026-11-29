package main

import (
	"log"
	"net/http"

	"pulse/api/internal/config"
	"pulse/api/internal/httpapi"
	"pulse/api/internal/store"
)

func main() {
	cfg := config.Load()
	s := httpapi.New(cfg, store.NewMemory())
	log.Printf("pulse listening on %s (db=%v)", cfg.Addr, cfg.DatabaseURL != "")
	if err := http.ListenAndServe(cfg.Addr, s.Routes()); err != nil {
		log.Fatal(err)
	}
}
