package beszel

import (
	"context"
	"time"

	"github.com/Rouche01/fleetloom/internal/inventory"
)

// MappingHubTimeout bounds Hub login + systems list for mapping reports so
// doctor and telemetry map stay responsive when the Hub is down.
const MappingHubTimeout = 5 * time.Second

// LoadMappingReport resolves stored/env creds, lists Hub systems, and builds
// the mapping report. Hub and creds failures are reported in HubError, never
// returned as errors.
func LoadMappingReport(ctx context.Context, servers []inventory.ResolvedServer, store CredsStore) MappingReport {
	in := ReportInput{Servers: servers}

	creds, enabled, err := store.Resolve()
	if err != nil {
		in.HubError = err.Error()
		return BuildMappingReport(in)
	}
	if !enabled {
		return BuildMappingReport(in)
	}
	in.Configured = true
	in.HubURL = creds.URL

	systems, err := listSystemsWithTimeout(ctx, creds)
	if err != nil {
		in.HubError = err.Error()
		return BuildMappingReport(in)
	}
	in.Systems = systems
	return BuildMappingReport(in)
}

func listSystemsWithTimeout(ctx context.Context, creds Creds) ([]System, error) {
	client, err := NewClient(creds.URL, creds.Email, creds.Password, Options{})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, MappingHubTimeout)
	defer cancel()
	if err := client.Authenticate(ctx); err != nil {
		return nil, err
	}
	return client.ListSystems(ctx)
}
