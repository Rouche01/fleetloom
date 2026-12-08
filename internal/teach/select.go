package teach

import (
	"fmt"
	"strings"

	"github.com/Rouche01/fleetloom/internal/model"
)

const loadPerCoreTeachFloor = 0.85

// ForStatus returns notes for signals present in a fleet status result.
func ForStatus(status model.FleetStatus) []model.TeachNote {
	var notes []model.TeachNote
	for _, h := range status.Snapshot.Hosts {
		notes = appendHostSignals(notes, h)
	}
	if len(status.Drift) > 0 {
		notes = appendNote(notes, TopicDrift, fmt.Sprintf("%d drift finding(s) across the fleet", len(status.Drift)))
	}
	for _, p := range status.Policies {
		switch p.Kind {
		case model.PolicyHostTagConflict:
			notes = appendNote(notes, TopicTrustBoundary, fmt.Sprintf("policy %s on %s", p.PolicyID, label(p.HostName, p.ServerID)))
		case model.PolicyAntiAffinity:
			notes = appendNote(notes, TopicAntiAffinity, fmt.Sprintf("policy %s on %s", p.PolicyID, label(p.HostName, p.ServerID)))
		}
	}
	return notes
}

// ForHost returns notes for one host deep-dive.
func ForHost(detail model.HostDetail) []model.TeachNote {
	notes := appendHostSignals(nil, detail.Facts)
	if len(detail.Drift) > 0 {
		notes = appendNote(notes, TopicDrift, fmt.Sprintf("%d drift finding(s) on %s", len(detail.Drift), label(detail.Name, detail.ServerID)))
	}
	if detail.Headroom.MemoryAboveMinMB < 512 || detail.Headroom.DiskAboveMinGB < 5 {
		notes = appendNote(notes, TopicHeadroom,
			fmt.Sprintf("%s headroom mem%+dMiB disk%+.1fGiB above floors",
				label(detail.Name, detail.ServerID), detail.Headroom.MemoryAboveMinMB, detail.Headroom.DiskAboveMinGB))
	}
	for _, tag := range detail.Tags {
		switch strings.ToLower(tag) {
		case "public-apps", "internal-only":
			notes = appendNote(notes, TopicTrustBoundary, fmt.Sprintf("%s tagged %s", label(detail.Name, detail.ServerID), tag))
		}
	}
	return notes
}

// ForPlacement returns notes from a placement decision and its request.
func ForPlacement(decision model.PlacementDecision) []model.TeachNote {
	req := decision.Request
	var notes []model.TeachNote
	if req.Stateful {
		notes = appendNote(notes, TopicStatefulWorkload, fmt.Sprintf("workload %q marked stateful", req.Name))
	}
	if len(req.AntiAffinityServices) > 0 {
		notes = appendNote(notes, TopicAntiAffinity, fmt.Sprintf("anti-affinity: %s", strings.Join(req.AntiAffinityServices, ", ")))
	}
	if hasTag(req.Tags, "public-apps") || hasTag(req.RequiredTags, "public-apps") ||
		hasTag(req.ForbiddenTags, "internal-only") || hasTag(req.Tags, "internal-only") {
		notes = appendNote(notes, TopicTrustBoundary, fmt.Sprintf("workload %q uses public/internal tag constraints", req.Name))
	}
	if decision.NeedsNewServer {
		notes = appendNote(notes, TopicNeedsNewServer, fmt.Sprintf("no eligible host for %q", req.Name))
	}
	for _, c := range decision.Candidates {
		for _, reason := range c.RejectReasons {
			lr := strings.ToLower(reason)
			if strings.Contains(lr, "load") {
				notes = appendNote(notes, TopicLoadPerCore, reason)
			}
			if strings.Contains(lr, "memory") || strings.Contains(lr, "ram") {
				notes = appendNote(notes, TopicMemoryAvailable, reason)
			}
			if strings.Contains(lr, "disk") {
				notes = appendNote(notes, TopicStorageMount, reason)
			}
			if strings.Contains(lr, "tag") || strings.Contains(lr, "internal-only") || strings.Contains(lr, "public-apps") {
				notes = appendNote(notes, TopicTrustBoundary, reason)
			}
			if strings.Contains(lr, "anti-affinity") || strings.Contains(lr, "already running") {
				notes = appendNote(notes, TopicAntiAffinity, reason)
			}
		}
		for _, con := range c.Cons {
			if strings.Contains(strings.ToLower(con), "cpu psi") {
				notes = appendNote(notes, TopicCPUPSI, con)
			}
		}
	}
	return notes
}

