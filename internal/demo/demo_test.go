package demo_test

import (
	"context"
	"testing"

	"github.com/Rouche01/fleetloom/internal/demo"
)

func TestNewAppStatusPlaceHeadroomOffline(t *testing.T) {
	t.Parallel()

	a, err := demo.NewApp()
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}

	status, err := a.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if status.Summary == "" {
		t.Fatal("empty status summary")
	}
	if len(status.Snapshot.Hosts) != 2 {
		t.Fatalf("hosts = %d, want 2", len(status.Snapshot.Hosts))
	}
	var sawHome bool
	for _, h := range status.Snapshot.Hosts {
		if !h.Reachable {
			t.Fatalf("host %s unreachable in demo mode", h.ServerID)
		}
		if h.CPUPSI == nil {
			t.Fatalf("host %s missing cpuPsi in demo fixtures", h.ServerID)
		}
		if h.ServerID == "home-box" {
			sawHome = true
			// load5-dominant (4.40 on 8 cores) with low CPU PSI → I/O-wait story.
			if h.CPUPSIElevated() || h.CPUPSISustained() {
				t.Fatalf("home-box should have low CPU PSI for I/O-wait demo, got %#v", h.CPUPSI)
			}
			if h.Load5 <= h.Load1 {
				t.Fatalf("home-box fixture should keep load5 > load1, got load1=%v load5=%v", h.Load1, h.Load5)
			}
		}
	}
	if !sawHome {
		t.Fatal("expected home-box in demo snapshot")
	}

	decision, err := a.Place(context.Background(), demo.SampleWorkload())
	if err != nil {
		t.Fatalf("Place: %v", err)
	}
	if decision.Summary == "" {
		t.Fatal("empty place summary")
	}
	if decision.RecommendedServerID == "" && !decision.NeedsNewServer {
		t.Fatal("expected recommendation or NeedsNewServer")
	}

	report, err := a.Headroom(context.Background())
	if err != nil {
		t.Fatalf("Headroom: %v", err)
	}
	if report.Summary == "" {
		t.Fatal("empty headroom summary")
	}
	if len(report.Hosts) != 2 {
		t.Fatalf("headroom hosts = %d, want 2", len(report.Hosts))
	}

	diag, err := a.Diagnose(context.Background(), "vps-1", 0)
	if err != nil {
		t.Fatalf("Diagnose: %v", err)
	}
	if diag.Summary == "" {
		t.Fatal("empty diagnose summary")
	}
	if len(diag.Findings) == 0 {
		t.Fatal("expected demo diagnose findings")
	}
}
