package summarize

import (
	"fmt"
	"strings"

	"github.com/Rouche01/fleetloom/internal/model"
)

// hostPressureSignals mirrors the active-pressure side of advise.UnderPressure
// without inventory constraints: MemAvailable floor, memory PSI, disk, and load.
// Swap occupancy alone is informational and does not mark a host under pressure.
func hostPressureSignals(h model.HostFacts) (underPressure bool, swapOccupied bool) {
	if !h.Reachable {
		return false, false
	}
	swapOccupied = h.SwapOccupied()
	if h.LowMemoryAvailable() || h.MemoryPSIElevated() {
		underPressure = true
	}
	if h.HighDiskUtilization(0) {
		underPressure = true
	}
	if h.CPUCores > 0 && h.SustainedLoadPerCore() >= 0.85 {
		underPressure = true
	}
	if h.CPUPSISustained() {
		underPressure = true
	}
	return underPressure, swapOccupied
}

// Fleet builds a short plain-English fleet health summary.
func Fleet(snap model.FleetSnapshot) string {
	if len(snap.Hosts) == 0 {
		return "No servers were polled."
	}

	var healthy, pressure, unreachable []string
	var heaviestName string
	var heaviestCPU float64
	var rebootHosts, failedUnitHosts, swapHosts []string
	degradedCount := 0
	telemetryEnriched := 0

	for _, h := range snap.Hosts {
		label := displayName(h)
		if !h.Reachable {
			unreachable = append(unreachable, label)
			continue
		}
		if h.Telemetry != nil && strings.TrimSpace(h.Telemetry.Provider) != "" {
			telemetryEnriched++
		}
		underPressure, swapOccupied := hostPressureSignals(h)
		if swapOccupied {
			swapHosts = append(swapHosts, label)
		}
		degraded := h.CollectionDegraded()
		if degraded {
			degradedCount++
		}
		if underPressure {
			pressure = append(pressure, label)
		} else if !degraded {
			healthy = append(healthy, label)
		}
		if h.RebootRequired {
			rebootHosts = append(rebootHosts, label)
		}
		if len(h.FailedUnits) > 0 {
			failedUnitHosts = append(failedUnitHosts, label)
		}
		for _, c := range h.Containers {
			if c.CPUPercent > heaviestCPU {
				heaviestCPU = c.CPUPercent
				heaviestName = c.Name
			}
		}
	}

	parts := []string{}
	switch {
	case len(healthy) == 1:
		parts = append(parts, fmt.Sprintf("%s is healthy", healthy[0]))
	case len(healthy) > 1:
		parts = append(parts, fmt.Sprintf("%s are healthy", joinNames(healthy)))
	}
	if len(pressure) == 1 {
		parts = append(parts, fmt.Sprintf("%s is under pressure", pressure[0]))
	} else if len(pressure) > 1 {
		parts = append(parts, fmt.Sprintf("%s are under pressure", joinNames(pressure)))
	}
	if len(unreachable) == 1 {
		parts = append(parts, fmt.Sprintf("%s is unreachable", unreachable[0]))
	} else if len(unreachable) > 1 {
		parts = append(parts, fmt.Sprintf("%s are unreachable", joinNames(unreachable)))
	}
	if degradePart := collectionDegradeSummary(snap.Hosts); degradePart != "" {
		parts = append(parts, degradePart)
	}
	if heaviestName != "" {
		parts = append(parts, fmt.Sprintf("%s is the heaviest running service (%.1f%% CPU)", heaviestName, heaviestCPU))
	}
	if len(swapHosts) == 1 {
		parts = append(parts, fmt.Sprintf("%s has swap occupied (informational)", swapHosts[0]))
	} else if len(swapHosts) > 1 {
		parts = append(parts, fmt.Sprintf("%s have swap occupied (informational)", joinNames(swapHosts)))
	}
	if len(rebootHosts) == 1 {
		parts = append(parts, fmt.Sprintf("%s needs a reboot", rebootHosts[0]))
	} else if len(rebootHosts) > 1 {
		parts = append(parts, fmt.Sprintf("%s need a reboot", joinNames(rebootHosts)))
	}
	if len(failedUnitHosts) == 1 {
		parts = append(parts, fmt.Sprintf("%s has failed systemd units", failedUnitHosts[0]))
	} else if len(failedUnitHosts) > 1 {
		parts = append(parts, fmt.Sprintf("%s have failed systemd units", joinNames(failedUnitHosts)))
	}
	if driftPart := summarizeDrift(snap.Drift); driftPart != "" {
		parts = append(parts, driftPart)
	}
	if telemetryEnriched == 1 {
		parts = append(parts, "1 host uses Hub telemetry for load/memory")
	} else if telemetryEnriched > 1 {
		parts = append(parts, fmt.Sprintf("%d hosts use Hub telemetry for load/memory", telemetryEnriched))
	}
	if len(pressure) == 0 && len(unreachable) == 0 && degradedCount == 0 && len(snap.Drift) == 0 &&
		len(rebootHosts) == 0 && len(failedUnitHosts) == 0 {
		parts = append(parts, "no host is under immediate pressure")
	}

	if len(parts) == 0 {
		return "Fleet status collected, but no hosts reported usable facts."
	}
	return capitalize(strings.Join(parts, "; ")) + "."
}

