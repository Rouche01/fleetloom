package teach_test

import (
	"strings"
	"testing"
	"time"

	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/teach"
)

func TestAllTopicsMatchOntologySet(t *testing.T) {
	want := map[string]struct{}{
		"load-per-core":        {},
		"cpu-psi":              {},
		"memory-available":     {},
		"swap-pressure":        {},
		"storage-mount":        {},
		"headroom":             {},
		"stateful-workload":    {},
		"anti-affinity":        {},
		"trust-boundary":       {},
		"proxy-ports":          {},
		"drift":                {},
		"collection-degraded":  {},
		"needs-new-server":     {},
	}
	got := teach.AllTopics()
	if len(got) != len(want) {
		t.Fatalf("topic count %d != %d", len(got), len(want))
	}
	for _, topic := range got {
		if _, ok := want[topic]; !ok {
			t.Fatalf("unexpected topic %q", topic)
		}
	}
}

func TestForStatusTriggerDriven(t *testing.T) {
	status := model.FleetStatus{
		Snapshot: model.FleetSnapshot{
			CollectedAt: time.Now().UTC(),
			Hosts: []model.HostFacts{
				{
					ServerID:        "box",
					Name:            "box",
					Reachable:       true,
					CPUCores:        2,
					Load1:           2.0,
					Load5:           1.9,
					MemoryAvailMB:   512,
					DiskUsedPercent: 90,
					DiskFreeGB:      4,
					ListeningPorts:  []int{443},
				},
			},
		},
		Drift: []model.DriftFinding{{
			ServerID: "box",
			Kind:     model.DriftMissingExpected,
			Target:   "nextcloud",
		}},
		Policies: []model.PolicyFinding{{
			ServerID: "box",
			Kind:     model.PolicyHostTagConflict,
			PolicyID: "no-public-on-internal",
		}},
	}
	notes := teach.ForStatus(status)
	topics := map[string]bool{}
	for _, n := range notes {
		topics[n.Topic] = true
		if n.Explanation == "" || n.Trigger == "" {
			t.Fatalf("incomplete note: %#v", n)
		}
	}
	for _, want := range []string{
		teach.TopicLoadPerCore,
		teach.TopicMemoryAvailable,
		teach.TopicStorageMount,
		teach.TopicProxyPorts,
		teach.TopicDrift,
		teach.TopicTrustBoundary,
	} {
		if !topics[want] {
			t.Fatalf("missing topic %s in %#v", want, notes)
		}
	}
}

func TestForPlacementStatefulAndNeedsNewServer(t *testing.T) {
	notes := teach.ForPlacement(model.PlacementDecision{
		Request: model.WorkloadRequest{
			Name:                 "db",
			Stateful:             true,
			AntiAffinityServices: []string{"nextcloud"},
			Tags:                 []string{"public-apps"},
		},
		NeedsNewServer: true,
	})
	topics := map[string]bool{}
	for _, n := range notes {
		topics[n.Topic] = true
	}
	for _, want := range []string{
		teach.TopicStatefulWorkload,
		teach.TopicAntiAffinity,
		teach.TopicTrustBoundary,
		teach.TopicNeedsNewServer,
	} {
		if !topics[want] {
			t.Fatalf("missing topic %s", want)
		}
	}
}

func TestForStatusDedupesTopic(t *testing.T) {
	status := model.FleetStatus{
		Snapshot: model.FleetSnapshot{
			Hosts: []model.HostFacts{
				{ServerID: "a", Name: "a", Reachable: true, CPUCores: 1, Load1: 2, Load5: 2},
				{ServerID: "b", Name: "b", Reachable: true, CPUCores: 1, Load1: 3, Load5: 3},
			},
		},
	}
	notes := teach.ForStatus(status)
	count := 0
	for _, n := range notes {
		if n.Topic == teach.TopicLoadPerCore {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected one load-per-core note, got %d in %#v", count, notes)
	}
}

func TestForStatusCPUPSIWhenLoadDisagrees(t *testing.T) {
	t.Parallel()

	status := model.FleetStatus{
		Snapshot: model.FleetSnapshot{
			Hosts: []model.HostFacts{{
				ServerID:  "io-wait",
				Name:      "io-wait",
				Reachable: true,
				CPUCores:  4,
				Load1:     2.4, // 0.6 per core
				Load5:     2.4,
				CPUPSI:    &model.PSIFacts{SomeAvg10: 1.0, SomeAvg60: 2.0},
			}},
		},
	}
	notes := teach.ForStatus(status)
	found := false
	for _, n := range notes {
		if n.Topic == teach.TopicCPUPSI {
			found = true
			if !strings.Contains(n.Trigger, "low CPU PSI") {
				t.Fatalf("trigger should mention low CPU PSI: %#v", n)
			}
			break
		}
	}
	if !found {
		t.Fatalf("expected cpu-psi teach note, got %#v", notes)
	}
}

func TestForPlacementCPUPSIFromCons(t *testing.T) {
	t.Parallel()

	notes := teach.ForPlacement(model.PlacementDecision{
		Request: model.WorkloadRequest{Name: "app"},
		Candidates: []model.PlacementCandidate{{
			ServerID: "busy",
			Cons:     []string{"CPU PSI sustained (some.avg60=31.00)"},
		}},
	})
	found := false
	for _, n := range notes {
		if n.Topic == teach.TopicCPUPSI {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected cpu-psi from placement cons, got %#v", notes)
	}
}
