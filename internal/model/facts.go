package model

import "time"

// ContainerFacts is normalized Docker container state from a single poll.
type ContainerFacts struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Image          string  `json:"image,omitempty"`
	State          string  `json:"state,omitempty"`
	Status         string  `json:"status,omitempty"`
	Ports          string  `json:"ports,omitempty"`
	ComposeProject string  `json:"composeProject,omitempty"`
	CPUPercent     float64 `json:"cpuPercent"`
	MemoryUsedMB   float64 `json:"memoryUsedMb"`
	MemoryLimitMB  float64 `json:"memoryLimitMb,omitempty"`
	MemoryPercent  float64 `json:"memoryPercent"`
}

// MountFacts is one real filesystem from df.
type MountFacts struct {
	Filesystem  string  `json:"filesystem,omitempty"`
	MountPoint  string  `json:"mountPoint"`
	TotalGB     float64 `json:"totalGb"`
	FreeGB      float64 `json:"freeGb"`
	UsedPercent float64 `json:"usedPercent"`
}

// GPUFacts is optional NVIDIA GPU capacity from nvidia-smi (fail-soft).
type GPUFacts struct {
	Name               string  `json:"name"`
	VRAMTotalMB        int64   `json:"vramTotalMb,omitempty"`
	VRAMFreeMB         int64   `json:"vramFreeMb,omitempty"`
	UtilizationPercent float64 `json:"utilizationPercent,omitempty"`
}

// ProxyFacts is a detected reverse-proxy endpoint on a host (fail-soft).
type ProxyFacts struct {
	Kind          string   `json:"kind"`   // caddy|traefik|nginx-proxy-manager|nginx|tailscale-serve
	Source        string   `json:"source"` // container|tailscale
	ContainerName string   `json:"containerName,omitempty"`
	Image         string   `json:"image,omitempty"`
	Networks      []string `json:"networks,omitempty"`
}

// ComposeStackDir is a Compose project working directory inferred from container labels.
type ComposeStackDir struct {
	Project string `json:"project"`
	Path    string `json:"path"`
}

// Drift finding kinds reported by analyze.DetectDrift.
const (
	DriftMissingExpected    = "missing_expected"
	DriftUnhealthyContainer = "unhealthy_container"
	DriftUnexpectedRunning  = "unexpected_running"
)

// DriftFinding is one deterministic expectedServices / container health mismatch.
type DriftFinding struct {
	ServerID string `json:"serverId"`
	HostName string `json:"hostName,omitempty"`
	Kind     string `json:"kind"`
	Target   string `json:"target"`
	Detail   string `json:"detail,omitempty"`
}

// HostFacts is normalized capacity and service state for one server.
type HostFacts struct {
	ServerID          string              `json:"serverId"`
	Name              string              `json:"name"`
	Hostname          string              `json:"hostname,omitempty"`
	Tags              []string            `json:"tags,omitempty"`
	ExpectedServices  []string            `json:"expectedServices,omitempty"`
	StorageMount      string              `json:"storageMount,omitempty"`
	Reachable         bool                `json:"reachable"`
	CPUCores          int                 `json:"cpuCores,omitempty"`
	Load1             float64             `json:"load1,omitempty"`
	Load5             float64             `json:"load5,omitempty"`
	Load15            float64             `json:"load15,omitempty"`
	UptimeSeconds     float64             `json:"uptimeSeconds,omitempty"`
	MemoryTotalMB     int64               `json:"memoryTotalMb,omitempty"`
	MemoryUsedMB      int64               `json:"memoryUsedMb,omitempty"`
	MemoryAvailMB     int64               `json:"memoryAvailMb,omitempty"`
	SwapTotalMB       int64               `json:"swapTotalMb,omitempty"`
	SwapUsedMB        int64               `json:"swapUsedMb,omitempty"`
	DiskTotalGB       float64             `json:"diskTotalGb,omitempty"`
	DiskFreeGB        float64             `json:"diskFreeGb,omitempty"`
	DiskUsedPercent   float64             `json:"diskUsedPercent,omitempty"`
	Mounts            []MountFacts        `json:"mounts,omitempty"`
	RebootRequired    bool                `json:"rebootRequired,omitempty"`
	FailedUnits       []string            `json:"failedUnits,omitempty"`
	ListeningPorts    []int               `json:"listeningPorts,omitempty"`
	GPUs              []GPUFacts          `json:"gpus,omitempty"`
	Containers        []ContainerFacts    `json:"containers,omitempty"`
	DockerNetworks    []string            `json:"dockerNetworks,omitempty"`
	ComposeStackDirs  []ComposeStackDir   `json:"composeStackDirs,omitempty"`
	Proxies           []ProxyFacts        `json:"proxies,omitempty"`
	ContainerNetworks map[string][]string `json:"containerNetworks,omitempty"`
	TailscaleServe    bool                `json:"tailscaleServe,omitempty"`
	CollectedAt       time.Time           `json:"collectedAt"`
	CollectionErrors  []string            `json:"collectionErrors,omitempty"`
}

// FleetSnapshot is one parallel poll across the inventory.
type FleetSnapshot struct {
	CollectedAt time.Time      `json:"collectedAt"`
	Hosts       []HostFacts    `json:"hosts"`
	Drift       []DriftFinding `json:"drift,omitempty"`
}

// LoadPerCore returns 1-minute load divided by CPU cores when cores are known.
func (h HostFacts) LoadPerCore() float64 {
	if h.CPUCores <= 0 {
		return h.Load1
	}
	return h.Load1 / float64(h.CPUCores)
}

// SwapUsedPercent returns swap utilization 0–100 when swap exists.
func (h HostFacts) SwapUsedPercent() float64 {
	if h.SwapTotalMB <= 0 {
		return 0
	}
	return 100 * float64(h.SwapUsedMB) / float64(h.SwapTotalMB)
}

// HighSwapPressure is true when swap is meaningfully in use.
func (h HostFacts) HighSwapPressure() bool {
	if h.SwapTotalMB <= 0 {
		return false
	}
	if h.SwapUsedMB >= 512 {
		return true
	}
	return h.SwapUsedPercent() >= 25
}
