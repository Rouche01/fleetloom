package advise_test

import (
	"slices"
	"testing"

	"github.com/Rouche01/fleetloom/internal/advise"
	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
)

func ptrFloat(v float64) *float64 { return &v }

func TestUnderPressureIgnoresStaleSwapWhenHealthy(t *testing.T) {
	t.Parallel()

	facts := model.HostFacts{
		ServerID:        "home-thinkpad",
		Name:            "home-thinkpad",
		Reachable:       true,
		CPUCores:        8,
		Load1:           0.4,
		MemoryAvailMB:   4800,
		DiskFreeGB:      80,
		DiskUsedPercent: 40,
		SwapTotalMB:     8192,
		SwapUsedMB:      718,
		MemoryPSI: &model.PSIMemoryFacts{
			SomeAvg10: 0, SomeAvg60: 0, SomeAvg300: 0,
			FullAvg10: 0, FullAvg60: 0, FullAvg300: 0,
		},
	}
	c := inventory.ResourceConstraints{
		MinMemoryFreeMb: ptrFloat(1024),
		MinDiskFreeGb:   ptrFloat(10),
	}
	ok, reasons := advise.UnderPressure(facts, c)
	if ok {
		t.Fatalf("stale swap with healthy MemAvailable must not be under pressure; reasons=%v", reasons)
	}
}

func TestUnderPressureFromElevatedMemoryPSI(t *testing.T) {
	t.Parallel()

	facts := model.HostFacts{
		ServerID:        "hot",
		Name:            "Hot",
		Reachable:       true,
		CPUCores:        4,
		Load1:           0.2,
		Load5:           0.2,
		MemoryAvailMB:   6000,
		DiskFreeGB:      100,
		DiskUsedPercent: 20,
		SwapTotalMB:     2048,
		SwapUsedMB:      0,
		MemoryPSI: &model.PSIMemoryFacts{
			SomeAvg10: 9.5,
			SomeAvg60: 6.0,
		},
	}
	ok, reasons := advise.UnderPressure(facts, inventory.ResourceConstraints{})
	if !ok {
		t.Fatal("elevated memory PSI must mark under pressure")
	}
	if len(reasons) == 0 {
		t.Fatal("expected PSI reason")
	}
}

func TestUnderPressureIgnoresHighDiskPercentWithAmpleFree(t *testing.T) {
	t.Parallel()

	facts := model.HostFacts{
		Reachable:       true,
		CPUCores:        4,
		Load1:           0.2,
		Load5:           0.2,
		MemoryAvailMB:   8000,
		DiskFreeGB:      280,
		DiskUsedPercent: 86,
	}
	ok, reasons := advise.UnderPressure(facts, inventory.ResourceConstraints{
		MinDiskFreeGb: ptrFloat(20),
	})
	if ok {
		t.Fatalf("86%% used with 280 GiB free must not be under pressure; reasons=%v", reasons)
	}
}

func TestUnderPressureIgnoresBriefLoad1Spike(t *testing.T) {
	t.Parallel()

	facts := model.HostFacts{
		Reachable:       true,
		CPUCores:        4,
		Load1:           4.0, // 1.0 per core spike
		Load5:           1.2, // 0.3 per core sustained
		MemoryAvailMB:   8000,
		DiskFreeGB:      100,
		DiskUsedPercent: 40,
	}
	ok, reasons := advise.UnderPressure(facts, inventory.ResourceConstraints{})
	if ok {
		t.Fatalf("Load1 spike with calm Load5 must not be under pressure; reasons=%v", reasons)
	}
}

func TestUnderPressureLabelsLoad1Fallback(t *testing.T) {
	t.Parallel()

	facts := model.HostFacts{
		Reachable:       true,
		CPUCores:        4,
		Load1:           4.0,
		MemoryAvailMB:   8000,
		DiskFreeGB:      100,
		DiskUsedPercent: 40,
	}
	ok, reasons := advise.UnderPressure(facts, inventory.ResourceConstraints{})
	if !ok || !slices.Contains(reasons, "load1/core 1.00") {
		t.Fatalf("missing load5 should fall back to load1 and say so; reasons=%v", reasons)
	}
}

