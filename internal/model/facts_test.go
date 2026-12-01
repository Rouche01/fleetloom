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

func TestMemoryPressureActiveFromFullPSI(t *testing.T) {
	t.Parallel()

	h := model.HostFacts{
		Reachable:     true,
		MemoryAvailMB: 8000,
		MemoryPSI: &model.PSIMemoryFacts{
			FullAvg10: 0.5,
		},
	}
	if !h.MemoryPressureActive() {
		t.Fatal("any full.avg10 > 0 must mark active memory pressure")
	}
}
