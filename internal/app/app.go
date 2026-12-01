package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Rouche01/fleetloom/internal/analyze"
	"github.com/Rouche01/fleetloom/internal/collect"
	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/place"
	"github.com/Rouche01/fleetloom/internal/summarize"
)

// App wires inventory loading, collection, placement, and summaries.
type App struct {
	InventoryPath string
	Collector     *collect.Collector
}

// New creates an App with the default SSH collector (30s disk-backed cache).
func New(inventoryPath string) *App {
	return NewWithCacheTTL(inventoryPath, collect.DefaultCacheTTL())
}

// NewWithCacheTTL creates an App whose collector uses the given snapshot cache TTL.
// Non-positive TTL disables caching.
func NewWithCacheTTL(inventoryPath string, ttl time.Duration) *App {
	return &App{
		InventoryPath: inventoryPath,
		Collector:     collect.NewWithTTL(ttl),
	}
}

func (a *App) loadInventory() (*inventory.Inventory, error) {
	path := a.InventoryPath
	if path == "" {
		path = "servers.json"
	}
	return inventory.Load(path)
}

func (a *App) collector() *collect.Collector {
	if a.Collector != nil {
		return a.Collector
	}
	return collect.New()
}

// Status polls the fleet and returns structured facts plus a human summary.
func (a *App) Status(ctx context.Context) (*model.FleetStatus, error) {
	inv, err := a.loadInventory()
	if err != nil {
		return nil, err
	}
	servers := inventory.ResolveEnabledServers(inv)
	snap := a.collector().CollectFleet(ctx, servers)
	drift := analyze.DetectDrift(*snap)
	snap.Drift = drift
	return &model.FleetStatus{
		Summary:  summarize.Fleet(*snap),
		Snapshot: *snap,
		Drift:    drift,
	}, nil
}

// Place scores enabled hosts for a workload request.
func (a *App) Place(ctx context.Context, req model.WorkloadRequest) (*model.PlacementDecision, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, fmt.Errorf("workload name is required")
	}
	inv, err := a.loadInventory()
	if err != nil {
		return nil, err
	}
	servers := inventory.ResolveEnabledServers(inv)
	snap := a.collector().CollectFleet(ctx, servers)
	decision := place.Score(req, servers, snap)
	decision.Summary = summarize.Placement(decision)
	return &decision, nil
}

// ListServers returns configured servers, optionally enriched with a live poll.
func (a *App) ListServers(ctx context.Context, live bool) (*model.ListServersResult, error) {
	inv, err := a.loadInventory()
	if err != nil {
		return nil, err
	}
	resolved := inventory.ResolveServers(inv)
	listings := make([]model.ServerListing, 0, len(resolved))

	var byID map[string]model.HostFacts
	if live {
		enabled := inventory.ResolveEnabledServers(inv)
		snap := a.collector().CollectFleet(ctx, enabled)
		byID = make(map[string]model.HostFacts, len(snap.Hosts))
		for _, h := range snap.Hosts {
			byID[h.ServerID] = h
		}
	}

	for _, s := range resolved {
		item := model.ServerListing{
			ID:               s.ID,
			Name:             s.Name,
			SSHHost:          s.SSH.Host,
			Tags:             append([]string(nil), s.Tags...),
			ExpectedServices: append([]string(nil), s.ExpectedServices...),
			Enabled:          s.Enabled,
			Notes:            s.Notes,
		}
		if h, ok := byID[s.ID]; ok {
			reachable := h.Reachable
			item.Reachable = &reachable
			if h.Reachable {
				mem := h.MemoryAvailMB
				disk := h.DiskFreeGB
				item.MemoryAvailMB = &mem
				item.DiskFreeGB = &disk
			}
		}
		listings = append(listings, item)
	}

	return &model.ListServersResult{
		Summary: summarize.ListServers(listings),
		Servers: listings,
	}, nil
}
