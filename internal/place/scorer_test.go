package place_test

import (
	"testing"

	"github.com/richardemate/fleetloom/internal/inventory"
	"github.com/richardemate/fleetloom/internal/model"
	"github.com/richardemate/fleetloom/internal/place"
)

func ptrFloat(v float64) *float64 { return &v }

func TestScorePrefersRoomierHost(t *testing.T) {
	t.Parallel()

	servers := []inventory.ResolvedServer{
		{
			ID:   "sovg-1",
			Name: "Sovg-1",
			Tags: []string{"public-apps", "storage-heavy"},
			ExpectedServices: []string{"nextcloud", "stirling-pdf"},
			Constraints: inventory.ResourceConstraints{
				MinMemoryFreeMb: ptrFloat(1024),
				MinDiskFreeGb:   ptrFloat(15),
			},
		},
		{
			ID:   "lab-cpu",
			Name: "Lab CPU box",
			Tags: []string{"cpu-heavy", "internal-only"},
			Constraints: inventory.ResourceConstraints{
				MinMemoryFreeMb: ptrFloat(1024),
				MinDiskFreeGb:   ptrFloat(15),
			},
		},
	}

	snap := &model.FleetSnapshot{
		Hosts: []model.HostFacts{
			{
				ServerID:         "sovg-1",
				Name:             "Sovg-1",
				Reachable:        true,
				CPUCores:         4,
				Load1:            1.6,
				MemoryAvailMB:    1500,
				DiskFreeGB:       40,
				DiskUsedPercent:  60,
				ExpectedServices: []string{"nextcloud", "stirling-pdf"},
				Containers: []model.ContainerFacts{
					{Name: "nextcloud", CPUPercent: 8},
					{Name: "stirling-pdf", CPUPercent: 12},
				},
			},
			{
				ServerID:        "lab-cpu",
				Name:            "Lab CPU box",
				Reachable:       true,
				CPUCores:        8,
				Load1:           0.4,
				MemoryAvailMB:   12000,
				DiskFreeGB:      160,
				DiskUsedPercent: 16,
			},
		},
	}

	req := model.WorkloadRequest{
		Name:            "batch-worker",
		Tags:            []string{"cpu-heavy", "internal-only"},
		MinMemoryFreeMB: 2048,
		MinDiskFreeGB:   20,
		Stateful:        false,
	}

	decision := place.Score(req, servers, snap)
	if decision.NeedsNewServer {
		t.Fatal("expected a recommendation")
	}
	if decision.RecommendedServerID != "lab-cpu" {
		t.Fatalf("recommended = %q, want lab-cpu; candidates=%#v", decision.RecommendedServerID, decision.Candidates)
	}
}

func TestScoreNeedsNewServerWhenAllRejected(t *testing.T) {
	t.Parallel()

	servers := []inventory.ResolvedServer{
		{
			ID:   "tiny",
			Name: "Tiny",
			Constraints: inventory.ResourceConstraints{
				MinMemoryFreeMb: ptrFloat(1024),
			},
		},
	}
	snap := &model.FleetSnapshot{
		Hosts: []model.HostFacts{
			{
				ServerID:      "tiny",
				Name:          "Tiny",
				Reachable:     true,
				CPUCores:      2,
				Load1:         0.1,
				MemoryAvailMB: 512,
				DiskFreeGB:    5,
			},
		},
	}

	decision := place.Score(model.WorkloadRequest{
		Name:            "nextcloud",
		Tags:            []string{"storage-heavy", "memory-heavy"},
		MinMemoryFreeMB: 4096,
		MinDiskFreeGB:   50,
		Stateful:        true,
	}, servers, snap)

	if !decision.NeedsNewServer {
		t.Fatal("expected NeedsNewServer")
	}
	if decision.RecommendedServerID != "" {
		t.Fatalf("recommended = %q, want empty", decision.RecommendedServerID)
	}
	if decision.Candidates[0].Eligible {
		t.Fatal("expected tiny to be ineligible")
	}
}

func TestScoreRejectsUnreachable(t *testing.T) {
	t.Parallel()

	servers := []inventory.ResolvedServer{{ID: "down", Name: "Down"}}
	snap := &model.FleetSnapshot{
		Hosts: []model.HostFacts{{ServerID: "down", Name: "Down", Reachable: false}},
	}
	decision := place.Score(model.WorkloadRequest{Name: "app"}, servers, snap)
	if decision.Candidates[0].Eligible {
		t.Fatal("unreachable host should be ineligible")
	}
}
