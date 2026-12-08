package advise

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
)

var profileTags = []string{
	"storage-heavy",
	"memory-heavy",
	"cpu-heavy",
	"public-apps",
	"internal-only",
	"gpu",
}

// HostHeadroom computes usable capacity above configured constraints.
func HostHeadroom(facts model.HostFacts, c inventory.ResourceConstraints) model.HostHeadroom {
	h := model.HostHeadroom{LoadPerCore: facts.LoadPerCore(), Load5PerCore: facts.Load5PerCore()}
	if c.MinMemoryFreeMb != nil {
		h.MinMemoryFreeMB = int64(*c.MinMemoryFreeMb)
	}
	if c.MinDiskFreeGb != nil {
		h.MinDiskFreeGB = *c.MinDiskFreeGb
	}
	if c.MaxCpuLoadPerCore != nil {
		h.MaxCpuLoadPerCore = *c.MaxCpuLoadPerCore
	}
	if c.MaxDiskUsedPercent != nil {
		h.MaxDiskUsedPercent = *c.MaxDiskUsedPercent
	}
	if facts.Reachable {
		h.MemoryAboveMinMB = facts.MemoryAvailMB - h.MinMemoryFreeMB
		h.DiskAboveMinGB = facts.DiskFreeGB - h.MinDiskFreeGB
	}
	return h
}

// UnderPressure reports whether a host is past safe capacity signals.
// Swap occupancy alone is not treated as pressure when MemAvailable is healthy
// and memory PSI is quiet (stale cold pages after reclaim are common).
func UnderPressure(facts model.HostFacts, c inventory.ResourceConstraints) (bool, []string) {
	if !facts.Reachable {
		return false, nil
	}
	var reasons []string
	h := HostHeadroom(facts, c)
	if h.MemoryAboveMinMB < 0 || facts.LowMemoryAvailable() {
		reasons = append(reasons, fmt.Sprintf("memory headroom %d MiB", h.MemoryAboveMinMB))
	}
	if facts.MemoryPSIElevated() {
		psi := facts.MemoryPSI
		reasons = append(reasons, fmt.Sprintf(
			"memory PSI some.avg10=%.2f full.avg10=%.2f", psi.SomeAvg10, psi.FullAvg10))
	}
	if h.DiskAboveMinGB < 0 || facts.HighDiskUtilization(h.MinDiskFreeGB) {
		reasons = append(reasons, fmt.Sprintf("disk headroom %.1f GiB (used %.0f%%)", h.DiskAboveMinGB, facts.DiskUsedPercent))
	}
	if facts.CPUCores > 0 {
		maxLoad := 0.85
		if c.MaxCpuLoadPerCore != nil && *c.MaxCpuLoadPerCore > 0 {
			maxLoad = *c.MaxCpuLoadPerCore
		}
		if sustained := facts.SustainedLoadPerCore(); sustained >= maxLoad {
			msg := fmt.Sprintf("%s/core %.2f", facts.SustainedLoadWindow(), sustained)
			if note := facts.TelemetryLoadNote(); note != "" {
				msg += " (" + note + ")"
			}
			reasons = append(reasons, msg)
		}
	}
	if facts.CPUPSISustained() {
		reasons = append(reasons, fmt.Sprintf("cpu PSI some.avg60=%.2f", facts.CPUPSI.SomeAvg60))
	}
	return len(reasons) > 0, reasons
}

// BuildHeadroomReport aggregates per-host and per-tag-profile usable headroom.
func BuildHeadroomReport(servers []inventory.ResolvedServer, snap *model.FleetSnapshot) model.HeadroomReport {
	byID := map[string]model.HostFacts{}
	if snap != nil {
		for _, h := range snap.Hosts {
			byID[h.ServerID] = h
		}
	}

	hosts := make([]model.HostHeadroomRow, 0, len(servers))
	for _, server := range servers {
		facts, ok := byID[server.ID]
		if !ok {
			facts = model.HostFacts{
				ServerID:  server.ID,
				Name:      server.Name,
				Tags:      server.Tags,
				Reachable: false,
			}
		}
		hr := HostHeadroom(facts, server.Constraints)
		pressured, reasons := UnderPressure(facts, server.Constraints)
		hosts = append(hosts, model.HostHeadroomRow{
			ServerID:        server.ID,
			Name:            server.Name,
			Tags:            append([]string(nil), server.Tags...),
			Reachable:       facts.Reachable,
			MemoryAvailMB:   facts.MemoryAvailMB,
			DiskFreeGB:      facts.DiskFreeGB,
			CPUCores:        facts.CPUCores,
			Headroom:        hr,
			UnderPressure:   pressured,
			PressureReasons: reasons,
		})
	}
	sort.Slice(hosts, func(i, j int) bool { return hosts[i].ServerID < hosts[j].ServerID })

	profiles := buildProfiles(hosts)
	advice := nextServerAdvice(hosts, profiles)
	report := model.HeadroomReport{
		Hosts:      hosts,
		Profiles:   profiles,
		NextServer: advice,
	}
	report.Summary = summarizeHeadroom(report)
	return report
}

