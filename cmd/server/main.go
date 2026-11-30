package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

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

	log.Printf("🚀 PVE-Pulse starting")
	log.Printf("• Port: %s", cfg.Port)
	log.Printf("• Node: %s", cfg.PVENode)
	log.Printf("• Cache TTL: %v", cfg.CacheTTL)
	log.Printf("• Cron overdue window: %v", cfg.CronOverdue)
	log.Printf("• Demo Mode: %t", cfg.DemoMode)

	if cfg.APIToken == "" {
		log.Printf("⚠️  API_TOKEN is not set: the API is unauthenticated (LAN-only mode)")
	} else if len(cfg.APIToken) < 16 {
		log.Printf("⚠️  API_TOKEN is shorter than 16 characters; generate one with `openssl rand -hex 32`")
	}
	if cfg.PVEInsecureTLS {
		log.Printf("⚠️  PVE_INSECURE_TLS is on: Proxmox certificate is not verified")
	} else {
		log.Printf("• Proxmox TLS: certificate verified against the system trust store")
	}

	pve := proxmox.NewClient(cfg)
	telemetryCache := cache.New()
	snitch := cron.NewSnitch(cfg.CronOverdue)
	handler := api.NewHandler(cfg, pve, telemetryCache, snitch)

	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: handler.Router(),
		// A slow or malicious client must not hold a connection forever.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Serve in the background, then wait for SIGINT/SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("🚀 listening on http://localhost:%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("❌ HTTP server failed: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("🛑 shutdown signal received; draining connections")

	// Give in-flight requests (a power command, a slow upstream call) time to
	// finish instead of cutting them mid-response.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("❌ graceful shutdown failed: %v", err)
		return
	}

	log.Println("✅ server stopped cleanly")
}
