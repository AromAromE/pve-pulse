package proxmox

// Standard Proxmox JSON response envelope
type PVEEnvelope[T any] struct {
	Data T `json:"data"`
}

// NodeStatusDTO is the normalized telemetry payload for the host node
type NodeStatusDTO struct {
	NodeName  string    `json:"node_name"`
	Status    string    `json:"status"` // "online", "offline"
	Uptime    int64     `json:"uptime_seconds"`
	CPU       float64   `json:"cpu_usage_percent"`
	CPUCores  int       `json:"cpu_cores"`
	CPUModel  string    `json:"cpu_model"`
	MemUsed   uint64    `json:"memory_used_bytes"`
	MemTotal  uint64    `json:"memory_total_bytes"`
	SwapUsed  uint64    `json:"swap_used_bytes"`
	SwapTotal uint64    `json:"swap_total_bytes"`
	LoadAvg   []float64 `json:"load_average"`

	// Degraded is set when the value did not come from Proxmox. The request
	// still succeeds (a blip should not blank the dashboard), but the client
	// must be able to tell real telemetry from a fallback.
	Degraded    bool   `json:"degraded"`
	StaleReason string `json:"stale_reason,omitempty"`
}

// GuestList is the merged LXC + QEMU snapshot together with its provenance.
type GuestList struct {
	Guests      []GuestDTO `json:"guests"`
	Degraded    bool       `json:"degraded"`
	StaleReason string     `json:"stale_reason,omitempty"`
}

// StorageList is the storage snapshot together with its provenance.
type StorageList struct {
	Storage     []StorageDTO `json:"storage"`
	Degraded    bool         `json:"degraded"`
	StaleReason string       `json:"stale_reason,omitempty"`
}

// GuestDTO represents a unified LXC container or QEMU virtual machine
type GuestDTO struct {
	VMID      int     `json:"vmid"`
	Name      string  `json:"name"`
	Type      string  `json:"type"`   // "lxc" or "qemu"
	Status    string  `json:"status"` // "running", "stopped"
	CPU       float64 `json:"cpu_usage_percent"`
	MaxCPU    int     `json:"max_cpu"`
	MemUsed   uint64  `json:"memory_used_bytes"`
	MemTotal  uint64  `json:"memory_total_bytes"`
	DiskUsed  uint64  `json:"disk_used_bytes"`
	DiskTotal uint64  `json:"disk_total_bytes"`
	Uptime    int64   `json:"uptime_seconds"`
}

// StorageDTO represents a Proxmox storage pool
type StorageDTO struct {
	Storage string  `json:"storage"`
	Type    string  `json:"type"`
	Used    uint64  `json:"used_bytes"`
	Total   uint64  `json:"total_bytes"`
	Free    uint64  `json:"free_bytes"`
	Percent float64 `json:"used_percent"`
	Active  bool    `json:"active"`
}

// PowerActionRequest is the payload for guest power operations
type PowerActionRequest struct {
	Action string `json:"action" binding:"required"` // "start", "stop", "shutdown", "reboot"
}

// PowerActionResponse returns the Proxmox UPID (Unique Process ID)
type PowerActionResponse struct {
	UPID    string `json:"upid"`
	Message string `json:"message"`
}
