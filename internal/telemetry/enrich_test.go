package telemetry_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/telemetry"
)

type fakeProvider struct {
	name    string
	patches map[string]telemetry.Patch
	issues  []telemetry.HostIssue
	err     error
}

func (f *fakeProvider) Name() string { return f.name }

func (f *fakeProvider) Patches(ctx context.Context, servers []inventory.ResolvedServer, hosts []model.HostFacts) (map[string]telemetry.Patch, []telemetry.HostIssue, error) {
	return f.patches, f.issues, f.err
}

func TestEnrichAppliesPatchAndProvenance(t *testing.T) {
	t.Parallel()
	load5 := 2.5
	avail := int64(4096)
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{{
		ServerID:      "home",
		Reachable:     true,
		Load5:         9.9,
		MemoryAvailMB: 100,
	}}}
	servers := []inventory.ResolvedServer{{ID: "home", Name: "home"}}
	p := &fakeProvider{
		name: "beszel",
		patches: map[string]telemetry.Patch{
			"home": {Load5: &load5, MemoryAvailMB: &avail, Samples: 15, Window: "15m", SystemID: "sys1"},
		},
	}
	telemetry.Enrich(context.Background(), servers, snap, []telemetry.Provider{p})
	h := snap.Hosts[0]
	if h.Load5 != 2.5 || h.MemoryAvailMB != 4096 {
		t.Fatalf("facts = load5=%v avail=%d", h.Load5, h.MemoryAvailMB)
	}
	if h.Telemetry == nil || h.Telemetry.Provider != "beszel" || h.Telemetry.Samples != 15 || h.Telemetry.SystemID != "sys1" {
		t.Fatalf("telemetry = %#v", h.Telemetry)
	}
}

func TestEnrichSkipsDiskWhenCustomStorageMount(t *testing.T) {
	t.Parallel()
	free := 50.0
	used := 40.0
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{{
		ServerID:        "home",
		Reachable:       true,
		StorageMount:    "/mnt/data",
		DiskFreeGB:      200,
		DiskUsedPercent: 10,
	}}}
	p := &fakeProvider{
		name: "beszel",
		patches: map[string]telemetry.Patch{
			"home": {DiskFreeGB: &free, DiskUsedPercent: &used, Samples: 1, SystemID: "sys1"},
		},
	}
	telemetry.Enrich(context.Background(), []inventory.ResolvedServer{{ID: "home"}}, snap, []telemetry.Provider{p})
	h := snap.Hosts[0]
	if h.DiskFreeGB != 200 || h.DiskUsedPercent != 10 {
		t.Fatalf("disk should stay SSH values, got free=%v used%%=%v", h.DiskFreeGB, h.DiskUsedPercent)
	}
	if h.Telemetry == nil {
		t.Fatal("expected provenance even when disk skipped")
	}
}

func TestEnrichAppliesDiskOnRootMount(t *testing.T) {
	t.Parallel()
	free := 300.0
	used := 40.0
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{{
		ServerID:        "home",
		Reachable:       true,
		StorageMount:    "/",
		DiskFreeGB:      1,
		DiskUsedPercent: 99,
	}}}
	p := &fakeProvider{
		name: "beszel",
		patches: map[string]telemetry.Patch{
			"home": {DiskFreeGB: &free, DiskUsedPercent: &used, Samples: 1, SystemID: "sys1"},
		},
	}
	telemetry.Enrich(context.Background(), []inventory.ResolvedServer{{ID: "home"}}, snap, []telemetry.Provider{p})
	h := snap.Hosts[0]
	if h.DiskFreeGB != 300 || h.DiskUsedPercent != 40 {
		t.Fatalf("disk = free=%v used%%=%v", h.DiskFreeGB, h.DiskUsedPercent)
	}
}

func TestEnrichProviderErrorSoftIssues(t *testing.T) {
	t.Parallel()
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{
		{ServerID: "a", Reachable: true, Load5: 1},
		{ServerID: "b", Reachable: false, Load5: 1},
	}}
	p := &fakeProvider{name: "beszel", err: errors.New("connection refused")}
	telemetry.Enrich(context.Background(), nil, snap, []telemetry.Provider{p})
	if snap.Hosts[0].Load5 != 1 {
		t.Fatal("SSH load should remain")
	}
	if snap.Hosts[0].Telemetry != nil {
		t.Fatal("no provenance on hub failure")
	}
	if len(snap.Hosts[0].CollectionIssues) != 1 || snap.Hosts[0].CollectionIssues[0].Code != telemetry.CodeHub {
		t.Fatalf("issues = %#v", snap.Hosts[0].CollectionIssues)
	}
	if len(snap.Hosts[1].CollectionIssues) != 0 {
		t.Fatal("unreachable host should not get hub issues")
	}
}

func TestEnrichHostIssues(t *testing.T) {
	t.Parallel()
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{{ServerID: "home", Reachable: true}}}
	p := &fakeProvider{
		name: "beszel",
		issues: []telemetry.HostIssue{{
			ServerID: "home",
			Issue:    model.NewCollectionIssue(telemetry.CodeUnmap, model.CollectionSeverityInfo, "unmap", "", "", ""),
		}},
	}
	telemetry.Enrich(context.Background(), nil, snap, []telemetry.Provider{p})
	if len(snap.Hosts[0].CollectionIssues) != 1 {
		t.Fatalf("issues = %#v", snap.Hosts[0].CollectionIssues)
	}
}

func TestEnrichNilSafe(t *testing.T) {
	t.Parallel()
	telemetry.Enrich(context.Background(), nil, nil, nil)
	telemetry.Enrich(context.Background(), nil, &model.FleetSnapshot{}, []telemetry.Provider{&fakeProvider{name: "x"}})
}
