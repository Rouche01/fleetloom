package summarize_test

import (
	"strings"
	"testing"

	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/summarize"
)

func TestDoctorSummaryIgnoresRecommendationFails(t *testing.T) {
	t.Parallel()
	summary := summarize.Doctor([]model.DoctorCheck{
		{ID: "inventory", Status: model.DoctorPass, Level: model.DoctorLevelRequired},
		{ID: "setup.tags", Status: model.DoctorWarn, Level: model.DoctorLevelRecommended, Message: "no tags"},
		{ID: "setup.telemetry.hub", Status: model.DoctorWarn, Level: model.DoctorLevelOptional, Message: "no hub"},
	})
	if strings.Contains(strings.ToLower(summary), "fix:") {
		t.Fatalf("recommendations must not become fix: %q", summary)
	}
	if !strings.Contains(summary, "setup works") {
		t.Fatalf("summary=%q", summary)
	}
	if !strings.Contains(summary, "1 recommendation") || !strings.Contains(summary, "1 nice-to-have") {
		t.Fatalf("summary=%q", summary)
	}
}

func TestFleetSummaryStaleSwapNotUnderPressure(t *testing.T) {
	t.Parallel()

	summary := summarize.Fleet(model.FleetSnapshot{
		Hosts: []model.HostFacts{
			{
				ServerID:        "home-thinkpad",
				Name:            "home-thinkpad",
				Reachable:       true,
				CPUCores:        8,
				Load1:           0.3,
				MemoryAvailMB:   4800,
				DiskUsedPercent: 35,
				SwapTotalMB:     8192,
				SwapUsedMB:      718,
				MemoryPSI: &model.PSIMemoryFacts{
					SomeAvg10: 0, SomeAvg60: 0, SomeAvg300: 0,
					FullAvg10: 0, FullAvg60: 0, FullAvg300: 0,
				},
			},
		},
	})
	if strings.Contains(summary, "is under pressure") {
		t.Fatalf("stale swap must not mark under pressure: %q", summary)
	}
	if !strings.Contains(summary, "swap occupied (informational)") {
		t.Fatalf("expected informational swap note in %q", summary)
	}
	if strings.Contains(summary, "significant swap") {
		t.Fatalf("old significant-swap wording should be gone: %q", summary)
	}
}

func TestMaintenanceSummaryNeedsReboot(t *testing.T) {
	t.Parallel()

	summary := summarize.Maintenance([]model.HostMaintenanceRow{
		{
			ServerID:       "home-thinkpad",
			Name:           "home-thinkpad",
			Reachable:      true,
			RebootRequired: true,
			Actions: []model.MaintenanceAction{
				{Kind: model.MaintenanceActionReboot, Priority: model.MaintenancePriorityRecommended},
			},
		},
		{
			ServerID:  "sovg-1",
			Name:      "Sovg-1",
			Reachable: true,
		},
	})
	if !strings.Contains(strings.ToLower(summary), "home-thinkpad needs a reboot") {
		t.Fatalf("summary = %q", summary)
	}
}

func TestFleetSummaryHealthy(t *testing.T) {
	t.Parallel()

	summary := summarize.Fleet(model.FleetSnapshot{
		Hosts: []model.HostFacts{
			{
				ServerID:        "sovg-1",
				Name:            "Sovg-1",
				Reachable:       true,
				CPUCores:        4,
				Load1:           0.4,
				MemoryAvailMB:   6000,
				DiskUsedPercent: 40,
				Containers: []model.ContainerFacts{
					{Name: "stirling-pdf", CPUPercent: 12.5},
					{Name: "vaultwarden", CPUPercent: 1.2},
				},
			},
		},
	})
	if !strings.Contains(summary, "Sovg-1 is healthy") {
		t.Fatalf("summary = %q", summary)
	}
	if !strings.Contains(summary, "stirling-pdf") {
		t.Fatalf("expected heaviest service in %q", summary)
	}
}

