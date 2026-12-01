package place

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
)

// memoryHeavyHints are expected/live service name substrings that consume RAM.
var memoryHeavyHints = []string{
	"nextcloud",
	"stirling",
	"jellyfin",
	"plex",
	"elasticsearch",
	"opensearch",
	"postgres",
	"mysql",
	"mariadb",
	"mongodb",
}

// Score ranks fleet hosts for a workload using inventory constraints + live facts.
func Score(req model.WorkloadRequest, servers []inventory.ResolvedServer, snap *model.FleetSnapshot) model.PlacementDecision {
	byID := map[string]model.HostFacts{}
	if snap != nil {
		for _, h := range snap.Hosts {
			byID[h.ServerID] = h
		}
	}

	candidates := make([]model.PlacementCandidate, 0, len(servers))
	for _, server := range servers {
		facts, ok := byID[server.ID]
		if !ok {
			facts = model.HostFacts{
				ServerID:         server.ID,
				Name:             server.Name,
				Tags:             server.Tags,
				ExpectedServices: server.ExpectedServices,
				Reachable:        false,
				CollectionErrors: []string{"no live facts for host"},
			}
		}
		candidates = append(candidates, scoreOne(req, server, facts))
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Eligible != candidates[j].Eligible {
			return candidates[i].Eligible
		}
		if candidates[i].Score == candidates[j].Score {
			return candidates[i].ServerID < candidates[j].ServerID
		}
		return candidates[i].Score > candidates[j].Score
	})

	decision := model.PlacementDecision{
		Request:        req,
		Candidates:     candidates,
		NeedsNewServer: true,
	}
	for _, c := range candidates {
		if c.Eligible {
			decision.RecommendedServerID = c.ServerID
			decision.NeedsNewServer = false
			break
		}
	}
	return decision
}

