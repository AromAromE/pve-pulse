package main

import (
	"log"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"

	"pve-pulse/internal/api"
	"pve-pulse/internal/cache"
	"pve-pulse/internal/config"
	"pve-pulse/internal/cron"
	"pve-pulse/internal/proxmox"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("❌ Startup failed: %v", err)
	}

	// Debug mode prints the route table and per-request logs; release mode is
	// what you want in the container. An explicit GIN_MODE wins either way.
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	log.Printf("🚀 Config loaded successfully!")
	log.Printf("• Port: %s", cfg.Port)
	log.Printf("• Node: %s", cfg.PVENode)
	log.Printf("• Cache TTL: %v", cfg.CacheTTL)
	log.Printf("• Cron overdue window: %v", cfg.CronOverdue)
	log.Printf("• Demo Mode: %t", cfg.DemoMode)

	pve := proxmox.NewClient(cfg)
	telemetryCache := cache.New()
	snitch := cron.NewSnitch(cfg.CronOverdue)
	handler := api.NewHandler(cfg, pve, telemetryCache, snitch)

	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: handler.Router(),
	}

	log.Printf("🚀 PVE-Pulse listening on http://localhost:%s", cfg.Port)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("❌ HTTP server failed: %v", err)
	}
}
