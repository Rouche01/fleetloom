package telemetry

import "github.com/Rouche01/fleetloom/internal/model"

// Stable telemetry collection issue codes.
const (
	CodeHub      = "telemetry.hub"
	CodeUnmap    = "telemetry.unmap"
	CodeConflict = "telemetry.conflict"
	CodeFetch    = "telemetry.fetch"
	CodeEmpty    = "telemetry.empty"
)

func issueHub(provider, detail string) model.CollectionIssue {
	return model.NewCollectionIssue(
		CodeHub,
		model.CollectionSeverityWarn,
		provider+" Hub unavailable",
		"Using SSH snapshot only; historical load/memory/disk enrichment skipped",
		"Check fleetloom telemetry status / login, Hub URL, and network reachability",
		detail,
	)
}
