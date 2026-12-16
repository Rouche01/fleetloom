package place_test

import (
	"strings"
	"testing"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/place"
)

func ptrFloat(v float64) *float64 { return &v }

func TestScorePrefersRoomierHost(t *testing.T) {
	t.Parallel()

	servers := []inventory.ResolvedServer{
		{
			ID:               "sovg-1",
			Name:             "Sovg-1",
			Tags:             []string{"public-apps", "storage-heavy"},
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

	decision := place.Score(req, servers, snap, place.Options{})
	if decision.NeedsNewServer {
		t.Fatal("expected a recommendation")
	}
	if decision.RecommendedServerID != "lab-cpu" {
		t.Fatalf("recommended = %q, want lab-cpu; candidates=%#v", decision.RecommendedServerID, decision.Candidates)
	}
	if len(decision.Candidates[0].ScoreBreakdown) == 0 {
		t.Fatal("expected score breakdown")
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
	}, servers, snap, place.Options{})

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
	decision := place.Score(model.WorkloadRequest{Name: "app"}, servers, snap, place.Options{})
	if decision.Candidates[0].Eligible {
		t.Fatal("unreachable host should be ineligible")
	}
}

func TestScoreRequiredAndForbiddenTags(t *testing.T) {
	t.Parallel()

	servers := []inventory.ResolvedServer{
		{ID: "public", Name: "Public", Tags: []string{"public-apps"}},
		{ID: "internal", Name: "Internal", Tags: []string{"internal-only"}},
	}
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{
		{ServerID: "public", Name: "Public", Reachable: true, MemoryAvailMB: 8000, DiskFreeGB: 100, CPUCores: 4},
		{ServerID: "internal", Name: "Internal", Reachable: true, MemoryAvailMB: 8000, DiskFreeGB: 100, CPUCores: 4},
	}}

	decision := place.Score(model.WorkloadRequest{
		Name:          "web",
		RequiredTags:  []string{"public-apps"},
		ForbiddenTags: []string{"internal-only"},
	}, servers, snap, place.Options{})
	if decision.RecommendedServerID != "public" {
		t.Fatalf("recommended = %q", decision.RecommendedServerID)
	}
	for _, c := range decision.Candidates {
		if c.ServerID == "internal" && c.Eligible {
			t.Fatal("internal should be rejected")
		}
	}
}

func TestScoreBatchAvoidsStacking(t *testing.T) {
	t.Parallel()

	servers := []inventory.ResolvedServer{
		{ID: "only", Name: "Only", Constraints: inventory.ResourceConstraints{MinMemoryFreeMb: ptrFloat(512)}},
	}
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{
		{ServerID: "only", Name: "Only", Reachable: true, MemoryAvailMB: 3000, DiskFreeGB: 40, CPUCores: 4},
	}}
	reqs := []model.WorkloadRequest{
		{Name: "a", MinMemoryFreeMB: 2000},
		{Name: "b", MinMemoryFreeMB: 2000},
	}
	plan := place.ScoreBatch(reqs, servers, snap, place.Options{})
	if len(plan.Steps) != 2 {
		t.Fatalf("steps = %d", len(plan.Steps))
	}
	if plan.Steps[0].RecommendedServerID != "only" {
		t.Fatalf("step0 = %q", plan.Steps[0].RecommendedServerID)
	}
	if !plan.Steps[1].NeedsNewServer {
		t.Fatal("expected second workload to need a new server after virtual subtraction")
	}
}

