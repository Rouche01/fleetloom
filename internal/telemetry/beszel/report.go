package beszel

import (
	"fmt"
	"strings"

	"github.com/Rouche01/fleetloom/internal/inventory"
)

// Host mapping states for MappingReport.
const (
	StateMapped         = "mapped"
	StateUnmapped       = "unmapped"
	StateConflict       = "conflict"
	StateSkipped        = "skipped"
	StateHubUnavailable = "hub_unavailable"
)

// ReportInput feeds BuildMappingReport. Systems may be empty when the Hub is
// off or failed; HubError is a non-secret message for operators/agents.
type ReportInput struct {
	Servers     []inventory.ResolvedServer
	Systems     []System
	Configured  bool
	HubURL      string
	HubError    string
	ResolveHost HostResolver
}

// MappingReport is the read-only inventory ↔ Hub mapping payload (CLI/MCP).
type MappingReport struct {
	Configured bool           `json:"configured"`
	HubURL     string         `json:"hubUrl,omitempty"`
	HubError   string         `json:"hubError,omitempty"`
	Systems    []MappedSystem `json:"systems"`
	Hosts      []MappedHost   `json:"hosts"`
}

// MappedSystem is one Hub system row in the report.
type MappedSystem struct {
	ID        string `json:"id"`
	Name      string `json:"name,omitempty"`
	Host      string `json:"host,omitempty"`
	Status    string `json:"status,omitempty"`
	ClaimedBy string `json:"claimedBy,omitempty"`
}

// MappedHost is one inventory server row in the report.
type MappedHost struct {
	ServerID        string `json:"serverId"`
	Name            string `json:"name,omitempty"`
	SSHHost         string `json:"sshHost,omitempty"`
	State           string `json:"state"`
	Match           string `json:"match"`
	SystemID        string `json:"systemId,omitempty"`
	SystemName      string `json:"systemName,omitempty"`
	Reason          string `json:"reason"`
	Suggestion      string `json:"suggestion,omitempty"`
	SuggestedSystem string `json:"suggestedSystem,omitempty"`
}

type hostDraft struct {
	server inventory.ResolvedServer
	host   MappedHost
	result ResolveResult
}

