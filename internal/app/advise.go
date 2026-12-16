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
	snap := a.collectFleet(ctx, servers)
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
	snap := a.collectFleet(ctx, servers)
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
	snap := a.collectFleet(ctx, servers)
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
	snap := a.collectFleet(ctx, []inventory.ResolvedServer{server})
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
	units, invRules, silentProbes := diagnoseInputsFromServer(server, facts)
	puller := a.DiagnosePuller
	if puller == nil {
		puller = &diagnose.Puller{}
	}
	pull, err := puller.Pull(ctx, server.SSH, since, containers, units)
	if err != nil {
		report := diagnose.BuildReport(diagnose.ReportInput{
			ServerID:      server.ID,
			HostName:      server.Name,
			Since:         since,
			Facts:         facts,
			Selected:      pull.Script.Selected,
			SelectedUnits: pull.Script.SelectedUnits,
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

	in := pull.Parse.MatchInput()
	in.InventoryRules = invRules
	in.SilentUnits = silentProbes
	match := diagnose.Match(in)
	report := diagnose.BuildReport(diagnose.ReportInput{
		ServerID:      server.ID,
		HostName:      server.Name,
		Since:         since,
		Facts:         facts,
		Parse:         pull.Parse,
		Match:         match,
		Selected:      pull.Script.Selected,
		SelectedUnits: pull.Script.SelectedUnits,
	})
	report.Summary = summarize.Diagnose(report)
	return &report, nil
}

func diagnoseInputsFromServer(server inventory.ResolvedServer, facts model.HostFacts) (units []string, rules []diagnose.InventoryLogRule, silent []diagnose.SilentUnitProbe) {
	active := map[string]bool{}
	for _, st := range facts.UnitStatuses {
		if strings.EqualFold(strings.TrimSpace(st.ActiveState), "active") {
			active[strings.TrimSpace(st.Unit)] = true
		}
	}
	for _, eu := range server.ExpectedUnits {
		unit := strings.TrimSpace(eu.Unit)
		if unit == "" {
			continue
		}
		units = append(units, unit)

		var prefixes []string
		if eu.Diagnose != nil {
			prefixes = append(prefixes, eu.Diagnose.Prefixes...)
			rules = append(rules, diagnose.InventoryLogRule{
				Unit:       unit,
				Prefixes:   append([]string(nil), eu.Diagnose.Prefixes...),
				ErrorHints: append([]string(nil), eu.Diagnose.ErrorHints...),
			})
		}
		if eu.Liveness != nil {
			prefixes = append(prefixes, eu.Liveness.Prefixes...)
			if pack, ok := inventory.KnownLivenessProfiles[strings.TrimSpace(eu.Liveness.Profile)]; ok {
				prefixes = append(prefixes, pack...)
			}
		}
		prefixes = uniqueNonEmpty(prefixes)
		if active[unit] && len(prefixes) > 0 {
			silent = append(silent, diagnose.SilentUnitProbe{Unit: unit, Prefixes: prefixes})
		}
	}
	return units, rules, silent
}

func uniqueNonEmpty(in []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// AdviseDeploy polls the fleet and returns a host-grounded deployment brief.
func (a *App) AdviseDeploy(ctx context.Context, req model.WorkloadRequest, hostID string) (*model.DeploymentBrief, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, fmt.Errorf("workload name is required")
	}
	if err := model.ValidateWorkloadRequest(&req, model.WorkloadSourceOpts{}); err != nil {
		return nil, err
	}
	inv, err := a.loadInventory()
	if err != nil {
		return nil, err
	}
	servers := inventory.ResolveEnabledServers(inv)
	snap := a.collectFleet(ctx, servers)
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
