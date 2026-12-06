package beszel

import (
	"net"
	"strings"

	"github.com/Rouche01/fleetloom/internal/inventory"
)

// MatchKind describes how an inventory server was linked to a Hub system.
type MatchKind string

const (
	MatchNone     MatchKind = ""
	MatchExplicit MatchKind = "explicit"
	MatchName     MatchKind = "name"
	MatchHost     MatchKind = "host"
)

// ResolveResult is the outcome of ResolveSystemWith.
type ResolveResult struct {
	System System
	Kind   MatchKind
	OK     bool
}

// HostResolver looks up the canonical hostname for an SSH config alias
// (typically via `ssh -G`). It must not contact the remote host.
// Return empty string when the alias cannot be resolved.
type HostResolver func(sshHost string) string

// ResolveOptions tunes ResolveSystemWith. Zero value uses DefaultSSHHostResolver.
type ResolveOptions struct {
	ResolveHost HostResolver
}

// ResolveSystem finds the Beszel system for an inventory server.
//
// Rules (unique hit required at each step; otherwise continue / fail):
//   - Non-beszel telemetry.provider → skip (ok=false).
//   - Explicit telemetry.system → id/name exact, then EqualFold.
//   - Auto name → inventory id/name vs system Name, exact then EqualFold.
//   - Auto host → Hub Host (and short host label) vs ssh.host, ssh -G hostname,
//     and inventory id/name; skip empty and socket paths.
func ResolveSystem(server inventory.ResolvedServer, systems []System) (System, bool) {
	r := ResolveSystemWith(server, systems, ResolveOptions{})
	return r.System, r.OK
}

// ResolveSystemWith is ResolveSystem with injectable host resolution (for tests).
func ResolveSystemWith(server inventory.ResolvedServer, systems []System, opts ResolveOptions) ResolveResult {
	if server.Telemetry != nil {
		provider := strings.TrimSpace(server.Telemetry.Provider)
		if provider != "" && provider != inventory.TelemetryProviderBeszel {
			return ResolveResult{}
		}
		if sys := strings.TrimSpace(server.Telemetry.System); sys != "" {
			return matchExplicit(sys, systems)
		}
	}
	if r := matchAutoName(server.ID, server.Name, systems); r.OK {
		return r
	}
	return matchAutoHost(server, systems, opts.ResolveHost)
}

func matchExplicit(needle string, systems []System) ResolveResult {
	if hit, ok := uniqueSystems(systems, func(s System) bool {
		return s.ID == needle || s.Name == needle
	}); ok {
		return ResolveResult{System: hit, Kind: MatchExplicit, OK: true}
	}
	if hit, ok := uniqueSystems(systems, func(s System) bool {
		return strings.EqualFold(s.ID, needle) || strings.EqualFold(s.Name, needle)
	}); ok {
		return ResolveResult{System: hit, Kind: MatchExplicit, OK: true}
	}
	return ResolveResult{}
}

func matchAutoName(serverID, serverName string, systems []System) ResolveResult {
	names := uniqueNonEmpty(serverID, serverName)
	if len(names) == 0 {
		return ResolveResult{}
	}
	if hit, ok := uniqueSystems(systems, func(s System) bool {
		for _, n := range names {
			if s.Name == n {
				return true
			}
		}
		return false
	}); ok {
		return ResolveResult{System: hit, Kind: MatchName, OK: true}
	}
	if hit, ok := uniqueSystems(systems, func(s System) bool {
		for _, n := range names {
			if strings.EqualFold(s.Name, n) {
				return true
			}
		}
		return false
	}); ok {
		return ResolveResult{System: hit, Kind: MatchName, OK: true}
	}
	return ResolveResult{}
}

func matchAutoHost(server inventory.ResolvedServer, systems []System, resolve HostResolver) ResolveResult {
	if resolve == nil {
		resolve = DefaultSSHHostResolver
	}
	sshHost := strings.TrimSpace(server.SSH.Host)
	var resolved string
	if sshHost != "" {
		resolved = strings.TrimSpace(resolve(sshHost))
	}
	candidates := uniqueNonEmptyFold(server.ID, server.Name, sshHost, resolved)
	if len(candidates) == 0 {
		return ResolveResult{}
	}

	if hit, ok := uniqueSystems(systems, func(s System) bool {
		return hostMatches(s.Host, candidates)
	}); ok {
		return ResolveResult{System: hit, Kind: MatchHost, OK: true}
	}
	return ResolveResult{}
}

func hostMatches(hubHost string, candidates []string) bool {
	hubHost = normalizeHost(hubHost)
	if hubHost == "" || isSocketPath(hubHost) {
		return false
	}
	hubLabels := uniqueNonEmptyFold(hubHost, shortHost(hubHost))
	for _, h := range hubLabels {
		for _, c := range candidates {
			if hostEqual(h, c) {
				return true
			}
		}
	}
	return false
}

func hostEqual(a, b string) bool {
	return strings.EqualFold(normalizeHost(a), normalizeHost(b))
}

func normalizeHost(h string) string {
	h = strings.TrimSpace(h)
	h = strings.TrimSuffix(h, ".")
	return h
}

func isSocketPath(h string) bool {
	return strings.HasPrefix(h, "/")
}

// shortHost returns the first DNS label when host looks like a dotted name
// (not an IP and not a bare label).
func shortHost(h string) string {
	h = normalizeHost(h)
	if h == "" || isSocketPath(h) || net.ParseIP(h) != nil {
		return ""
	}
	if i := strings.IndexByte(h, '.'); i > 0 {
		return h[:i]
	}
	return ""
}

func uniqueSystems(systems []System, pred func(System) bool) (System, bool) {
	var hits []System
	seen := map[string]struct{}{}
	for _, s := range systems {
		if !pred(s) {
			continue
		}
		if _, ok := seen[s.ID]; ok {
			continue
		}
		seen[s.ID] = struct{}{}
		hits = append(hits, s)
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

// uniqueNonEmptyFold dedupes by EqualFold while preserving first-seen casing.
func uniqueNonEmptyFold(vals ...string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, v := range vals {
		v = normalizeHost(v)
		if v == "" {
			continue
		}
		key := strings.ToLower(v)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, v)
	}
	return out
}
