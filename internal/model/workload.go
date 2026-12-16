package model

// Workload runtime kinds for placement. Empty Runtime on WorkloadRequest means docker.
const (
	RuntimeDocker  = "docker"
	RuntimeSystemd = "systemd"
)

// WorkloadRequest is the only input the placement scorer accepts.
// Natural-language intent must be reduced to these fields first.
type WorkloadRequest struct {
	Name                 string   `json:"name"`
	Runtime              string   `json:"runtime,omitempty"` // docker (default) | systemd
	Tags                 []string `json:"tags,omitempty"`
	RequiredTags         []string `json:"requiredTags,omitempty"`
	ForbiddenTags        []string `json:"forbiddenTags,omitempty"`
	AntiAffinityServices []string `json:"antiAffinityServices,omitempty"`
	MinMemoryFreeMB      int64    `json:"minMemoryFreeMb,omitempty"`
	MinDiskFreeGB        float64  `json:"minDiskFreeGb,omitempty"`
	MaxLoadPerCore       float64  `json:"maxLoadPerCore,omitempty"` // 0 means unset
	MinCPUCores          int      `json:"minCpuCores,omitempty"`
	ExpectedCpuCores     float64  `json:"expectedCpuCores,omitempty"` // steady-state cores to keep busy; 0 means unknown
	RequiredPorts        []int    `json:"requiredPorts,omitempty"`
	NeedsGPU             bool     `json:"needsGpu,omitempty"`
	MinVRAMMB            int64    `json:"minVramMb,omitempty"`
	Stateful             bool     `json:"stateful,omitempty"`
	Notes                string   `json:"notes,omitempty"`
	Preset               string   `json:"preset,omitempty"`
}

// ScoreFactor is one auditable contribution to a placement score.
type ScoreFactor struct {
	Category string  `json:"category"`
	Delta    float64 `json:"delta"`
	Reason   string  `json:"reason"`
}

// PlacementCandidate is one scored host for a workload.
type PlacementCandidate struct {
	ServerID       string        `json:"serverId"`
	Name           string        `json:"name"`
	Score          float64       `json:"score"`
	Eligible       bool          `json:"eligible"`
	RejectReasons  []string      `json:"rejectReasons,omitempty"`
	Pros           []string      `json:"pros,omitempty"`
	Cons           []string      `json:"cons,omitempty"`
	ScoreBreakdown []ScoreFactor `json:"scoreBreakdown,omitempty"`
}

// PlacementDecision ranks hosts for a workload and explains the choice.
type PlacementDecision struct {
	Request             WorkloadRequest      `json:"request"`
	RecommendedServerID string               `json:"recommendedServerId,omitempty"`
	Summary             string               `json:"summary"`
	Candidates          []PlacementCandidate `json:"candidates"`
	NeedsNewServer      bool                 `json:"needsNewServer"`
	TeachNotes          []TeachNote          `json:"teachNotes,omitempty"`
}

// BatchPlacementResult is the sequential what-if placement plan output.
type BatchPlacementResult struct {
	Summary        string              `json:"summary"`
	Steps          []PlacementDecision `json:"steps"`
	NeedsNewServer bool                `json:"needsNewServer"`
}

// Policy finding kinds from analyze.AuditPolicies.
const (
	PolicyHostTagConflict = "host_tag_conflict"
	PolicyAntiAffinity    = "anti_affinity_violation"
)

// PolicyFinding is one deterministic fleet policy audit issue.
type PolicyFinding struct {
	ServerID string `json:"serverId"`
	HostName string `json:"hostName,omitempty"`
	PolicyID string `json:"policyId,omitempty"`
	Kind     string `json:"kind"`
	Detail   string `json:"detail"`
}

// FleetStatus is the structured + human status output.
type FleetStatus struct {
	Summary    string          `json:"summary"`
	Snapshot   FleetSnapshot   `json:"snapshot"`
	Drift      []DriftFinding  `json:"drift,omitempty"`
	Policies   []PolicyFinding `json:"policyFindings,omitempty"`
	TeachNotes []TeachNote     `json:"teachNotes,omitempty"`
}

// ServerListing is inventory metadata optionally enriched with live facts.
type ServerListing struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	SSHHost          string   `json:"sshHost"`
	Tags             []string `json:"tags,omitempty"`
	ExpectedServices []string `json:"expectedServices,omitempty"`
	Enabled          bool     `json:"enabled"`
	Notes            string   `json:"notes,omitempty"`
	Reachable        *bool    `json:"reachable,omitempty"`
	MemoryAvailMB    *int64   `json:"memoryAvailMb,omitempty"`
	DiskFreeGB       *float64 `json:"diskFreeGb,omitempty"`
}

// ListServersResult is the list-servers command/MCP payload.
type ListServersResult struct {
	Summary string          `json:"summary"`
	Servers []ServerListing `json:"servers"`
}

