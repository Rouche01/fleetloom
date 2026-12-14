package model

import "time"

// DiagnoseFinding is one signature match in a diagnose report.
type DiagnoseFinding struct {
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
	Unit       string     `json:"unit,omitempty"` // when tied to a systemd unit
}

// DiagnoseNameCount is a unit or container with an unmatched warning count.
type DiagnoseNameCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// DiagnoseOtherWarnings summarizes lines that matched no signature.
type DiagnoseOtherWarnings struct {
	Count int                 `json:"count"`
	Top   []DiagnoseNameCount `json:"top,omitempty"`
}

// DiagnoseContext is snapshot capacity/state shown alongside log findings.
type DiagnoseContext struct {
	Reachable            bool      `json:"reachable"`
	MemoryAvailMB        int64     `json:"memoryAvailMb,omitempty"`
	DiskFreeGB           float64   `json:"diskFreeGb,omitempty"`
	Load1PerCore         float64   `json:"load1PerCore,omitempty"`
	Load5PerCore         float64   `json:"load5PerCore,omitempty"`
	SustainedLoadPerCore float64   `json:"sustainedLoadPerCore,omitempty"`
	SustainedLoadWindow  string    `json:"sustainedLoadWindow,omitempty"`
	FailedUnits          []string  `json:"failedUnits,omitempty"`
	SnapshotAt           time.Time `json:"snapshotAt,omitempty"`
	ContainersDiagnosed  []string  `json:"containersDiagnosed,omitempty"`
	UnitsDiagnosed       []string  `json:"unitsDiagnosed,omitempty"`
}

// DiagnoseReport is the fleetloom diagnose / diagnose_host payload.
type DiagnoseReport struct {
	Summary       string                `json:"summary"`
	ServerID      string                `json:"serverId"`
	HostName      string                `json:"hostName,omitempty"`
	Since         string                `json:"since"`
	Findings      []DiagnoseFinding     `json:"findings,omitempty"`
	OtherWarnings DiagnoseOtherWarnings `json:"otherWarnings"`
	Issues        []CollectionIssue     `json:"issues,omitempty"`
	Actions       []MaintenanceAction   `json:"actions,omitempty"` // advisory only; never executed over SSH
	Context       DiagnoseContext       `json:"context"`
}
