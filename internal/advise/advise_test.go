package advise_test

import (
	"testing"

	"github.com/Rouche01/fleetloom/internal/advise"
	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
)

func ptrFloat(v float64) *float64 { return &v }

func TestBuildHeadroomReportNextServer(t *testing.T) {
	t.Parallel()

	servers := []inventory.ResolvedServer{
		{
			ID:   "a",
			Name: "A",
			Tags: []string{"storage-heavy", "memory-heavy"},
			Constraints: inventory.ResourceConstraints{
				MinMemoryFreeMb: ptrFloat(2048),
				MinDiskFreeGb:   ptrFloat(20),
			},
		},
	}
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{{
		ServerID:        "a",
		Name:            "A",
		Reachable:       true,
		CPUCores:        4,
		Load1:           4.0,
		MemoryAvailMB:   500,
		DiskFreeGB:      5,
		DiskUsedPercent: 90,
		SwapTotalMB:     2048,
		SwapUsedMB:      1024,
	}}}

	report := advise.BuildHeadroomReport(servers, snap)
	if report.Summary == "" {
		t.Fatal("empty summary")
	}
	if len(report.Hosts) != 1 || !report.Hosts[0].UnderPressure {
		t.Fatalf("hosts = %#v", report.Hosts)
	}
	if report.NextServer == nil || !report.NextServer.Needed {
		t.Fatal("expected next-server advice")
	}
	if report.NextServer.MinMemoryMB < 2048 {
		t.Fatalf("minMemory = %d", report.NextServer.MinMemoryMB)
	}
}

func TestSuggestRebalanceMovesOffPressuredHost(t *testing.T) {
	t.Parallel()

	servers := []inventory.ResolvedServer{
		{
			ID:   "hot",
			Name: "Hot",
			Tags: []string{"public-apps"},
			Constraints: inventory.ResourceConstraints{
				MinMemoryFreeMb: ptrFloat(1024),
				MinDiskFreeGb:   ptrFloat(10),
			},
		},
		{
			ID:   "cool",
			Name: "Cool",
			Tags: []string{"public-apps"},
			Constraints: inventory.ResourceConstraints{
				MinMemoryFreeMb: ptrFloat(1024),
				MinDiskFreeGb:   ptrFloat(10),
			},
		},
	}
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{
		{
			ServerID:      "hot",
			Name:          "Hot",
			Reachable:     true,
			CPUCores:      4,
			Load1:         0.2,
			MemoryAvailMB: 400,
			DiskFreeGB:    40,
			Containers: []model.ContainerFacts{
				{ID: "1", Name: "batch-worker", State: "running", Status: "Up 1h", MemoryUsedMB: 800, MemoryLimitMB: 1024},
			},
		},
		{
			ServerID:      "cool",
			Name:          "Cool",
			Reachable:     true,
			CPUCores:      8,
			Load1:         0.1,
			MemoryAvailMB: 12000,
			DiskFreeGB:    200,
			Containers:    []model.ContainerFacts{},
		},
	}}

	result := advise.SuggestRebalance(servers, snap, advise.RebalanceOptions{})
	if result.Suggestion == nil {
		t.Fatalf("expected suggestion, got %#v", result)
	}
	if result.Suggestion.FromServerID != "hot" || result.Suggestion.ToServerID != "cool" {
		t.Fatalf("suggestion = %#v", result.Suggestion)
	}
	if result.Suggestion.ContainerName != "batch-worker" {
		t.Fatalf("container = %q", result.Suggestion.ContainerName)
	}
}