// Doctor check statuses.
const (
	DoctorPass = "pass"
	DoctorWarn = "warn"
	DoctorFail = "fail"
)

// Doctor check levels (setup recommendations). Empty Level means required.
const (
	DoctorLevelRequired    = "required"
	DoctorLevelRecommended = "recommended"
	DoctorLevelOptional    = "optional"
)

// DoctorCheck is one structured diagnostic item with remediation hint.
type DoctorCheck struct {
	ID        string `json:"id"`
	ServerID  string `json:"serverId,omitempty"`
	Status    string `json:"status"`
	Level     string `json:"level,omitempty"`
	Message   string `json:"message"`
	Hint      string `json:"hint,omitempty"`
	LatencyMS int64  `json:"latencyMs,omitempty"`
}

// EffectiveLevel returns Level, defaulting empty to required.
func (c DoctorCheck) EffectiveLevel() string {
	switch c.Level {
	case DoctorLevelRecommended, DoctorLevelOptional:
		return c.Level
	default:
		return DoctorLevelRequired
	}
}

// DoctorResult is the fleetloom doctor / fleet_doctor payload.
type DoctorResult struct {
	Summary string        `json:"summary"`
	Checks  []DoctorCheck `json:"checks"`
}

// HostHeadroom is usable capacity above configured constraints.
type HostHeadroom struct {
	MinMemoryFreeMB    int64   `json:"minMemoryFreeMb,omitempty"`
	MinDiskFreeGB      float64 `json:"minDiskFreeGb,omitempty"`
	MemoryAboveMinMB   int64   `json:"memoryAboveMinMb"`
	DiskAboveMinGB     float64 `json:"diskAboveMinGb"`
	MaxCpuLoadPerCore  float64 `json:"maxCpuLoadPerCore,omitempty"`
	LoadPerCore        float64 `json:"loadPerCore,omitempty"`
	Load5PerCore       float64 `json:"load5PerCore,omitempty"`
	MaxDiskUsedPercent float64 `json:"maxDiskUsedPercent,omitempty"`
}

// ComposeGroup is containers grouped by Compose project label.
type ComposeGroup struct {
	Project    string           `json:"project"`
	Containers []ContainerFacts `json:"containers"`
}

// HostDetail is the deep-dive payload for fleetloom host / explain_host.
type HostDetail struct {
	Summary       string             `json:"summary"`
	ServerID      string             `json:"serverId"`
	Name          string             `json:"name"`
	SSHHost       string             `json:"sshHost"`
	Tags          []string           `json:"tags,omitempty"`
	Enabled       bool               `json:"enabled"`
	Notes         string             `json:"notes,omitempty"`
	Constraints   map[string]float64 `json:"constraints,omitempty"`
	Facts         HostFacts          `json:"facts"`
	Headroom      HostHeadroom       `json:"headroom"`
	Drift         []DriftFinding     `json:"drift,omitempty"`
	ComposeGroups []ComposeGroup     `json:"composeGroups,omitempty"`
	TeachNotes    []TeachNote        `json:"teachNotes,omitempty"`
}

// FindMatch is one service/location hit for fleetloom find.
type FindMatch struct {
	ServerID  string          `json:"serverId"`
	HostName  string          `json:"hostName"`
	MatchType string          `json:"matchType"` // container_name|image|compose_project|expected_service|port
	Match     string          `json:"match"`
	Container *ContainerFacts `json:"container,omitempty"`
}

// FindResult is the fleetloom find / find_service payload.
type FindResult struct {
	Summary string      `json:"summary"`
	Query   string      `json:"query"`
	Matches []FindMatch `json:"matches"`
}

// CompareHost is one column in a host comparison.
type CompareHost struct {
	ServerID       string       `json:"serverId"`
	Name           string       `json:"name"`
	Tags           []string     `json:"tags,omitempty"`
	Reachable      bool         `json:"reachable"`
	CPUCores       int          `json:"cpuCores,omitempty"`
	Load1          float64      `json:"load1,omitempty"`
	CPUPSI         *PSIFacts    `json:"cpuPsi,omitempty"`
	MemoryAvailMB  int64        `json:"memoryAvailMb,omitempty"`
	DiskFreeGB     float64      `json:"diskFreeGb,omitempty"`
	ContainerCount int          `json:"containerCount"`
	Headroom       HostHeadroom `json:"headroom"`
	ActiveStacks   []string     `json:"activeStacks,omitempty"`
}

// CompareResult is the fleetloom compare / compare_hosts payload.
type CompareResult struct {
	Summary string        `json:"summary"`
	Hosts   []CompareHost `json:"hosts"`
}

