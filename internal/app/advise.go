package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/Rouche01/fleetloom/internal/advise"
	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/place"
	"github.com/Rouche01/fleetloom/internal/summarize"
)

// Headroom polls the fleet and reports usable capacity above constraints.
func (a *App) Headroom(ctx context.Context) (*model.HeadroomReport, error) {
	inv, err := a.loadInventory()
	if err != nil {
		return nil, err
	}
	servers := inventory.ResolveEnabledServers(inv)
	snap := a.collector().CollectFleet(ctx, servers)
	report := advise.BuildHeadroomReport(servers, snap)
	return &report, nil
}

// Rebalance polls the fleet and suggests one advisory container move.
func (a *App) Rebalance(ctx context.Context, includeStateful bool) (*model.RebalanceResult, error) {
	inv, err := a.loadInventory()
	if err != nil {
		return nil, err
	}
	servers := inventory.ResolveEnabledServers(inv)
	snap := a.collector().CollectFleet(ctx, servers)
	result := advise.SuggestRebalance(servers, snap, advise.RebalanceOptions{
		IncludeStateful: includeStateful,
		PlaceOpts:       place.OptionsFromInventory(inv),
	})
	return &result, nil
}

// Maintenance polls the fleet and reports pending reboot/kernel/unit/restart work.
// Optional serverID limits the report to one inventory host.
func (a *App) Maintenance(ctx context.Context, serverID string) (*model.MaintenanceReport, error) {
	inv, err := a.loadInventory()
	if err != nil {
		return nil, err
	}
	servers := inventory.ResolveEnabledServers(inv)
	serverID = strings.TrimSpace(serverID)
	if serverID != "" {
		server, ok := inventory.FindServer(inv, serverID)
		if !ok {
			return nil, fmt.Errorf("unknown server id %q", serverID)
		}
		servers = []inventory.ResolvedServer{server}
	}
	snap := a.collector().CollectFleet(ctx, servers)
	report := advise.BuildMaintenanceReport(servers, snap)
	report.Summary = summarize.Maintenance(report.Hosts)
	return &report, nil
}

// AdviseDeploy polls the fleet and returns a host-grounded deployment brief.
func (a *App) AdviseDeploy(ctx context.Context, req model.WorkloadRequest, hostID string) (*model.DeploymentBrief, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, fmt.Errorf("workload name is required")
	}
	inv, err := a.loadInventory()
	if err != nil {
		return nil, err
	}
	servers := inventory.ResolveEnabledServers(inv)
	snap := a.collector().CollectFleet(ctx, servers)
	brief, err := advise.BuildDeploymentBrief(servers, snap, advise.DeployOptions{
		HostID:    hostID,
		Request:   req,
		PlaceOpts: place.OptionsFromInventory(inv),
	})
	if err != nil {
		return nil, err
	}
	return &brief, nil
}
