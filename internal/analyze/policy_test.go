package analyze_test

import (
	"testing"

	"github.com/Rouche01/fleetloom/internal/analyze"
	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
)

func TestAuditPoliciesHostTagConflict(t *testing.T) {
	t.Parallel()

	servers := []inventory.ResolvedServer{
		{ID: "bad", Name: "Bad", Tags: []string{"public-apps", "internal-only"}},
	}
	snap := model.FleetSnapshot{Hosts: []model.HostFacts{
		{ServerID: "bad", Name: "Bad", Reachable: true, Tags: []string{"public-apps", "internal-only"}},
	}}
	findings := analyze.AuditPolicies(servers, snap, []inventory.PolicyRule{{
		ID:               "no-public-on-internal",
		Type:             inventory.PolicyForbidHostTags,
		WhenWorkloadTags: []string{"public-apps"},
		ForbidHostTags:   []string{"internal-only"},
	}})
	if len(findings) != 1 {
		t.Fatalf("findings = %#v", findings)
	}
}

func TestAuditPoliciesAntiAffinity(t *testing.T) {
	t.Parallel()

	servers := []inventory.ResolvedServer{{ID: "db", Name: "DB"}}
	snap := model.FleetSnapshot{Hosts: []model.HostFacts{{
		ServerID:  "db",
		Name:      "DB",
		Reachable: true,
		Containers: []model.ContainerFacts{
			{Name: "postgres", State: "running"},
			{Name: "mysql", State: "running"},
		},
	}}}
	findings := analyze.AuditPolicies(servers, snap, []inventory.PolicyRule{{
		Type:                 inventory.PolicyAntiAffinity,
		AntiAffinityServices: []string{"postgres", "mysql"},
	}})
	if len(findings) != 1 {
		t.Fatalf("findings = %#v", findings)
	}
}
