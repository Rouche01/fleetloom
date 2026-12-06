package app_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Rouche01/fleetloom/internal/app"
	"github.com/Rouche01/fleetloom/internal/collect"
	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/telemetry"
)

type scriptRunner struct {
	out map[string]string
}

func (s *scriptRunner) Run(_ context.Context, target inventory.SSHTarget, _ string) (string, error) {
	raw, ok := s.out[target.Host]
	if !ok {
		return "", os.ErrNotExist
	}
	return raw, nil
}

func TestAppStatusAndPlace(t *testing.T) {
	t.Parallel()

	okRaw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample", "remote_ok.txt"))
	if err != nil {
		t.Fatal(err)
	}
	noDockerRaw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample", "remote_no_docker.txt"))
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	invPath := filepath.Join(dir, "servers.json")
	example, err := os.ReadFile(filepath.Join("..", "..", "servers.example.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(invPath, example, 0o644); err != nil {
		t.Fatal(err)
	}

	a := &app.App{
		InventoryPath:      invPath,
		TelemetryProviders: []telemetry.Provider{}, // SSH-only: do not read developer Hub creds
		Collector: &collect.Collector{
			Runner: &scriptRunner{out: map[string]string{
				"vps-1":   string(okRaw),
				"lab-cpu": string(noDockerRaw),
			}},
			Cache: collect.NewCache(0),
			Now:   func() time.Time { return time.Date(2026, 11, 29, 20, 0, 0, 0, time.UTC) },
		},
	}

	status, err := a.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if status.Summary == "" {
		t.Fatal("empty status summary")
	}
	if len(status.Snapshot.Hosts) != 2 {
		t.Fatalf("hosts = %d, want 2", len(status.Snapshot.Hosts))
	}

	decision, err := a.Place(context.Background(), model.WorkloadRequest{
		Name:            "batch-worker",
		Tags:            []string{"cpu-heavy", "internal-only"},
		MinMemoryFreeMB: 2048,
		MinDiskFreeGB:   20,
	})
	if err != nil {
		t.Fatalf("Place: %v", err)
	}
	if decision.Summary == "" {
		t.Fatal("empty place summary")
	}
	if decision.RecommendedServerID == "" && !decision.NeedsNewServer {
		t.Fatal("expected recommendation or NeedsNewServer")
	}

	listed, err := a.ListServers(context.Background(), true)
	if err != nil {
		t.Fatalf("ListServers: %v", err)
	}
	if len(listed.Servers) != 2 {
		t.Fatalf("servers = %d, want 2", len(listed.Servers))
	}
	for _, h := range status.Snapshot.Hosts {
		if h.Telemetry != nil {
			t.Fatalf("SSH-only status should not set telemetry provenance: %#v", h.Telemetry)
		}
	}
}

type enrichFakeProvider struct {
	load5 float64
}

func (e *enrichFakeProvider) Name() string { return "beszel" }

func (e *enrichFakeProvider) Patches(_ context.Context, _ []inventory.ResolvedServer, hosts []model.HostFacts) (map[string]telemetry.Patch, []telemetry.HostIssue, error) {
	out := make(map[string]telemetry.Patch, len(hosts))
	v := e.load5
	for _, h := range hosts {
		if !h.Reachable {
			continue
		}
		out[h.ServerID] = telemetry.Patch{
			Load5:    &v,
			Samples:  15,
			Window:   "15m",
			SystemID: "sys-" + h.ServerID,
		}
	}
	return out, nil, nil
}

func TestAppStatusEnrichesFromTelemetryProvider(t *testing.T) {
	t.Parallel()

	okRaw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample", "remote_ok.txt"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	invPath := filepath.Join(dir, "servers.json")
	if err := os.WriteFile(invPath, []byte(`{
		"version": 1,
		"servers": [{"id": "vps-1", "ssh": {"host": "vps-1"}, "enabled": true}]
	}`), 0o644); err != nil {
		t.Fatal(err)
	}

	a := &app.App{
		InventoryPath:      invPath,
		TelemetryProviders: []telemetry.Provider{&enrichFakeProvider{load5: 0.42}},
		Collector: &collect.Collector{
			Runner: &scriptRunner{out: map[string]string{"vps-1": string(okRaw)}},
			Cache:  collect.NewCache(0),
			Now:    func() time.Time { return time.Date(2026, 11, 29, 20, 0, 0, 0, time.UTC) },
		},
	}

	status, err := a.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if len(status.Snapshot.Hosts) != 1 {
		t.Fatalf("hosts = %d", len(status.Snapshot.Hosts))
	}
	h := status.Snapshot.Hosts[0]
	if h.Load5 != 0.42 {
		t.Fatalf("load5 = %v, want enriched 0.42", h.Load5)
	}
	if h.Telemetry == nil || h.Telemetry.Provider != "beszel" || h.Telemetry.Samples != 15 {
		t.Fatalf("telemetry = %#v", h.Telemetry)
	}

	decision, err := a.Place(context.Background(), model.WorkloadRequest{Name: "job"})
	if err != nil {
		t.Fatalf("Place: %v", err)
	}
	// Placement should see the same enriched snapshot path (via collectFleet).
	if decision == nil {
		t.Fatal("nil decision")
	}
}
