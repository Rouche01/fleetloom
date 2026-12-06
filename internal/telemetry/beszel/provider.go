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
}

// Name returns the inventory/provider id.
func (p *Provider) Name() string {
	return inventory.TelemetryProviderBeszel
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

	patches := make(map[string]telemetry.Patch)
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

		sys, ok := ResolveSystem(server, systems)
		if !ok {
			issues = append(issues, telemetry.HostIssue{
				ServerID: server.ID,
				Issue:    unmapIssue(),
			})
			continue
		}

		records, err := p.Client.FetchSystemStats(ctx, sys.ID, StatsQuery{})
		if err != nil {
			issues = append(issues, telemetry.HostIssue{
				ServerID: server.ID,
				Issue:    fetchIssue(err.Error()),
			})
			continue
		}
		patch, err := PatchFromStatRecords(sys.ID, records)
		if err != nil {
			issues = append(issues, telemetry.HostIssue{
				ServerID: server.ID,
				Issue:    fetchIssue(err.Error()),
			})
			continue
		}
		if patch.Samples == 0 {
			issues = append(issues, telemetry.HostIssue{
				ServerID: server.ID,
				Issue:    emptyIssue(),
			})
			continue
		}
		patches[server.ID] = patch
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
