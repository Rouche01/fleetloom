package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Rouche01/fleetloom/internal/analyze"
	"github.com/Rouche01/fleetloom/internal/collect"
	"github.com/Rouche01/fleetloom/internal/diagnose"
	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/place"
	"github.com/Rouche01/fleetloom/internal/summarize"
	"github.com/Rouche01/fleetloom/internal/telemetry"
	"github.com/Rouche01/fleetloom/internal/telemetry/beszel"
)

// App wires inventory loading, collection, placement, and summaries.
type App struct {
	InventoryPath string
	// Inventory, when non-nil, is used instead of loading InventoryPath from disk
	// (e.g. bundled demo mode).
	Inventory *inventory.Inventory
	Collector *collect.Collector
	// DiagnosePuller, when non-nil, is used by Diagnose (tests / demo fixtures).
	DiagnosePuller *diagnose.Puller
	// TelemetryProviders, when non-nil, replaces beszel.ProvidersFromConfig
	// (including an empty slice for SSH-only tests).
	TelemetryProviders []telemetry.Provider
	// HubSetupOverride, when non-nil, replaces live Hub login/mapping probes in Doctor.
	HubSetupOverride *HubSetup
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
	if a.Inventory != nil {
		return a.Inventory, nil
	}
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

// collectFleet polls hosts over SSH then optionally enriches with Hub telemetry.
// Telemetry failures are soft (collectionIssues); the SSH snapshot is always kept.
func (a *App) collectFleet(ctx context.Context, servers []inventory.ResolvedServer) *model.FleetSnapshot {
	snap := a.collector().CollectFleet(ctx, servers)
	providers, err := a.resolveTelemetryProviders()
	if err != nil {
		issue := model.NewCollectionIssue(
			telemetry.CodeHub,
			model.CollectionSeverityWarn,
			"telemetry configuration error",
			"Using SSH snapshot only; historical enrichment skipped",
			"Run fleetloom telemetry status / login, or unset invalid FLEETLOOM_BESZEL_* env vars",
			err.Error(),
		)
		for i := range snap.Hosts {
			if snap.Hosts[i].Reachable {
				snap.Hosts[i].AppendCollectionIssue(issue)
			}
		}
		return snap
	}
	telemetry.Enrich(ctx, servers, snap, providers)
	return snap
}

func (a *App) resolveTelemetryProviders() ([]telemetry.Provider, error) {
	if a.TelemetryProviders != nil {
		return a.TelemetryProviders, nil
	}
	return beszel.ProvidersFromConfig()
}

// Status polls the fleet and returns structured facts plus a human summary.
func (a *App) Status(ctx context.Context) (*model.FleetStatus, error) {
	inv, err := a.loadInventory()
	if err != nil {
		return nil, err
	}
	servers := inventory.ResolveEnabledServers(inv)
	snap := a.collectFleet(ctx, servers)
	drift := analyze.DetectDrift(*snap)
	snap.Drift = drift
	policies := analyze.AuditPolicies(servers, *snap, inv.Policies)
	return &model.FleetStatus{
		Summary:  summarize.Fleet(*snap),
		Snapshot: *snap,
		Drift:    drift,
		Policies: policies,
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
	snap := a.collectFleet(ctx, servers)
	decision := place.Score(req, servers, snap, place.OptionsFromInventory(inv))
	decision.Summary = summarize.Placement(decision)
	return &decision, nil
}

// PlaceBatch sequentially places multiple workloads against a virtualized snapshot.
func (a *App) PlaceBatch(ctx context.Context, reqs []model.WorkloadRequest) (*model.BatchPlacementResult, error) {
	if len(reqs) == 0 {
		return nil, fmt.Errorf("at least one workload is required")
	}
	for i, req := range reqs {
		if strings.TrimSpace(req.Name) == "" {
			return nil, fmt.Errorf("workload[%d]: name is required", i)
		}
	}
	inv, err := a.loadInventory()
	if err != nil {
		return nil, err
	}
	servers := inventory.ResolveEnabledServers(inv)
	snap := a.collectFleet(ctx, servers)
	result := place.ScoreBatch(reqs, servers, snap, place.OptionsFromInventory(inv))
	for i := range result.Steps {
		result.Steps[i].Summary = summarize.Placement(result.Steps[i])
	}
	return &result, nil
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
		snap := a.collectFleet(ctx, enabled)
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

// Doctor validates inventory and probes SSH/tooling/Docker on enabled hosts.
func (a *App) Doctor(ctx context.Context) (*model.DoctorResult, error) {
	inv, err := a.loadInventory()
	if err != nil {
		checks := []model.DoctorCheck{{
			ID:      "inventory",
			Status:  model.DoctorFail,
			Level:   model.DoctorLevelRequired,
			Message: err.Error(),
			Hint:    "Fix servers.json (version, ids, ssh.host, tags) then re-run fleetloom doctor.",
		}}
		return &model.DoctorResult{
			Summary: summarize.Doctor(checks),
			Checks:  checks,
		}, nil
	}

	checks := []model.DoctorCheck{{
		ID:      "inventory",
		Status:  model.DoctorPass,
		Level:   model.DoctorLevelRequired,
		Message: fmt.Sprintf("inventory OK (%d server(s))", len(inv.Servers)),
	}}

	servers := inventory.ResolveEnabledServers(inv)
	if len(servers) == 0 {
		checks = append(checks, model.DoctorCheck{
			ID:      "hosts",
			Status:  model.DoctorWarn,
			Level:   model.DoctorLevelRequired,
			Message: "no enabled servers to probe",
			Hint:    "Set enabled: true on at least one server in servers.json.",
		})
		checks = append(checks, SetupRecommendationChecks(inv, servers, a.resolveHubSetup(ctx, servers))...)
		return &model.DoctorResult{
			Summary: summarize.Doctor(checks),
			Checks:  checks,
		}, nil
	}

	c := a.collector()
	for _, server := range servers {
		probe := c.ProbeDoctor(ctx, server)
		checks = append(checks, collect.HostDoctorChecks(server, probe)...)
	}
	checks = append(checks, SetupRecommendationChecks(inv, servers, a.resolveHubSetup(ctx, servers))...)

	return &model.DoctorResult{
		Summary: summarize.Doctor(checks),
		Checks:  checks,
	}, nil
}

func (a *App) resolveHubSetup(ctx context.Context, servers []inventory.ResolvedServer) HubSetup {
	if a.HubSetupOverride != nil {
		return *a.HubSetupOverride
	}

	store := beszel.CredsStore{}
	creds, enabled, err := store.Resolve()
	if err != nil {
		return HubSetup{Configured: false, Error: err.Error()}
	}
	if !enabled {
		return HubSetup{Configured: false}
	}

	hub := HubSetup{Configured: true, URL: creds.URL}
	client, err := beszel.NewClient(creds.URL, creds.Email, creds.Password, beszel.Options{})
	if err != nil {
		hub.Error = err.Error()
		return hub
	}
	if err := client.Authenticate(ctx); err != nil {
		hub.Error = err.Error()
		return hub
	}
	systems, err := client.ListSystems(ctx)
	if err != nil {
		hub.Error = err.Error()
		return hub
	}
	report := beszel.BuildMappingReport(beszel.ReportInput{
		Servers:    servers,
		Systems:    systems,
		Configured: true,
		HubURL:     creds.URL,
	})
	hub.Report = &report
	return hub
}
