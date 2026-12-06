package beszel_test

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Rouche01/fleetloom/internal/telemetry/beszel"
)

func TestPatchFromStatRecordsFixture(t *testing.T) {
	t.Parallel()

	raw := mustRead(t, "system_stats_1m.json")
	var page struct {
		Items []beszel.StatRecord `json:"items"`
	}
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	patch, err := beszel.PatchFromStatRecords("sys_home", page.Items)
	if err != nil {
		t.Fatalf("PatchFromStatRecords: %v", err)
	}
	if patch.Samples != 3 {
		t.Fatalf("samples = %d, want 3", patch.Samples)
	}
	if patch.Window != "15m" || patch.SystemID != "sys_home" {
		t.Fatalf("provenance window/system = %q/%q", patch.Window, patch.SystemID)
	}

	// load averages: (1.8+1.2+0.9)/3, (1.5+1.4+1.3)/3, (1.2+1.1+1.0)/3
	assertFloat(t, "load1", deref(patch.Load1), 1.3)
	assertFloat(t, "load5", deref(patch.Load5), 1.4)
	assertFloat(t, "load15", deref(patch.Load15), 1.1)

	// newest sample mem bytes: 16GiB total, 10GiB used → avail 6GiB
	if patch.MemoryTotalMB == nil || *patch.MemoryTotalMB != 16384 {
		t.Fatalf("MemoryTotalMB = %#v, want 16384", patch.MemoryTotalMB)
	}
	if patch.MemoryUsedMB == nil || *patch.MemoryUsedMB != 10240 {
		t.Fatalf("MemoryUsedMB = %#v, want 10240", patch.MemoryUsedMB)
	}
	if patch.MemoryAvailMB == nil || *patch.MemoryAvailMB != 6144 {
		t.Fatalf("MemoryAvailMB = %#v, want 6144", patch.MemoryAvailMB)
	}

	assertFloat(t, "diskFreeGB", deref(patch.DiskFreeGB), 300)
	assertFloat(t, "diskUsedPercent", deref(patch.DiskUsedPercent), 40)
}

func TestPatchFromStatRecordsLegacyMemoryOnly(t *testing.T) {
	t.Parallel()

	records := []beszel.StatRecord{{
		Stats: json.RawMessage(`{"la":[0.5,0.4,0.3],"m":8,"mu":3,"mp":37.5,"d":100,"du":25,"dp":25}`),
	}}
	patch, err := beszel.PatchFromStatRecords("x", records)
	if err != nil {
		t.Fatalf("PatchFromStatRecords: %v", err)
	}
	if patch.MemoryTotalMB == nil || *patch.MemoryTotalMB != 8192 {
		t.Fatalf("MemoryTotalMB = %#v", patch.MemoryTotalMB)
	}
	if patch.MemoryAvailMB == nil || *patch.MemoryAvailMB != 5120 {
		t.Fatalf("MemoryAvailMB = %#v, want 5120", patch.MemoryAvailMB)
	}
}

func TestPatchFromStatRecordsEmpty(t *testing.T) {
	t.Parallel()
	patch, err := beszel.PatchFromStatRecords("sys", nil)
	if err != nil {
		t.Fatal(err)
	}
	if patch.Samples != 0 || patch.Load5 != nil {
		t.Fatalf("patch = %#v", patch)
	}
}

func deref(p *float64) float64 {
	if p == nil {
		return math.NaN()
	}
	return *p
}

func assertFloat(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.IsNaN(got) || math.Abs(got-want) > 1e-9 {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
}

func TestFixtureFilesPresent(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"auth_ok.json", "systems_list.json", "system_stats_1m.json"} {
		if _, err := os.Stat(filepath.Join("testdata", name)); err != nil {
			t.Fatal(err)
		}
	}
}
