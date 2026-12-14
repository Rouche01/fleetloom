package model

import (
	"fmt"
	"math"
	"strings"
	"time"
)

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
	DriftMissingExpected     = "missing_expected"
	DriftUnhealthyContainer  = "unhealthy_container"
	DriftUnexpectedRunning   = "unexpected_running"
	DriftMissingExpectedUnit = "missing_expected_unit"
	DriftUnitNotActive       = "unit_not_active"
	DriftUnitLivenessStale   = "unit_liveness_stale"
	DriftUnitLivenessListen  = "unit_liveness_listen"
)

// DriftFinding is one deterministic expectedServices / expectedUnits mismatch.
type DriftFinding struct {
	ServerID string `json:"serverId"`
	HostName string `json:"hostName,omitempty"`
	Kind     string `json:"kind"`
	Target   string `json:"target"`
	Detail   string `json:"detail,omitempty"`
}

// UnitStatusFacts is observed state for one inventory-declared systemd unit.
type UnitStatusFacts struct {
	Unit                 string `json:"unit"`
	ID                   string `json:"id,omitempty"`
	LoadState            string `json:"loadState,omitempty"`
	ActiveState          string `json:"activeState,omitempty"`
	SubState             string `json:"subState,omitempty"`
	MainPID              int    `json:"mainPid,omitempty"`
	NRestarts            int    `json:"nRestarts,omitempty"`
	ActiveEnterTimestamp string `json:"activeEnterTimestamp,omitempty"`
}

// UnitListenIntent is a declared listen probe copied onto HostFacts for drift.
type UnitListenIntent struct {
	Host string `json:"host,omitempty"`
	Port int    `json:"port"`
}

// UnitLivenessIntent is declared liveness copied from inventory onto HostFacts.
type UnitLivenessIntent struct {
	JournalUnit     string            `json:"journalUnit,omitempty"`
	MustMatchWithin string            `json:"mustMatchWithin,omitempty"`
	Prefixes        []string          `json:"prefixes,omitempty"`
	Patterns        []string          `json:"patterns,omitempty"`
	Profile         string            `json:"profile,omitempty"`
	Listen          *UnitListenIntent `json:"listen,omitempty"`
}

// ExpectedUnitIntent is declared unit + optional liveness for drift/liveness checks.
type ExpectedUnitIntent struct {
	Unit     string              `json:"unit"`
	Liveness *UnitLivenessIntent `json:"liveness,omitempty"`
}

// UnitJournalSnippet is a capped journalctl -u slice for one declared unit.
type UnitJournalSnippet struct {
	Unit  string   `json:"unit"`
	Lines []string `json:"lines,omitempty"`
}

// TelemetryProvenance records optional external metric enrichment on HostFacts.
// Provider is a plain string (e.g. "beszel") so new providers need no model change.
// Secrets never appear here — only non-secret ids and window metadata.
type TelemetryProvenance struct {
	Provider string `json:"provider"`
	SystemID string `json:"systemId,omitempty"`
	Window   string `json:"window,omitempty"`
	Samples  int    `json:"samples,omitempty"`
}

