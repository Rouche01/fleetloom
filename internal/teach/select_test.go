package teach_test

import (
	"testing"
	"time"

	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/teach"
)

func TestAllTopicsMatchOntologySet(t *testing.T) {
	want := map[string]struct{}{
		"load-per-core":        {},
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
