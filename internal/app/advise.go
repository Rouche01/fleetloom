package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Rouche01/fleetloom/internal/advise"
	"github.com/Rouche01/fleetloom/internal/diagnose"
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

// Diagnose polls one host for capacity context (via the collector cache) and
// pulls a capped log window for signature-based findings.
func (a *App) Diagnose(ctx context.Context, serverID string, since time.Duration) (*model.DiagnoseReport, error) {
	serverID = strings.TrimSpace(serverID)
	if serverID == "" {
		return nil, fmt.Errorf("server id is required")
	}
	inv, err := a.loadInventory()
	if err != nil {
		return nil, err
	}
	server, ok := inventory.FindServer(inv, serverID)
	if !ok {
		return nil, fmt.Errorf("unknown server id %q", serverID)
	}

	since = diagnose.NormalizeSince(since)
	snap := a.collector().CollectFleet(ctx, []inventory.ResolvedServer{server})
	facts := model.HostFacts{
		ServerID:  server.ID,
		Name:      server.Name,
		Reachable: false,
	}
	for _, h := range snap.Hosts {
		if h.ServerID == server.ID {
			facts = h
			break
		}
	}

	if !facts.Reachable {
		report := diagnose.BuildReport(diagnose.ReportInput{
			ServerID: server.ID,
			HostName: server.Name,
			Since:    since,
			Facts:    facts,
		})
		report.Summary = summarize.Diagnose(report)
		return &report, nil
	}

	containers := diagnose.UnhealthyContainerNames(facts)
	puller := a.DiagnosePuller
	if puller == nil {
		puller = &diagnose.Puller{}
	}
	pull, err := puller.Pull(ctx, server.SSH, since, containers)
	if err != nil {
		report := diagnose.BuildReport(diagnose.ReportInput{
			ServerID: server.ID,
			HostName: server.Name,
			Since:    since,
			Facts:    facts,
			Selected: pull.Script.Selected,
			Parse: diagnose.ParseResult{
				Issues: []model.CollectionIssue{
					model.NewCollectionIssue(
						"diagnose.ssh.failed", model.CollectionSeverityError,
						"diagnose SSH pull failed",
						"no log findings are available",
						"Check SSH/Tailscale connectivity; run fleetloom doctor",
						err.Error(),
					),
				},
			},
		})
		report.Summary = summarize.Diagnose(report)
		return &report, nil
	}

	match := diagnose.Match(pull.Parse.MatchInput())
	report := diagnose.BuildReport(diagnose.ReportInput{
		ServerID: server.ID,
		HostName: server.Name,
		Since:    since,
		Facts:    facts,
		Parse:    pull.Parse,
		Match:    match,
		Selected: pull.Script.Selected,
	})
	report.Summary = summarize.Diagnose(report)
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
