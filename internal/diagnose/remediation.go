package diagnose

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Rouche01/fleetloom/internal/analyze"
	"github.com/Rouche01/fleetloom/internal/model"
)

// finding IDs that warrant copy-pasteable systemctl restart advice.
var restartFindingIDs = map[string]string{
	"unit-active-silent":   "unit active but silent in diagnose window",
	"inventory-log-match":  "inventory-declared log prefix/hint matched",
	"unit-failed":          "systemd unit failure in logs",
	"conn-reset":           "connection reset / network fetch errors",
}

// RemediationActions builds advisory restart-unit actions from diagnose findings
// and unit drift on the snapshot. Fleetloom never executes these over SSH.
func RemediationActions(findings []Finding, facts model.HostFacts) []model.MaintenanceAction {
	seen := map[string]struct{}{}
	var out []model.MaintenanceAction

	add := func(unit, reason string) {
		unit = strings.TrimSpace(unit)
		if unit == "" {
			return
		}
		if _, ok := seen[unit]; ok {
			return
		}
		seen[unit] = struct{}{}
		out = append(out, model.MaintenanceAction{
			Kind:     model.MaintenanceActionRestartUnit,
			Priority: model.MaintenancePriorityRecommended,
			Unit:     unit,
			Command:  fmt.Sprintf("systemctl restart %s", unit),
			Reason:   reason + " (advisory; Fleetloom will not restart over SSH)",
		})
	}

	for _, f := range findings {
		reason, ok := restartFindingIDs[f.ID]
		if !ok {
			continue
		}
		unit := strings.TrimSpace(f.Unit)
		// conn-reset alone is not unit-scoped unless Unit is set.
		if f.ID == "conn-reset" && unit == "" {
			continue
		}
		if unit == "" {
			continue
		}
		add(unit, reason)
	}

	host := facts
	host.Reachable = true
	for _, d := range analyze.DetectDrift(model.FleetSnapshot{Hosts: []model.HostFacts{host}}) {
		switch d.Kind {
		case model.DriftUnitNotActive, model.DriftUnitLivenessStale, model.DriftUnitLivenessListen:
			add(d.Target, fmt.Sprintf("%s: %s", d.Kind, d.Detail))
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Unit < out[j].Unit
	})
	return out
}