// BuildMappingReport links inventory servers to Hub systems without SSH polls.
// Conflict rules match enrichment (claimTally); the elimination suggestion
// fires only when exactly one host is unmapped and exactly one Hub system is
// unclaimed.
func BuildMappingReport(in ReportInput) MappingReport {
	report := MappingReport{
		Configured: in.Configured,
		HubURL:     strings.TrimSpace(in.HubURL),
		HubError:   strings.TrimSpace(in.HubError),
		Systems:    make([]MappedSystem, 0, len(in.Systems)),
		Hosts:      make([]MappedHost, 0, len(in.Servers)),
	}

	hubReady := in.Configured && report.HubError == ""
	opts := ResolveOptions{ResolveHost: in.ResolveHost}

	drafts := make([]hostDraft, 0, len(in.Servers))
	for _, server := range in.Servers {
		d := hostDraft{server: server}
		d.host = MappedHost{
			ServerID: server.ID,
			Name:     server.Name,
			SSHHost:  strings.TrimSpace(server.SSH.Host),
			Match:    string(MatchNone),
		}
		if d.host.Match == "" {
			d.host.Match = "none"
		}

		if skipped, reason := skipNonBeszel(server); skipped {
			d.host.State = StateSkipped
			d.host.Reason = reason
			drafts = append(drafts, d)
			continue
		}
		if !hubReady {
			d.host.State = StateHubUnavailable
			if report.HubError != "" {
				d.host.Reason = "Beszel Hub unavailable: " + report.HubError
			} else {
				d.host.Reason = "Beszel Hub is not configured (run fleetloom telemetry login)"
			}
			drafts = append(drafts, d)
			continue
		}

		res := ResolveSystemWith(server, in.Systems, opts)
		d.result = res
		if !res.OK {
			d.host.State = StateUnmapped
			d.host.Match = "none"
			d.host.Reason = unmappedReason(server, in.Systems)
			drafts = append(drafts, d)
			continue
		}
		d.host.Match = string(res.Kind)
		d.host.SystemID = res.System.ID
		d.host.SystemName = res.System.Name
		d.host.State = StateMapped
		d.host.Reason = matchReason(server, res)
		drafts = append(drafts, d)
	}

	results := make([]ResolveResult, 0, len(drafts))
	for _, d := range drafts {
		if d.host.State == StateMapped {
			results = append(results, d.result)
		}
	}
	tally := newClaimTally(results)
	for i := range drafts {
		d := &drafts[i]
		if d.host.State != StateMapped {
			continue
		}
		if reason := tally.conflict(d.result); reason != "" {
			d.host.State = StateConflict
			d.host.Reason = reason
			// Keep systemId/name so the conflict is inspectable.
		}
	}

	claimed := map[string]string{} // systemID -> serverID (unique mapped only)
	for _, d := range drafts {
		if d.host.State != StateMapped {
			continue
		}
		if _, taken := claimed[d.host.SystemID]; taken {
			continue
		}
		claimed[d.host.SystemID] = d.server.ID
	}

	for _, sys := range in.Systems {
		report.Systems = append(report.Systems, MappedSystem{
			ID:        sys.ID,
			Name:      sys.Name,
			Host:      sys.Host,
			Status:    sys.Status,
			ClaimedBy: claimed[sys.ID],
		})
	}

	var unmappedIdx []int
	for i, d := range drafts {
		if d.host.State == StateUnmapped {
			unmappedIdx = append(unmappedIdx, i)
		}
	}
	var unclaimed []System
	for _, sys := range in.Systems {
		if claimed[sys.ID] == "" {
			unclaimed = append(unclaimed, sys)
		}
	}

	if hubReady && len(unmappedIdx) == 1 && len(unclaimed) == 1 {
		i := unmappedIdx[0]
		sys := unclaimed[0]
		needle := strings.TrimSpace(sys.Name)
		if needle == "" {
			needle = sys.ID
		}
		drafts[i].host.Suggestion = suggestionSnippet(needle)
		drafts[i].host.SuggestedSystem = needle
		drafts[i].host.Reason = fmt.Sprintf(
			"%s; suggested pairing with sole unclaimed Hub system %s",
			drafts[i].host.Reason,
			systemLabel(sys),
		)
	} else if hubReady && len(unmappedIdx) > 0 && len(unclaimed) > 0 {
		names := make([]string, 0, len(unclaimed))
		for _, sys := range unclaimed {
			names = append(names, systemLabel(sys))
		}
		hint := "Hub systems still unclaimed: " + strings.Join(names, ", ")
		for _, i := range unmappedIdx {
			drafts[i].host.Reason = drafts[i].host.Reason + "; " + hint
		}
	}

	for _, d := range drafts {
		report.Hosts = append(report.Hosts, d.host)
	}
	return report
}

func skipNonBeszel(server inventory.ResolvedServer) (bool, string) {
	if server.Telemetry == nil {
		return false, ""
	}
	prov := strings.TrimSpace(server.Telemetry.Provider)
	if prov == "" || prov == inventory.TelemetryProviderBeszel {
		return false, ""
	}
	return true, fmt.Sprintf("telemetry.provider is %q (not beszel)", prov)
}

func matchReason(server inventory.ResolvedServer, r ResolveResult) string {
	switch r.Kind {
	case MatchExplicit:
		needle := ""
		if server.Telemetry != nil {
			needle = strings.TrimSpace(server.Telemetry.System)
		}
		return fmt.Sprintf("explicit telemetry.system %q matches Hub %s", needle, systemLabel(r.System))
	case MatchName:
		return fmt.Sprintf("Hub name %q matches inventory id/name", r.System.Name)
	case MatchHost:
		host := strings.TrimSpace(r.System.Host)
		return fmt.Sprintf("Hub host %q matches inventory ssh host or id/name", host)
	default:
		return "mapped"
	}
}

func unmappedReason(server inventory.ResolvedServer, systems []System) string {
	_ = systems
	parts := uniqueNonEmpty(server.ID, server.Name, strings.TrimSpace(server.SSH.Host))
	if len(parts) == 0 {
		return "no Hub system matched this inventory host"
	}
	return fmt.Sprintf("no Hub system matched inventory %s", strings.Join(parts, "/"))
}

func systemLabel(s System) string {
	if n := strings.TrimSpace(s.Name); n != "" {
		return n
	}
	return s.ID
}

func suggestionSnippet(systemNeedle string) string {
	return fmt.Sprintf(`"telemetry": { "provider": "beszel", "system": %q }`, systemNeedle)
}
