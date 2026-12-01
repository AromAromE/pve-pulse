package api

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"pve-pulse/internal/cache"
	"pve-pulse/internal/config"
	"pve-pulse/internal/cron"
	"pve-pulse/internal/proxmox"
	"pve-pulse/internal/webui"
)

// Cache keys are shared by the read path and any future invalidation.
// A const keeps the two from drifting apart.
const (
	cacheKeyNodeStatus = "node:status"
	cacheKeyGuests     = "guests:list"
	cacheKeyStorage    = "storage:list"
)

// Guest types and power actions accepted by Proxmox. Anything else is rejected
// before a request reaches the pveproxy daemon, and the type is used as a URL
// path segment upstream, so a whitelist also prevents path injection.
var (
	validGuestTypes   = map[string]bool{"lxc": true, "qemu": true}
	validPowerActions = map[string]bool{"start": true, "stop": true, "shutdown": true, "reboot": true}
)

// Handler bundles the dependencies shared by all routes.
type Handler struct {
	cfg    *config.Config
	pve    *proxmox.Client
	cache  *cache.Cache
	snitch *cron.Snitch

	// Outbound webhook client. Separate from the Proxmox client: it must not
	// inherit the TLS-skip settings or the 8s budget.
	triggerClient *http.Client

	started time.Time

	// ui serves the embedded dashboard (or a placeholder when it was not built).
	ui http.Handler
}

func NewHandler(cfg *config.Config, pve *proxmox.Client, c *cache.Cache, snitch *cron.Snitch) *Handler {
	return &Handler{
		cfg:           cfg,
		pve:           pve,
		cache:         c,
		snitch:        snitch,
		triggerClient: &http.Client{Timeout: 10 * time.Second},
		started:       time.Now(),
		ui:            webui.Handler(),
	}
}

// Router builds the Gin engine with middleware and routes.
func (h *Handler) Router() *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery(), corsMiddleware())

	// Public: used by container healthchecks and uptime monitors. A healthcheck
	// that needs a secret is a healthcheck your orchestrator cannot use.
	r.GET("/healthz", h.health)

	// Versioned API. Moving to /api/v1 is free now; doing it after a client
	// exists is not.
	api := r.Group("/api/v1")
	api.Use(authMiddleware(h.cfg.APIToken))
	{
		api.GET("/node/status", h.nodeStatus)
		api.GET("/node/guests", h.guests)
		api.GET("/node/storage", h.storage)
		api.POST("/node/guests/:type/:vmid/power", h.guestPower)

		hermes := api.Group("/cron/hermes")
		hermes.GET("", h.hermesStatus)
		hermes.POST("/ping", h.hermesPing)
		hermes.POST("/trigger", h.hermesTrigger)
	}

	// A JSON 404 keeps the error contract identical to every other failure —
	// except for browser navigations, which belong to the SPA router.
	r.NoRoute(func(c *gin.Context) {
		isBrowserPath := c.Request.Method == http.MethodGet &&
			!strings.HasPrefix(c.Request.URL.Path, "/api/") &&
			c.Request.URL.Path != "/healthz"

		if isBrowserPath {
			// Gin pre-sets 404 before running NoRoute handlers; without this the
			// dashboard body would be served with a 404 status.
			c.Status(http.StatusOK)
			h.ui.ServeHTTP(c.Writer, c.Request)
			return
		}

		c.JSON(http.StatusNotFound, gin.H{"error": "route not found"})
	})

	return r
}

// health reports liveness plus whether the payloads are mock data.
func (h *Handler) health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":         "ok",
		"demo_mode":      h.cfg.DemoMode,
		"uptime_seconds": int64(time.Since(h.started).Seconds()),
	})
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
	list, hit, err := cached(c.Request.Context(), h, cacheKeyGuests, h.pve.GetGuests)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}

	if list == nil {
		list = &proxmox.GuestList{}
	}
	// A nil slice marshals to JSON null; an empty list must be [].
	if list.Guests == nil {
		list.Guests = []proxmox.GuestDTO{}
	}

	setCacheHeader(c, hit)
	c.JSON(http.StatusOK, gin.H{
		"guests":       list.Guests,
		"count":        len(list.Guests),
		"degraded":     list.Degraded,
		"stale_reason": list.StaleReason,
	})
}

// storage serves storage pool usage.
func (h *Handler) storage(c *gin.Context) {
	pools, hit, err := cached(c.Request.Context(), h, cacheKeyStorage, h.pve.GetStorage)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}

	if pools == nil {
		pools = &proxmox.StorageList{}
	}
	if pools.Storage == nil {
		pools.Storage = []proxmox.StorageDTO{}
	}

	setCacheHeader(c, hit)
	c.JSON(http.StatusOK, gin.H{
		"storage":      pools.Storage,
		"degraded":     pools.Degraded,
		"stale_reason": pools.StaleReason,
	})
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

