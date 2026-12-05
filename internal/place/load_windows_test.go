package place_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/place"
)

// loadPair scores a quiet peer against a host with the given load windows.
// Both hosts are otherwise identical, so only CPU load separates them.
func loadPair(t *testing.T, load1, load5, maxLoad float64) (quiet, busy model.PlacementCandidate) {
	t.Helper()
	servers := []inventory.ResolvedServer{
		{ID: "quiet", Name: "Quiet", Constraints: inventory.ResourceConstraints{MaxCpuLoadPerCore: ptrFloat(maxLoad)}},
		{ID: "busy", Name: "Busy", Constraints: inventory.ResourceConstraints{MaxCpuLoadPerCore: ptrFloat(maxLoad)}},
	}
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{
		{ServerID: "quiet", Name: "Quiet", Reachable: true, CPUCores: 4, Load1: 0.4, Load5: 0.4, MemoryAvailMB: 8000, DiskFreeGB: 100},
		{ServerID: "busy", Name: "Busy", Reachable: true, CPUCores: 4, Load1: load1, Load5: load5, MemoryAvailMB: 8000, DiskFreeGB: 100},
	}}
	decision := place.Score(model.WorkloadRequest{Name: "app"}, servers, snap, place.Options{})
	for _, c := range decision.Candidates {
		switch c.ServerID {
		case "quiet":
			quiet = c
		case "busy":
			busy = c
		}
	}
	return quiet, busy
}

func TestScoreRejectsIdleTroughOnSustainedLoad(t *testing.T) {
	t.Parallel()

	// load1/core 0.2, load5/core 0.9: the last minute was quiet, the last five were not.
	_, busy := loadPair(t, 0.8, 3.6, 0.85)
	if busy.Eligible {
		t.Fatalf("expected sustained load5 above max to reject; candidate=%#v", busy)
	}
	if len(busy.RejectReasons) == 0 || !strings.Contains(busy.RejectReasons[0], "sustained load5/core 0.90") {
		t.Fatalf("reject reason should name the sustained window: %v", busy.RejectReasons)
	}
}

func TestScoreRanksIdleTroughBelowQuietPeer(t *testing.T) {
	t.Parallel()

	// load1/core 0.2, load5/core 0.7: under the max, but not a comfortable host.
	quiet, busy := loadPair(t, 0.8, 2.8, 0.85)
	if !busy.Eligible {
		t.Fatalf("expected eligible below max; reasons=%v", busy.RejectReasons)
	}
	if busy.Score >= quiet.Score {
		t.Fatalf("idle-trough host score %v should rank below quiet peer %v", busy.Score, quiet.Score)
	}
	if slices.Contains(busy.Pros, "CPU load is comfortable") {
		t.Fatal("a quiet minute must not make a busy host look comfortable")
	}
}

func TestScoreKeepsSpikeEligibleButCautious(t *testing.T) {
	t.Parallel()

	// load1/core 0.9, load5/core 0.2: brief spike, calm sustained load.
	quiet, busy := loadPair(t, 3.6, 0.8, 0.85)
	if !busy.Eligible {
		t.Fatalf("a brief load1 spike must not reject; reasons=%v", busy.RejectReasons)
	}
	if busy.Score >= quiet.Score {
		t.Fatalf("spiking host score %v should rank below quiet peer %v", busy.Score, quiet.Score)
	}
	if !slices.Contains(busy.Cons, "CPU load is elevated") {
		t.Fatalf("expected elevated-load con; cons=%v", busy.Cons)
	}
}

func TestScoreFallsBackToLoad1WithoutLoad5(t *testing.T) {
	t.Parallel()

	_, busy := loadPair(t, 3.6, 0, 0.85)
	if busy.Eligible {
		t.Fatal("without load5, load1 above max must still reject")
	}
	if !strings.Contains(busy.RejectReasons[0], "sustained load1/core 0.90") {
		t.Fatalf("reject reason should name the load1 fallback: %v", busy.RejectReasons)
	}
}

func TestScoreRejectsAtExactMax(t *testing.T) {
	t.Parallel()

	// load5/core exactly 0.85 matches advise.UnderPressure (>=).
	_, busy := loadPair(t, 0.4, 3.4, 0.85)
	if busy.Eligible {
		t.Fatal("sustained load exactly at max must reject, matching headroom pressure")
	}
}
