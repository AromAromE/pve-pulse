package api

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"pve-pulse/internal/cache"
	"pve-pulse/internal/config"
	"pve-pulse/internal/proxmox"
)

// Cache keys are shared by the read path and any future invalidation.
// A const keeps the two from drifting apart.
const (
	cacheKeyNodeStatus = "node:status"
	cacheKeyGuests     = "guests:list"
	cacheKeyStorage    = "storage:list"
)

// Handler bundles the dependencies shared by all routes.
type Handler struct {
	cfg   *config.Config
	pve   *proxmox.Client
	cache *cache.Cache
}

func NewHandler(cfg *config.Config, pve *proxmox.Client, c *cache.Cache) *Handler {
	return &Handler{cfg: cfg, pve: pve, cache: c}
}

// Router builds the Gin engine with middleware and routes.
func (h *Handler) Router() *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery(), corsMiddleware())

	r.GET("/api/node/status", h.nodeStatus)
	r.GET("/api/node/guests", h.guests)
	r.GET("/api/node/storage", h.storage)

	// A JSON 404 keeps the error contract identical to every other failure.
	r.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{"error": "route not found"})
	})

	return r
}

// --- Telemetry ---------------------------------------------------------------

// nodeStatus serves node telemetry, cache-aside: RAM first, Proxmox on a miss.
func (h *Handler) nodeStatus(c *gin.Context) {
	status, hit, err := cached(c.Request.Context(), h, cacheKeyNodeStatus, h.pve.GetNodeStatus)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}

	setCacheHeader(c, hit)
	c.JSON(http.StatusOK, status)
}

// guests serves the unified LXC + QEMU list behind an envelope: the shape can
// grow (count, updated_at) without breaking clients that expect an object.
func (h *Handler) guests(c *gin.Context) {
	guests, hit, err := cached(c.Request.Context(), h, cacheKeyGuests, h.pve.GetGuests)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}

	// A nil slice marshals to JSON null; an empty list must be [].
	if guests == nil {
		guests = []proxmox.GuestDTO{}
	}

	setCacheHeader(c, hit)
	c.JSON(http.StatusOK, gin.H{"guests": guests, "count": len(guests)})
}

// storage serves storage pool usage.
func (h *Handler) storage(c *gin.Context) {
	pools, hit, err := cached(c.Request.Context(), h, cacheKeyStorage, h.pve.GetStorage)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}

	if pools == nil {
		pools = []proxmox.StorageDTO{}
	}

	setCacheHeader(c, hit)
	c.JSON(http.StatusOK, gin.H{"storage": pools})
}

// cached is the read-through helper shared by every telemetry route.
// It reports whether the value came from RAM. A failed loader is never cached:
// one upstream hiccup must not outlive its cause for the whole TTL.
//
// It is a package-level function because Go methods cannot declare their own
// type parameters. The cost is passing *Handler explicitly.
func cached[T any](
	ctx context.Context,
	h *Handler,
	key string,
	load func(context.Context) (T, error),
) (T, bool, error) {
	if raw, found := h.cache.Get(key); found {
		// Comma-ok: a wrong type is a miss, never a panic.
		if typed, ok := raw.(T); ok {
			return typed, true, nil
		}
	}

	value, err := load(ctx)
	if err != nil {
		var zero T
		return zero, false, err
	}

	h.cache.Set(key, value, h.cfg.CacheTTL)
	return value, false, nil
}

func setCacheHeader(c *gin.Context, hit bool) {
	if hit {
		c.Header("X-Cache", "HIT")
		return
	}
	c.Header("X-Cache", "MISS")
}

// --- Middleware --------------------------------------------------------------

// corsMiddleware lets a browser frontend on another origin call this API.
// Preflight must Abort: returning without it lets Gin continue into the route
// handler, which would then answer an OPTIONS request with route logic.
func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")
		c.Header("Access-Control-Max-Age", "86400")

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}
