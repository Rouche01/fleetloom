package model_test

import (
	"testing"

	"github.com/Rouche01/fleetloom/internal/model"
)

func TestSwapOccupiedDoesNotImplyMemoryPressure(t *testing.T) {
	t.Parallel()

	// home-thinkpad style: stale swap after reclaim, healthy MemAvailable, PSI quiet.
	h := model.HostFacts{
		Reachable:     true,
		MemoryAvailMB: 4800,
		SwapTotalMB:   8192,
		SwapUsedMB:    718,
		MemoryPSI: &model.PSIMemoryFacts{
			SomeAvg10: 0, SomeAvg60: 0, SomeAvg300: 0,
			FullAvg10: 0, FullAvg60: 0, FullAvg300: 0,
		},
	}
	if !h.SwapOccupied() {
		t.Fatal("expected SwapOccupied for ~718 MiB swap used")
	}
	if h.MemoryPressureActive() {
		t.Fatal("healthy MemAvailable + zero PSI must not be active memory pressure")
	}
	if h.HighSwapPressure() {
		t.Fatal("HighSwapPressure alias must follow MemoryPressureActive, not occupancy")
	}
}

func TestMemoryPressureActiveFromLowAvailable(t *testing.T) {
	t.Parallel()

	h := model.HostFacts{
		Reachable:     true,
		MemoryAvailMB: 512,
		SwapTotalMB:   2048,
		SwapUsedMB:    0,
	}
	if !h.MemoryPressureActive() {
		t.Fatal("expected active pressure from low MemAvailable")
	}
}

func TestMemoryPressureActiveFromElevatedPSI(t *testing.T) {
	t.Parallel()

	h := model.HostFacts{
		Reachable:     true,
		MemoryAvailMB: 6000,
		SwapTotalMB:   2048,
		SwapUsedMB:    100,
		MemoryPSI: &model.PSIMemoryFacts{
			SomeAvg10: 12.5,
			SomeAvg60: 8.0,
		},
	}
	if h.SwapOccupied() {
		t.Fatal("100 MiB swap should not count as occupied")
	}
	if !h.MemoryPSIElevated() || !h.MemoryPressureActive() {
		t.Fatal("elevated PSI some.avg10 must mark active memory pressure")
	}
}

func TestMemoryPSIIgnoresTinyFullAndLaggingAvg60(t *testing.T) {
	t.Parallel()

	tinyFull := model.HostFacts{
		Reachable:     true,
		MemoryAvailMB: 8000,
		MemoryPSI:     &model.PSIMemoryFacts{FullAvg10: 0.05},
	}
	if tinyFull.MemoryPSIElevated() {
		t.Fatal("tiny full.avg10 must not count as elevated")
	}

	lagging60 := model.HostFacts{
		Reachable:     true,
		MemoryAvailMB: 8000,
		MemoryPSI: &model.PSIMemoryFacts{
			SomeAvg10: 0,
			SomeAvg60: 8.0,
			FullAvg60: 2.0,
		},
	}
	if lagging60.MemoryPSIElevated() {
		t.Fatal("avg60-only warmth after a recovered spike must not hard-flag pressure")
	}
}

func TestMemoryPressureActiveFromFullPSI(t *testing.T) {
	t.Parallel()

	h := model.HostFacts{
		Reachable:     true,
		MemoryAvailMB: 8000,
		MemoryPSI: &model.PSIMemoryFacts{
			FullAvg10: 1.5,
		},
	}
	if !h.MemoryPressureActive() {
		t.Fatal("full.avg10 at/above floor must mark active memory pressure")
	}
}

func TestHighDiskUtilizationNeedsScarceFree(t *testing.T) {
	t.Parallel()

	roomy := model.HostFacts{DiskUsedPercent: 90, DiskFreeGB: 280}
	if roomy.HighDiskUtilization(20) {
		t.Fatal("high used% with hundreds of GiB free must not be disk pressure")
	}

	tight := model.HostFacts{DiskUsedPercent: 90, DiskFreeGB: 5}
	if !tight.HighDiskUtilization(0) {
		t.Fatal("high used% with scarce free must be disk pressure")
	}
}

func TestLoadWindowHelpers(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		h             model.HostFacts
		sustained     float64
		window        string
		placementLoad float64
	}{
		{"idle trough", model.HostFacts{CPUCores: 4, Load1: 0.8, Load5: 3.6}, 0.9, "load5", 0.9},
		{"brief spike", model.HostFacts{CPUCores: 4, Load1: 3.6, Load5: 0.8}, 0.2, "load5", 0.9},
		{"missing load5", model.HostFacts{CPUCores: 4, Load1: 2}, 0.5, "load1", 0.5},
		{"zero cores", model.HostFacts{Load1: 0.3, Load5: 0.6}, 0.6, "load5", 0.6},
	}
	for _, tc := range cases {
		if got := tc.h.SustainedLoadPerCore(); got != tc.sustained {
			t.Errorf("%s: SustainedLoadPerCore = %v, want %v", tc.name, got, tc.sustained)
		}
		if got := tc.h.SustainedLoadWindow(); got != tc.window {
			t.Errorf("%s: SustainedLoadWindow = %q, want %q", tc.name, got, tc.window)
		}
		if got := tc.h.PlacementLoadPerCore(); got != tc.placementLoad {
			t.Errorf("%s: PlacementLoadPerCore = %v, want %v", tc.name, got, tc.placementLoad)
		}
	}
}

func TestTelemetryLoadNote(t *testing.T) {
	t.Parallel()
	if got := (model.HostFacts{}).TelemetryLoadNote(); got != "" {
		t.Fatalf("empty = %q", got)
	}
	h := model.HostFacts{
		Load5: 1.2,
		Telemetry: &model.TelemetryProvenance{
			Provider: "beszel",
			Window:   "15m",
			Samples:  12,
		},
	}
	got := h.TelemetryLoadNote()
	if got != "load5 from beszel 15m avg" {
		t.Fatalf("got %q", got)
	}
}