// HostFacts is normalized capacity and service state for one server.
type HostFacts struct {
	ServerID                 string               `json:"serverId"`
	Name                     string               `json:"name"`
	Hostname                 string               `json:"hostname,omitempty"`
	Tags                     []string             `json:"tags,omitempty"`
	ExpectedServices         []string             `json:"expectedServices,omitempty"`
	ExpectedUnits            []string             `json:"expectedUnits,omitempty"`       // declared systemd unit names (intent)
	ExpectedUnitIntents      []ExpectedUnitIntent `json:"expectedUnitIntents,omitempty"` // unit + liveness for drift
	UnitStatuses             []UnitStatusFacts    `json:"unitStatuses,omitempty"`        // observed systemctl show
	UnitJournalSnippets      []UnitJournalSnippet `json:"unitJournalSnippets,omitempty"` // capped journals for liveness
	StorageMount             string               `json:"storageMount,omitempty"`
	Reachable                bool                 `json:"reachable"`
	CPUCores                 int                  `json:"cpuCores,omitempty"`
	Load1                    float64              `json:"load1,omitempty"`
	Load5                    float64              `json:"load5,omitempty"`
	Load15                   float64              `json:"load15,omitempty"`
	UptimeSeconds            float64              `json:"uptimeSeconds,omitempty"`
	MemoryTotalMB            int64                `json:"memoryTotalMb,omitempty"`
	MemoryUsedMB             int64                `json:"memoryUsedMb,omitempty"`
	MemoryAvailMB            int64                `json:"memoryAvailMb,omitempty"`
	SwapTotalMB              int64                `json:"swapTotalMb,omitempty"`
	SwapUsedMB               int64                `json:"swapUsedMb,omitempty"`
	MemoryPSI                *PSIFacts            `json:"memoryPsi,omitempty"`
	CPUPSI                   *PSIFacts            `json:"cpuPsi,omitempty"`
	DiskTotalGB              float64              `json:"diskTotalGb,omitempty"`
	DiskFreeGB               float64              `json:"diskFreeGb,omitempty"`
	DiskUsedPercent          float64              `json:"diskUsedPercent,omitempty"`
	Mounts                   []MountFacts         `json:"mounts,omitempty"`
	RebootRequired           bool                 `json:"rebootRequired,omitempty"`
	RebootPackages           []string             `json:"rebootPackages,omitempty"`
	KernelRunning            string               `json:"kernelRunning,omitempty"`
	KernelInstalledLatest    string               `json:"kernelInstalledLatest,omitempty"`
	KernelUpdatePending      bool                 `json:"kernelUpdatePending,omitempty"`
	FailedUnits              []string             `json:"failedUnits,omitempty"`
	ServiceRestartsSuggested []string             `json:"serviceRestartsSuggested,omitempty"`
	ListeningPorts           []int                `json:"listeningPorts,omitempty"`
	GPUs                     []GPUFacts           `json:"gpus,omitempty"`
	Containers               []ContainerFacts     `json:"containers,omitempty"`
	DockerPSFormat           string               `json:"dockerPsFormat,omitempty"` // rich|simple|minimal|none from collect ladder
	DockerNetworks           []string             `json:"dockerNetworks,omitempty"`
	ComposeStackDirs         []ComposeStackDir    `json:"composeStackDirs,omitempty"`
	Proxies                  []ProxyFacts         `json:"proxies,omitempty"`
	ContainerNetworks        map[string][]string  `json:"containerNetworks,omitempty"`
	TailscaleServe           bool                 `json:"tailscaleServe,omitempty"`
	CollectedAt              time.Time            `json:"collectedAt"`
	CollectionIssues         []CollectionIssue    `json:"collectionIssues,omitempty"`
	CollectionErrors         []string             `json:"collectionErrors,omitempty"` // derived from CollectionIssues for compatibility
	Telemetry                *TelemetryProvenance `json:"telemetry,omitempty"`
}

// PSIFacts holds Linux /proc/pressure/* averages when the kernel exposes PSI.
type PSIFacts struct {
	SomeAvg10  float64 `json:"someAvg10,omitempty"`
	SomeAvg60  float64 `json:"someAvg60,omitempty"`
	SomeAvg300 float64 `json:"someAvg300,omitempty"`
	FullAvg10  float64 `json:"fullAvg10,omitempty"`
	FullAvg60  float64 `json:"fullAvg60,omitempty"`
	FullAvg300 float64 `json:"fullAvg300,omitempty"`
}

// PSIMemoryFacts is an alias kept for compatibility with existing callers.
type PSIMemoryFacts = PSIFacts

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

// SwapOccupied is true when swap holds a meaningful number of pages.
// This is informational: stale cold pages after reclaim are common and
// do not by themselves mean active memory pressure.
func (h HostFacts) SwapOccupied() bool {
	if h.SwapTotalMB <= 0 {
		return false
	}
	if h.SwapUsedMB >= 512 {
		return true
	}
	return h.SwapUsedPercent() >= 25
}

// AbsoluteMemoryPressureFloorMB is the hard MemAvailable floor used when
// inventory constraints are absent or already satisfied.
const AbsoluteMemoryPressureFloorMB int64 = 1024

// AbsoluteDiskPressureFloorGB is used with high disk-used% so large volumes
// with plenty of free space are not marked under pressure on percent alone.
const AbsoluteDiskPressureFloorGB float64 = 10

