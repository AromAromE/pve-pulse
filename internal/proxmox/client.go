package proxmox

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"pve-pulse/internal/config"
)

type Client struct {
	cfg        *config.Config
	httpClient *http.Client
}

// NewClient initializes a resilient Proxmox API client
func NewClient(cfg *config.Config) *Client {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			// Proxmox ships a self-signed certificate on :8006. Default to
			// skipping verification for the LAN, but let PVE_INSECURE_TLS=false
			// use the system trust store when the cert is properly signed.
			InsecureSkipVerify: cfg.PVEInsecureTLS,
		},
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 10,
		IdleConnTimeout:     90 * time.Second,
	}

	return &Client{
		cfg: cfg,
		httpClient: &http.Client{
			Transport: transport,
			Timeout:   8 * time.Second,
		},
	}
}

// Raw GET request with context support
func (c *Client) get(ctx context.Context, endpoint string) ([]byte, error) {
	fullURL := fmt.Sprintf("%s%s", strings.TrimRight(c.cfg.PVEHost, "/"), endpoint)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", fmt.Sprintf("PVEAPIToken=%s", c.cfg.PVEToken))
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("pve api status %d: %s", resp.StatusCode, string(body))
	}

	return body, nil
}

// Raw POST request with form-encoded data
func (c *Client) post(ctx context.Context, endpoint string, data url.Values) ([]byte, error) {
	fullURL := fmt.Sprintf("%s%s", strings.TrimRight(c.cfg.PVEHost, "/"), endpoint)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fullURL, bytes.NewBufferString(data.Encode()))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", fmt.Sprintf("PVEAPIToken=%s", c.cfg.PVEToken))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http post failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("pve api status %d: %s", resp.StatusCode, string(body))
	}

	return body, nil
}

// GetNodeStatus fetches and normalizes node telemetry
func (c *Client) GetNodeStatus(ctx context.Context) (*NodeStatusDTO, error) {
	if c.cfg.DemoMode {
		return GetMockNodeStatus(c.cfg.PVENode), nil
	}

	endpoint := fmt.Sprintf("/api2/json/nodes/%s/status", c.cfg.PVENode)
	body, err := c.get(ctx, endpoint)
	if err != nil {
		log.Printf("[PVE API WARN] Failed to reach Proxmox, falling back to mock: %v", err)
		mock := GetMockNodeStatus(c.cfg.PVENode)
		mock.Degraded = true
		mock.StaleReason = "Proxmox API unreachable; showing mock telemetry"
		return mock, nil
	}

	var raw struct {
		Data struct {
			Uptime  int64   `json:"uptime"`
			CPU     float64 `json:"cpu"`
			CPUInfo struct {
				Cores int    `json:"cpus"`
				Model string `json:"model"`
			} `json:"cpuinfo"`
			Memory struct {
				Used  uint64 `json:"used"`
				Total uint64 `json:"total"`
				Free  uint64 `json:"free"`
			} `json:"memory"`
			Swap struct {
				Used  uint64 `json:"used"`
				Total uint64 `json:"total"`
			} `json:"swap"`
			LoadAvg []string `json:"loadavg"`
		} `json:"data"`
	}

	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("failed to unmarshal node status: %w", err)
	}

	// Parse load averages (Proxmox returns them as an array of strings ["0.15", "0.20", "0.18"])
	loadAverages := make([]float64, 3)
	for i := 0; i < len(raw.Data.LoadAvg) && i < 3; i++ {
		var val float64
		fmt.Sscanf(raw.Data.LoadAvg[i], "%f", &val)
		loadAverages[i] = val
	}

	return &NodeStatusDTO{
		NodeName:  c.cfg.PVENode,
		Status:    "online",
		Uptime:    raw.Data.Uptime,
		CPU:       raw.Data.CPU * 100.0, // Proxmox returns 0.15 for 15%
		CPUCores:  raw.Data.CPUInfo.Cores,
		CPUModel:  raw.Data.CPUInfo.Model,
		MemUsed:   raw.Data.Memory.Used,
		MemTotal:  raw.Data.Memory.Total,
		SwapUsed:  raw.Data.Swap.Used,
		SwapTotal: raw.Data.Swap.Total,
		LoadAvg:   loadAverages,
	}, nil
}