func summarizeDrift(findings []model.DriftFinding) string {
	if len(findings) == 0 {
		return ""
	}
	var missing, unhealthy, unexpected, missingUnits, inactiveUnits, staleUnits, listenUnits []string
	for _, f := range findings {
		label := f.Target
		if f.HostName != "" {
			label = fmt.Sprintf("%s on %s", f.Target, f.HostName)
		}
		switch f.Kind {
		case model.DriftMissingExpected:
			missing = append(missing, label)
		case model.DriftUnhealthyContainer:
			unhealthy = append(unhealthy, label)
		case model.DriftUnexpectedRunning:
			unexpected = append(unexpected, label)
		case model.DriftMissingExpectedUnit:
			missingUnits = append(missingUnits, label)
		case model.DriftUnitNotActive:
			inactiveUnits = append(inactiveUnits, label)
		case model.DriftUnitLivenessStale:
			staleUnits = append(staleUnits, label)
		case model.DriftUnitLivenessListen:
			listenUnits = append(listenUnits, label)
		}
	}
	var bits []string
	if len(missing) == 1 {
		bits = append(bits, fmt.Sprintf("missing expected service %s", missing[0]))
	} else if len(missing) > 1 {
		bits = append(bits, fmt.Sprintf("missing %d expected services (%s)", len(missing), joinNames(missing)))
	}
	if len(unhealthy) == 1 {
		bits = append(bits, fmt.Sprintf("%s is unhealthy/exited", unhealthy[0]))
	} else if len(unhealthy) > 1 {
		bits = append(bits, fmt.Sprintf("%d unhealthy/exited containers (%s)", len(unhealthy), joinNames(unhealthy)))
	}
	if len(unexpected) == 1 {
		bits = append(bits, fmt.Sprintf("unexpected running service %s", unexpected[0]))
	} else if len(unexpected) > 1 {
		bits = append(bits, fmt.Sprintf("%d unexpected running services", len(unexpected)))
	}
	if len(missingUnits) == 1 {
		bits = append(bits, fmt.Sprintf("missing expected unit %s", missingUnits[0]))
	} else if len(missingUnits) > 1 {
		bits = append(bits, fmt.Sprintf("missing %d expected units (%s)", len(missingUnits), joinNames(missingUnits)))
	}
	if len(inactiveUnits) == 1 {
		bits = append(bits, fmt.Sprintf("expected unit not active: %s", inactiveUnits[0]))
	} else if len(inactiveUnits) > 1 {
		bits = append(bits, fmt.Sprintf("%d expected units not active (%s)", len(inactiveUnits), joinNames(inactiveUnits)))
	}
	if len(staleUnits) == 1 {
		bits = append(bits, fmt.Sprintf("stale unit liveness: %s", staleUnits[0]))
	} else if len(staleUnits) > 1 {
		bits = append(bits, fmt.Sprintf("%d units with stale liveness (%s)", len(staleUnits), joinNames(staleUnits)))
	}
	if len(listenUnits) == 1 {
		bits = append(bits, fmt.Sprintf("unit listen miss: %s", listenUnits[0]))
	} else if len(listenUnits) > 1 {
		bits = append(bits, fmt.Sprintf("%d unit listen misses (%s)", len(listenUnits), joinNames(listenUnits)))
	}
	return strings.Join(bits, "; ")
}

func displayName(h model.HostFacts) string {
	if h.Name != "" {
		return h.Name
	}
	return h.ServerID
}

func joinNames(names []string) string {
	if len(names) == 0 {
		return ""
	}
	if len(names) == 1 {
		return names[0]
	}
	if len(names) == 2 {
		return names[0] + " and " + names[1]
	}
	return strings.Join(names[:len(names)-1], ", ") + ", and " + names[len(names)-1]
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
