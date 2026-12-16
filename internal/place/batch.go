package place

import (
	"fmt"
	"strings"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
)

// ScoreBatch places multiple workloads sequentially against a virtualized snapshot.
// After each successful recommendation it subtracts that workload's resource ask
// and records a virtual service (docker) or unit (systemd) for anti-affinity on later steps.
func ScoreBatch(reqs []model.WorkloadRequest, servers []inventory.ResolvedServer, snap *model.FleetSnapshot, opts Options) model.BatchPlacementResult {
	virtual := cloneSnapshot(snap)
	steps := make([]model.PlacementDecision, 0, len(reqs))
	needsNew := false

	for i, req := range reqs {
		decision := Score(req, servers, virtual, opts)
		steps = append(steps, decision)
		if decision.NeedsNewServer || decision.RecommendedServerID == "" {
			needsNew = true
			// Still continue so later steps show the cascade.
			continue
		}
		applyVirtualPlacement(virtual, decision.RecommendedServerID, req)
		_ = i
	}

	summary := summarizeBatch(steps, needsNew)
	return model.BatchPlacementResult{
		Summary:        summary,
		Steps:          steps,
		NeedsNewServer: needsNew,
	}
}

func cloneSnapshot(snap *model.FleetSnapshot) *model.FleetSnapshot {
	if snap == nil {
		return &model.FleetSnapshot{Hosts: []model.HostFacts{}}
	}
	out := *snap
	out.Hosts = append([]model.HostFacts(nil), snap.Hosts...)
	for i := range out.Hosts {
		h := out.Hosts[i]
		h.Containers = append([]model.ContainerFacts(nil), h.Containers...)
		h.ExpectedServices = append([]string(nil), h.ExpectedServices...)
		h.ExpectedUnits = append([]string(nil), h.ExpectedUnits...)
		h.ExpectedUnitIntents = append([]model.ExpectedUnitIntent(nil), h.ExpectedUnitIntents...)
		h.UnitStatuses = append([]model.UnitStatusFacts(nil), h.UnitStatuses...)
		h.ListeningPorts = append([]int(nil), h.ListeningPorts...)
		h.GPUs = append([]model.GPUFacts(nil), h.GPUs...)
		out.Hosts[i] = h
	}
	return &out
}

func applyVirtualPlacement(snap *model.FleetSnapshot, serverID string, req model.WorkloadRequest) {
	for i := range snap.Hosts {
		if snap.Hosts[i].ServerID != serverID {
			continue
		}
		h := snap.Hosts[i]
		if req.MinMemoryFreeMB > 0 {
			h.MemoryAvailMB -= req.MinMemoryFreeMB
			if h.MemoryAvailMB < 0 {
				h.MemoryAvailMB = 0
			}
		}
		if req.MinDiskFreeGB > 0 {
			h.DiskFreeGB -= req.MinDiskFreeGB
			if h.DiskFreeGB < 0 {
				h.DiskFreeGB = 0
			}
		}
		if req.ExpectedCpuCores > 0 {
			// One busy core ≈ +1.0 on load average; keep load1 and load5 in sync
			// so later steps project from the same virtual demand.
			h.Load1 += req.ExpectedCpuCores
			h.Load5 += req.ExpectedCpuCores
		}
		for _, port := range req.RequiredPorts {
			h.ListeningPorts = append(h.ListeningPorts, port)
		}
		name := strings.TrimSpace(req.Name)
		if name != "" {
			if model.IsSystemdRuntime(req) {
				unit := inventory.SuggestUnitName(name)
				h.ExpectedUnits = append(h.ExpectedUnits, unit)
				h.ExpectedUnitIntents = append(h.ExpectedUnitIntents, model.ExpectedUnitIntent{Unit: unit})
				h.UnitStatuses = append(h.UnitStatuses, model.UnitStatusFacts{
					Unit:        unit,
					ActiveState: "active",
					SubState:    "running",
					LoadState:   "loaded",
				})
			} else {
				h.ExpectedServices = append(h.ExpectedServices, name)
				h.Containers = append(h.Containers, model.ContainerFacts{
					Name:   name,
					State:  "running",
					Status: "Up (virtual)",
				})
			}
		}
		snap.Hosts[i] = h
		return
	}
}

func summarizeBatch(steps []model.PlacementDecision, needsNew bool) string {
	if len(steps) == 0 {
		return "No workloads were planned."
	}
	parts := make([]string, 0, len(steps))
	for _, step := range steps {
		name := step.Request.Name
		if name == "" {
			name = "workload"
		}
		if step.NeedsNewServer || step.RecommendedServerID == "" {
			parts = append(parts, fmt.Sprintf("%s → needs new server", name))
			continue
		}
		host := step.RecommendedServerID
		for _, c := range step.Candidates {
			if c.ServerID == step.RecommendedServerID {
				host = c.Name
				break
			}
		}
		parts = append(parts, fmt.Sprintf("%s → %s", name, host))
	}
	msg := "Placement plan: " + strings.Join(parts, "; ")
	if needsNew {
		msg += ". At least one workload needs a new server."
	} else {
		msg += "."
	}
	return msg
}
