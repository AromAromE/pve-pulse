package proxmox

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	"pve-pulse/internal/config"
)

// newTestClient points the client at a fake Proxmox API. HTTP (not HTTPS) so
// the test does not depend on certificate handling.
func newTestClient(t *testing.T, handler http.Handler) *Client {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return NewClient(&config.Config{
		PVEHost:        server.URL,
		PVENode:        "pve",
		PVEToken:       "test@token",
		DemoMode:       false,
		PVEInsecureTLS: true,
	})
}

func writeJSON(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = fmt.Fprint(w, body)
}

func TestGetNodeStatusParsesProxmoxPayload(t *testing.T) {
	var gotAuth string

	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api2/json/nodes/pve/status" {
			http.NotFound(w, r)
			return
		}
		gotAuth = r.Header.Get("Authorization")
		writeJSON(w, `{"data":{
			"uptime":12345,
			"cpu":0.15,
			"cpuinfo":{"cpus":8,"model":"Intel(R) Core(TM) i3-10100"},
			"memory":{"used":1000,"total":2000,"free":1000},
			"swap":{"used":10,"total":20},
			"loadavg":["0.15","0.20","0.18"]
		}}`)
	}))

	status, err := client.GetNodeStatus(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if gotAuth != "PVEAPIToken=test@token" {
		t.Errorf("auth header = %q", gotAuth)
	}
	if status.Degraded {
		t.Error("a real payload must not be marked degraded")
	}
	if status.NodeName != "pve" {
		t.Errorf("node name = %q", status.NodeName)
	}
	if math.Abs(status.CPU-15.0) > 0.001 {
		t.Errorf("cpu should be normalized to percent, got %v", status.CPU)
	}
	if status.CPUCores != 8 || status.MemTotal != 2000 || status.SwapTotal != 20 {
		t.Errorf("unexpected fields: %+v", status)
	}
	if len(status.LoadAvg) != 3 || math.Abs(status.LoadAvg[0]-0.15) > 0.001 {
		t.Errorf("load average not parsed: %v", status.LoadAvg)
	}
}

func TestGetNodeStatusDegradesWhenUpstreamFails(t *testing.T) {
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"data":null,"message":"boom"}`, http.StatusInternalServerError)
	}))

	status, err := client.GetNodeStatus(context.Background())
	if err != nil {
		t.Fatalf("degraded mode should not surface an error: %v", err)
	}
	if !status.Degraded {
		t.Fatal("fallback data must be marked degraded")
	}
	if status.StaleReason == "" {
		t.Error("fallback must explain itself in stale_reason")
	}
}

func TestGetStorageComputesPercent(t *testing.T) {
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api2/json/nodes/pve/storage" {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, `{"data":[
			{"storage":"local","type":"dir","used":50,"total":200,"avail":150,"active":1},
			{"storage":"hdd","type":"dir","used":0,"total":0,"avail":0,"active":0}
		]}`)
	}))

	list, err := client.GetStorage(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if list.Degraded {
		t.Error("real storage data must not be degraded")
	}
	if len(list.Storage) != 2 {
		t.Fatalf("expected 2 pools, got %d", len(list.Storage))
	}
	if math.Abs(list.Storage[0].Percent-25.0) > 0.001 {
		t.Errorf("percent = %v, want 25", list.Storage[0].Percent)
	}
	if !list.Storage[0].Active || list.Storage[1].Active {
		t.Errorf("active flag not mapped: %+v", list.Storage)
	}
	// A zero total must not divide by zero.
	if list.Storage[1].Percent != 0 {
		t.Errorf("zero total percent = %v, want 0", list.Storage[1].Percent)
	}
}

func TestGetGuestsMergesLXCAndQEMU(t *testing.T) {
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api2/json/nodes/pve/lxc":
			writeJSON(w, `{"data":[{"vmid":100,"name":"app-hub","status":"running","cpu":0.5,"cpus":4,"mem":100,"maxmem":200,"disk":10,"maxdisk":20,"uptime":99}]}`)
		case "/api2/json/nodes/pve/qemu":
			writeJSON(w, `{"data":[{"vmid":200,"name":"test-vm","status":"stopped","cpu":0,"cpus":2,"mem":0,"maxmem":2048,"disk":0,"maxdisk":100,"uptime":0}]}`)
		default:
			http.NotFound(w, r)
		}
	}))

	list, err := client.GetGuests(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if list.Degraded {
		t.Error("both lists succeeded; must not be degraded")
	}
	if len(list.Guests) != 2 {
		t.Fatalf("expected 2 guests, got %d", len(list.Guests))
	}
	if list.Guests[0].Type != "lxc" || list.Guests[1].Type != "qemu" {
		t.Errorf("types = %q, %q", list.Guests[0].Type, list.Guests[1].Type)
	}
	if math.Abs(list.Guests[0].CPU-50.0) > 0.001 {
		t.Errorf("guest cpu should be a percent, got %v", list.Guests[0].CPU)
	}
}

func TestGetGuestsDegradesOnPartialFailure(t *testing.T) {
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api2/json/nodes/pve/lxc" {
			writeJSON(w, `{"data":[{"vmid":100,"name":"app-hub","status":"running","cpu":0.5,"cpus":4,"mem":1,"maxmem":2,"disk":1,"maxdisk":2,"uptime":5}]}`)
			return
		}
		http.Error(w, "qemu is down", http.StatusInternalServerError)
	}))

	list, err := client.GetGuests(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !list.Degraded {
		t.Fatal("a partial list must be marked degraded")
	}
	if list.StaleReason == "" {
		t.Error("partial list must explain itself")
	}
	if len(list.Guests) != 1 || list.Guests[0].Type != "lxc" {
		t.Errorf("expected only the LXC guest, got %+v", list.Guests)
	}
}

func TestGetGuestsDegradesWhenBothFail(t *testing.T) {
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))

	list, err := client.GetGuests(context.Background())
	if err != nil {
		t.Fatalf("degraded mode should not surface an error: %v", err)
	}
	if !list.Degraded {
		t.Fatal("mock fallback must be marked degraded")
	}
	if len(list.Guests) == 0 {
		t.Error("fallback should still return demo guests")
	}
}

func TestGetStorageDegradesWhenUpstreamFails(t *testing.T) {
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusBadGateway)
	}))

	list, err := client.GetStorage(context.Background())
	if err != nil {
		t.Fatalf("degraded mode should not surface an error: %v", err)
	}
	if !list.Degraded || list.StaleReason == "" {
		t.Fatal("fallback storage must be marked degraded with a reason")
	}
}
