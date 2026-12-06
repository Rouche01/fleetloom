package app

import (
	"fmt"
	"net"
	"strings"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/telemetry/beszel"
)

// HubSetup is Hub login / mapping state for inventory-only doctor recommendations.
type HubSetup struct {
	Configured bool
	URL        string
	Report     *beszel.MappingReport
	Error      string
}

// SetupRecommendationChecks returns inventory-only recommended/optional doctor checks.
// Recommendation checks use pass/warn only (never fail).
func SetupRecommendationChecks(inv *inventory.Inventory, servers []inventory.ResolvedServer, hub HubSetup) []model.DoctorCheck {
	var checks []model.DoctorCheck
	if len(servers) == 0 {
		return checks
	}

	checks = append(checks, setupSSHAliasChecks(servers)...)
	checks = append(checks, setupTagsChecks(servers)...)
	checks = append(checks, setupConstraintsCheck(inv, servers))
	checks = append(checks, setupTelemetryChecks(hub)...)
	checks = append(checks, setupExpectedServicesCheck(servers))
	checks = append(checks, setupDeployProfileCheck(servers))
	return checks
}

func setupSSHAliasChecks(servers []inventory.ResolvedServer) []model.DoctorCheck {
	var warns []model.DoctorCheck
	for _, s := range servers {
		host := strings.TrimSpace(s.SSH.Host)
		if host == "" || net.ParseIP(host) == nil {
			continue
		}
		warns = append(warns, model.DoctorCheck{
			ID:       "setup.ssh.alias",
			ServerID: s.ID,
			Status:   model.DoctorWarn,
			Level:    model.DoctorLevelRecommended,
			Message:  fmt.Sprintf("%s uses a raw IP for ssh.host (%s)", serverLabel(s), host),
			Hint:     "Prefer an SSH config Host alias or Tailscale MagicDNS name so inventory stays stable when IPs change.",
		})
	}
	if len(warns) > 0 {
		return warns
	}
	return []model.DoctorCheck{{
		ID:      "setup.ssh.alias",
		Status:  model.DoctorPass,
		Level:   model.DoctorLevelRecommended,
		Message: "all enabled hosts use non-IP ssh.host aliases",
	}}
}

func setupTagsChecks(servers []inventory.ResolvedServer) []model.DoctorCheck {
	var warns []model.DoctorCheck
	for _, s := range servers {
		if len(s.Tags) > 0 {
			continue
		}
		warns = append(warns, model.DoctorCheck{
			ID:       "setup.tags",
			ServerID: s.ID,
			Status:   model.DoctorWarn,
			Level:    model.DoctorLevelRecommended,
			Message:  fmt.Sprintf("%s has no tags", serverLabel(s)),
			Hint:     "Add placement tags (e.g. storage-heavy, public-apps) so place_service can use affinity.",
		})
	}
	if len(warns) > 0 {
		return warns
	}
	return []model.DoctorCheck{{
		ID:      "setup.tags",
		Status:  model.DoctorPass,
		Level:   model.DoctorLevelRecommended,
		Message: "all enabled hosts have placement tags",
	}}
}

func setupConstraintsCheck(inv *inventory.Inventory, servers []inventory.ResolvedServer) model.DoctorCheck {
	if constraintsSet(inv, servers) {
		return model.DoctorCheck{
			ID:      "setup.constraints",
			Status:  model.DoctorPass,
			Level:   model.DoctorLevelRecommended,
			Message: "capacity constraints are configured",
		}
	}
	return model.DoctorCheck{
		ID:      "setup.constraints",
		Status:  model.DoctorWarn,
		Level:   model.DoctorLevelRecommended,
		Message: "no defaults.constraints or per-host constraints set",
		Hint:    "Set defaults.constraints (or per-host overrides) so placement/headroom use your floors instead of built-in defaults.",
	}
}

func constraintsSet(inv *inventory.Inventory, servers []inventory.ResolvedServer) bool {
	if inv != nil && inv.Defaults != nil && !constraintsEmpty(inv.Defaults.Constraints) {
		return true
	}
	for _, s := range servers {
		if !constraintsEmpty(s.Constraints) {
			return true
		}
	}
	return false
}

func constraintsEmpty(c inventory.ResourceConstraints) bool {
	return c.MinDiskFreeGb == nil && c.MinMemoryFreeMb == nil &&
		c.MaxCpuLoadPerCore == nil && c.MaxDiskUsedPercent == nil
}

