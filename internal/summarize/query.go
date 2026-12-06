package summarize

import (
	"fmt"
	"strings"

	"github.com/Rouche01/fleetloom/internal/model"
)

// Host builds a short deep-dive summary for one server.
func Host(detail model.HostDetail) string {
	name := detail.Name
	if name == "" {
		name = detail.ServerID
	}
	if !detail.Facts.Reachable {
		return fmt.Sprintf("%s is unreachable.", name)
	}
	parts := []string{fmt.Sprintf("%s: %d MiB mem free, %.1f GiB disk free, load1 %.2f",
		name, detail.Facts.MemoryAvailMB, detail.Facts.DiskFreeGB, detail.Facts.Load1)}
	if note := detail.Facts.TelemetryLoadNote(); note != "" {
		parts = append(parts, note)
	}
	if detail.Headroom.MemoryAboveMinMB >= 0 {
		parts = append(parts, fmt.Sprintf("%d MiB above memory floor", detail.Headroom.MemoryAboveMinMB))
	} else {
		parts = append(parts, fmt.Sprintf("%d MiB below memory floor", -detail.Headroom.MemoryAboveMinMB))
	}
	if len(detail.Drift) > 0 {
		parts = append(parts, fmt.Sprintf("%d drift finding(s)", len(detail.Drift)))
	}
	if issue, ok := PrimaryDegradingIssue(detail.Facts); ok {
		brief := FormatIssueBrief(issue)
		if hint := strings.TrimSpace(issue.Hint); hint != "" {
			parts = append(parts, fmt.Sprintf("degraded: %s (%s)", brief, hint))
		} else {
			parts = append(parts, fmt.Sprintf("degraded: %s", brief))
		}
	}
	running := 0
	for _, c := range detail.Facts.Containers {
		if strings.EqualFold(c.State, "running") || strings.HasPrefix(strings.ToLower(c.Status), "up") {
			running++
		}
	}
	parts = append(parts, fmt.Sprintf("%d/%d containers running", running, len(detail.Facts.Containers)))
	return capitalize(strings.Join(parts, "; ")) + "."
}

// Find summarizes service search hits.
func Find(result model.FindResult) string {
	if len(result.Matches) == 0 {
		return fmt.Sprintf("No matches for %q.", result.Query)
	}
	hosts := map[string]struct{}{}
	for _, m := range result.Matches {
		hosts[m.ServerID] = struct{}{}
	}
	return fmt.Sprintf("Found %d match(es) for %q across %d host(s).", len(result.Matches), result.Query, len(hosts))
}

// Compare summarizes a side-by-side host comparison.
func Compare(result model.CompareResult) string {
	if len(result.Hosts) == 0 {
		return "No hosts to compare."
	}
	bestMem := result.Hosts[0]
	bestDisk := result.Hosts[0]
	for _, h := range result.Hosts[1:] {
		if h.MemoryAvailMB > bestMem.MemoryAvailMB {
			bestMem = h
		}
		if h.DiskFreeGB > bestDisk.DiskFreeGB {
			bestDisk = h
		}
	}
	return fmt.Sprintf("Compared %d hosts; most free memory on %s (%d MiB); most free disk on %s (%.1f GiB).",
		len(result.Hosts), bestMem.Name, bestMem.MemoryAvailMB, bestDisk.Name, bestDisk.DiskFreeGB)
}