// --- Guest power control -----------------------------------------------------

type powerRequest struct {
	Action string `json:"action"`
}

// guestPower dispatches start/stop/shutdown/reboot and purges the guest cache.
func (h *Handler) guestPower(c *gin.Context) {
	guestType := strings.ToLower(c.Param("type"))
	if !validGuestTypes[guestType] {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": fmt.Sprintf("unsupported guest type %q (want lxc or qemu)", guestType),
		})
		return
	}

	vmid, err := strconv.Atoi(c.Param("vmid"))
	if err != nil || vmid <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "vmid must be a positive integer"})
		return
	}

	// Query parameter first so `curl -X POST ...?action=start` needs no body;
	// otherwise take a JSON body.
	action := strings.ToLower(c.Query("action"))
	if action == "" {
		var req powerRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON body: " + err.Error()})
			return
		}
		action = strings.ToLower(req.Action)
	}
	if !validPowerActions[action] {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": fmt.Sprintf("unsupported action %q (want start, stop, shutdown or reboot)", action),
		})
		return
	}

	resp, err := h.pve.ExecutePowerAction(c.Request.Context(), guestType, vmid, action)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}

	// Proactive invalidation: the next poll must observe the transition, not a
	// cached "running" for up to CACHE_TTL_SECONDS. Delete only after a
	// successful dispatch — a rejected command must not discard a good entry.
	h.cache.Delete(cacheKeyGuests)

	// 202, not 200: Proxmox has queued an async task, the guest has not changed
	// state yet. The UPID identifies that task.
	c.JSON(http.StatusAccepted, gin.H{
		"vmid":    vmid,
		"type":    guestType,
		"action":  action,
		"upid":    resp.UPID,
		"message": resp.Message,
	})
}

// --- Hermes dead-man's snitch ------------------------------------------------

// heartbeatRequest is validated at the edge: an unknown status must never
// reset the "last seen" clock.
type heartbeatRequest struct {
	Status     string `json:"status" binding:"required,oneof=running success failed"`
	DurationMs int64  `json:"duration_ms"`
	Message    string `json:"message"`
}

// hermesPing records a heartbeat from the scheduled Hermes job.
func (h *Handler) hermesPing(c *gin.Context) {
	var req heartbeatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid heartbeat: " + err.Error()})
		return
	}

	state := h.snitch.Ping(req.Status, req.DurationMs, req.Message)
	c.JSON(http.StatusOK, gin.H{"recorded": true, "state": state})
}

// hermesStatus reports the last run, how long ago it was, and whether the job
// is overdue. Silence reads as overdue from the very first call.
func (h *Handler) hermesStatus(c *gin.Context) {
	c.JSON(http.StatusOK, h.snitch.Snapshot())
}

// hermesTrigger asks the external scheduler to start a run now.
func (h *Handler) hermesTrigger(c *gin.Context) {
	if h.cfg.HermesTriggerURL == "" {
		// Refusing loudly beats a fake 200 that makes the dashboard think a run
		// started.
		c.JSON(http.StatusNotImplemented, gin.H{
			"error": "HERMES_TRIGGER_URL is not configured; nothing to call",
		})
		return
	}

	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, h.cfg.HermesTriggerURL, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	resp, err := h.triggerClient.Do(req)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "trigger request failed: " + err.Error()})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		c.JSON(http.StatusBadGateway, gin.H{
			"error":         fmt.Sprintf("trigger returned status %d", resp.StatusCode),
			"upstream_code": resp.StatusCode,
		})
		return
	}

	c.JSON(http.StatusAccepted, gin.H{
		"triggered":     true,
		"upstream_code": resp.StatusCode,
	})
}

// --- Middleware --------------------------------------------------------------

// authMiddleware enforces a bearer token when API_TOKEN is configured.
// An empty token means LAN-only mode: allowed, but main logs a warning.
// Constant-time comparison avoids leaking the token length/prefix by timing.
func authMiddleware(token string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if token == "" {
			c.Next()
			return
		}

		const prefix = "Bearer "
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, prefix) ||
			subtle.ConstantTimeCompare([]byte(strings.TrimPrefix(header, prefix)), []byte(token)) != 1 {
			// RFC 7235: a 401 must say which scheme the client should use.
			c.Header("WWW-Authenticate", `Bearer realm="pve-pulse"`)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}

		c.Next()
	}
}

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
