package advise

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Rouche01/fleetloom/internal/analyze"
	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
)

// BuildMaintenanceReport builds a read-only reboot/kernel/units/restart advisory.
// It does not treat swap occupancy or capacity pressure as maintenance signals.
// Caller should set Summary (e.g. via summarize.Maintenance).
func BuildMaintenanceReport(servers []inventory.ResolvedServer, snap *model.FleetSnapshot) model.MaintenanceReport {
	byID := map[string]model.HostFacts{}
	if snap != nil {
		for _, h := range snap.Hosts {
			byID[h.ServerID] = h
		}
	}

	hosts := make([]model.HostMaintenanceRow, 0, len(servers))
	for _, server := range servers {
		facts, ok := byID[server.ID]
		if !ok {
			facts = model.HostFacts{
				ServerID:  server.ID,
				Name:      server.Name,
				Reachable: false,
			}
		}
		row := hostMaintenanceRow(server, facts)
		hosts = append(hosts, row)
	}

	sort.Slice(hosts, func(i, j int) bool {
		return hosts[i].Name < hosts[j].Name
	})

	return model.MaintenanceReport{Hosts: hosts}
}

func hostMaintenanceRow(server inventory.ResolvedServer, facts model.HostFacts) model.HostMaintenanceRow {
	name := server.Name
	if name == "" {
		name = server.ID
	}
	row := model.HostMaintenanceRow{
		ServerID:                 server.ID,
		Name:                     name,
		Reachable:                facts.Reachable,
		RebootRequired:           facts.RebootRequired,
		RebootPackages:           append([]string(nil), facts.RebootPackages...),
		KernelRunning:            facts.KernelRunning,
		KernelInstalledLatest:    facts.KernelInstalledLatest,
		KernelUpdatePending:      facts.KernelUpdatePending,
		FailedUnits:              append([]string(nil), facts.FailedUnits...),
		ServiceRestartsSuggested: append([]string(nil), facts.ServiceRestartsSuggested...),
		UptimeSeconds:            facts.UptimeSeconds,
	}
	if !facts.Reachable {
		return row
	}
	row.Actions = maintenanceActions(row, facts)
	return row
}

func maintenanceActions(row model.HostMaintenanceRow, facts model.HostFacts) []model.MaintenanceAction {
	var actions []model.MaintenanceAction
	if row.RebootRequired || row.KernelUpdatePending {
		reason := rebootReason(row)
		actions = append(actions, model.MaintenanceAction{
			Kind:     model.MaintenanceActionReboot,
			Priority: model.MaintenancePriorityRecommended,
			Reason:   reason,
		})
	}
	if len(row.FailedUnits) > 0 {
		actions = append(actions, model.MaintenanceAction{
			Kind:     model.MaintenanceActionFixUnits,
			Priority: model.MaintenancePriorityRecommended,
			Reason:   fmt.Sprintf("%d failed systemd unit(s): %s", len(row.FailedUnits), strings.Join(row.FailedUnits, ", ")),
		})
	}
	if len(row.ServiceRestartsSuggested) > 0 {
		actions = append(actions, model.MaintenanceAction{
			Kind:     model.MaintenanceActionRestartServices,
			Priority: model.MaintenancePriorityOptional,
			Reason: fmt.Sprintf("needrestart suggests restarting: %s (advisory; Fleetloom will not restart)",
				strings.Join(row.ServiceRestartsSuggested, ", ")),
		})
	}
	actions = append(actions, restartUnitActionsFromFacts(facts)...)
	return actions
}

func restartUnitActionsFromFacts(facts model.HostFacts) []model.MaintenanceAction {
	seen := map[string]struct{}{}
	var out []model.MaintenanceAction
	host := facts
	host.Reachable = true
	for _, d := range analyze.DetectDrift(model.FleetSnapshot{Hosts: []model.HostFacts{host}}) {
		switch d.Kind {
		case model.DriftUnitNotActive, model.DriftUnitLivenessStale, model.DriftUnitLivenessListen:
			unit := strings.TrimSpace(d.Target)
			if unit == "" {
				continue
			}
			if _, ok := seen[unit]; ok {
				continue
			}
			seen[unit] = struct{}{}
			out = append(out, model.MaintenanceAction{
				Kind:     model.MaintenanceActionRestartUnit,
				Priority: model.MaintenancePriorityRecommended,
				Unit:     unit,
				Command:  fmt.Sprintf("systemctl restart %s", unit),
				Reason: fmt.Sprintf("%s: %s (advisory; Fleetloom will not restart over SSH)",
					d.Kind, d.Detail),
			})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Unit < out[j].Unit
	})
	return out
}

func rebootReason(row model.HostMaintenanceRow) string {
	var parts []string
	if row.RebootRequired {
		if len(row.RebootPackages) > 0 {
			parts = append(parts, fmt.Sprintf("reboot-required packages: %s", strings.Join(row.RebootPackages, ", ")))
		} else {
			parts = append(parts, "OS marks reboot as required")
		}
	}
	if row.KernelUpdatePending {
		parts = append(parts, fmt.Sprintf("running kernel %s differs from newest installed %s",
			row.KernelRunning, row.KernelInstalledLatest))
	}
	if row.UptimeSeconds > 0 {
		parts = append(parts, fmt.Sprintf("uptime %s", formatUptime(row.UptimeSeconds)))
	}
	return strings.Join(parts, "; ")
}

func formatUptime(sec float64) string {
	d := time.Duration(sec * float64(time.Second))
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	if days > 0 {
		return fmt.Sprintf("%dd%dh", days, hours)
	}
	mins := int(d.Minutes()) % 60
	if hours > 0 {
		return fmt.Sprintf("%dh%dm", hours, mins)
	}
	return fmt.Sprintf("%dm", mins)
}
