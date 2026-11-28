package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"pve-pulse/internal/cache"
	"pve-pulse/internal/config"
	"pve-pulse/internal/proxmox"
)

// cacheKeyNodeStatus is shared by the read path and any future invalidation.
// A const keeps the two from drifting apart.
const cacheKeyNodeStatus = "node:status"

// Handler bundles the dependencies shared by all routes.
type Handler struct {
	cfg   *config.Config
	pve   *proxmox.Client
	cache *cache.Cache
}

func NewHandler(cfg *config.Config, pve *proxmox.Client, c *cache.Cache) *Handler {
	return &Handler{cfg: cfg, pve: pve, cache: c}
}

// Router builds the Gin engine with the routes.
func (h *Handler) Router() *gin.Engine {
	r := gin.New()
	r.GET("/api/node/status", h.nodeStatus)
	return r
}

// nodeStatus serves node telemetry, cache-aside: RAM first, Proxmox on a miss.
func (h *Handler) nodeStatus(c *gin.Context) {
	if raw, found := h.cache.Get(cacheKeyNodeStatus); found {
		// Comma-ok: a wrong type is a miss, never a panic.
		if status, ok := raw.(*proxmox.NodeStatusDTO); ok {
			c.Header("X-Cache", "HIT")
			c.JSON(http.StatusOK, status)
			return
		}
	}

	status, err := h.pve.GetNodeStatus(c.Request.Context())
	if err != nil {
		// Errors are never cached: a transient upstream failure would otherwise
		// outlive its cause for the whole TTL.
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}

	h.cache.Set(cacheKeyNodeStatus, status, h.cfg.CacheTTL)
	c.Header("X-Cache", "MISS")
	c.JSON(http.StatusOK, status)
}
