package summarize

import (
	"fmt"
	"strings"

	"github.com/Rouche01/fleetloom/internal/model"
)

// Maintenance builds a short plain-English maintenance summary.
func Maintenance(hosts []model.HostMaintenanceRow) string {
	if len(hosts) == 0 {
		return "No servers were checked for maintenance."
	}

	var reboot, failed, restarts, unreachable, clean []string
	for _, h := range hosts {
		label := h.Name
		if label == "" {
			label = h.ServerID
		}
		if !h.Reachable {
			unreachable = append(unreachable, label)
			continue
		}
		needs := false
		if h.RebootRequired || h.KernelUpdatePending {
			reboot = append(reboot, label)
			needs = true
		}
		if len(h.FailedUnits) > 0 {
			failed = append(failed, label)
			needs = true
		}
		if len(h.ServiceRestartsSuggested) > 0 {
			restarts = append(restarts, label)
			needs = true
		}
		if !needs {
			clean = append(clean, label)
		}
	}

	parts := []string{}
	if len(reboot) == 1 {
		parts = append(parts, fmt.Sprintf("%s needs a reboot", reboot[0]))
	} else if len(reboot) > 1 {
		parts = append(parts, fmt.Sprintf("%s need a reboot", joinNames(reboot)))
	}
	if len(failed) == 1 {
		parts = append(parts, fmt.Sprintf("%s has failed systemd units", failed[0]))
	} else if len(failed) > 1 {
		parts = append(parts, fmt.Sprintf("%s have failed systemd units", joinNames(failed)))
	}
	if len(restarts) == 1 {
		parts = append(parts, fmt.Sprintf("%s may need service restarts (needrestart)", restarts[0]))
	} else if len(restarts) > 1 {
		parts = append(parts, fmt.Sprintf("%s may need service restarts (needrestart)", joinNames(restarts)))
	}
	if len(unreachable) == 1 {
		parts = append(parts, fmt.Sprintf("%s is unreachable", unreachable[0]))
	} else if len(unreachable) > 1 {
		parts = append(parts, fmt.Sprintf("%s are unreachable", joinNames(unreachable)))
	}
	if len(parts) == 0 {
		if len(clean) == 1 {
			parts = append(parts, fmt.Sprintf("%s has no pending maintenance", clean[0]))
		} else {
			parts = append(parts, "no host has pending maintenance")
		}
	}

	return capitalize(strings.Join(parts, "; ")) + "."
}
