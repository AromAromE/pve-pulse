package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"pve-pulse/internal/cache"
	"pve-pulse/internal/config"
	"pve-pulse/internal/cron"
	"pve-pulse/internal/proxmox"
)

func testConfig() *config.Config {
	return &config.Config{
		PVENode:        "pve",
		Port:           "8080",
		CacheTTL:       4 * time.Second,
		DemoMode:       true,
		PVEInsecureTLS: true,
		CronOverdue:    90 * time.Minute,
	}
}

func newTestRouterWith(cfg *config.Config) (*gin.Engine, *Handler) {
	gin.SetMode(gin.TestMode)

	snitch := cron.NewSnitch(cfg.CronOverdue)
	h := NewHandler(cfg, proxmox.NewClient(cfg), cache.New(), snitch)
	return h.Router(), h
}

func newTestRouter() (*gin.Engine, *Handler) {
	return newTestRouterWith(testConfig())
}

func doRequest(t *testing.T, router *gin.Engine, method, path string, body []byte) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func doRequestWithAuth(t *testing.T, router *gin.Engine, method, path, token string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func decodeJSON(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()

	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("response is not valid JSON: %v (body=%s)", err, rec.Body.String())
	}
	return payload
}

func TestHealthzIsPublicAndReportsDemoMode(t *testing.T) {
	cfg := testConfig()
	cfg.APIToken = "secret"
	router, _ := newTestRouterWith(cfg)

	// No Authorization header: health must still answer.
	rec := doRequest(t, router, http.MethodGet, "/healthz", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 without a token, got %d", rec.Code)
	}

	payload := decodeJSON(t, rec)
	if payload["status"] != "ok" {
		t.Errorf("expected status ok, got %v", payload["status"])
	}
	if payload["demo_mode"] != true {
		t.Errorf("expected demo_mode true, got %v", payload["demo_mode"])
	}
}

func TestAuthRequiredWhenTokenConfigured(t *testing.T) {
	cfg := testConfig()
	cfg.APIToken = "s3cret"
	router, _ := newTestRouterWith(cfg)

	cases := []struct {
		name  string
		token string
		want  int
	}{
		{"no header", "", http.StatusUnauthorized},
		{"wrong token", "nope", http.StatusUnauthorized},
		{"correct token", "s3cret", http.StatusOK},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doRequestWithAuth(t, router, http.MethodGet, "/api/v1/node/status", tc.token)
			if rec.Code != tc.want {
				t.Fatalf("expected %d, got %d (body=%s)", tc.want, rec.Code, rec.Body.String())
			}
			if tc.want == http.StatusUnauthorized {
				if got := rec.Header().Get("WWW-Authenticate"); got != `Bearer realm="pve-pulse"` {
					t.Errorf("401 must advertise the auth scheme, got %q", got)
				}
			}
		})
	}
}

func TestAuthPreflightIsNotBlocked(t *testing.T) {
	cfg := testConfig()
	cfg.APIToken = "s3cret"
	router, _ := newTestRouterWith(cfg)

	// Browsers never attach Authorization to a preflight, so CORS must answer
	// before auth runs.
	rec := doRequest(t, router, http.MethodOptions, "/api/v1/node/status", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 preflight, got %d", rec.Code)
	}
}

func TestLegacyUnversionedPathIsNotFound(t *testing.T) {
	router, _ := newTestRouter()

	rec := doRequest(t, router, http.MethodGet, "/api/node/status", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for the pre-v1 path, got %d", rec.Code)
	}
}

func TestNodeStatusIsCached(t *testing.T) {
	router, _ := newTestRouter()

	first := doRequest(t, router, http.MethodGet, "/api/v1/node/status", nil)
	if first.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", first.Code)
	}
	if got := first.Header().Get("X-Cache"); got != "MISS" {
		t.Errorf("first request should be MISS, got %q", got)
	}

	second := doRequest(t, router, http.MethodGet, "/api/v1/node/status", nil)
	if got := second.Header().Get("X-Cache"); got != "HIT" {
		t.Errorf("second request should be HIT, got %q", got)
	}

	// A HIT must return the stored bytes, not recompute them. The mock adds
	// random CPU jitter per call, so identical bodies prove the cache served.
	if first.Body.String() != second.Body.String() {
		t.Errorf("cached body differs from fresh body:\nfirst:  %s\nsecond: %s",
			first.Body.String(), second.Body.String())
	}
}

