package telemetry

import (
	"context"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
)

// Provider fetches optional historical metrics for inventory hosts.
// Implementations must be fail-soft: return HostIssues instead of aborting the fleet poll.
type Provider interface {
	// Name is the provider id recorded on HostFacts.Telemetry (e.g. "beszel").
	Name() string
	// Patches returns per-server patches keyed by inventory server id.
	// A non-nil error means the whole provider failed (Hub down/auth); Enrich turns
	// that into soft issues and keeps SSH facts.
	Patches(ctx context.Context, servers []inventory.ResolvedServer, hosts []model.HostFacts) (map[string]Patch, []HostIssue, error)
}

// HostIssue is a soft collection issue for one server during enrichment.
type HostIssue struct {
	ServerID string
	Issue    model.CollectionIssue
}
