package advise

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/place"
)

// RebalanceOptions controls which containers may be suggested to move.
type RebalanceOptions struct {
	IncludeStateful bool
	PlaceOpts       place.Options
}

// SuggestRebalance finds the single advisory move that best relieves pressure.
func SuggestRebalance(servers []inventory.ResolvedServer, snap *model.FleetSnapshot, opts RebalanceOptions) model.RebalanceResult {
	byServer := map[string]inventory.ResolvedServer{}
	for _, s := range servers {
		byServer[s.ID] = s
	}
	byFacts := map[string]model.HostFacts{}
	if snap != nil {
		for _, h := range snap.Hosts {
			byFacts[h.ServerID] = h
		}
	}

	var stressed []string
	for _, s := range servers {
		facts := byFacts[s.ID]
		if ok, _ := UnderPressure(facts, s.Constraints); ok {
			stressed = append(stressed, s.ID)
		}
	}

	result := model.RebalanceResult{StressedHosts: stressed}
	if len(stressed) == 0 {
		result.Summary = "No hosts are under pressure; no rebalance suggested."
		return result
	}

	var best *model.RebalanceSuggestion
	considered := 0

	for _, fromID := range stressed {
		fromServer := byServer[fromID]
		fromFacts := byFacts[fromID]
		pressureBefore := pressureScore(fromFacts, fromServer.Constraints)

		for _, c := range fromFacts.Containers {
			if !isRunning(c) {
				continue
			}
			stateful := looksStateful(c, opts.PlaceOpts.MemoryHeavyServices)
			if stateful && !opts.IncludeStateful {
				continue
			}
			considered++

			req := workloadFromContainer(c, fromServer)
			// Score against fleet with source capacity virtually restored.
			virtual := cloneHosts(snap)
			restoreCapacity(virtual, fromID, c)
			decision := place.Score(req, servers, virtual, opts.PlaceOpts)
			if decision.NeedsNewServer || decision.RecommendedServerID == "" {
				continue
			}
			toID := decision.RecommendedServerID
			if strings.EqualFold(toID, fromID) {
				continue
			}

			// Estimate source pressure after removing the container.
			afterFacts := fromFacts
			afterFacts.MemoryAvailMB += estimateMemMB(c)
			afterFacts.Containers = withoutContainer(afterFacts.Containers, c.ID, c.Name)
			pressureAfter := pressureScore(afterFacts, fromServer.Constraints)
			relief := pressureBefore - pressureAfter
			if relief <= 0 {
				continue
			}

			toName := toID
			for _, cand := range decision.Candidates {
				if cand.ServerID == toID {
					toName = cand.Name
					break
				}
			}
			sug := model.RebalanceSuggestion{
				ContainerName:  c.Name,
				ContainerID:    c.ID,
				FromServerID:   fromID,
				FromHostName:   fromServer.Name,
				ToServerID:     toID,
				ToHostName:     toName,
				Stateful:       stateful,
				PressureRelief: math.Round(relief*10) / 10,
				Reason:         fmt.Sprintf("moving %s off pressured %s onto %s (relief %.1f)", c.Name, fromServer.Name, toName, relief),
			}
			if best == nil || sug.PressureRelief > best.PressureRelief {
				cp := sug
				best = &cp
			}
		}
	}

	result.CandidatesConsidered = considered
	result.Suggestion = best
	if best == nil {
		result.Summary = fmt.Sprintf("%d host(s) under pressure, but no safe single-container move was found (tried %d candidate(s)).",
			len(stressed), considered)
		if !opts.IncludeStateful {
			result.Summary += " Try --include-stateful if a stateful move is acceptable."
		}
	} else {
		result.Summary = fmt.Sprintf("Suggest moving %s from %s to %s to relieve pressure (advisory only).",
			best.ContainerName, best.FromHostName, best.ToHostName)
	}
	return result
}

func workloadFromContainer(c model.ContainerFacts, host inventory.ResolvedServer) model.WorkloadRequest {
	req := model.WorkloadRequest{
		Name:  c.Name,
		Tags:  append([]string(nil), host.Tags...),
		Notes: "rebalance-candidate",
	}
	mem := estimateMemMB(c)
	if mem > 0 {
		req.MinMemoryFreeMB = mem + 256
	} else {
		req.MinMemoryFreeMB = 512
	}
	req.MinDiskFreeGB = 5
	if looksStateful(c, nil) {
		req.Stateful = true
		req.MinDiskFreeGB = 10
	}
	req.RequiredPorts = publishedPorts(c.Ports)
	return req
}