// InventoryView is a sanitized inventory snapshot for MCP resources (no secret paths).
type InventoryView struct {
	Summary string              `json:"summary"`
	Version int                 `json:"version"`
	Servers []InventoryViewHost `json:"servers"`
}

// InventoryViewHost is one sanitized inventory entry.
type InventoryViewHost struct {
	ID               string                  `json:"id"`
	Name             string                  `json:"name"`
	SSHHost          string                  `json:"sshHost"`
	SSHUser          string                  `json:"sshUser,omitempty"`
	SSHPort          *int                    `json:"sshPort,omitempty"`
	Tags             []string                `json:"tags,omitempty"`
	ExpectedServices []string                `json:"expectedServices,omitempty"`
	StorageMount     string                  `json:"storageMount,omitempty"`
	DeployProfile    *InventoryDeployProfile `json:"deployProfile,omitempty"`
	Enabled          bool                    `json:"enabled"`
	Notes            string                  `json:"notes,omitempty"`
}

// InventoryDeployProfile is the sanitized deployProfile for MCP inventory views.
type InventoryDeployProfile struct {
	StacksDir    string `json:"stacksDir,omitempty"`
	Proxy        string `json:"proxy,omitempty"`
	ProxyNetwork string `json:"proxyNetwork,omitempty"`
	DomainSuffix string `json:"domainSuffix,omitempty"`
	Notes        string `json:"notes,omitempty"`
}

// HostHeadroomRow is one host line in a fleet headroom report.
type HostHeadroomRow struct {
	ServerID        string       `json:"serverId"`
	Name            string       `json:"name"`
	Tags            []string     `json:"tags,omitempty"`
	Reachable       bool         `json:"reachable"`
	MemoryAvailMB   int64        `json:"memoryAvailMb,omitempty"`
	DiskFreeGB      float64      `json:"diskFreeGb,omitempty"`
	CPUCores        int          `json:"cpuCores,omitempty"`
	Headroom        HostHeadroom `json:"headroom"`
	UnderPressure   bool         `json:"underPressure,omitempty"`
	PressureReasons []string     `json:"pressureReasons,omitempty"`
}

// TagProfileHeadroom aggregates usable headroom for hosts sharing a tag.
type TagProfileHeadroom struct {
	Tag                   string  `json:"tag"`
	HostCount             int     `json:"hostCount"`
	TotalMemoryAboveMinMB int64   `json:"totalMemoryAboveMinMb"`
	TotalDiskAboveMinGB   float64 `json:"totalDiskAboveMinGb"`
	MinMemoryAboveMinMB   int64   `json:"minMemoryAboveMinMb"`
	MinDiskAboveMinGB     float64 `json:"minDiskAboveMinGb"`
	Saturated             bool    `json:"saturated"`
}

// NextServerAdvice is concrete sizing guidance when the fleet is tight.
type NextServerAdvice struct {
	Needed            bool     `json:"needed"`
	SaturatedProfiles []string `json:"saturatedProfiles,omitempty"`
	SuggestedTags     []string `json:"suggestedTags,omitempty"`
	MinMemoryMB       int64    `json:"minMemoryMb,omitempty"`
	MinDiskGB         float64  `json:"minDiskGb,omitempty"`
	MinCPUCores       int      `json:"minCpuCores,omitempty"`
	Reason            string   `json:"reason,omitempty"`
}

// HeadroomReport is the fleetloom headroom / fleet_headroom payload.
type HeadroomReport struct {
	Summary    string               `json:"summary"`
	Hosts      []HostHeadroomRow    `json:"hosts"`
	Profiles   []TagProfileHeadroom `json:"profiles,omitempty"`
	NextServer *NextServerAdvice    `json:"nextServer,omitempty"`
}

// RebalanceSuggestion is one advisory container move.
type RebalanceSuggestion struct {
	ContainerName  string  `json:"containerName"`
	ContainerID    string  `json:"containerId,omitempty"`
	FromServerID   string  `json:"fromServerId"`
	FromHostName   string  `json:"fromHostName"`
	ToServerID     string  `json:"toServerId"`
	ToHostName     string  `json:"toHostName"`
	Stateful       bool    `json:"stateful,omitempty"`
	PressureRelief float64 `json:"pressureRelief"`
	Reason         string  `json:"reason"`
}

// RebalanceResult is the fleetloom rebalance / suggest_rebalance payload.
type RebalanceResult struct {
	Summary              string               `json:"summary"`
	StressedHosts        []string             `json:"stressedHosts,omitempty"`
	Suggestion           *RebalanceSuggestion `json:"suggestion,omitempty"`
	CandidatesConsidered int                  `json:"candidatesConsidered"`
}

// Maintenance action kinds and priorities (read-only advisory).
const (
	MaintenanceActionReboot          = "reboot"
	MaintenanceActionRestartServices = "restart-services"
	MaintenanceActionFixUnits        = "fix-units"
	MaintenanceActionRestartUnit     = "restart-unit"

	MaintenancePriorityRecommended = "recommended"
	MaintenancePriorityOptional    = "optional"
)