func setupTelemetryChecks(hub HubSetup) []model.DoctorCheck {
	if !hub.Configured && hub.Error != "" {
		return []model.DoctorCheck{{
			ID:      "setup.telemetry.hub",
			Status:  model.DoctorWarn,
			Level:   model.DoctorLevelRecommended,
			Message: "Beszel Hub credentials could not be read: " + hub.Error,
			Hint:    "Run fleetloom telemetry login to rewrite the creds file, or fix FLEETLOOM_BESZEL_* env vars.",
		}}
	}
	if !hub.Configured {
		return []model.DoctorCheck{{
			ID:      "setup.telemetry.hub",
			Status:  model.DoctorWarn,
			Level:   model.DoctorLevelOptional,
			Message: "Beszel Hub telemetry is not configured",
			Hint:    "Optional: run fleetloom telemetry login so place/status can use short historical load/memory windows.",
		}}
	}

	out := []model.DoctorCheck{{
		ID:      "setup.telemetry.hub",
		Status:  model.DoctorPass,
		Level:   model.DoctorLevelOptional,
		Message: "Beszel Hub credentials are configured",
	}}

	if hub.Error != "" {
		out = append(out, model.DoctorCheck{
			ID:      "setup.telemetry.map",
			Status:  model.DoctorWarn,
			Level:   model.DoctorLevelRecommended,
			Message: "could not load Hub systems for mapping check: " + hub.Error,
			Hint:    "Run fleetloom telemetry map / MCP telemetry_map after fixing Hub reachability (TLS, URL, credentials).",
		})
		return out
	}
	if hub.Report == nil {
		out = append(out, model.DoctorCheck{
			ID:      "setup.telemetry.map",
			Status:  model.DoctorWarn,
			Level:   model.DoctorLevelRecommended,
			Message: "Hub mapping report unavailable",
			Hint:    "Run fleetloom telemetry map to inspect inventory ↔ Hub links.",
		})
		return out
	}

	var bad []string
	for _, h := range hub.Report.Hosts {
		switch h.State {
		case beszel.StateUnmapped, beszel.StateConflict, beszel.StateHubUnavailable:
			bad = append(bad, h.ServerID+"="+h.State)
		}
	}
	if len(bad) > 0 {
		out = append(out, model.DoctorCheck{
			ID:      "setup.telemetry.map",
			Status:  model.DoctorWarn,
			Level:   model.DoctorLevelRecommended,
			Message: fmt.Sprintf("%d host(s) lack a clean Beszel mapping", len(bad)),
			Hint:    "Run fleetloom telemetry map (MCP telemetry_map) for reasons/suggestions; set servers[].telemetry.system when auto-match is ambiguous.",
		})
		return out
	}
	out = append(out, model.DoctorCheck{
		ID:      "setup.telemetry.map",
		Status:  model.DoctorPass,
		Level:   model.DoctorLevelRecommended,
		Message: "all enabled hosts map cleanly to Beszel systems",
	})
	return out
}

func setupExpectedServicesCheck(servers []inventory.ResolvedServer) model.DoctorCheck {
	for _, s := range servers {
		if len(s.ExpectedServices) > 0 {
			return model.DoctorCheck{
				ID:      "setup.expectedServices",
				Status:  model.DoctorPass,
				Level:   model.DoctorLevelOptional,
				Message: "expectedServices declared on at least one host",
			}
		}
	}
	return model.DoctorCheck{
		ID:      "setup.expectedServices",
		Status:  model.DoctorWarn,
		Level:   model.DoctorLevelOptional,
		Message: "no expectedServices declared on any host",
		Hint:    "Optional: list expected container/service names so status can report drift when something is missing.",
	}
}

func setupDeployProfileCheck(servers []inventory.ResolvedServer) model.DoctorCheck {
	for _, s := range servers {
		if s.DeployProfile != nil {
			return model.DoctorCheck{
				ID:      "setup.deployProfile",
				Status:  model.DoctorPass,
				Level:   model.DoctorLevelOptional,
				Message: "deployProfile set on at least one host",
			}
		}
	}
	return model.DoctorCheck{
		ID:      "setup.deployProfile",
		Status:  model.DoctorWarn,
		Level:   model.DoctorLevelOptional,
		Message: "no deployProfile on any host",
		Hint:    "Optional: set deployProfile (proxy, stacksDir, …) so advise_deploy does not rely only on detection.",
	}
}

func serverLabel(s inventory.ResolvedServer) string {
	if n := strings.TrimSpace(s.Name); n != "" {
		return n
	}
	return s.ID
}
