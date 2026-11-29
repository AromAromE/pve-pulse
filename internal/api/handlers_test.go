package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"pve-pulse/internal/cache"
	"pve-pulse/internal/config"
	"pve-pulse/internal/proxmox"
)

func newTestRouter() (*gin.Engine, *Handler) {
	gin.SetMode(gin.TestMode)

	cfg := &config.Config{
		PVENode:  "aromarome",
		Port:     "8080",
		CacheTTL: 4 * time.Second,
		DemoMode: true,
	}

	h := NewHandler(cfg, proxmox.NewClient(cfg), cache.New())
	return h.Router(), h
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

func decodeJSON(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()

	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("response is not valid JSON: %v (body=%s)", err, rec.Body.String())
	}
	return payload
}

func TestNodeStatusIsCached(t *testing.T) {
	router, _ := newTestRouter()

	first := doRequest(t, router, http.MethodGet, "/api/node/status", nil)
	if first.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", first.Code)
	}
	if got := first.Header().Get("X-Cache"); got != "MISS" {
		t.Errorf("first request should be MISS, got %q", got)
	}

	second := doRequest(t, router, http.MethodGet, "/api/node/status", nil)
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

	rec := doRequest(t, router, http.MethodGet, "/api/node/guests", nil)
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

	rec := doRequest(t, router, http.MethodGet, "/api/node/storage", nil)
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

	rec := doRequest(t, router, http.MethodOptions, "/api/node/status", nil)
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

func TestGuestPowerRejectsBadInput(t *testing.T) {
	cases := []struct {
		name string
		path string
		body []byte
	}{
		{"unknown guest type", "/api/node/guests/docker/100/power?action=start", nil},
		{"non-numeric vmid", "/api/node/guests/lxc/abc/power?action=start", nil},
		{"negative vmid", "/api/node/guests/lxc/-1/power?action=start", nil},
		{"action not whitelisted", "/api/node/guests/lxc/100/power?action=destroy", nil},
		{"missing action", "/api/node/guests/lxc/100/power", []byte(`{}`)},
		{"malformed json", "/api/node/guests/lxc/100/power", []byte(`{"action":`)},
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
	doRequest(t, router, http.MethodGet, "/api/node/guests", nil)
	if _, found := h.cache.Get(cacheKeyGuests); !found {
		t.Fatal("expected guests to be cached after the first read")
	}

	rec := doRequest(t, router, http.MethodPost, "/api/node/guests/lxc/100/power?action=shutdown", nil)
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
	after := doRequest(t, router, http.MethodGet, "/api/node/guests", nil)
	if got := after.Header().Get("X-Cache"); got != "MISS" {
		t.Errorf("expected MISS after invalidation, got %q", got)
	}
}

func TestGuestPowerAcceptsJSONBody(t *testing.T) {
	router, _ := newTestRouter()

	rec := doRequest(t, router, http.MethodPost, "/api/node/guests/qemu/200/power",
		[]byte(`{"action":"reboot"}`))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d (body=%s)", rec.Code, rec.Body.String())
	}

	payload := decodeJSON(t, rec)
	if payload["type"] != "qemu" || payload["action"] != "reboot" {
		t.Errorf("unexpected response: %v", payload)
	}
}