func TestScoreBatchSpreadsCPUDemand(t *testing.T) {
	t.Parallel()

	// Two 4-core hosts, calm load. Three cpu-heavy asks of 2 expected cores each
	// must not all land on one host (virtual Load1/Load5 carry demand forward).
	maxLoad := 0.85
	servers := []inventory.ResolvedServer{
		{ID: "a", Name: "A", Constraints: inventory.ResourceConstraints{MaxCpuLoadPerCore: &maxLoad}},
		{ID: "b", Name: "B", Constraints: inventory.ResourceConstraints{MaxCpuLoadPerCore: &maxLoad}},
	}
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{
		{ServerID: "a", Name: "A", Reachable: true, CPUCores: 4, Load1: 0.4, Load5: 0.4, MemoryAvailMB: 16000, DiskFreeGB: 200},
		{ServerID: "b", Name: "B", Reachable: true, CPUCores: 4, Load1: 0.4, Load5: 0.4, MemoryAvailMB: 16000, DiskFreeGB: 200},
	}}
	reqs := []model.WorkloadRequest{
		{Name: "cpu-1", Tags: []string{"cpu-heavy"}, ExpectedCpuCores: 2, MinMemoryFreeMB: 512},
		{Name: "cpu-2", Tags: []string{"cpu-heavy"}, ExpectedCpuCores: 2, MinMemoryFreeMB: 512},
		{Name: "cpu-3", Tags: []string{"cpu-heavy"}, ExpectedCpuCores: 2, MinMemoryFreeMB: 512},
	}
	plan := place.ScoreBatch(reqs, servers, snap, place.Options{})
	if len(plan.Steps) != 3 {
		t.Fatalf("steps = %d", len(plan.Steps))
	}

	counts := map[string]int{}
	placed := 0
	for _, step := range plan.Steps {
		if step.RecommendedServerID == "" {
			continue
		}
		counts[step.RecommendedServerID]++
		placed++
	}
	if placed < 2 {
		t.Fatalf("expected at least two placements across hosts, got %#v (%s)", counts, plan.Summary)
	}
	if counts["a"] == 3 || counts["b"] == 3 {
		t.Fatalf("expected CPU demand to prevent stacking all three on one host, got %#v (%s)", counts, plan.Summary)
	}
	// After one 2-core ask on each 4-core host, a third 2-core ask should need a new server.
	if !plan.NeedsNewServer && !plan.Steps[2].NeedsNewServer {
		t.Fatalf("expected third workload to need a new server after both hosts absorb 2 cores: %s", plan.Summary)
	}
}

func TestScoreSystemdAntiAffinityExpectedUnit(t *testing.T) {
	t.Parallel()

	servers := []inventory.ResolvedServer{
		{
			ID:   "busy",
			Name: "Busy",
			ExpectedUnits: []inventory.ExpectedUnit{
				{Unit: "relay-os-scheduler.service"},
			},
		},
		{ID: "free", Name: "Free"},
	}
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{
		{
			ServerID:      "busy",
			Name:          "Busy",
			Reachable:     true,
			MemoryAvailMB: 8000,
			DiskFreeGB:    100,
			CPUCores:      4,
			ExpectedUnits: []string{"relay-os-scheduler.service"},
		},
		{
			ServerID:      "free",
			Name:          "Free",
			Reachable:     true,
			MemoryAvailMB: 8000,
			DiskFreeGB:    100,
			CPUCores:      4,
		},
	}}

	decision := place.Score(model.WorkloadRequest{
		Name:                 "relay-os-worker",
		Runtime:              model.RuntimeSystemd,
		MinMemoryFreeMB:      512,
		AntiAffinityServices: []string{"relay-os-scheduler"},
	}, servers, snap, place.Options{})

	if decision.RecommendedServerID != "free" {
		t.Fatalf("recommended = %q, want free; %#v", decision.RecommendedServerID, decision.Candidates)
	}
	for _, c := range decision.Candidates {
		if c.ServerID != "busy" {
			continue
		}
		if c.Eligible {
			t.Fatal("busy host should be rejected for systemd unit anti-affinity")
		}
		if len(c.RejectReasons) == 0 || !strings.Contains(c.RejectReasons[0], "anti-affinity (systemd)") {
			t.Fatalf("reject reason should mention systemd: %v", c.RejectReasons)
		}
	}
}

func TestScoreSystemdAntiAffinityActiveUnit(t *testing.T) {
	t.Parallel()

	servers := []inventory.ResolvedServer{{ID: "host", Name: "Host"}}
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{{
		ServerID:      "host",
		Name:          "Host",
		Reachable:     true,
		MemoryAvailMB: 8000,
		DiskFreeGB:    100,
		CPUCores:      4,
		UnitStatuses: []model.UnitStatusFacts{
			{Unit: "relay-os-scheduler.service", ActiveState: "active"},
		},
	}}}

	decision := place.Score(model.WorkloadRequest{
		Name:                 "worker",
		Runtime:              model.RuntimeSystemd,
		AntiAffinityServices: []string{"relay-os-scheduler.service"},
	}, servers, snap, place.Options{})

	if decision.Candidates[0].Eligible {
		t.Fatal("expected reject for active unit")
	}
	if !strings.Contains(decision.Candidates[0].RejectReasons[0], "active unit") {
		t.Fatalf("reasons = %v", decision.Candidates[0].RejectReasons)
	}
}

