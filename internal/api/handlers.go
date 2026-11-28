package api

import (
	"github.com/gin-gonic/gin"

	"pve-pulse/internal/config"
	"pve-pulse/internal/proxmox"
)

// Handler bundles the dependencies shared by all routes.
type Handler struct {
	cfg *config.Config
	pve *proxmox.Client
}

func NewHandler(cfg *config.Config, pve *proxmox.Client) *Handler {
	return &Handler{cfg: cfg, pve: pve}
}

// Router builds the Gin engine with the routes.
func (h *Handler) Router() *gin.Engine {
	r := gin.New()
	// TODO: register GET /api/node/status -> h.nodeStatus
	r.GET("/api/node/status", h.nodeStatus)
	return r
}

func (h *Handler) nodeStatus(c *gin.Context) {
	// TODO:
	// 1. call h.pve.GetNodeStatus(c.Request.Context())
	// 2. on error -> c.JSON(502, gin.H{"error": err.Error()})
	// 3. on success -> c.JSON(200, status)
	status, err := h.pve.GetNodeStatus(c.Request.Context())
	if err != nil {
		c.JSON(502, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, status)
}
