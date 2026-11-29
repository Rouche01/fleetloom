package app_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/richardemate/fleetloom/internal/app"
	"github.com/richardemate/fleetloom/internal/collect"
	"github.com/richardemate/fleetloom/internal/inventory"
	"github.com/richardemate/fleetloom/internal/model"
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
		InventoryPath: invPath,
		Collector: &collect.Collector{
			Runner: &scriptRunner{out: map[string]string{
				"sovg-1":  string(okRaw),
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
}