func TestScoreSystemdAntiAffinityCrossRuntimeContainer(t *testing.T) {
	t.Parallel()

	servers := []inventory.ResolvedServer{{ID: "host", Name: "Host"}}
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{{
		ServerID:      "host",
		Name:          "Host",
		Reachable:     true,
		MemoryAvailMB: 8000,
		DiskFreeGB:    100,
		CPUCores:      4,
		Containers:    []model.ContainerFacts{{Name: "postgres", State: "running"}},
	}}}

	decision := place.Score(model.WorkloadRequest{
		Name:                 "db-sidekick",
		Runtime:              model.RuntimeSystemd,
		AntiAffinityServices: []string{"postgres"},
	}, servers, snap, place.Options{})

	if decision.Candidates[0].Eligible {
		t.Fatal("systemd place should still reject when anti-affinity names a Docker container")
	}
	if !strings.Contains(decision.Candidates[0].RejectReasons[0], "container/service") {
		t.Fatalf("reasons = %v", decision.Candidates[0].RejectReasons)
	}
}

func TestScoreDockerIgnoresUnitAntiAffinity(t *testing.T) {
	t.Parallel()

	// Default docker runtime must not reject solely because a systemd unit exists.
	servers := []inventory.ResolvedServer{{ID: "host", Name: "Host"}}
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{{
		ServerID:      "host",
		Name:          "Host",
		Reachable:     true,
		MemoryAvailMB: 8000,
		DiskFreeGB:    100,
		CPUCores:      4,
		ExpectedUnits: []string{"relay-os-scheduler.service"},
	}}}

	decision := place.Score(model.WorkloadRequest{
		Name:                 "api",
		AntiAffinityServices: []string{"relay-os-scheduler"},
	}, servers, snap, place.Options{})

	if !decision.Candidates[0].Eligible {
		t.Fatalf("docker runtime should ignore unit-only anti-affinity; reasons=%v", decision.Candidates[0].RejectReasons)
	}
}

func TestScoreSystemdSkipsDockerMemoryHeavyColocation(t *testing.T) {
	t.Parallel()

	servers := []inventory.ResolvedServer{
		{
			ID:               "heavy",
			Name:             "Heavy",
			ExpectedServices: []string{"nextcloud", "postgres"},
		},
		{ID: "light", Name: "Light"},
	}
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{
		{
			ServerID:         "heavy",
			Name:             "Heavy",
			Reachable:        true,
			MemoryAvailMB:    8000,
			DiskFreeGB:       100,
			CPUCores:         4,
			ExpectedServices: []string{"nextcloud", "postgres"},
			Containers: []model.ContainerFacts{
				{Name: "nextcloud"},
				{Name: "postgres"},
			},
		},
		{
			ServerID:      "light",
			Name:          "Light",
			Reachable:     true,
			MemoryAvailMB: 8000,
			DiskFreeGB:    100,
			CPUCores:      4,
		},
	}}

	docker := place.Score(model.WorkloadRequest{
		Name:            "api",
		MinMemoryFreeMB: 512,
	}, servers, snap, place.Options{})
	if docker.RecommendedServerID != "light" {
		t.Fatalf("docker should prefer light away from memory-heavy containers; got %q", docker.RecommendedServerID)
	}

	systemd := place.Score(model.WorkloadRequest{
		Name:            "worker.service",
		Runtime:         model.RuntimeSystemd,
		MinMemoryFreeMB: 512,
	}, servers, snap, place.Options{})
	// Without Docker colocation penalty, both hosts score similarly; either is fine,
	// but heavy must remain eligible (not soft-eliminated by compose heuristics).
	for _, c := range systemd.Candidates {
		if c.ServerID == "heavy" && !c.Eligible {
			t.Fatalf("systemd should not reject heavy for Docker memory-heavy colocation: %#v", c)
		}
		if c.ServerID == "heavy" {
			for _, con := range c.Cons {
				if strings.Contains(con, "memory-sensitive") {
					t.Fatalf("systemd should skip Docker memory-heavy cons: %v", c.Cons)
				}
			}
		}
	}
}

