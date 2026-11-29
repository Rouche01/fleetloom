package summarize_test

import (
	"strings"
	"testing"

	"github.com/richardemate/fleetloom/internal/model"
	"github.com/richardemate/fleetloom/internal/summarize"
)

func TestFleetSummaryHealthy(t *testing.T) {
	t.Parallel()

	summary := summarize.Fleet(model.FleetSnapshot{
		Hosts: []model.HostFacts{
			{
				ServerID:      "sovg-1",
				Name:          "Sovg-1",
				Reachable:     true,
				CPUCores:      4,
				Load1:         0.4,
				MemoryAvailMB: 6000,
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