func TestGuestsReturnsUnifiedList(t *testing.T) {
	router, _ := newTestRouter()

	rec := doRequest(t, router, http.MethodGet, "/api/v1/node/guests", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (body=%s)", rec.Code, rec.Body.String())
	}

	payload := decodeJSON(t, rec)
	if payload["count"] != float64(4) {
		t.Errorf("expected 4 demo guests, got %v", payload["count"])
	}

	guests, ok := payload["guests"].([]any)
	if !ok || len(guests) != 4 {
		t.Fatalf("expected a 4-element guests array, got %v", payload["guests"])
	}

	first, _ := guests[0].(map[string]any)
	if first["type"] != "lxc" || first["vmid"] != float64(100) {
		t.Errorf("unexpected first guest: %v", first)
	}
}

func TestStorageReturnsPools(t *testing.T) {
	router, _ := newTestRouter()

	rec := doRequest(t, router, http.MethodGet, "/api/v1/node/storage", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (body=%s)", rec.Code, rec.Body.String())
	}

	payload := decodeJSON(t, rec)
	pools, ok := payload["storage"].([]any)
	if !ok || len(pools) != 2 {
		t.Fatalf("expected 2 demo storage pools, got %v", payload["storage"])
	}
}

func TestCORSPreflight(t *testing.T) {
	router, _ := newTestRouter()

	rec := doRequest(t, router, http.MethodOptions, "/api/v1/node/status", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("expected Access-Control-Allow-Origin *, got %q", got)
	}
}

func TestUnknownRouteReturnsJSON404(t *testing.T) {
	router, _ := newTestRouter()

	rec := doRequest(t, router, http.MethodGet, "/api/nope", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("expected JSON content type, got %q", got)
	}

	payload := decodeJSON(t, rec)
	if payload["error"] != "route not found" {
		t.Errorf("expected route-not-found error, got %v", payload["error"])
	}
}

func TestRootServesDashboard(t *testing.T) {
	router, _ := newTestRouter()

	rec := doRequest(t, router, http.MethodGet, "/", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for the dashboard root, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "PVE-Pulse") {
		t.Errorf("root body does not look like the dashboard: %s", rec.Body.String())
	}
}

func TestClientRouteFallsBackToDashboard(t *testing.T) {
	router, _ := newTestRouter()

	// A refresh on a client-side route must render the app, not a JSON 404.
	rec := doRequest(t, router, http.MethodGet, "/guests/100", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected the SPA fallback, got %d", rec.Code)
	}
}

func TestUnknownAPIRouteStillReturnsJSON(t *testing.T) {
	router, _ := newTestRouter()

	rec := doRequest(t, router, http.MethodGet, "/api/v1/nope", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
	decodeJSON(t, rec)
}

func TestGuestPowerRejectsBadInput(t *testing.T) {
	cases := []struct {
		name string
		path string
		body []byte
	}{
		{"unknown guest type", "/api/v1/node/guests/docker/100/power?action=start", nil},
		{"non-numeric vmid", "/api/v1/node/guests/lxc/abc/power?action=start", nil},
		{"negative vmid", "/api/v1/node/guests/lxc/-1/power?action=start", nil},
		{"action not whitelisted", "/api/v1/node/guests/lxc/100/power?action=destroy", nil},
		{"missing action", "/api/v1/node/guests/lxc/100/power", []byte(`{}`)},
		{"malformed json", "/api/v1/node/guests/lxc/100/power", []byte(`{"action":`)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router, h := newTestRouter()

			rec := doRequest(t, router, http.MethodPost, tc.path, tc.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d (body=%s)", rec.Code, rec.Body.String())
			}

			// A rejected command must not touch the cache or the upstream client.
			if _, found := h.cache.Get(cacheKeyGuests); found {
				t.Error("cache must not be touched by an invalid command")
			}
		})
	}
}

