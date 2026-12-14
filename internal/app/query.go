package app

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/Rouche01/fleetloom/internal/advise"
	"github.com/Rouche01/fleetloom/internal/analyze"
	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/summarize"
)

// Host returns a deep-dive for one inventory server.
func (a *App) Host(ctx context.Context, serverID string) (*model.HostDetail, error) {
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

	enabled := inventory.ResolveEnabledServers(inv)
	snap := a.collectFleet(ctx, enabled)
	var facts model.HostFacts
	found := false
	for _, h := range snap.Hosts {
		if strings.EqualFold(h.ServerID, server.ID) {
			facts = h
			found = true
			break
		}
	}
	if !found {
		expectedUnits := make([]string, 0, len(server.ExpectedUnits))
		for _, u := range server.ExpectedUnits {
			if name := strings.TrimSpace(u.Unit); name != "" {
				expectedUnits = append(expectedUnits, name)
			}
		}
		facts = model.HostFacts{
			ServerID:         server.ID,
			Name:             server.Name,
			Tags:             append([]string(nil), server.Tags...),
			ExpectedServices: append([]string(nil), server.ExpectedServices...),
			ExpectedUnits:    expectedUnits,
			Reachable:        false,
		}
		facts.AppendCollectionIssue(model.NewCollectionIssue(
			"facts.missing",
			model.CollectionSeverityError,
			"host was not included in the live poll (disabled or unreachable)",
			"Placement and explain use incomplete host facts",
			"Ensure the host is enabled and included in a live poll (fleetloom status)",
			"",
		))
	}

	driftAll := analyze.DetectDrift(model.FleetSnapshot{Hosts: []model.HostFacts{facts}})
	detail := model.HostDetail{
		ServerID:      server.ID,
		Name:          server.Name,
		SSHHost:       server.SSH.Host,
		Tags:          append([]string(nil), server.Tags...),
		Enabled:       server.Enabled,
		Notes:         server.Notes,
		Constraints:   constraintsMap(server.Constraints),
		Facts:         facts,
		Headroom:      advise.HostHeadroom(facts, server.Constraints),
		Drift:         driftAll,
		ComposeGroups: groupByCompose(facts.Containers),
	}
	detail.Summary = summarize.Host(detail)
	return &detail, nil
}