// ForDeploy returns notes from a deployment brief.
func ForDeploy(brief model.DeploymentBrief) []model.TeachNote {
	notes := ForPlacement(model.PlacementDecision{Request: brief.Workload})
	switch brief.Networking.Strategy {
	case "proxy_network", "tailscale_serve":
		notes = appendNote(notes, TopicProxyPorts, fmt.Sprintf("networking strategy %s", brief.Networking.Strategy))
	case "bind_free_port", "host_ports":
		if len(brief.Networking.AvoidHostPorts) > 0 || containsPort(brief.Networking.SuggestedPorts, 80) || containsPort(brief.Networking.SuggestedPorts, 443) {
			notes = appendNote(notes, TopicProxyPorts, brief.Networking.Detail)
		}
	}
	if brief.Topology.Proxy != "" || brief.Topology.ProxyNetwork != "" {
		notes = appendNote(notes, TopicProxyPorts, fmt.Sprintf("proxy %s network %s", brief.Topology.Proxy, brief.Topology.ProxyNetwork))
	}
	if brief.StorageTarget != "" && brief.StorageTarget != "/" {
		notes = appendNote(notes, TopicStorageMount, fmt.Sprintf("storage target %s", brief.StorageTarget))
	}
	if brief.Headroom.MemoryAboveMinMB < 512 || brief.Headroom.DiskAboveMinGB < 5 {
		notes = appendNote(notes, TopicHeadroom,
			fmt.Sprintf("headroom mem%+dMiB disk%+.1fGiB", brief.Headroom.MemoryAboveMinMB, brief.Headroom.DiskAboveMinGB))
	}
	return notes
}

func appendHostSignals(notes []model.TeachNote, h model.HostFacts) []model.TeachNote {
	name := label(h.Name, h.ServerID)
	if !h.Reachable {
		return notes
	}
	if h.CPUCores > 0 && (h.LoadPerCore() >= loadPerCoreTeachFloor || h.Load5PerCore() >= loadPerCoreTeachFloor) {
		notes = appendNote(notes, TopicLoadPerCore,
			fmt.Sprintf("%s load1/core=%.2f load5/core=%.2f", name, h.LoadPerCore(), h.Load5PerCore()))
	}
	if h.CPUPSI != nil && h.CPUCores > 0 {
		lowPSI := !h.CPUPSIElevated() && !h.CPUPSISustained() && h.CPUPSI.SomeAvg10 < 5 && h.CPUPSI.SomeAvg60 < 5
		highLoad := h.PlacementLoadPerCore() >= 0.5
		if highLoad && lowPSI {
			notes = appendNote(notes, TopicCPUPSI,
				fmt.Sprintf("%s load/core=%.2f with low CPU PSI (some.avg10=%.2f avg60=%.2f)",
					name, h.PlacementLoadPerCore(), h.CPUPSI.SomeAvg10, h.CPUPSI.SomeAvg60))
		} else if !highLoad && (h.CPUPSIElevated() || h.CPUPSISustained()) {
			notes = appendNote(notes, TopicCPUPSI,
				fmt.Sprintf("%s calm load/core=%.2f with elevated CPU PSI (some.avg10=%.2f avg60=%.2f)",
					name, h.PlacementLoadPerCore(), h.CPUPSI.SomeAvg10, h.CPUPSI.SomeAvg60))
		}
	}
	if h.LowMemoryAvailable() {
		notes = appendNote(notes, TopicMemoryAvailable, fmt.Sprintf("%s memAvail=%dMiB", name, h.MemoryAvailMB))
	}
	if h.MemoryPSIElevated() {
		notes = appendNote(notes, TopicSwapPressure, fmt.Sprintf("%s elevated memory PSI (active pressure)", name))
	} else if h.SwapOccupied() {
		notes = appendNote(notes, TopicSwapPressure, fmt.Sprintf("%s swap occupied (often informational)", name))
	}
	if h.StorageMount != "" && h.StorageMount != "/" {
		notes = appendNote(notes, TopicStorageMount, fmt.Sprintf("%s storageMount=%s", name, h.StorageMount))
	}
	if h.HighDiskUtilization(0) {
		notes = appendNote(notes, TopicStorageMount, fmt.Sprintf("%s disk used=%.0f%% free=%.1fGiB", name, h.DiskUsedPercent, h.DiskFreeGB))
	}
	if len(h.Proxies) > 0 || hasListeningPort(h, 80) || hasListeningPort(h, 443) {
		notes = appendNote(notes, TopicProxyPorts, fmt.Sprintf("%s proxy/ports in use on common HTTP ports", name))
	}
	if h.CollectionDegraded() {
		notes = appendNote(notes, TopicCollectionDegraded, fmt.Sprintf("%s has warn/error collection issues", name))
	}
	return notes
}

func appendNote(notes []model.TeachNote, topic, trigger string) []model.TeachNote {
	for _, n := range notes {
		if n.Topic == topic {
			return notes
		}
	}
	explanation, ok := explanations[topic]
	if !ok {
		explanation = "See docs/data-model.md for this concept."
	}
	return append(notes, model.TeachNote{
		Topic:       topic,
		Trigger:     strings.TrimSpace(trigger),
		Explanation: explanation,
	})
}

func label(name, id string) string {
	if strings.TrimSpace(name) != "" {
		return name
	}
	return id
}

func hasTag(tags []string, want string) bool {
	want = strings.ToLower(want)
	for _, t := range tags {
		if strings.ToLower(t) == want {
			return true
		}
	}
	return false
}

func hasListeningPort(h model.HostFacts, port int) bool {
	for _, p := range h.ListeningPorts {
		if p == port {
			return true
		}
	}
	return false
}

func containsPort(ports []int, port int) bool {
	for _, p := range ports {
		if p == port {
			return true
		}
	}
	return false
}