func TestScoreSystemdReusesCapacityHardRules(t *testing.T) {
	t.Parallel()

	servers := []inventory.ResolvedServer{{ID: "tiny", Name: "Tiny"}}
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{{
		ServerID:      "tiny",
		Name:          "Tiny",
		Reachable:     true,
		MemoryAvailMB: 256,
		DiskFreeGB:    5,
		CPUCores:      2,
	}}}

	decision := place.Score(model.WorkloadRequest{
		Name:            "worker",
		Runtime:         model.RuntimeSystemd,
		MinMemoryFreeMB: 2048,
	}, servers, snap, place.Options{})
	if decision.Candidates[0].Eligible {
		t.Fatal("systemd place must still enforce memory floor")
	}
}

func TestScoreBatchSystemdReservesUnitsNotContainers(t *testing.T) {
	t.Parallel()

	servers := []inventory.ResolvedServer{
		{ID: "a", Name: "A"},
		{ID: "b", Name: "B"},
	}
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{
		{ServerID: "a", Name: "A", Reachable: true, MemoryAvailMB: 8000, DiskFreeGB: 100, CPUCores: 4},
		{ServerID: "b", Name: "B", Reachable: true, MemoryAvailMB: 8000, DiskFreeGB: 100, CPUCores: 4},
	}}
	reqs := []model.WorkloadRequest{
		{
			Name:                 "relay-os-scheduler",
			Runtime:              model.RuntimeSystemd,
			MinMemoryFreeMB:      512,
			AntiAffinityServices: []string{"relay-os-scheduler"},
		},
		{
			Name:                 "relay-os-worker",
			Runtime:              model.RuntimeSystemd,
			MinMemoryFreeMB:      512,
			AntiAffinityServices: []string{"relay-os-scheduler"},
		},
	}
	plan := place.ScoreBatch(reqs, servers, snap, place.Options{})
	if plan.Steps[0].RecommendedServerID == "" {
		t.Fatalf("step0 needs a host: %#v", plan.Steps[0])
	}
	if plan.Steps[1].RecommendedServerID == "" {
		t.Fatalf("step1 needs a host: %#v", plan.Steps[1])
	}
	if plan.Steps[0].RecommendedServerID == plan.Steps[1].RecommendedServerID {
		t.Fatalf("systemd anti-affinity should spread scheduler/worker across hosts; both on %q (%s)",
			plan.Steps[0].RecommendedServerID, plan.Summary)
	}

	// Original snapshot must be unchanged (no fake containers leaked).
	for _, h := range snap.Hosts {
		if len(h.Containers) != 0 {
			t.Fatalf("batch must not mutate caller's containers: %#v", h.Containers)
		}
		if len(h.ExpectedUnits) != 0 {
			t.Fatalf("batch must not mutate caller's expectedUnits: %#v", h.ExpectedUnits)
		}
	}
}

func TestScoreBatchSystemdSubtractsCapacity(t *testing.T) {
	t.Parallel()

	servers := []inventory.ResolvedServer{
		{ID: "only", Name: "Only", Constraints: inventory.ResourceConstraints{MinMemoryFreeMb: ptrFloat(256)}},
	}
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{
		{ServerID: "only", Name: "Only", Reachable: true, MemoryAvailMB: 3000, DiskFreeGB: 40, CPUCores: 4},
	}}
	reqs := []model.WorkloadRequest{
		{Name: "a", Runtime: model.RuntimeSystemd, MinMemoryFreeMB: 2000},
		{Name: "b", Runtime: model.RuntimeSystemd, MinMemoryFreeMB: 2000},
	}
	plan := place.ScoreBatch(reqs, servers, snap, place.Options{})
	if plan.Steps[0].RecommendedServerID != "only" {
		t.Fatalf("step0 = %q", plan.Steps[0].RecommendedServerID)
	}
	if !plan.Steps[1].NeedsNewServer {
		t.Fatal("expected second systemd workload to need a new server after virtual mem subtraction")
	}
}