// Find locates services/containers/ports across the live fleet.
func (a *App) Find(ctx context.Context, query string) (*model.FindResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("query is required")
	}
	inv, err := a.loadInventory()
	if err != nil {
		return nil, err
	}
	servers := inventory.ResolveEnabledServers(inv)
	snap := a.collectFleet(ctx, servers)
	needle := strings.ToLower(query)
	portQuery, portErr := strconv.Atoi(query)

	var matches []model.FindMatch
	for _, h := range snap.Hosts {
		hostName := h.Name
		if hostName == "" {
			hostName = h.ServerID
		}
		for _, svc := range h.ExpectedServices {
			if strings.Contains(strings.ToLower(svc), needle) {
				matches = append(matches, model.FindMatch{
					ServerID:  h.ServerID,
					HostName:  hostName,
					MatchType: "expected_service",
					Match:     svc,
				})
			}
		}
		for _, unit := range h.ExpectedUnits {
			if strings.Contains(strings.ToLower(unit), needle) {
				matches = append(matches, model.FindMatch{
					ServerID:  h.ServerID,
					HostName:  hostName,
					MatchType: "expected_unit",
					Match:     unit,
				})
			}
		}
		for _, st := range h.UnitStatuses {
			if strings.Contains(strings.ToLower(st.Unit), needle) ||
				(st.ID != "" && strings.Contains(strings.ToLower(st.ID), needle)) {
				match := st.Unit
				if st.ActiveState != "" {
					match = fmt.Sprintf("%s (%s)", st.Unit, st.ActiveState)
				}
				matches = append(matches, model.FindMatch{
					ServerID:  h.ServerID,
					HostName:  hostName,
					MatchType: "unit_status",
					Match:     match,
				})
			}
		}
		for _, c := range h.Containers {
			c := c
			if strings.Contains(strings.ToLower(c.Name), needle) {
				matches = append(matches, model.FindMatch{
					ServerID:  h.ServerID,
					HostName:  hostName,
					MatchType: "container_name",
					Match:     c.Name,
					Container: &c,
				})
			}
			if c.Image != "" && strings.Contains(strings.ToLower(c.Image), needle) {
				matches = append(matches, model.FindMatch{
					ServerID:  h.ServerID,
					HostName:  hostName,
					MatchType: "image",
					Match:     c.Image,
					Container: &c,
				})
			}
			if c.ComposeProject != "" && strings.Contains(strings.ToLower(c.ComposeProject), needle) {
				matches = append(matches, model.FindMatch{
					ServerID:  h.ServerID,
					HostName:  hostName,
					MatchType: "compose_project",
					Match:     c.ComposeProject,
					Container: &c,
				})
			}
			if portErr == nil && containerPublishesPort(c.Ports, portQuery) {
				matches = append(matches, model.FindMatch{
					ServerID:  h.ServerID,
					HostName:  hostName,
					MatchType: "port",
					Match:     strconv.Itoa(portQuery),
					Container: &c,
				})
			}
		}
		if portErr == nil {
			for _, p := range h.ListeningPorts {
				if p == portQuery {
					matches = append(matches, model.FindMatch{
						ServerID:  h.ServerID,
						HostName:  hostName,
						MatchType: "port",
						Match:     strconv.Itoa(portQuery),
					})
					break
				}
			}
		}
	}

	result := model.FindResult{Query: query, Matches: matches}
	result.Summary = summarize.Find(result)
	return &result, nil
}

// Compare returns a side-by-side view of two or more hosts.
func (a *App) Compare(ctx context.Context, ids []string) (*model.CompareResult, error) {
	if len(ids) < 2 {
		return nil, fmt.Errorf("compare requires at least two server ids")
	}
	inv, err := a.loadInventory()
	if err != nil {
		return nil, err
	}
	resolved := make([]inventory.ResolvedServer, 0, len(ids))
	seen := map[string]struct{}{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		server, ok := inventory.FindServer(inv, id)
		if !ok {
			return nil, fmt.Errorf("unknown server id %q", id)
		}
		key := strings.ToLower(server.ID)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		resolved = append(resolved, server)
	}
	if len(resolved) < 2 {
		return nil, fmt.Errorf("compare requires at least two distinct server ids")
	}

	enabled := inventory.ResolveEnabledServers(inv)
	snap := a.collectFleet(ctx, enabled)
	byID := map[string]model.HostFacts{}
	for _, h := range snap.Hosts {
		byID[strings.ToLower(h.ServerID)] = h
	}

	hosts := make([]model.CompareHost, 0, len(resolved))
	for _, server := range resolved {
		facts, ok := byID[strings.ToLower(server.ID)]
		if !ok {
			facts = model.HostFacts{ServerID: server.ID, Name: server.Name, Reachable: false}
		}
		hosts = append(hosts, model.CompareHost{
			ServerID:       server.ID,
			Name:           server.Name,
			Tags:           append([]string(nil), server.Tags...),
			Reachable:      facts.Reachable,
			CPUCores:       facts.CPUCores,
			Load1:          facts.Load1,
			CPUPSI:         facts.CPUPSI,
			MemoryAvailMB:  facts.MemoryAvailMB,
			DiskFreeGB:     facts.DiskFreeGB,
			ContainerCount: len(facts.Containers),
			Headroom:       advise.HostHeadroom(facts, server.Constraints),
			ActiveStacks:   activeStacks(facts.Containers),
		})
	}
	result := model.CompareResult{Hosts: hosts}
	result.Summary = summarize.Compare(result)
	return &result, nil
}

