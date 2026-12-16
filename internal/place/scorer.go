package place

import (
	"fmt"
	"math"
	"sort"
	"strconv"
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
func Score(req model.WorkloadRequest, servers []inventory.ResolvedServer, snap *model.FleetSnapshot, opts Options) model.PlacementDecision {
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
				ExpectedUnits:    expectedUnitNames(server),
				Reachable:        false,
			}
			facts.AppendCollectionIssue(model.NewCollectionIssue(
				"facts.missing",
				model.CollectionSeverityError,
				"no live facts for host",
				"Placement and explain use incomplete host facts",
				"Ensure the host is enabled and included in a live poll (fleetloom status)",
				"",
			))
		} else if len(facts.ExpectedUnits) == 0 {
			// Prefer live/collect facts; fall back to inventory intent for anti-affinity.
			facts.ExpectedUnits = expectedUnitNames(server)
		}
		candidates = append(candidates, scoreOne(req, server, facts, opts))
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

func scoreOne(req model.WorkloadRequest, server inventory.ResolvedServer, facts model.HostFacts, opts Options) model.PlacementCandidate {
	c := model.PlacementCandidate{
		ServerID:       server.ID,
		Name:           server.Name,
		Eligible:       true,
		RejectReasons:  []string{},
		Pros:           []string{},
		Cons:           []string{},
		ScoreBreakdown: []model.ScoreFactor{},
	}

	add := func(category string, delta float64, reason string) {
		if delta == 0 && !strings.HasPrefix(category, "reject") {
			return
		}
		c.ScoreBreakdown = append(c.ScoreBreakdown, model.ScoreFactor{
			Category: category,
			Delta:    math.Round(delta*10) / 10,
			Reason:   reason,
		})
	}
	reject := func(reason string) {
		c.Eligible = false
		c.RejectReasons = append(c.RejectReasons, reason)
		add("reject", 0, reason)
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
		reject("host unreachable")
		c.Score = -1000
		add("base", -1000, "unreachable host floor")
		return c
	}

	serverTags := toSet(server.Tags)
	workloadTags := toSet(req.Tags)

	for _, tag := range req.RequiredTags {
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag == "" {
			continue
		}
		if _, ok := serverTags[tag]; !ok {
			reject(fmt.Sprintf("missing required tag %q", tag))
		}
	}
	for _, tag := range req.ForbiddenTags {
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag == "" {
			continue
		}
		if _, ok := serverTags[tag]; ok {
			reject(fmt.Sprintf("has forbidden tag %q", tag))
		}
	}

	anti := append([]string(nil), req.AntiAffinityServices...)
	for _, policy := range opts.Policies {
		if !policyApplies(policy, req.Tags) {
			continue
		}
		switch policy.Type {
		case inventory.PolicyForbidHostTags:
			for _, tag := range policy.ForbidHostTags {
				tag = strings.ToLower(strings.TrimSpace(tag))
				if tag == "" {
					continue
				}
				if _, ok := serverTags[tag]; ok {
					id := policy.ID
					if id == "" {
						id = inventory.PolicyForbidHostTags
					}
					reject(fmt.Sprintf("policy %s forbids host tag %q", id, tag))
				}
			}
		case inventory.PolicyAntiAffinity:
			anti = append(anti, policy.AntiAffinityServices...)
		}
	}

	systemd := model.IsSystemdRuntime(req)
	for _, svc := range uniqueStrings(anti) {
		if hit, where := antiAffinityHit(facts, svc, systemd); hit {
			if systemd {
				reject(fmt.Sprintf("anti-affinity (systemd): host already has %s %q", where, svc))
			} else {
				reject(fmt.Sprintf("anti-affinity: host already runs %q", svc))
			}
		}
	}

	if minMem > 0 && facts.MemoryAvailMB < minMem {
		reject(fmt.Sprintf("available memory %d MiB below required %d MiB", facts.MemoryAvailMB, minMem))
	}
	if minDisk > 0 && facts.DiskFreeGB < minDisk {
		reject(fmt.Sprintf("free disk %.1f GiB below required %.1f GiB", facts.DiskFreeGB, minDisk))
	}

	demand := req.ExpectedCpuCores
	currentSustained := facts.SustainedLoadPerCore()
	currentPlacement := facts.PlacementLoadPerCore()
	sustainedForGate := currentSustained
	placementForScore := currentPlacement
	if demand > 0 && facts.CPUCores > 0 {
		if demand > float64(facts.CPUCores) {
			reject(fmt.Sprintf("expected %.1f cores exceeds host's %d cores", demand, facts.CPUCores))
		} else {
			perCore := demand / float64(facts.CPUCores)
			sustainedForGate = currentSustained + perCore
			placementForScore = currentPlacement + perCore
		}
	}

	if maxLoad > 0 && facts.CPUCores > 0 && sustainedForGate >= maxLoad {
		var msg string
		if demand > 0 && demand <= float64(facts.CPUCores) {
			msg = fmt.Sprintf(
				"projected sustained %s/core %.2f (now %.2f + %.2f from %.1f cores) at or above max %.2f",
				facts.SustainedLoadWindow(), sustainedForGate, currentSustained,
				demand/float64(facts.CPUCores), demand, maxLoad)
		} else {
			msg = fmt.Sprintf("sustained %s/core %.2f at or above max %.2f (load1/core %.2f, load5/core %.2f)",
				facts.SustainedLoadWindow(), currentSustained, maxLoad,
				facts.LoadPerCore(), facts.Load5PerCore())
		}
		if note := facts.TelemetryLoadNote(); note != "" {
			msg += " (" + note + ")"
		}
		reject(msg)
	}
	if server.Constraints.MaxDiskUsedPercent != nil && facts.DiskUsedPercent > *server.Constraints.MaxDiskUsedPercent {
		reject(fmt.Sprintf("disk used %.0f%% above max %.0f%%", facts.DiskUsedPercent, *server.Constraints.MaxDiskUsedPercent))
	}
	if req.MinCPUCores > 0 && facts.CPUCores > 0 && facts.CPUCores < req.MinCPUCores {
		reject(fmt.Sprintf("cpu cores %d below required %d", facts.CPUCores, req.MinCPUCores))
	}
	occupied := occupiedPorts(facts)
	for _, port := range req.RequiredPorts {
		if _, taken := occupied[port]; taken {
			reject(fmt.Sprintf("required port %d is already in use", port))
		}
	}
	if req.NeedsGPU || req.MinVRAMMB > 0 {
		_, hasGPUTag := serverTags["gpu"]
		if len(facts.GPUs) == 0 && !hasGPUTag {
			reject("GPU required but host has no GPU facts or gpu tag")
		}
		if req.MinVRAMMB > 0 {
			free := maxFreeVRAM(facts)
			if free < req.MinVRAMMB {
				reject(fmt.Sprintf("free VRAM %d MiB below required %d MiB", free, req.MinVRAMMB))
			}
		}
	}

	score := 50.0
	add("base", 50, "baseline score")

	memDelta := math.Min(float64(facts.MemoryAvailMB)/1024.0, 32) * 2
	score += memDelta
	add("memory", memDelta, fmt.Sprintf("%d MiB available", facts.MemoryAvailMB))

	diskDelta := math.Min(facts.DiskFreeGB, 500) / 10
	score += diskDelta
	add("disk", diskDelta, fmt.Sprintf("%.1f GiB free", facts.DiskFreeGB))

	if facts.CPUCores > 0 {
		loadDelta := math.Max(0, 20-placementForScore*20)
		score += loadDelta
		cpuReason := fmt.Sprintf("load1/core %.2f, load5/core %.2f", facts.LoadPerCore(), facts.Load5PerCore())
		if demand > 0 && demand <= float64(facts.CPUCores) {
			cpuReason = fmt.Sprintf(
				"load1/core %.2f, load5/core %.2f → projected placement/core %.2f (+%.2f from %.1f expected cores)",
				facts.LoadPerCore(), facts.Load5PerCore(), placementForScore,
				demand/float64(facts.CPUCores), demand)
		}
		if note := facts.TelemetryLoadNote(); note != "" {
			cpuReason += " (" + note + ")"
		}
		add("cpu", loadDelta, cpuReason)
	}

	if _, ok := workloadTags["storage-heavy"]; ok {
		d := math.Min(facts.DiskFreeGB, 200) / 5
		score += d
		add("tag-storage", d, "storage-heavy workload disk bonus")
		if _, ok := serverTags["storage-heavy"]; ok {
			score += 15
			add("tag-match", 15, "tagged storage-heavy")
			c.Pros = append(c.Pros, "tagged storage-heavy")
		}
	}
	if _, ok := workloadTags["cpu-heavy"]; ok {
		d := float64(facts.CPUCores) * 2
		score += d
		add("tag-cpu", d, "cpu-heavy core bonus")
		if facts.CPUCores > 0 {
			d2 := math.Max(0, 15-placementForScore*15)
			score += d2
			add("tag-cpu", d2, "cpu-heavy load bonus")
		}
		if _, ok := serverTags["cpu-heavy"]; ok {
			score += 15
			add("tag-match", 15, "tagged cpu-heavy")
			c.Pros = append(c.Pros, "tagged cpu-heavy")
		}
	}
	if _, ok := workloadTags["memory-heavy"]; ok || req.Stateful {
		d := math.Min(float64(facts.MemoryAvailMB)/512.0, 40)
		score += d
		add("tag-memory", d, "memory-heavy/stateful bonus")
		if _, ok := serverTags["memory-heavy"]; ok {
			score += 10
			add("tag-match", 10, "tagged memory-heavy")
			c.Pros = append(c.Pros, "tagged memory-heavy")
		}
	}
	if _, ok := workloadTags["public-apps"]; ok {
		if _, ok := serverTags["public-apps"]; ok {
			score += 10
			add("tag-match", 10, "tagged public-apps")
			c.Pros = append(c.Pros, "tagged public-apps")
		}
		if _, ok := serverTags["internal-only"]; ok {
			score -= 20
			add("tag-penalty", -20, "tagged internal-only")
			c.Cons = append(c.Cons, "tagged internal-only")
		}
	}
	if _, ok := workloadTags["internal-only"]; ok {
		if _, ok := serverTags["internal-only"]; ok {
			score += 10
			add("tag-match", 10, "tagged internal-only")
			c.Pros = append(c.Pros, "tagged internal-only")
		}
	}
	if _, ok := workloadTags["gpu"]; ok {
		if _, ok := serverTags["gpu"]; ok {
			score += 12
			add("tag-match", 12, "tagged gpu")
			c.Pros = append(c.Pros, "tagged gpu")
		}
	}

	// Docker compose colocation heuristic — skip for systemd so unit placement
	// is not penalized for unrelated containers on the same host.
	if !systemd {
		heavyCount := countMemoryHeavy(server.ExpectedServices, facts.Containers, opts.MemoryHeavyServices)
		if heavyCount > 0 {
			penalty := float64(heavyCount) * 12
			score -= penalty
			add("colocation", -penalty, fmt.Sprintf("%d memory-sensitive service(s)", heavyCount))
			c.Cons = append(c.Cons, fmt.Sprintf("already hosts %d memory-sensitive service(s)", heavyCount))
		}
	}

	if facts.MemoryPressureActive() {
		score -= 15
		add("memory-pressure", -15, "active memory pressure")
		if facts.MemoryPSIElevated() {
			c.Cons = append(c.Cons, fmt.Sprintf(
				"memory PSI elevated (some.avg10=%.2f)", facts.MemoryPSI.SomeAvg10))
		} else {
			c.Cons = append(c.Cons, fmt.Sprintf("low memory available (%d MiB)", facts.MemoryAvailMB))
		}
	} else if facts.SwapOccupied() {
		score -= 5
		add("swap", -5, fmt.Sprintf("%d/%d MiB swap occupied", facts.SwapUsedMB, facts.SwapTotalMB))
		c.Cons = append(c.Cons, fmt.Sprintf("swap occupied (%d/%d MiB; not active pressure)", facts.SwapUsedMB, facts.SwapTotalMB))
	}
	if facts.CPUPSISustained() {
		score -= 15
		reason := fmt.Sprintf("CPU PSI sustained (some.avg60=%.2f)", facts.CPUPSI.SomeAvg60)
		add("cpu-psi", -15, reason)
		c.Cons = append(c.Cons, reason)
	} else if facts.CPUPSIElevated() {
		score -= 6
		reason := fmt.Sprintf("CPU PSI elevated (some.avg10=%.2f)", facts.CPUPSI.SomeAvg10)
		add("cpu-psi", -6, reason)
		c.Cons = append(c.Cons, reason)
	} else if facts.CPUPSI != nil && facts.CPUCores > 0 && facts.PlacementLoadPerCore() >= 0.5 &&
		facts.CPUPSI.SomeAvg10 < 5 && facts.CPUPSI.SomeAvg60 < 5 {
		c.Cons = append(c.Cons, "load likely I/O wait (CPU PSI low)")
	}
	if facts.RebootRequired {
		score -= 5
		add("host-state", -5, "reboot required")
		c.Cons = append(c.Cons, "reboot required")
	}
	if len(facts.FailedUnits) > 0 {
		score -= 8
		add("host-state", -8, fmt.Sprintf("%d failed systemd unit(s)", len(facts.FailedUnits)))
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
	if facts.CPUCores > 0 && placementForScore < 0.4 {
		c.Pros = append(c.Pros, "CPU load is comfortable")
	} else if facts.CPUCores > 0 && placementForScore > 0.75 {
		c.Cons = append(c.Cons, "CPU load is elevated")
	}
	if note := facts.TelemetryLoadNote(); note != "" {
		c.Pros = append(c.Pros, note)
	}

	if !c.Eligible {
		score = math.Min(score, 0)
		add("eligible-cap", 0, "score capped because host is ineligible")
	}
	c.Score = math.Round(score*10) / 10
	return c
}

func policyApplies(policy inventory.PolicyRule, workloadTags []string) bool {
	if len(policy.WhenWorkloadTags) == 0 {
		return true
	}
	tags := toSet(workloadTags)
	for _, want := range policy.WhenWorkloadTags {
		want = strings.ToLower(strings.TrimSpace(want))
		if _, ok := tags[want]; ok {
			return true
		}
	}
	return false
}

func expectedUnitNames(server inventory.ResolvedServer) []string {
	if len(server.ExpectedUnits) == 0 {
		return nil
	}
	out := make([]string, 0, len(server.ExpectedUnits))
	for _, u := range server.ExpectedUnits {
		name := strings.TrimSpace(u.Unit)
		if name == "" {
			continue
		}
		out = append(out, name)
	}
	return out
}

func hostHasService(facts model.HostFacts, needle string) bool {
	n := strings.ToLower(strings.TrimSpace(needle))
	if n == "" {
		return false
	}
	for _, s := range facts.ExpectedServices {
		if strings.Contains(strings.ToLower(s), n) {
			return true
		}
	}
	for _, c := range facts.Containers {
		if strings.Contains(strings.ToLower(c.Name), n) ||
			strings.Contains(strings.ToLower(c.Image), n) ||
			strings.Contains(strings.ToLower(c.ComposeProject), n) {
			return true
		}
	}
	return false
}

// antiAffinityHit reports whether needle matches a co-located workload.
// For systemd runtime: expectedUnits / intents / active unitStatuses, then
// containers/expectedServices (cross-runtime). For docker: services/containers only.
func antiAffinityHit(facts model.HostFacts, needle string, systemd bool) (bool, string) {
	n := strings.TrimSpace(needle)
	if n == "" {
		return false, ""
	}
	if systemd {
		for _, u := range facts.ExpectedUnits {
			if unitNameMatches(u, n) {
				return true, "expected unit"
			}
		}
		for _, intent := range facts.ExpectedUnitIntents {
			if unitNameMatches(intent.Unit, n) {
				return true, "expected unit"
			}
		}
		for _, st := range facts.UnitStatuses {
			if !unitLooksRunning(st) {
				continue
			}
			if unitNameMatches(st.Unit, n) || unitNameMatches(st.ID, n) {
				return true, "active unit"
			}
		}
		if hostHasService(facts, n) {
			return true, "container/service"
		}
		return false, ""
	}
	if hostHasService(facts, n) {
		return true, "service"
	}
	return false, ""
}

func unitLooksRunning(st model.UnitStatusFacts) bool {
	switch strings.ToLower(strings.TrimSpace(st.ActiveState)) {
	case "active", "activating", "reloading":
		return true
	default:
		return false
	}
}

func unitNameMatches(haystack, needle string) bool {
	h := strings.ToLower(strings.TrimSpace(haystack))
	n := strings.ToLower(strings.TrimSpace(needle))
	if h == "" || n == "" {
		return false
	}
	if strings.Contains(h, n) {
		return true
	}
	hb := unitBaseName(h)
	nb := unitBaseName(n)
	if hb == "" || nb == "" {
		return false
	}
	return hb == nb || strings.Contains(hb, nb)
}

func unitBaseName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, suf := range []string{".service", ".timer", ".socket", ".target", ".path", ".mount"} {
		if strings.HasSuffix(name, suf) {
			return strings.TrimSuffix(name, suf)
		}
	}
	return name
}