// GetGuests queries both LXC containers and QEMU VMs and unifies them.
// A partial failure returns what it could read and marks the list degraded.
func (c *Client) GetGuests(ctx context.Context) (*GuestList, error) {
	if c.cfg.DemoMode {
		return &GuestList{Guests: GetMockGuests()}, nil
	}

	list := &GuestList{}

	type guestRaw struct {
		VMID    int     `json:"vmid"`
		Name    string  `json:"name"`
		Status  string  `json:"status"`
		CPU     float64 `json:"cpu"`
		CPUs    int     `json:"cpus"`
		Mem     uint64  `json:"mem"`
		MaxMem  uint64  `json:"maxmem"`
		Disk    uint64  `json:"disk"`
		MaxDisk uint64  `json:"maxdisk"`
		Uptime  int64   `json:"uptime"`
	}

	collect := func(guestType, endpoint string) error {
		body, err := c.get(ctx, endpoint)
		if err != nil {
			return err
		}

		var response struct {
			Data []guestRaw `json:"data"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return fmt.Errorf("failed to unmarshal %s guests: %w", guestType, err)
		}

		for _, g := range response.Data {
			list.Guests = append(list.Guests, GuestDTO{
				VMID:      g.VMID,
				Name:      g.Name,
				Type:      guestType,
				Status:    g.Status,
				CPU:       g.CPU * 100.0,
				MaxCPU:    g.CPUs,
				MemUsed:   g.Mem,
				MemTotal:  g.MaxMem,
				DiskUsed:  g.Disk,
				DiskTotal: g.MaxDisk,
				Uptime:    g.Uptime,
			})
		}
		return nil
	}

	lxcErr := collect("lxc", fmt.Sprintf("/api2/json/nodes/%s/lxc", c.cfg.PVENode))
	qemuErr := collect("qemu", fmt.Sprintf("/api2/json/nodes/%s/qemu", c.cfg.PVENode))

	switch {
	case lxcErr != nil && qemuErr != nil:
		// Nothing readable: keep the dashboard alive, but never pretend this is
		// live data.
		log.Printf("[PVE API WARN] guest lists unavailable (lxc: %v, qemu: %v)", lxcErr, qemuErr)
		return &GuestList{
			Guests:      GetMockGuests(),
			Degraded:    true,
			StaleReason: "Proxmox guest lists unreachable; showing mock telemetry",
		}, nil

	case lxcErr != nil || qemuErr != nil:
		// Partial read: a list with only LXC guests would otherwise look complete.
		reason := "partial guest list: LXC unavailable"
		if lxcErr == nil {
			reason = "partial guest list: QEMU unavailable"
		}
		log.Printf("[PVE API WARN] %s (lxc: %v, qemu: %v)", reason, lxcErr, qemuErr)
		list.Degraded = true
		list.StaleReason = reason
	}

	if list.Guests == nil {
		list.Guests = []GuestDTO{}
	}

	return list, nil
}

// GetStorage fetches storage pool status.
func (c *Client) GetStorage(ctx context.Context) (*StorageList, error) {
	if c.cfg.DemoMode {
		return &StorageList{Storage: GetMockStorage()}, nil
	}

	endpoint := fmt.Sprintf("/api2/json/nodes/%s/storage", c.cfg.PVENode)
	body, err := c.get(ctx, endpoint)
	if err != nil {
		log.Printf("[PVE API WARN] Failed to get storage, fallback to mock: %v", err)
		return &StorageList{
			Storage:     GetMockStorage(),
			Degraded:    true,
			StaleReason: "Proxmox storage API unreachable; showing mock telemetry",
		}, nil
	}

	var raw struct {
		Data []struct {
			Storage string `json:"storage"`
			Type    string `json:"type"`
			Used    uint64 `json:"used"`
			Total   uint64 `json:"total"`
			Avail   uint64 `json:"avail"`
			Active  int    `json:"active"`
		} `json:"data"`
	}

	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("failed to unmarshal storage data: %w", err)
	}

	var storageList []StorageDTO
	for _, s := range raw.Data {
		percent := 0.0
		if s.Total > 0 {
			percent = (float64(s.Used) / float64(s.Total)) * 100.0
		}
		storageList = append(storageList, StorageDTO{
			Storage: s.Storage,
			Type:    s.Type,
			Used:    s.Used,
			Total:   s.Total,
			Free:    s.Avail,
			Percent: percent,
			Active:  s.Active == 1,
		})
	}

	return &StorageList{Storage: storageList}, nil
}

// ExecutePowerAction issues power state commands (start, stop, reboot, shutdown)
func (c *Client) ExecutePowerAction(ctx context.Context, guestType string, vmid int, action string) (*PowerActionResponse, error) {
	if c.cfg.DemoMode {
		return &PowerActionResponse{
			UPID:    fmt.Sprintf("UPID:%s:00000001:DEMO:%s:%d:root@pam:", c.cfg.PVENode, action, vmid),
			Message: fmt.Sprintf("[DEMO MODE] Command '%s' dispatched for guest %d", action, vmid),
		}, nil
	}

	// Endpoint: /api2/json/nodes/{node}/{lxc|qemu}/{vmid}/status/{action}
	endpoint := fmt.Sprintf("/api2/json/nodes/%s/%s/%d/status/%s", c.cfg.PVENode, guestType, vmid, action)
	body, err := c.post(ctx, endpoint, url.Values{})
	if err != nil {
		return nil, fmt.Errorf("power action failed: %w", err)
	}

	var raw struct {
		Data string `json:"data"` // Proxmox returns the UPID string in "data"
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("failed to parse upid response: %w", err)
	}

	return &PowerActionResponse{
		UPID:    raw.Data,
		Message: fmt.Sprintf("Action '%s' queued successfully with UPID %s", action, raw.Data),
	}, nil
}