func scoreOne(req model.WorkloadRequest, server inventory.ResolvedServer, facts model.HostFacts) model.PlacementCandidate {
	c := model.PlacementCandidate{
		ServerID:      server.ID,
		Name:          server.Name,
		Eligible:      true,
		RejectReasons: []string{},
		Pros:          []string{},
		Cons:          []string{},
	}

	minMem := req.MinMemoryFreeMB
	if server.Constraints.MinMemoryFreeMb != nil {
		v := int64(*server.Constraints.MinMemoryFreeMb)
		if v > minMem {
			minMem = v
		}
	}
	minDisk := req.MinDiskFreeGB
	if server.Constraints.MinDiskFreeGb != nil && *server.Constraints.MinDiskFreeGb > minDisk {
		minDisk = *server.Constraints.MinDiskFreeGb
	}
	maxLoad := req.MaxLoadPerCore
	if server.Constraints.MaxCpuLoadPerCore != nil {
		if maxLoad <= 0 || *server.Constraints.MaxCpuLoadPerCore < maxLoad {
			maxLoad = *server.Constraints.MaxCpuLoadPerCore
		}
	}

	if !facts.Reachable {
		c.Eligible = false
		c.RejectReasons = append(c.RejectReasons, "host unreachable")
		c.Score = -1000
		return c
	}

	if minMem > 0 && facts.MemoryAvailMB < minMem {
		c.Eligible = false
		c.RejectReasons = append(c.RejectReasons,
			fmt.Sprintf("available memory %d MiB below required %d MiB", facts.MemoryAvailMB, minMem))
	}
	if minDisk > 0 && facts.DiskFreeGB < minDisk {
		c.Eligible = false
		c.RejectReasons = append(c.RejectReasons,
			fmt.Sprintf("free disk %.1f GiB below required %.1f GiB", facts.DiskFreeGB, minDisk))
	}
	if maxLoad > 0 && facts.CPUCores > 0 && facts.LoadPerCore() > maxLoad {
		c.Eligible = false
		c.RejectReasons = append(c.RejectReasons,
			fmt.Sprintf("load per core %.2f above max %.2f", facts.LoadPerCore(), maxLoad))
	}
	if server.Constraints.MaxDiskUsedPercent != nil && facts.DiskUsedPercent > *server.Constraints.MaxDiskUsedPercent {
		c.Eligible = false
		c.RejectReasons = append(c.RejectReasons,
			fmt.Sprintf("disk used %.0f%% above max %.0f%%", facts.DiskUsedPercent, *server.Constraints.MaxDiskUsedPercent))
	}

	score := 50.0
	// Capacity soft scores.
	score += math.Min(float64(facts.MemoryAvailMB)/1024.0, 32) * 2 // up to +64
	score += math.Min(facts.DiskFreeGB, 500) / 10                  // up to +50
	if facts.CPUCores > 0 {
		score += math.Max(0, 20-facts.LoadPerCore()*20)
	}

	workloadTags := toSet(req.Tags)
	serverTags := toSet(server.Tags)

	if _, ok := workloadTags["storage-heavy"]; ok {
		score += math.Min(facts.DiskFreeGB, 200) / 5
		if _, ok := serverTags["storage-heavy"]; ok {
			score += 15
			c.Pros = append(c.Pros, "tagged storage-heavy")
		}
	}
	if _, ok := workloadTags["cpu-heavy"]; ok {
		score += float64(facts.CPUCores) * 2
		if facts.CPUCores > 0 {
			score += math.Max(0, 15-facts.LoadPerCore()*15)
		}
		if _, ok := serverTags["cpu-heavy"]; ok {
			score += 15
			c.Pros = append(c.Pros, "tagged cpu-heavy")
		}
	}
	if _, ok := workloadTags["memory-heavy"]; ok || req.Stateful {
		score += math.Min(float64(facts.MemoryAvailMB)/512.0, 40)
		if _, ok := serverTags["memory-heavy"]; ok {
			score += 10
			c.Pros = append(c.Pros, "tagged memory-heavy")
		}
	}
	if _, ok := workloadTags["public-apps"]; ok {
		if _, ok := serverTags["public-apps"]; ok {
			score += 10
			c.Pros = append(c.Pros, "tagged public-apps")
		}
		if _, ok := serverTags["internal-only"]; ok {
			score -= 20
			c.Cons = append(c.Cons, "tagged internal-only")
		}
	}
	if _, ok := workloadTags["internal-only"]; ok {
		if _, ok := serverTags["internal-only"]; ok {
			score += 10
			c.Pros = append(c.Pros, "tagged internal-only")
		}
	}

	heavyCount := countMemoryHeavy(server.ExpectedServices, facts.Containers)
	if heavyCount > 0 {
		penalty := float64(heavyCount) * 12
		score -= penalty
		c.Cons = append(c.Cons, fmt.Sprintf("already hosts %d memory-sensitive service(s)", heavyCount))
	}

	if facts.HighSwapPressure() {
		score -= 15
		c.Cons = append(c.Cons, fmt.Sprintf("swap pressure (%d/%d MiB used)", facts.SwapUsedMB, facts.SwapTotalMB))
	}
	if facts.RebootRequired {
		score -= 5
		c.Cons = append(c.Cons, "reboot required")
	}
	if len(facts.FailedUnits) > 0 {
		score -= 8
		c.Cons = append(c.Cons, fmt.Sprintf("%d failed systemd unit(s)", len(facts.FailedUnits)))
	}
	if facts.StorageMount != "" {
		c.Pros = append(c.Pros, fmt.Sprintf("scoring disk on %s", facts.StorageMount))
	}

	if facts.MemoryAvailMB >= 4096 {
		c.Pros = append(c.Pros, fmt.Sprintf("%.1f GiB memory available", float64(facts.MemoryAvailMB)/1024.0))
	} else if facts.MemoryAvailMB > 0 && facts.MemoryAvailMB < 2048 {
		c.Cons = append(c.Cons, fmt.Sprintf("only %d MiB memory available", facts.MemoryAvailMB))
	}
	if facts.DiskFreeGB >= 50 {
		c.Pros = append(c.Pros, fmt.Sprintf("%.0f GiB disk free", facts.DiskFreeGB))
	} else if facts.DiskFreeGB > 0 && facts.DiskFreeGB < 20 {
		c.Cons = append(c.Cons, fmt.Sprintf("only %.1f GiB disk free", facts.DiskFreeGB))
	}
	if facts.CPUCores > 0 && facts.LoadPerCore() < 0.4 {
		c.Pros = append(c.Pros, "CPU load is comfortable")
	} else if facts.CPUCores > 0 && facts.LoadPerCore() > 0.75 {
		c.Cons = append(c.Cons, "CPU load is elevated")
	}

	if !c.Eligible {
		score = math.Min(score, 0)
	}
	c.Score = math.Round(score*10) / 10
	return c
}

func countMemoryHeavy(expected []string, containers []model.ContainerFacts) int {
	seen := map[string]struct{}{}
	check := func(name string) {
		lower := strings.ToLower(name)
		for _, hint := range memoryHeavyHints {
			if strings.Contains(lower, hint) {
				seen[hint] = struct{}{}
			}
		}
	}
	for _, s := range expected {
		check(s)
	}
	for _, c := range containers {
		check(c.Name)
		check(c.Image)
	}
	return len(seen)
}

func toSet(items []string) map[string]struct{} {
	out := make(map[string]struct{}, len(items))
	for _, item := range items {
		out[strings.ToLower(strings.TrimSpace(item))] = struct{}{}
	}
	return out
}
