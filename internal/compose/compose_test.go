package compose_test

import (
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
		MinMemoryFreeMB: 4096,
		Stateful:        true,
	})
	if merged.Name != "api-prod" {
		t.Fatalf("name = %q", merged.Name)
	}
	if merged.MinMemoryFreeMB != 4096 {
		t.Fatalf("ram = %d", merged.MinMemoryFreeMB)
	}
	if !merged.Stateful {
		t.Fatal("expected stateful")
	}
}