// PSI averages are percent of time tasks stalled. Hard pressure uses the
// recent avg10 window only so a recovered spike (avg60 still warm) does not
// keep the host flagged. Tiny full values are ignored as noise.
const (
	psiSomeElevated = 5.0
	psiFullElevated = 1.0

	// CPU PSI thresholds (% of time at least one task waited for CPU).
	// System-wide CPU full is undefined or zero on most kernels, so only some is checked.
	cpuPSISomeElevated  = 10.0
	cpuPSISomeSustained = 25.0
)

// MemoryPSIElevated is true when /proc/pressure/memory shows recent stalls.
func (h HostFacts) MemoryPSIElevated() bool {
	psi := h.MemoryPSI
	if psi == nil {
		return false
	}
	if psi.SomeAvg10 >= psiSomeElevated {
		return true
	}
	return psi.FullAvg10 >= psiFullElevated
}

// CPUPSIElevated is true when /proc/pressure/cpu shows recent CPU contention.
func (h HostFacts) CPUPSIElevated() bool {
	if h.CPUPSI == nil {
		return false
	}
	return h.CPUPSI.SomeAvg10 >= cpuPSISomeElevated
}

// CPUPSISustained is true when /proc/pressure/cpu shows sustained CPU contention
// over the 60-second window (mirroring load5 preference over load1).
func (h HostFacts) CPUPSISustained() bool {
	if h.CPUPSI == nil {
		return false
	}
	return h.CPUPSI.SomeAvg60 >= cpuPSISomeSustained
}

// Load5PerCore returns 5-minute load divided by CPU cores when cores are known.
func (h HostFacts) Load5PerCore() float64 {
	if h.CPUCores <= 0 {
		return h.Load5
	}
	return h.Load5 / float64(h.CPUCores)
}

// SustainedLoadPerCore prefers 5-minute load per core so a brief Load1 spike
// is not treated as pressure. Falls back to Load1 when Load5 is missing.
func (h HostFacts) SustainedLoadPerCore() float64 {
	if h.Load5 > 0 {
		return h.Load5PerCore()
	}
	return h.LoadPerCore()
}

// SustainedLoadWindow names the window SustainedLoadPerCore used: "load5" or "load1".
func (h HostFacts) SustainedLoadWindow() string {
	if h.Load5 > 0 {
		return "load5"
	}
	return "load1"
}

// TelemetryLoadNote is a short provenance phrase when Hub enrichment applied
// load (e.g. "load5 from beszel 15m avg"). Empty when no telemetry provenance.
func (h HostFacts) TelemetryLoadNote() string {
	if h.Telemetry == nil {
		return ""
	}
	provider := strings.TrimSpace(h.Telemetry.Provider)
	if provider == "" {
		return ""
	}
	window := strings.TrimSpace(h.Telemetry.Window)
	if window == "" {
		window = "15m"
	}
	return fmt.Sprintf("%s from %s %s avg", h.SustainedLoadWindow(), provider, window)
}

// PlacementLoadPerCore is the larger of 1- and 5-minute load per core, so
// placement ranking is not fooled by a quiet minute or a brief spike.
func (h HostFacts) PlacementLoadPerCore() float64 {
	return math.Max(h.LoadPerCore(), h.Load5PerCore())
}

// HighDiskUtilization is true when used% is high and free space is also scarce.
// Percent alone is not enough (large disks often sit above 85% with ample GiB free).
func (h HostFacts) HighDiskUtilization(minDiskFreeGB float64) bool {
	if h.DiskUsedPercent < 85 {
		return false
	}
	floor := AbsoluteDiskPressureFloorGB
	if minDiskFreeGB > floor {
		floor = minDiskFreeGB
	}
	return h.DiskFreeGB < floor
}

// LowMemoryAvailable is true when MemAvailable is known and below the absolute floor.
func (h HostFacts) LowMemoryAvailable() bool {
	return h.MemoryAvailMB > 0 && h.MemoryAvailMB < AbsoluteMemoryPressureFloorMB
}

// MemoryPressureActive is true for reclaim/refault-style pressure (low available
// memory and/or elevated memory PSI). Swap occupancy alone is not enough.
func (h HostFacts) MemoryPressureActive() bool {
	return h.LowMemoryAvailable() || h.MemoryPSIElevated()
}

// HighSwapPressure is deprecated: historically true for swap occupancy alone.
// Prefer SwapOccupied (informational) or MemoryPressureActive (real pressure).
// Kept as an alias of MemoryPressureActive so older call sites stop false-positiving.
func (h HostFacts) HighSwapPressure() bool {
	return h.MemoryPressureActive()
}