// InventoryView returns a sanitized inventory document (no identity file paths).
func (a *App) InventoryView() (*model.InventoryView, error) {
	inv, err := a.loadInventory()
	if err != nil {
		return nil, err
	}
	resolved := inventory.ResolveServers(inv)
	hosts := make([]model.InventoryViewHost, 0, len(resolved))
	for _, s := range resolved {
		host := model.InventoryViewHost{
			ID:               s.ID,
			Name:             s.Name,
			SSHHost:          s.SSH.Host,
			SSHUser:          s.SSH.User,
			SSHPort:          s.SSH.Port,
			Tags:             append([]string(nil), s.Tags...),
			ExpectedServices: append([]string(nil), s.ExpectedServices...),
			StorageMount:     s.StorageMount,
			Enabled:          s.Enabled,
			Notes:            s.Notes,
		}
		if s.DeployProfile != nil {
			host.DeployProfile = &model.InventoryDeployProfile{
				StacksDir:    s.DeployProfile.StacksDir,
				Proxy:        s.DeployProfile.Proxy,
				ProxyNetwork: s.DeployProfile.ProxyNetwork,
				DomainSuffix: s.DeployProfile.DomainSuffix,
				Notes:        s.DeployProfile.Notes,
			}
		}
		hosts = append(hosts, host)
	}
	return &model.InventoryView{
		Summary: summarize.ListServers(toListings(resolved)),
		Version: inv.Version,
		Servers: hosts,
	}, nil
}

func toListings(resolved []inventory.ResolvedServer) []model.ServerListing {
	out := make([]model.ServerListing, 0, len(resolved))
	for _, s := range resolved {
		out = append(out, model.ServerListing{
			ID:               s.ID,
			Name:             s.Name,
			SSHHost:          s.SSH.Host,
			Tags:             append([]string(nil), s.Tags...),
			ExpectedServices: append([]string(nil), s.ExpectedServices...),
			Enabled:          s.Enabled,
			Notes:            s.Notes,
		})
	}
	return out
}

func constraintsMap(c inventory.ResourceConstraints) map[string]float64 {
	out := map[string]float64{}
	if c.MinMemoryFreeMb != nil {
		out["minMemoryFreeMb"] = *c.MinMemoryFreeMb
	}
	if c.MinDiskFreeGb != nil {
		out["minDiskFreeGb"] = *c.MinDiskFreeGb
	}
	if c.MaxCpuLoadPerCore != nil {
		out["maxCpuLoadPerCore"] = *c.MaxCpuLoadPerCore
	}
	if c.MaxDiskUsedPercent != nil {
		out["maxDiskUsedPercent"] = *c.MaxDiskUsedPercent
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func groupByCompose(containers []model.ContainerFacts) []model.ComposeGroup {
	by := map[string][]model.ContainerFacts{}
	for _, c := range containers {
		key := c.ComposeProject
		if key == "" {
			key = "(none)"
		}
		by[key] = append(by[key], c)
	}
	keys := make([]string, 0, len(by))
	for k := range by {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]model.ComposeGroup, 0, len(keys))
	for _, k := range keys {
		out = append(out, model.ComposeGroup{Project: k, Containers: by[k]})
	}
	return out
}

func activeStacks(containers []model.ContainerFacts) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, c := range containers {
		if !strings.EqualFold(c.State, "running") && !strings.HasPrefix(strings.ToLower(c.Status), "up") {
			continue
		}
		name := c.ComposeProject
		if name == "" {
			name = c.Name
		}
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func containerPublishesPort(ports string, want int) bool {
	for _, part := range strings.Split(ports, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		left := strings.Split(part, "->")[0]
		if i := strings.LastIndex(left, ":"); i >= 0 && i+1 < len(left) {
			if n, err := strconv.Atoi(left[i+1:]); err == nil && n == want {
				return true
			}
		}
	}
	return false
}