func estimateMemMB(c model.ContainerFacts) int64 {
	if c.MemoryLimitMB > 0 {
		return int64(c.MemoryLimitMB)
	}
	if c.MemoryUsedMB > 0 {
		return int64(c.MemoryUsedMB)
	}
	return 0
}

func looksStateful(c model.ContainerFacts, overrides []string) bool {
	hints := []string{
		"nextcloud", "postgres", "mysql", "mariadb", "mongodb", "redis",
		"elasticsearch", "opensearch", "jellyfin", "plex", "vaultwarden",
	}
	if len(overrides) > 0 {
		hints = overrides
	}
	blob := strings.ToLower(c.Name + " " + c.Image + " " + c.ComposeProject)
	for _, h := range hints {
		if strings.Contains(blob, strings.ToLower(h)) {
			return true
		}
	}
	return false
}

func isRunning(c model.ContainerFacts) bool {
	if strings.EqualFold(c.State, "running") {
		return true
	}
	return strings.HasPrefix(strings.ToLower(c.Status), "up")
}

func pressureScore(facts model.HostFacts, c inventory.ResourceConstraints) float64 {
	if !facts.Reachable {
		return 0
	}
	h := HostHeadroom(facts, c)
	score := 0.0
	if h.MemoryAboveMinMB < 0 {
		score += float64(-h.MemoryAboveMinMB)
	} else if facts.LowMemoryAvailable() {
		score += float64(model.AbsoluteMemoryPressureFloorMB - facts.MemoryAvailMB)
	}
	if h.DiskAboveMinGB < 0 {
		score += -h.DiskAboveMinGB * 100 // rough GiB→score weight
	}
	if facts.HighDiskUtilization(h.MinDiskFreeGB) {
		score += (facts.DiskUsedPercent - 85) * 20
	}
	maxLoad := 0.85
	if c.MaxCpuLoadPerCore != nil && *c.MaxCpuLoadPerCore > 0 {
		maxLoad = *c.MaxCpuLoadPerCore
	}
	if facts.CPUCores > 0 {
		sustained := facts.Load5PerCore()
		if facts.Load5 <= 0 {
			sustained = facts.LoadPerCore()
		}
		if sustained > maxLoad {
			score += (sustained - maxLoad) * 500
		}
	}
	if facts.MemoryPSIElevated() {
		score += 500
	}
	if facts.SwapOccupied() {
		// Mild occupancy signal only; stale swap is common without active pressure.
		score += float64(facts.SwapUsedMB) * 0.1
	}
	return score
}

func cloneHosts(snap *model.FleetSnapshot) *model.FleetSnapshot {
	if snap == nil {
		return &model.FleetSnapshot{}
	}
	out := *snap
	out.Hosts = append([]model.HostFacts(nil), snap.Hosts...)
	for i := range out.Hosts {
		h := out.Hosts[i]
		h.Containers = append([]model.ContainerFacts(nil), h.Containers...)
		h.ListeningPorts = append([]int(nil), h.ListeningPorts...)
		out.Hosts[i] = h
	}
	return &out
}

func restoreCapacity(snap *model.FleetSnapshot, serverID string, c model.ContainerFacts) {
	for i := range snap.Hosts {
		if snap.Hosts[i].ServerID != serverID {
			continue
		}
		h := snap.Hosts[i]
		h.MemoryAvailMB += estimateMemMB(c)
		h.Containers = withoutContainer(h.Containers, c.ID, c.Name)
		for _, p := range publishedPorts(c.Ports) {
			h.ListeningPorts = removePort(h.ListeningPorts, p)
		}
		snap.Hosts[i] = h
		return
	}
}

func withoutContainer(in []model.ContainerFacts, id, name string) []model.ContainerFacts {
	out := make([]model.ContainerFacts, 0, len(in))
	for _, c := range in {
		if id != "" && c.ID == id {
			continue
		}
		if name != "" && c.Name == name {
			continue
		}
		out = append(out, c)
	}
	return out
}

func publishedPorts(ports string) []int {
	var out []int
	for _, part := range strings.Split(ports, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		left := strings.Split(part, "->")[0]
		if i := strings.LastIndex(left, ":"); i >= 0 && i+1 < len(left) {
			if n, err := strconv.Atoi(left[i+1:]); err == nil && n > 0 {
				out = append(out, n)
			}
		}
	}
	return out
}

func removePort(ports []int, want int) []int {
	out := ports[:0]
	for _, p := range ports {
		if p != want {
			out = append(out, p)
		}
	}
	return out
}
