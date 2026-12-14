package diagnose

import "time"

// Log line sources from the diagnose pull script.
const (
	SourceJournal = "journal"
	SourceKernel  = "kernel"
	SourceDocker  = "docker"
	SourceSSHD    = "sshd"
)

// Finding severities for diagnose reports.
const (
	SeverityCritical = "critical"
	SeverityWarn     = "warn"
	SeverityInfo     = "info"
)

// MaxSamplesPerFinding caps redacted sample lines stored on a finding.
const MaxSamplesPerFinding = 3

// RestartCountThreshold is the docker RestartCount that alone triggers restart-loop.
const RestartCountThreshold = 5

// StartLineThreshold is how many docker "start/ready" lines per container
// count as a restart-loop signal when RestartCount is unknown or low.
const StartLineThreshold = 5

// LogLine is one parsed log entry. Text is raw; samples are redacted later.
type LogLine struct {
	Source     string
	Time       time.Time // zero if unknown
	TimeApprox bool      // true for dmesg -T and similar
	Text       string
	Unit       string // systemd unit when known
	Container  string // docker container when known
}

// AuthBucket is one hour bucket of sshd auth failures (counts only).
type AuthBucket struct {
	Hour  string // e.g. 2026-12-05T14 from journalctl short-iso prefix
	Count int
}

// Finding is one signature match aggregated across the diagnose window.
type Finding struct {
	ID         string     `json:"id"`
	Severity   string     `json:"severity"`
	Title      string     `json:"title"`
	Count      int        `json:"count"`
	FirstSeen  *time.Time `json:"firstSeen,omitempty"`
	LastSeen   *time.Time `json:"lastSeen,omitempty"`
	TimeApprox bool       `json:"timeApprox,omitempty"`
	Sources    []string   `json:"sources,omitempty"`
	Samples    []string   `json:"samples,omitempty"` // redacted
	Hint       string     `json:"hint,omitempty"`
	Unit       string     `json:"unit,omitempty"`
}

// NameCount is a unit or container with an unmatched warning count.
type NameCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// OtherWarnings summarizes lines that matched no signature.
type OtherWarnings struct {
	Count int         `json:"count"`
	Top   []NameCount `json:"top,omitempty"` // up to 5
}

// InventoryLogRule is an inventory-declared prefix/hint match (generic finding id).
type InventoryLogRule struct {
	Unit       string
	Prefixes   []string
	ErrorHints []string
}

// SilentUnitProbe asks Match to emit unit-active-silent when an active unit
// has no liveness/diagnose prefix hits in the diagnose window.
type SilentUnitProbe struct {
	Unit     string
	Prefixes []string
}

// MatchInput is everything the signature engine needs from the parser/runner.
type MatchInput struct {
	Lines          []LogLine
	AuthBuckets    []AuthBucket
	RestartCounts  map[string]int // container name → docker RestartCount
	InventoryRules []InventoryLogRule
	SilentUnits    []SilentUnitProbe
}

// MatchResult is the deterministic classify output before summarization.
type MatchResult struct {
	Findings      []Finding
	OtherWarnings OtherWarnings
}