func TestDegradingIssuesSkipsInfo(t *testing.T) {
	t.Parallel()

	var h model.HostFacts
	h.AppendCollectionIssue(model.NewCollectionIssue(
		"docker.empty",
		model.CollectionSeverityInfo,
		"no containers",
		"",
		"",
		"",
	))
	h.AppendCollectionIssue(model.NewCollectionIssue(
		"docker.ps",
		model.CollectionSeverityWarn,
		"ps missing",
		"partial",
		"hint here",
		"",
	))
	got := summarize.DegradingIssues(h)
	if len(got) != 1 || got[0].Code != "docker.ps" {
		t.Fatalf("DegradingIssues = %#v", got)
	}
	issue, ok := summarize.PrimaryDegradingIssue(h)
	if !ok || issue.Code != "docker.ps" {
		t.Fatalf("PrimaryDegradingIssue = %#v ok=%v", issue, ok)
	}
}

func TestFleetSummaryCollectionDegraded(t *testing.T) {
	t.Parallel()

	var host model.HostFacts
	host.ServerID = "sovg-1"
	host.Name = "Sovg-1"
	host.Reachable = true
	host.CPUCores = 4
	host.Load1 = 0.2
	host.MemoryAvailMB = 6000
	host.DiskUsedPercent = 40
	host.AppendCollectionIssue(model.NewCollectionIssue(
		"docker.ps",
		model.CollectionSeverityWarn,
		"docker ps data missing; using docker stats only",
		"identity may be incomplete",
		"Run fleetloom doctor",
		"",
	))

	summary := summarize.Fleet(model.FleetSnapshot{Hosts: []model.HostFacts{host}})
	if strings.Contains(summary, "is healthy") {
		t.Fatalf("degraded host must not be called healthy: %q", summary)
	}
	if !strings.Contains(summary, "degraded") {
		t.Fatalf("expected degraded note in %q", summary)
	}
	if !strings.Contains(summary, "docker.ps") && !strings.Contains(summary, "docker ps data missing") {
		t.Fatalf("expected issue brief in %q", summary)
	}
	if !strings.Contains(summary, "fleetloom doctor") {
		t.Fatalf("expected hint in %q", summary)
	}
}

func TestHostSummaryIncludesTelemetryNote(t *testing.T) {
	t.Parallel()
	detail := model.HostDetail{
		ServerID: "home",
		Name:     "home",
		Facts: model.HostFacts{
			Reachable:     true,
			MemoryAvailMB: 4096,
			DiskFreeGB:    100,
			Load1:         0.5,
			Load5:         0.8,
			Telemetry: &model.TelemetryProvenance{
				Provider: "beszel",
				Window:   "15m",
			},
		},
	}
	sum := summarize.Host(detail)
	if !strings.Contains(sum, "load5 from beszel 15m avg") {
		t.Fatalf("summary = %q", sum)
	}
}

func TestFleetSummaryIncludesTelemetryEnrichment(t *testing.T) {
	t.Parallel()
	snap := model.FleetSnapshot{Hosts: []model.HostFacts{{
		ServerID:  "home",
		Name:      "home",
		Reachable: true,
		CPUCores:  4,
		Load5:     0.2,
		Telemetry: &model.TelemetryProvenance{Provider: "beszel", Window: "15m"},
	}}}
	sum := summarize.Fleet(snap)
	if !strings.Contains(sum, "Hub telemetry") {
		t.Fatalf("summary = %q", sum)
	}
}

func TestHostSummaryIncludesCollectionIssue(t *testing.T) {
	t.Parallel()

	var facts model.HostFacts
	facts.Reachable = true
	facts.MemoryAvailMB = 4000
	facts.DiskFreeGB = 20
	facts.AppendCollectionIssue(model.NewCollectionIssue(
		"docker.unavailable",
		model.CollectionSeverityError,
		"no container data",
		"containers unavailable",
		"run fleetloom doctor",
		"",
	))
	summary := summarize.Host(model.HostDetail{
		ServerID: "lab",
		Name:     "Lab",
		Facts:    facts,
	})
	if !strings.Contains(strings.ToLower(summary), "degraded") {
		t.Fatalf("summary = %q", summary)
	}
	if !strings.Contains(summary, "fleetloom doctor") {
		t.Fatalf("expected hint in %q", summary)
	}
}