func buildProfiles(hosts []model.HostHeadroomRow) []model.TagProfileHeadroom {
	out := make([]model.TagProfileHeadroom, 0, len(profileTags))
	for _, tag := range profileTags {
		var rows []model.HostHeadroomRow
		for _, h := range hosts {
			if !h.Reachable {
				continue
			}
			if hasTag(h.Tags, tag) {
				rows = append(rows, h)
			}
		}
		if len(rows) == 0 {
			continue
		}
		p := model.TagProfileHeadroom{Tag: tag, HostCount: len(rows)}
		p.MinMemoryAboveMinMB = math.MaxInt64
		p.MinDiskAboveMinGB = math.MaxFloat64
		saturatedCount := 0
		for _, h := range rows {
			mem := h.Headroom.MemoryAboveMinMB
			disk := h.Headroom.DiskAboveMinGB
			if mem > 0 {
				p.TotalMemoryAboveMinMB += mem
			}
			if disk > 0 {
				p.TotalDiskAboveMinGB += disk
			}
			if mem < p.MinMemoryAboveMinMB {
				p.MinMemoryAboveMinMB = mem
			}
			if disk < p.MinDiskAboveMinGB {
				p.MinDiskAboveMinGB = disk
			}
			if mem <= 0 || disk <= 0 || h.UnderPressure {
				saturatedCount++
			}
		}
		if p.MinMemoryAboveMinMB == math.MaxInt64 {
			p.MinMemoryAboveMinMB = 0
		}
		if p.MinDiskAboveMinGB == math.MaxFloat64 {
			p.MinDiskAboveMinGB = 0
		}
		// Saturated when every reachable host in the profile is tight.
		p.Saturated = saturatedCount == len(rows)
		out = append(out, p)
	}
	return out
}

func nextServerAdvice(hosts []model.HostHeadroomRow, profiles []model.TagProfileHeadroom) *model.NextServerAdvice {
	var saturated []string
	for _, p := range profiles {
		if p.Saturated {
			saturated = append(saturated, p.Tag)
		}
	}
	if len(saturated) == 0 {
		// Also advise when all reachable hosts are under pressure.
		reachable, stressed := 0, 0
		for _, h := range hosts {
			if !h.Reachable {
				continue
			}
			reachable++
			if h.UnderPressure || h.Headroom.MemoryAboveMinMB <= 0 || h.Headroom.DiskAboveMinGB <= 0 {
				stressed++
			}
		}
		if reachable == 0 || stressed < reachable {
			return nil
		}
		saturated = []string{"fleet-wide"}
	}

	advice := &model.NextServerAdvice{
		Needed:            true,
		SaturatedProfiles: saturated,
		SuggestedTags:     append([]string(nil), saturated...),
		MinMemoryMB:       4096,
		MinDiskGB:         40,
		MinCPUCores:       4,
	}
	for _, h := range hosts {
		if !h.Reachable {
			continue
		}
		relevant := false
		for _, tag := range saturated {
			if tag == "fleet-wide" || hasTag(h.Tags, tag) {
				relevant = true
				break
			}
		}
		if !relevant {
			continue
		}
		needMem := h.Headroom.MinMemoryFreeMB + 2048
		if needMem > advice.MinMemoryMB {
			advice.MinMemoryMB = needMem
		}
		needDisk := h.Headroom.MinDiskFreeGB + 20
		if hasTag(h.Tags, "storage-heavy") {
			needDisk = h.Headroom.MinDiskFreeGB + 50
		}
		if needDisk > advice.MinDiskGB {
			advice.MinDiskGB = needDisk
		}
		if h.CPUCores > advice.MinCPUCores {
			advice.MinCPUCores = h.CPUCores
		}
	}
	advice.Reason = fmt.Sprintf("saturated profile(s): %s; size next host above current floors with spare headroom",
		strings.Join(saturated, ", "))
	// Strip fleet-wide from suggested tags if present.
	clean := advice.SuggestedTags[:0]
	for _, t := range advice.SuggestedTags {
		if t != "fleet-wide" {
			clean = append(clean, t)
		}
	}
	advice.SuggestedTags = clean
	return advice
}

func summarizeHeadroom(r model.HeadroomReport) string {
	reachable := 0
	stressed := 0
	for _, h := range r.Hosts {
		if !h.Reachable {
			continue
		}
		reachable++
		if h.UnderPressure {
			stressed++
		}
	}
	parts := []string{fmt.Sprintf("%d reachable host(s)", reachable)}
	if stressed > 0 {
		parts = append(parts, fmt.Sprintf("%d under pressure", stressed))
	} else {
		parts = append(parts, "none under immediate pressure")
	}
	var sat []string
	for _, p := range r.Profiles {
		if p.Saturated {
			sat = append(sat, p.Tag)
		}
	}
	if len(sat) > 0 {
		parts = append(parts, "saturated profiles: "+strings.Join(sat, ", "))
	}
	if r.NextServer != nil && r.NextServer.Needed {
		parts = append(parts, fmt.Sprintf("consider next server ≥%d MiB RAM, ≥%.0f GiB disk, ≥%d cores",
			r.NextServer.MinMemoryMB, r.NextServer.MinDiskGB, r.NextServer.MinCPUCores))
	}
	s := strings.Join(parts, "; ")
	if s == "" {
		return "No headroom data."
	}
	return strings.ToUpper(s[:1]) + s[1:] + "."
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
