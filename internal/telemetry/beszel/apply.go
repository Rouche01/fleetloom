package beszel

import (
	"fmt"
	"strings"

	"github.com/Rouche01/fleetloom/internal/inventory"
)

// AppliedMapping is one suggestion written (or that would be written) into inventory.
type AppliedMapping struct {
	ServerID string `json:"serverId"`
	System   string `json:"system"`
}

// ApplyReportSuggestions sets servers[].telemetry from MappingReport suggestions only.
// Hosts without SuggestedSystem are ignored. Existing non-beszel providers are refused.
func ApplyReportSuggestions(inv *inventory.Inventory, report MappingReport) ([]AppliedMapping, error) {
	if inv == nil {
		return nil, fmt.Errorf("inventory is nil")
	}
	byID := make(map[string]int, len(inv.Servers))
	for i, s := range inv.Servers {
		byID[s.ID] = i
	}

	var applied []AppliedMapping
	for _, h := range report.Hosts {
		system := strings.TrimSpace(h.SuggestedSystem)
		if system == "" {
			continue
		}
		idx, ok := byID[h.ServerID]
		if !ok {
			return nil, fmt.Errorf("suggestion targets unknown inventory server %q", h.ServerID)
		}
		cur := inv.Servers[idx].Telemetry
		if cur != nil {
			prov := strings.TrimSpace(cur.Provider)
			if prov != "" && prov != inventory.TelemetryProviderBeszel {
				return nil, fmt.Errorf(
					"server %q has telemetry.provider %q; refusing to overwrite with beszel",
					h.ServerID, prov,
				)
			}
			if strings.TrimSpace(cur.System) == system &&
				(prov == "" || prov == inventory.TelemetryProviderBeszel) {
				// Already matches; still count as applied for idempotent CLI output.
				applied = append(applied, AppliedMapping{ServerID: h.ServerID, System: system})
				continue
			}
		}
		inv.Servers[idx].Telemetry = &inventory.TelemetryConfig{
			Provider: inventory.TelemetryProviderBeszel,
			System:   system,
		}
		applied = append(applied, AppliedMapping{ServerID: h.ServerID, System: system})
	}
	return applied, nil
}