func TestFleetSummaryIncludesDrift(t *testing.T) {
	t.Parallel()

	summary := summarize.Fleet(model.FleetSnapshot{
		Hosts: []model.HostFacts{
			{
				ServerID:        "sovg-1",
				Name:            "Sovg-1",
				Reachable:       true,
				CPUCores:        4,
				Load1:           0.2,
				MemoryAvailMB:   6000,
				DiskUsedPercent: 40,
			},
		},
		Drift: []model.DriftFinding{
			{
				ServerID: "sovg-1",
				HostName: "Sovg-1",
				Kind:     model.DriftMissingExpected,
				Target:   "stirling-pdf",
			},
		},
	})
	if !strings.Contains(summary, "missing expected service stirling-pdf on Sovg-1") {
		t.Fatalf("summary = %q", summary)
	}
	if strings.Contains(summary, "no host is under immediate pressure") {
		t.Fatalf("did not expect pressure-clear phrase with drift: %q", summary)
	}
}

func TestFleetSummaryIncludesUnitDrift(t *testing.T) {
	t.Parallel()

	summary := summarize.Fleet(model.FleetSnapshot{
		Hosts: []model.HostFacts{
			{
				ServerID:        "home",
				Name:            "Home",
				Reachable:       true,
				CPUCores:        4,
				Load1:           0.1,
				MemoryAvailMB:   8000,
				DiskUsedPercent: 20,
			},
		},
		Drift: []model.DriftFinding{
			{
				ServerID: "home",
				HostName: "Home",
				Kind:     model.DriftMissingExpectedUnit,
				Target:   "relay-os-scheduler.service",
			},
			{
				ServerID: "home",
				HostName: "Home",
				Kind:     model.DriftUnitNotActive,
				Target:   "relay-os-admin.service",
			},
		},
	})
	if !strings.Contains(summary, "missing expected unit relay-os-scheduler.service on Home") {
		t.Fatalf("summary = %q", summary)
	}
	if !strings.Contains(summary, "expected unit not active: relay-os-admin.service on Home") {
		t.Fatalf("summary = %q", summary)
	}
}

func TestPlacementSummaryRecommend(t *testing.T) {
	t.Parallel()

	summary := summarize.Placement(model.PlacementDecision{
		Request:             model.WorkloadRequest{Name: "batch-worker"},
		RecommendedServerID: "lab-cpu",
		NeedsNewServer:      false,
		Candidates: []model.PlacementCandidate{
			{
				ServerID: "lab-cpu",
				Name:     "Lab CPU box",
				Eligible: true,
				Pros:     []string{"tagged cpu-heavy", "11.7 GiB memory available"},
			},
			{
				ServerID:      "sovg-1",
				Name:          "Sovg-1",
				Eligible:      false,
				RejectReasons: []string{"available memory 900 MiB below required 2048 MiB"},
			},
		},
	})
	if !strings.Contains(summary, "Deploy batch-worker to Lab CPU box") {
		t.Fatalf("summary = %q", summary)
	}
	if !strings.Contains(summary, "not Sovg-1") {
		t.Fatalf("expected alternative rejection in %q", summary)
	}
}

func TestPlacementSummaryNeedsNewServer(t *testing.T) {
	t.Parallel()

	summary := summarize.Placement(model.PlacementDecision{
		Request:        model.WorkloadRequest{Name: "nextcloud"},
		NeedsNewServer: true,
		Candidates: []model.PlacementCandidate{
			{
				ServerID:      "tiny",
				Name:          "Tiny",
				Eligible:      false,
				RejectReasons: []string{"available memory 512 MiB below required 4096 MiB"},
			},
		},
	})
	if !strings.Contains(summary, "consider adding a new server") {
		t.Fatalf("summary = %q", summary)
	}
}
