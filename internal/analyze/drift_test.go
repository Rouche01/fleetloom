package analyze_test

import (
	"testing"

	"github.com/Rouche01/fleetloom/internal/analyze"
	"github.com/Rouche01/fleetloom/internal/model"
)

func TestDetectDriftMissingUnhealthyUnexpected(t *testing.T) {
	t.Parallel()

	snap := model.FleetSnapshot{
		Hosts: []model.HostFacts{
			{
				ServerID:         "sovg-1",
				Name:             "Sovg-1",
				Reachable:        true,
				ExpectedServices: []string{"vaultwarden", "nextcloud", "stirling-pdf"},
				Containers: []model.ContainerFacts{
					{Name: "vaultwarden", Image: "vaultwarden/server", State: "running", Status: "Up 2 days (healthy)"},
					{Name: "nextcloud", Image: "nextcloud:stable", State: "exited", Status: "Exited (1) 3 minutes ago"},
					{Name: "orphan-redis", Image: "redis:7", State: "running", Status: "Up 1 hour"},
				},
			},
		},
	}

	findings := analyze.DetectDrift(snap)
	kinds := map[string]int{}
	targets := map[string]string{}
	for _, f := range findings {
		kinds[f.Kind]++
		targets[f.Kind+"|"+f.Target] = f.Kind
	}

	if kinds[model.DriftMissingExpected] != 1 {
		t.Fatalf("missing_expected = %d, want 1; findings=%v", kinds[model.DriftMissingExpected], findings)
	}
	if _, ok := targets[model.DriftMissingExpected+"|stirling-pdf"]; !ok {
		t.Fatalf("expected missing stirling-pdf; findings=%v", findings)
	}
	if kinds[model.DriftUnhealthyContainer] != 1 {
		t.Fatalf("unhealthy = %d, want 1; findings=%v", kinds[model.DriftUnhealthyContainer], findings)
	}
	if kinds[model.DriftUnexpectedRunning] != 1 {
		t.Fatalf("unexpected = %d, want 1; findings=%v", kinds[model.DriftUnexpectedRunning], findings)
	}
}

func TestDetectDriftComposeProjectMatch(t *testing.T) {
	t.Parallel()

	snap := model.FleetSnapshot{
		Hosts: []model.HostFacts{
			{
				ServerID:         "lab",
				Name:             "Lab",
				Reachable:        true,
				ExpectedServices: []string{"jobsync"},
				Containers: []model.ContainerFacts{
					{
						Name:           "jobsync-api-1",
						Image:          "ghcr.io/example/api:latest",
						State:          "running",
						Status:         "Up 10 minutes",
						ComposeProject: "jobsync",
					},
				},
			},
		},
	}

	findings := analyze.DetectDrift(snap)
	if len(findings) != 0 {
		t.Fatalf("expected no drift, got %#v", findings)
	}
}

func TestDetectDriftSkipsUnreachable(t *testing.T) {
	t.Parallel()

	snap := model.FleetSnapshot{
		Hosts: []model.HostFacts{
			{
				ServerID:         "down",
				Reachable:        false,
				ExpectedServices: []string{"anything"},
				ExpectedUnits:    []string{"app.service"},
			},
		},
	}
	if findings := analyze.DetectDrift(snap); len(findings) != 0 {
		t.Fatalf("expected no findings, got %#v", findings)
	}
}

func TestDetectDriftExpectedUnits(t *testing.T) {
	t.Parallel()

	snap := model.FleetSnapshot{
		Hosts: []model.HostFacts{
			{
				ServerID:      "home",
				Name:          "Home",
				Reachable:     true,
				ExpectedUnits: []string{"relay-os-scheduler.service", "relay-os-admin.service", "gone.service"},
				UnitStatuses: []model.UnitStatusFacts{
					{
						Unit:        "relay-os-scheduler.service",
						LoadState:   "loaded",
						ActiveState: "active",
						SubState:    "running",
						MainPID:     100,
					},
					{
						Unit:        "relay-os-admin.service",
						LoadState:   "loaded",
						ActiveState: "failed",
						SubState:    "failed",
					},
					{
						Unit:        "gone.service",
						LoadState:   "not-found",
						ActiveState: "inactive",
					},
				},
			},
		},
	}

	findings := analyze.DetectDrift(snap)
	kinds := map[string]int{}
	targets := map[string]string{}
	for _, f := range findings {
		kinds[f.Kind]++
		targets[f.Kind+"|"+f.Target] = f.Detail
	}
	if kinds[model.DriftMissingExpectedUnit] != 1 {
		t.Fatalf("missing_expected_unit = %d, want 1; findings=%#v", kinds[model.DriftMissingExpectedUnit], findings)
	}
	if _, ok := targets[model.DriftMissingExpectedUnit+"|gone.service"]; !ok {
		t.Fatalf("expected gone.service missing; findings=%#v", findings)
	}
	if kinds[model.DriftUnitNotActive] != 1 {
		t.Fatalf("unit_not_active = %d, want 1; findings=%#v", kinds[model.DriftUnitNotActive], findings)
	}
	if _, ok := targets[model.DriftUnitNotActive+"|relay-os-admin.service"]; !ok {
		t.Fatalf("expected admin unit_not_active; findings=%#v", findings)
	}
	for _, f := range findings {
		if f.Target == "relay-os-scheduler.service" {
			t.Fatalf("active scheduler should not drift; findings=%#v", findings)
		}
	}
}

func TestDetectDriftUnitActivatingOK(t *testing.T) {
	t.Parallel()

	snap := model.FleetSnapshot{
		Hosts: []model.HostFacts{
			{
				ServerID:      "home",
				Reachable:     true,
				ExpectedUnits: []string{"boot.service"},
				UnitStatuses: []model.UnitStatusFacts{
					{Unit: "boot.service", LoadState: "loaded", ActiveState: "activating", SubState: "start"},
				},
			},
		},
	}
	if findings := analyze.DetectDrift(snap); len(findings) != 0 {
		t.Fatalf("activating should not drift, got %#v", findings)
	}
}
