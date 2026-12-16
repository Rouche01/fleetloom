package compose_test

import (
	"strings"
	"testing"

	"github.com/Rouche01/fleetloom/internal/compose"
	"github.com/Rouche01/fleetloom/internal/model"
)

func TestParseWorkloadRequest(t *testing.T) {
	t.Parallel()

	raw := []byte(`
services:
  web:
    image: nginx:alpine
    ports:
      - "8080:80"
    deploy:
      resources:
        limits:
          memory: 1g
    volumes:
      - data:/var/www
volumes:
  data:
`)
	req, err := compose.ParseWorkloadRequest(raw, "compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if req.Name != "web" {
		t.Fatalf("name = %q", req.Name)
	}
	if !req.Stateful {
		t.Fatal("expected stateful")
	}
	if req.MinMemoryFreeMB < 1024 {
		t.Fatalf("minMemoryFreeMb = %d", req.MinMemoryFreeMB)
	}
	if len(req.RequiredPorts) != 1 || req.RequiredPorts[0] != 8080 {
		t.Fatalf("ports = %#v", req.RequiredPorts)
	}
}

func TestMergeRequestOverlayWins(t *testing.T) {
	t.Parallel()

	base, err := compose.ParseWorkloadRequest([]byte(`
services:
  api:
    image: api:latest
    mem_limit: 256m
`), "x.yaml")
	if err != nil {
		t.Fatal(err)
	}
	merged := compose.MergeRequest(base, model.WorkloadRequest{
		Name:            "api-prod",
		Runtime:         model.RuntimeDocker,
		MinMemoryFreeMB: 4096,
		Stateful:        true,
	})
	if merged.Name != "api-prod" {
		t.Fatalf("name = %q", merged.Name)
	}
	if merged.Runtime != model.RuntimeDocker {
		t.Fatalf("runtime = %q", merged.Runtime)
	}
	if merged.MinMemoryFreeMB != 4096 {
		t.Fatalf("ram = %d", merged.MinMemoryFreeMB)
	}
	if !merged.Stateful {
		t.Fatal("expected stateful")
	}
}

func TestParseWorkloadRequestSumsExpectedCPU(t *testing.T) {
	t.Parallel()

	raw := []byte(`
services:
  api:
    image: api:latest
    deploy:
      resources:
        reservations:
          cpus: "0.5"
  worker:
    image: worker:latest
    deploy:
      resources:
        limits:
          cpus: "1.5"
  legacy:
    image: legacy:latest
    cpus: "0.25"
`)
	req, err := compose.ParseWorkloadRequest(raw, "stack.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if req.ExpectedCpuCores != 2.25 {
		t.Fatalf("expectedCpuCores = %v, want 2.25", req.ExpectedCpuCores)
	}
	if !strings.Contains(req.Notes, "expectedCpuCores=2.25") {
		t.Fatalf("notes should mention expectedCpuCores: %q", req.Notes)
	}
	if !strings.Contains(req.Notes, "reservations.cpus") || !strings.Contains(req.Notes, "limits.cpus") || !strings.Contains(req.Notes, "cpus") {
		t.Fatalf("notes should mention CPU sources: %q", req.Notes)
	}
}

func TestParseWorkloadRequestPrefersReservationsOverLimits(t *testing.T) {
	t.Parallel()

	raw := []byte(`
services:
  app:
    image: app:latest
    cpus: "9"
    deploy:
      resources:
        reservations:
          cpus: "0.75"
        limits:
          cpus: "4"
`)
	req, err := compose.ParseWorkloadRequest(raw, "pref.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if req.ExpectedCpuCores != 0.75 {
		t.Fatalf("expectedCpuCores = %v, want 0.75 from reservations", req.ExpectedCpuCores)
	}
	if !strings.Contains(req.Notes, "reservations.cpus") {
		t.Fatalf("notes = %q", req.Notes)
	}
}

func TestMergeRequestExpectedCpuCoresOverlayWins(t *testing.T) {
	t.Parallel()

	merged := compose.MergeRequest(
		model.WorkloadRequest{ExpectedCpuCores: 1},
		model.WorkloadRequest{ExpectedCpuCores: 3},
	)
	if merged.ExpectedCpuCores != 3 {
		t.Fatalf("expectedCpuCores = %v, want 3", merged.ExpectedCpuCores)
	}
}