func TestUnderPressureFromSustainedCPUPSI(t *testing.T) {
	t.Parallel()

	facts := model.HostFacts{
		Reachable:       true,
		CPUCores:        4,
		Load1:           1.2, // 0.3 per core — under default max
		Load5:           1.2,
		MemoryAvailMB:   8000,
		DiskFreeGB:      100,
		DiskUsedPercent: 40,
		CPUPSI:          &model.PSIFacts{SomeAvg10: 8.0, SomeAvg60: 28.0},
	}
	ok, reasons := advise.UnderPressure(facts, inventory.ResourceConstraints{})
	if !ok || !slices.Contains(reasons, "cpu PSI some.avg60=28.00") {
		t.Fatalf("sustained CPU PSI must mark under pressure; reasons=%v", reasons)
	}
}

func TestUnderPressureIgnoresElevatedOnlyCPUPSI(t *testing.T) {
	t.Parallel()

	facts := model.HostFacts{
		Reachable:       true,
		CPUCores:        4,
		Load1:           1.2,
		Load5:           1.2,
		MemoryAvailMB:   8000,
		DiskFreeGB:      100,
		DiskUsedPercent: 40,
		CPUPSI:          &model.PSIFacts{SomeAvg10: 12.0, SomeAvg60: 8.0},
	}
	ok, reasons := advise.UnderPressure(facts, inventory.ResourceConstraints{})
	if ok {
		t.Fatalf("elevated-only CPU PSI should stay soft (place penalty), not UnderPressure; reasons=%v", reasons)
	}
}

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

func TestBuildDeploymentBriefUsesProxyNetwork(t *testing.T) {
	t.Parallel()

	servers := []inventory.ResolvedServer{
		{
			ID:   "edge",
			Name: "Edge",
			Tags: []string{"public-apps"},
			DeployProfile: &inventory.DeployProfile{
				StacksDir:    "/opt/stacks",
				DomainSuffix: "example.com",
			},
			Constraints: inventory.ResourceConstraints{
				MinMemoryFreeMb: ptrFloat(1024),
				MinDiskFreeGb:   ptrFloat(10),
			},
		},
	}
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{{
		ServerID:       "edge",
		Name:           "Edge",
		Reachable:      true,
		CPUCores:       4,
		Load1:          0.2,
		MemoryAvailMB:  8000,
		DiskFreeGB:     100,
		ListeningPorts: []int{22, 80, 443},
		DockerNetworks: []string{"bridge", "proxy"},
		ComposeStackDirs: []model.ComposeStackDir{
			{Project: "caddy", Path: "/opt/stacks/caddy"},
		},
		Proxies: []model.ProxyFacts{{
			Kind:          "caddy",
			Source:        "container",
			ContainerName: "caddy",
			Networks:      []string{"proxy"},
		}},
		Containers: []model.ContainerFacts{
			{Name: "caddy", Image: "caddy:2", State: "running", Status: "Up", Ports: "0.0.0.0:80->80/tcp"},
		},
	}}}

	brief, err := advise.BuildDeploymentBrief(servers, snap, advise.DeployOptions{
		HostID: "edge",
		Request: model.WorkloadRequest{
			Name:            "photos",
			Tags:            []string{"public-apps"},
			MinMemoryFreeMB: 2048,
			Stateful:        true,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if brief.Networking.Strategy != "proxy_network" || brief.Networking.AttachNetwork != "proxy" {
		t.Fatalf("networking = %#v", brief.Networking)
	}
	if brief.StackPath != "/opt/stacks/photos" {
		t.Fatalf("stackPath = %q", brief.StackPath)
	}
	if brief.Networking.DomainHint != "photos.example.com" {
		t.Fatalf("domainHint = %q", brief.Networking.DomainHint)
	}
	if brief.SuggestedMemoryLimitMB <= 0 {
		t.Fatalf("expected memory limit, got %d", brief.SuggestedMemoryLimitMB)
	}
	if len(brief.Checklist) == 0 {
		t.Fatal("expected checklist")
	}
}
