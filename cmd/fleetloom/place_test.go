package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBuildWorkloadRequestFromFlags(t *testing.T) {
	t.Parallel()

	req, err := buildWorkloadRequest(placeBuildInput{
		Name:             "batch-worker",
		Tags:             []string{"cpu-heavy", "internal-only"},
		MinRAMMB:         2048,
		MinDiskGB:        20,
		MaxLoadPerCore:   0.8,
		ExpectedCpuCores: 2,
		Stateful:         true,
		Notes:            "nightly jobs",
	})
	if err != nil {
		t.Fatal(err)
	}
	if req.Name != "batch-worker" {
		t.Fatalf("name = %q", req.Name)
	}
	if req.MinMemoryFreeMB != 2048 || req.MinDiskFreeGB != 20 || req.MaxLoadPerCore != 0.8 {
		t.Fatalf("capacity fields unexpected: %#v", req)
	}
	if req.ExpectedCpuCores != 2 {
		t.Fatalf("expectedCpuCores = %v, want 2", req.ExpectedCpuCores)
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

	req, err := buildWorkloadRequest(placeBuildInput{
		Name:        "override",
		MinRAMMB:    4096,
		RequestFile: path,
	})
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

	_, err := buildWorkloadRequest(placeBuildInput{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestBuildWorkloadRequestPreset(t *testing.T) {
	t.Parallel()

	req, err := buildWorkloadRequest(placeBuildInput{
		Name:   "db-main",
		Preset: "postgres",
	})
	if err != nil {
		t.Fatal(err)
	}
	if req.Name != "db-main" {
		t.Fatalf("name = %q", req.Name)
	}
	if !req.Stateful || req.MinMemoryFreeMB < 2048 {
		t.Fatalf("preset fields missing: %#v", req)
	}
}

func TestBuildWorkloadRequestFromCompose(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "compose.yaml")
	content := `
services:
  api:
    image: ghcr.io/example/api:latest
    mem_limit: 512m
    ports:
      - "8080:80"
    volumes:
      - data:/var/lib/api
volumes:
  data:
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	req, err := buildWorkloadRequest(placeBuildInput{FromCompose: path})
	if err != nil {
		t.Fatal(err)
	}
	if req.Name != "api" {
		t.Fatalf("name = %q", req.Name)
	}
	if !req.Stateful {
		t.Fatal("expected stateful from named volume")
	}
	if len(req.RequiredPorts) != 1 || req.RequiredPorts[0] != 8080 {
		t.Fatalf("ports = %#v", req.RequiredPorts)
	}
}

func TestBuildWorkloadRequestRuntime(t *testing.T) {
	t.Parallel()

	req, err := buildWorkloadRequest(placeBuildInput{
		Name:     "relay-os-worker",
		Runtime:  "systemd",
		MinRAMMB: 512,
	})
	if err != nil {
		t.Fatal(err)
	}
	if req.Runtime != "systemd" {
		t.Fatalf("runtime = %q", req.Runtime)
	}

	_, err = buildWorkloadRequest(placeBuildInput{
		Name:    "worker",
		Runtime: "podman",
	})
	if err == nil {
		t.Fatal("expected invalid runtime error")
	}

	_, err = buildWorkloadRequest(placeBuildInput{
		Name:    "worker",
		Runtime: "systemd",
		Preset:  "postgres",
	})
	if err == nil {
		t.Fatal("expected systemd+preset error")
	}
}

func TestBuildWorkloadRequestSystemdRejectsCompose(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "compose.yaml")
	if err := os.WriteFile(path, []byte(`
services:
  api:
    image: api:latest
`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := buildWorkloadRequest(placeBuildInput{
		Runtime:     "systemd",
		FromCompose: path,
	})
	if err == nil {
		t.Fatal("expected systemd+compose error")
	}
}
