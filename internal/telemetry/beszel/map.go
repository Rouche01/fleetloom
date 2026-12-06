package beszel

import (
	"strings"

	"github.com/Rouche01/fleetloom/internal/inventory"
)

// ResolveSystem finds the Beszel system for an inventory server.
//
// Rules:
//   - If telemetry.provider is set and is not "beszel", skip (ok=false).
//   - If telemetry.system is set, match that string against system id or name (exact).
//   - If telemetry is omitted (or system empty), auto-match when exactly one system
//     has name equal to inventory id or name (case-sensitive).
//   - Zero or multiple candidates → ok=false (caller adds soft unmap issue).
func ResolveSystem(server inventory.ResolvedServer, systems []System) (System, bool) {
	if server.Telemetry != nil {
		provider := strings.TrimSpace(server.Telemetry.Provider)
		if provider != "" && provider != inventory.TelemetryProviderBeszel {
			return System{}, false
		}
		if sys := strings.TrimSpace(server.Telemetry.System); sys != "" {
			return matchExplicit(sys, systems)
		}
	}
	return matchAuto(server.ID, server.Name, systems)
}

func matchExplicit(needle string, systems []System) (System, bool) {
	var hits []System
	for _, s := range systems {
		if s.ID == needle || s.Name == needle {
			hits = append(hits, s)
		}
	}
	if len(hits) == 1 {
		return hits[0], true
	}
	return System{}, false
}

func matchAuto(serverID, serverName string, systems []System) (System, bool) {
	names := uniqueNonEmpty(serverID, serverName)
	if len(names) == 0 {
		return System{}, false
	}
	var hits []System
	seen := map[string]struct{}{}
	for _, s := range systems {
		for _, n := range names {
			if s.Name == n {
				if _, ok := seen[s.ID]; ok {
					continue
				}
				seen[s.ID] = struct{}{}
				hits = append(hits, s)
				break
			}
		}
	}
	if len(hits) == 1 {
		return hits[0], true
	}
	return System{}, false
}

func uniqueNonEmpty(vals ...string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, v := range vals {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}
