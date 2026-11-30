package proxmox

import (
	"math/rand"
)

// GetMockNodeStatus generates realistic telemetry for demo mode.
// Values are generic on purpose: this repository should not ship one user's
// homelab names, so anyone who clones it sees a neutral example.
func GetMockNodeStatus(nodeName string) *NodeStatusDTO {
	// Slight jitter so the UI feels live when polling.
	jitter := float64(rand.Intn(100)) / 10.0 // 0.0 to 10.0%
	cpuUsage := 12.5 + jitter

	const totalRam = 16 * 1024 * 1024 * 1024 // 16 GB
	// Integer arithmetic on purpose: a constant float expression cannot be
	// converted to uint64 unless it has no fractional part.
	usedRam := uint64(totalRam * 42 / 100) // ~42% used (~6.7 GB)

	const totalSwap = 8 * 1024 * 1024 * 1024 // 8 GB
	usedSwap := uint64(512 * 1024 * 1024)    // 512 MB

	return &NodeStatusDTO{
		NodeName:  nodeName,
		Status:    "online",
		Uptime:    184200, // ~2.1 days
		CPU:       cpuUsage,
		CPUCores:  8,
		CPUModel:  "Intel(R) Core(TM) i3-10100 CPU @ 3.60GHz",
		MemUsed:   usedRam,
		MemTotal:  totalRam,
		SwapUsed:  usedSwap,
		SwapTotal: totalSwap,
		LoadAvg:   []float64{0.45, 0.52, 0.48},
	}
}

// GetMockGuests returns a generic LXC + QEMU mix for demo mode.
func GetMockGuests() []GuestDTO {
	return []GuestDTO{
		{
			VMID:      100,
			Name:      "web-01",
			Type:      "lxc",
			Status:    "running",
			CPU:       4.8,
			MaxCPU:    4,
			MemUsed:   2147483648, // 2 GB
			MemTotal:  4294967296, // 4 GB
			DiskUsed:  15032385536,
			DiskTotal: 32212254720,
			Uptime:    184000,
		},
		{
			VMID:      101,
			Name:      "db-01",
			Type:      "lxc",
			Status:    "running",
			CPU:       2.1,
			MaxCPU:    2,
			MemUsed:   1073741824, // 1 GB
			MemTotal:  2147483648, // 2 GB
			DiskUsed:  8589934592,
			DiskTotal: 21474836480,
			Uptime:    184000,
		},
		{
			VMID:      102,
			Name:      "media-01",
			Type:      "lxc",
			Status:    "running",
			CPU:       8.4,
			MaxCPU:    4,
			MemUsed:   3221225472, // 3 GB
			MemTotal:  4294967296, // 4 GB
			DiskUsed:  42949672960,
			DiskTotal: 107374182400,
			Uptime:    92000,
		},
		{
			VMID:      200,
			Name:      "test-vm",
			Type:      "qemu",
			Status:    "stopped",
			CPU:       0.0,
			MaxCPU:    4,
			MemUsed:   0,
			MemTotal:  6442450944, // 6 GB
			DiskUsed:  0,
			DiskTotal: 53687091200,
			Uptime:    0,
		},
	}
}

// GetMockStorage returns the default Proxmox root and LVM-thin storage pools.
func GetMockStorage() []StorageDTO {
	return []StorageDTO{
		{
			Storage: "local",
			Type:    "dir",
			Used:    12884901888,  // ~12 GB
			Total:   107374182400, // 100 GB
			Free:    94489280512,
			Percent: 12.0,
			Active:  true,
		},
		{
			Storage: "local-lvm",
			Type:    "lvmthin",
			Used:    161061273600, // ~150 GB
			Total:   483183820800, // ~450 GB
			Free:    322122547200,
			Percent: 33.3,
			Active:  true,
		},
	}
}
