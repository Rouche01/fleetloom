package place_test

import (
	"testing"

	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/place"
)

func TestApplyPresetFillsExpectedCpuCores(t *testing.T) {
	t.Parallel()

	req, err := place.ApplyPreset(model.WorkloadRequest{Name: "db"}, "postgres")
	if err != nil {
		t.Fatal(err)
	}
	if req.ExpectedCpuCores != 1 {
		t.Fatalf("postgres expectedCpuCores = %v, want 1", req.ExpectedCpuCores)
	}

	req, err = place.ApplyPreset(model.WorkloadRequest{Name: "cache"}, "redis")
	if err != nil {
		t.Fatal(err)
	}
	if req.ExpectedCpuCores != 0.25 {
		t.Fatalf("redis expectedCpuCores = %v, want 0.25", req.ExpectedCpuCores)
	}

	req, err = place.ApplyPreset(model.WorkloadRequest{
		Name:             "media",
		ExpectedCpuCores: 4,
	}, "jellyfin")
	if err != nil {
		t.Fatal(err)
	}
	if req.ExpectedCpuCores != 4 {
		t.Fatalf("explicit expectedCpuCores should win over preset, got %v", req.ExpectedCpuCores)
	}
}