func occupiedPorts(facts model.HostFacts) map[int]struct{} {
	out := map[int]struct{}{}
	for _, p := range facts.ListeningPorts {
		if p > 0 {
			out[p] = struct{}{}
		}
	}
	for _, c := range facts.Containers {
		for _, p := range parseContainerPorts(c.Ports) {
			out[p] = struct{}{}
		}
	}
	return out
}

func parseContainerPorts(ports string) []int {
	// Example: 0.0.0.0:8080->80/tcp,:::443->443/tcp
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

func maxFreeVRAM(facts model.HostFacts) int64 {
	var best int64
	for _, g := range facts.GPUs {
		if g.VRAMFreeMB > best {
			best = g.VRAMFreeMB
		}
	}
	return best
}

func countMemoryHeavy(expected []string, containers []model.ContainerFacts, overrides []string) int {
	hints := memoryHeavyHints
	if len(overrides) > 0 {
		hints = overrides
	}
	seen := map[string]struct{}{}
	check := func(name string) {
		lower := strings.ToLower(name)
		for _, hint := range hints {
			h := strings.ToLower(strings.TrimSpace(hint))
			if h == "" {
				continue
			}
			if strings.Contains(lower, h) {
				seen[h] = struct{}{}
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

func uniqueStrings(in []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		key := strings.ToLower(s)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, s)
	}
	return out
}
