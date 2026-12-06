package telemetry

import (
	"context"
	"strings"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
)

// Enrich merges provider patches into snap for reachable hosts.
// Provider failures become soft collectionIssues; Enrich does not fail the poll.
// Mutates snap in place. Nil snap or empty providers are no-ops.
func Enrich(ctx context.Context, servers []inventory.ResolvedServer, snap *model.FleetSnapshot, providers []Provider) {
	if snap == nil || len(providers) == 0 || len(snap.Hosts) == 0 {
		return
	}

	byID := make(map[string]int, len(snap.Hosts))
	for i := range snap.Hosts {
		byID[snap.Hosts[i].ServerID] = i
	}

	for _, p := range providers {
		if p == nil {
			continue
		}
		patches, hostIssues, err := p.Patches(ctx, servers, snap.Hosts)
		if err != nil {
			issue := issueHub(p.Name(), err.Error())
			for i := range snap.Hosts {
				if !snap.Hosts[i].Reachable {
					continue
				}
				snap.Hosts[i].AppendCollectionIssue(issue)
			}
			continue
		}
		for _, hi := range hostIssues {
			idx, ok := byID[hi.ServerID]
			if !ok {
				continue
			}
			snap.Hosts[idx].AppendCollectionIssue(hi.Issue)
		}
		for serverID, patch := range patches {
			idx, ok := byID[serverID]
			if !ok {
				continue
			}
			h := &snap.Hosts[idx]
			if !h.Reachable {
				continue
			}
			ApplyPatch(h, p.Name(), patch)
		}
	}
}

// ApplyPatch writes present patch fields onto facts and sets Telemetry provenance.
// Disk fields apply only when the scored mount is the primary root story
// (empty or "/"); dedicated storageMount values keep SSH disk facts.
func ApplyPatch(h *model.HostFacts, provider string, p Patch) {
	if h == nil {
		return
	}
	if p.Load1 != nil {
		h.Load1 = *p.Load1
	}
	if p.Load5 != nil {
		h.Load5 = *p.Load5
	}
	if p.Load15 != nil {
		h.Load15 = *p.Load15
	}
	if p.MemoryTotalMB != nil {
		h.MemoryTotalMB = *p.MemoryTotalMB
	}
	if p.MemoryUsedMB != nil {
		h.MemoryUsedMB = *p.MemoryUsedMB
	}
	if p.MemoryAvailMB != nil {
		h.MemoryAvailMB = *p.MemoryAvailMB
	}
	if primaryDiskMount(h.StorageMount) {
		if p.DiskFreeGB != nil {
			h.DiskFreeGB = *p.DiskFreeGB
		}
		if p.DiskUsedPercent != nil {
			h.DiskUsedPercent = *p.DiskUsedPercent
		}
		// Keep DiskTotalGB coherent when free + used% imply a total.
		if p.DiskFreeGB != nil && p.DiskUsedPercent != nil && *p.DiskUsedPercent < 100 {
			usedFrac := *p.DiskUsedPercent / 100
			if usedFrac > 0 {
				total := *p.DiskFreeGB / (1 - usedFrac)
				if total > 0 {
					h.DiskTotalGB = total
				}
			}
		}
	}

	prov := &model.TelemetryProvenance{
		Provider: provider,
		SystemID: p.SystemID,
		Window:   p.Window,
		Samples:  p.Samples,
	}
	if prov.Window == "" {
		prov.Window = "15m"
	}
	h.Telemetry = prov
}

func primaryDiskMount(mount string) bool {
	m := strings.TrimSpace(mount)
	return m == "" || m == "/"
}
