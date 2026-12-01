package app

import (
	"context"

	"github.com/Rouche01/fleetloom/internal/advise"
	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/place"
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
