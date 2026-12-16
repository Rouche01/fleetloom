package demo_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Rouche01/fleetloom/internal/demo"
	"github.com/Rouche01/fleetloom/internal/model"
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

	sysDecision, err := a.Place(context.Background(), demo.SampleSystemdWorkload())
	if err != nil {
		t.Fatalf("Place systemd: %v", err)
	}
	if sysDecision.Request.Runtime != model.RuntimeSystemd {
		t.Fatalf("runtime = %q", sysDecision.Request.Runtime)
	}
	if !sysDecision.NeedsNewServer {
		t.Fatalf("expected NeedsNewServer for internal-only + jobsync anti-affinity; summary=%q", sysDecision.Summary)
	}
	if !strings.Contains(sysDecision.Summary, "systemd") && !strings.Contains(sysDecision.Summary, "anti-affinity") {
		// Summary may list rejects; at least one candidate should mention systemd anti-affinity.
		saw := false
		for _, c := range sysDecision.Candidates {
			for _, r := range c.RejectReasons {
				if strings.Contains(r, "anti-affinity (systemd)") {
					saw = true
				}
			}
		}
		if !saw {
			t.Fatalf("expected systemd anti-affinity reject; summary=%q candidates=%#v", sysDecision.Summary, sysDecision.Candidates)
		}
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
