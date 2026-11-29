package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBuildWorkloadRequestFromFlags(t *testing.T) {
	t.Parallel()

	req, err := buildWorkloadRequest(
		"batch-worker",
		[]string{"cpu-heavy", "internal-only"},
		2048,
		20,
		0.8,
		true,
		"nightly jobs",
		"",
	)
	if err != nil {
		t.Fatal(err)
	}
	if req.Name != "batch-worker" {
		t.Fatalf("name = %q", req.Name)
	}
	if req.MinMemoryFreeMB != 2048 || req.MinDiskFreeGB != 20 || req.MaxLoadPerCore != 0.8 {
		t.Fatalf("capacity fields unexpected: %#v", req)
	}
	if !req.Stateful {
		t.Fatal("expected stateful")
	}
}

func TestBuildWorkloadRequestFromFileWithFlagOverride(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "req.json")
	if err := os.WriteFile(path, []byte(`{"name":"from-file","tags":["storage-heavy"],"minMemoryFreeMb":1024}`), 0o644); err != nil {
		t.Fatal(err)
	}

	req, err := buildWorkloadRequest("override", nil, 4096, 0, 0, false, "", path)
	if err != nil {
		t.Fatal(err)
	}
	if req.Name != "override" {
		t.Fatalf("name = %q, want override", req.Name)
	}
	if req.MinMemoryFreeMB != 4096 {
		t.Fatalf("minMemoryFreeMb = %d, want 4096", req.MinMemoryFreeMB)
	}
	if len(req.Tags) != 1 || req.Tags[0] != "storage-heavy" {
		t.Fatalf("tags = %#v", req.Tags)
	}
}

func TestBuildWorkloadRequestRequiresName(t *testing.T) {
	t.Parallel()

	_, err := buildWorkloadRequest("", nil, 0, 0, 0, false, "", "")
	if err == nil {
		t.Fatal("expected error")
	}
}