func TestGuestPowerAcceptsActionAndInvalidatesCache(t *testing.T) {
	router, h := newTestRouter()

	// Prime the guest cache through the public route.
	doRequest(t, router, http.MethodGet, "/api/v1/node/guests", nil)
	if _, found := h.cache.Get(cacheKeyGuests); !found {
		t.Fatal("expected guests to be cached after the first read")
	}

	rec := doRequest(t, router, http.MethodPost, "/api/v1/node/guests/lxc/100/power?action=shutdown", nil)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d (body=%s)", rec.Code, rec.Body.String())
	}

	payload := decodeJSON(t, rec)
	if payload["upid"] == "" || payload["upid"] == nil {
		t.Errorf("expected a UPID in the response, got %v", payload["upid"])
	}
	if payload["action"] != "shutdown" || payload["vmid"] != float64(100) {
		t.Errorf("unexpected response: %v", payload)
	}

	if _, found := h.cache.Get(cacheKeyGuests); found {
		t.Error("power command must purge the guest cache")
	}

	// The next poll must miss and rebuild the entry.
	after := doRequest(t, router, http.MethodGet, "/api/v1/node/guests", nil)
	if got := after.Header().Get("X-Cache"); got != "MISS" {
		t.Errorf("expected MISS after invalidation, got %q", got)
	}
}

func TestGuestPowerAcceptsJSONBody(t *testing.T) {
	router, _ := newTestRouter()

	rec := doRequest(t, router, http.MethodPost, "/api/v1/node/guests/qemu/200/power",
		[]byte(`{"action":"reboot"}`))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d (body=%s)", rec.Code, rec.Body.String())
	}

	payload := decodeJSON(t, rec)
	if payload["type"] != "qemu" || payload["action"] != "reboot" {
		t.Errorf("unexpected response: %v", payload)
	}
}

func TestCronPingRecordsHeartbeat(t *testing.T) {
	router, _ := newTestRouter()

	rec := doRequest(t, router, http.MethodPost, "/api/v1/cron/hermes/ping",
		[]byte(`{"status":"success","duration_ms":1234,"message":"nightly backup ok"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (body=%s)", rec.Code, rec.Body.String())
	}

	status := doRequest(t, router, http.MethodGet, "/api/v1/cron/hermes", nil)
	payload := decodeJSON(t, status)

	if payload["has_pinged"] != true {
		t.Errorf("expected has_pinged true, got %v", payload["has_pinged"])
	}
	if payload["status"] != "success" {
		t.Errorf("expected status success, got %v", payload["status"])
	}
	if payload["overdue"] != false {
		t.Errorf("fresh heartbeat must not be overdue, got %v", payload["overdue"])
	}
	if payload["duration_ms"] != float64(1234) {
		t.Errorf("expected duration_ms 1234, got %v", payload["duration_ms"])
	}
}

func TestCronPingRejectsUnknownStatus(t *testing.T) {
	router, h := newTestRouter()

	rec := doRequest(t, router, http.MethodPost, "/api/v1/cron/hermes/ping",
		[]byte(`{"status":"exploded","duration_ms":1}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d (body=%s)", rec.Code, rec.Body.String())
	}

	// A rejected heartbeat must not become proof of life.
	if h.snitch.Snapshot().HasPinged {
		t.Error("invalid heartbeat must not reset the last-seen clock")
	}
}

func TestCronStatusBeforeAnyPing(t *testing.T) {
	router, _ := newTestRouter()

	rec := doRequest(t, router, http.MethodGet, "/api/v1/cron/hermes", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	payload := decodeJSON(t, rec)
	if payload["has_pinged"] != false {
		t.Errorf("expected has_pinged false, got %v", payload["has_pinged"])
	}
	if payload["overdue"] != true {
		t.Error("a snitch that never heard a heartbeat must report overdue")
	}
	if payload["last_run"] != nil {
		t.Errorf("expected last_run null, got %v", payload["last_run"])
	}
}

func TestCronTriggerWithoutConfiguredURL(t *testing.T) {
	router, _ := newTestRouter()

	rec := doRequest(t, router, http.MethodPost, "/api/v1/cron/hermes/trigger", nil)
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("expected 501, got %d (body=%s)", rec.Code, rec.Body.String())
	}
}