// MaintenanceAction is one advisory maintenance step for a host.
// For restart-unit, Unit and Command are set to a copy-pasteable systemctl line;
// Fleetloom never runs the restart over SSH.
type MaintenanceAction struct {
	Kind     string `json:"kind"`
	Priority string `json:"priority"`
	Reason   string `json:"reason"`
	Unit     string `json:"unit,omitempty"`
	Command  string `json:"command,omitempty"`
}

// HostMaintenanceRow is per-host maintenance state for fleetloom maintenance.
type HostMaintenanceRow struct {
	ServerID                 string              `json:"serverId"`
	Name                     string              `json:"name"`
	Reachable                bool                `json:"reachable"`
	RebootRequired           bool                `json:"rebootRequired,omitempty"`
	RebootPackages           []string            `json:"rebootPackages,omitempty"`
	KernelRunning            string              `json:"kernelRunning,omitempty"`
	KernelInstalledLatest    string              `json:"kernelInstalledLatest,omitempty"`
	KernelUpdatePending      bool                `json:"kernelUpdatePending,omitempty"`
	FailedUnits              []string            `json:"failedUnits,omitempty"`
	ServiceRestartsSuggested []string            `json:"serviceRestartsSuggested,omitempty"`
	UptimeSeconds            float64             `json:"uptimeSeconds,omitempty"`
	Actions                  []MaintenanceAction `json:"actions,omitempty"`
}

// MaintenanceReport is the fleetloom maintenance / fleet_maintenance payload.
type MaintenanceReport struct {
	Summary string               `json:"summary"`
	Hosts   []HostMaintenanceRow `json:"hosts"`
}

// ResolvedDeployTopology is host-grounded deploy conventions after profile overlay.
type ResolvedDeployTopology struct {
	Proxy            string            `json:"proxy,omitempty"`
	ProxySource      string            `json:"proxySource,omitempty"` // detected|deployProfile
	ProxyNetwork     string            `json:"proxyNetwork,omitempty"`
	StacksDir        string            `json:"stacksDir,omitempty"`
	DomainSuffix     string            `json:"domainSuffix,omitempty"`
	StorageMount     string            `json:"storageMount,omitempty"`
	DockerNetworks   []string          `json:"dockerNetworks,omitempty"`
	ComposeStackDirs []ComposeStackDir `json:"composeStackDirs,omitempty"`
	DetectedProxies  []ProxyFacts      `json:"detectedProxies,omitempty"`
	ProfileNotes     string            `json:"profileNotes,omitempty"`
}

// NetworkingAdvice is exposure guidance for a deployment brief.
type NetworkingAdvice struct {
	Strategy       string `json:"strategy"` // proxy_network|bind_free_port|tailscale_serve|host_ports
	AttachNetwork  string `json:"attachNetwork,omitempty"`
	AvoidHostPorts []int  `json:"avoidHostPorts,omitempty"`
	SuggestedPorts []int  `json:"suggestedPorts,omitempty"`
	DomainHint     string `json:"domainHint,omitempty"`
	Detail         string `json:"detail"`
}

// SuggestedExpectedUnit is a copy-pasteable inventory expectedUnits snippet item.
type SuggestedExpectedUnit struct {
	Unit string `json:"unit"`
}

// DeploymentBrief is the fleetloom advise-deploy / advise_deploy payload.
type DeploymentBrief struct {
	Summary                string                  `json:"summary"`
	ServerID               string                  `json:"serverId"`
	HostName               string                  `json:"hostName"`
	Workload               WorkloadRequest         `json:"workload"`
	RecommendedServerID    string                  `json:"recommendedServerId,omitempty"`
	PlacementSummary       string                  `json:"placementSummary,omitempty"`
	Topology               ResolvedDeployTopology  `json:"topology"`
	Networking             NetworkingAdvice        `json:"networking"`
	StackPath              string                  `json:"stackPath,omitempty"`
	StorageTarget          string                  `json:"storageTarget,omitempty"`
	SuggestedMemoryLimitMB int64                   `json:"suggestedMemoryLimitMb,omitempty"`
	SuggestedUnit          string                  `json:"suggestedUnit,omitempty"`          // systemd runtime: unit file name
	SuggestedExpectedUnits []SuggestedExpectedUnit `json:"suggestedExpectedUnits,omitempty"` // systemd: merge into inventory after install
	Headroom               HostHeadroom            `json:"headroom"`
	Checklist              []string                `json:"checklist"`
	Notes                  []string                `json:"notes,omitempty"`
	TeachNotes             []TeachNote             `json:"teachNotes,omitempty"`
}
