package model

// WorkloadRequest is the only input the placement scorer accepts.
// Natural-language intent must be reduced to these fields first.
type WorkloadRequest struct {
	Name                 string   `json:"name"`
	Tags                 []string `json:"tags,omitempty"`
	RequiredTags         []string `json:"requiredTags,omitempty"`
	ForbiddenTags        []string `json:"forbiddenTags,omitempty"`
	AntiAffinityServices []string `json:"antiAffinityServices,omitempty"`
	MinMemoryFreeMB      int64    `json:"minMemoryFreeMb,omitempty"`
	MinDiskFreeGB        float64  `json:"minDiskFreeGb,omitempty"`
	MaxLoadPerCore       float64  `json:"maxLoadPerCore,omitempty"` // 0 means unset
	MinCPUCores          int      `json:"minCpuCores,omitempty"`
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
	Summary  string          `json:"summary"`
	Snapshot FleetSnapshot   `json:"snapshot"`
	Drift    []DriftFinding  `json:"drift,omitempty"`
	Policies []PolicyFinding `json:"policyFindings,omitempty"`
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

// DoctorCheck is one structured diagnostic item with remediation hint.
type DoctorCheck struct {
	ID        string `json:"id"`
	ServerID  string `json:"serverId,omitempty"`
	Status    string `json:"status"`
	Message   string `json:"message"`
	Hint      string `json:"hint,omitempty"`
	LatencyMS int64  `json:"latencyMs,omitempty"`
}

// DoctorResult is the fleetloom doctor / fleet_doctor payload.
type DoctorResult struct {
	Summary string        `json:"summary"`
	Checks  []DoctorCheck `json:"checks"`
}
