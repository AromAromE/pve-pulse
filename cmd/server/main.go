package main

import (
	"log"
	"net/http"

	"pve-pulse/internal/api"
	"pve-pulse/internal/cache"
	"pve-pulse/internal/config"
	"pve-pulse/internal/proxmox"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("❌ Startup failed: %v", err)
	}

	log.Printf("🚀 Config loaded successfully!")
	log.Printf("• Port: %s", cfg.Port)
	log.Printf("• Node: %s", cfg.PVENode)
	log.Printf("• Cache TTL: %v", cfg.CacheTTL)
	log.Printf("• Demo Mode: %t", cfg.DemoMode)

	pve := proxmox.NewClient(cfg)
	telemetryCache := cache.New()
	handler := api.NewHandler(cfg, pve, telemetryCache)

	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: handler.Router(),
	}

	log.Printf("🚀 PVE-Pulse listening on http://localhost:%s", cfg.Port)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("❌ HTTP server failed: %v", err)
	}
}
