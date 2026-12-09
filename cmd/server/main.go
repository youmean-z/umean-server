package main

import (
	"log"
	"os"

	"github.com/youmean/umean-server/internal/config"
	httpapi "github.com/youmean/umean-server/internal/http"
	"github.com/youmean/umean-server/internal/store"
)

func main() {
	cfg := config.Load()

	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		log.Fatalf("create data dir: %v", err)
	}
	if err := os.MkdirAll(cfg.AssetsDir, 0o755); err != nil {
		log.Fatalf("create assets dir: %v", err)
	}

	db, err := store.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	if err := store.Migrate(db); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	r := httpapi.NewRouter()
	log.Printf("umean-server listening on %s", cfg.Addr)
	if err := r.Run(cfg.Addr); err != nil {
		log.Fatalf("listen: %v", err)
	}
}
