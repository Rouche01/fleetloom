package beszel

import (
	"context"
	"fmt"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/telemetry"
)

// Provider implements telemetry.Provider for a Beszel Hub.
type Provider struct {
	Client *Client
	// ResolveHost overrides DefaultSSHHostResolver for tests; nil uses default.
	ResolveHost HostResolver
}

// Name returns the inventory/provider id.
func (p *Provider) Name() string {
	return inventory.TelemetryProviderBeszel
}

type resolvedClaim struct {
	server inventory.ResolvedServer
	result ResolveResult
}

// Patches authenticates (if needed), lists systems, and fetches recent 1m stats per mapped host.
func (p *Provider) Patches(ctx context.Context, servers []inventory.ResolvedServer, hosts []model.HostFacts) (map[string]telemetry.Patch, []telemetry.HostIssue, error) {
	if p == nil || p.Client == nil {
		return nil, nil, fmt.Errorf("beszel client is not configured")
	}

	reachable := map[string]struct{}{}
	for _, h := range hosts {
		if h.Reachable {
			reachable[h.ServerID] = struct{}{}
		}
	}
	if len(reachable) == 0 {
		return nil, nil, nil
	}

	if err := p.Client.Authenticate(ctx); err != nil {
		return nil, nil, err
	}
	systems, err := p.Client.ListSystems(ctx)
	if err != nil {
		return nil, nil, err
	}

	opts := ResolveOptions{ResolveHost: p.ResolveHost}
	var claims []resolvedClaim
	var issues []telemetry.HostIssue

	for _, server := range servers {
		if _, ok := reachable[server.ID]; !ok {
			continue
		}
		// Explicit non-beszel mapping: skip silently (another provider may own the host).
		if server.Telemetry != nil {
			prov := server.Telemetry.Provider
			if prov != "" && prov != inventory.TelemetryProviderBeszel {
				continue
			}
		}

		res := ResolveSystemWith(server, systems, opts)
		if !res.OK {
			issues = append(issues, telemetry.HostIssue{
				ServerID: server.ID,
				Issue:    unmapIssue(),
			})
			continue
		}
		claims = append(claims, resolvedClaim{server: server, result: res})
	}

	autoCount := map[string]int{}
	for _, c := range claims {
		if c.result.Kind != MatchExplicit {
			autoCount[c.result.System.ID]++
		}
	}

	patches := make(map[string]telemetry.Patch)
	for _, c := range claims {
		sys := c.result.System
		if c.result.Kind != MatchExplicit && autoCount[sys.ID] > 1 {
			issues = append(issues, telemetry.HostIssue{
				ServerID: c.server.ID,
				Issue:    conflictIssue(sys.Name, sys.ID),
			})
			continue
		}

		records, err := p.Client.FetchSystemStats(ctx, sys.ID, StatsQuery{})
		if err != nil {
			issues = append(issues, telemetry.HostIssue{
				ServerID: c.server.ID,
				Issue:    fetchIssue(err.Error()),
			})
			continue
		}
		patch, err := PatchFromStatRecords(sys.ID, records)
		if err != nil {
			issues = append(issues, telemetry.HostIssue{
				ServerID: c.server.ID,
				Issue:    fetchIssue(err.Error()),
			})
			continue
		}
		if patch.Samples == 0 {
			issues = append(issues, telemetry.HostIssue{
				ServerID: c.server.ID,
				Issue:    emptyIssue(),
			})
			continue
		}
		patches[c.server.ID] = patch
	}
	return patches, issues, nil
}

func unmapIssue() model.CollectionIssue {
	return model.NewCollectionIssue(
		telemetry.CodeUnmap,
		model.CollectionSeverityInfo,
		"no beszel system mapping for this host",
		"SSH facts unchanged; Hub metrics not applied",
		"Set servers[].telemetry.system to the Hub system id/name, or rename to match",
		"",
	)
}

func conflictIssue(systemName, systemID string) model.CollectionIssue {
	label := systemName
	if label == "" {
		label = systemID
	}
	return model.NewCollectionIssue(
		telemetry.CodeConflict,
		model.CollectionSeverityWarn,
		"multiple inventory hosts auto-matched Hub system "+label,
		"SSH facts unchanged; Hub metrics not applied for this host",
		"Set servers[].telemetry.system explicitly on each host to disambiguate",
		"",
	)
}

func fetchIssue(detail string) model.CollectionIssue {
	return model.NewCollectionIssue(
		telemetry.CodeFetch,
		model.CollectionSeverityWarn,
		"beszel stats fetch failed",
		"Using SSH snapshot only for this host",
		"Check Hub permissions and that the mapped system exists",
		detail,
	)
}

func emptyIssue() model.CollectionIssue {
	return model.NewCollectionIssue(
		telemetry.CodeEmpty,
		model.CollectionSeverityInfo,
		"beszel returned no recent stats samples",
		"SSH facts unchanged for this host",
		"Confirm the Hub is receiving agent data for this system",
		"",
	)
}
