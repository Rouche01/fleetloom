package collect_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/richardemate/fleetloom/internal/collect"
	"github.com/richardemate/fleetloom/internal/inventory"
)

type fakeRunner struct {
	calls atomic.Int64
	out   map[string]string
	err   map[string]error
}

func (f *fakeRunner) Run(_ context.Context, target inventory.SSHTarget, _ string) (string, error) {
	f.calls.Add(1)
	if err, ok := f.err[target.Host]; ok {
		return "", err
	}
	out, ok := f.out[target.Host]
	if !ok {
		return "", fmt.Errorf("no fixture for %s", target.Host)
	}
	return out, nil
}

func TestCollectFleetParallelAndPartialFailure(t *testing.T) {
	t.Parallel()

	okRaw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample", "remote_ok.txt"))
	if err != nil {
		t.Fatal(err)
	}
	noDockerRaw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample", "remote_no_docker.txt"))
	if err != nil {
		t.Fatal(err)
	}

	runner := &fakeRunner{
		out: map[string]string{
			"sovg-1":  string(okRaw),
			"lab-cpu": string(noDockerRaw),
		},
		err: map[string]error{
			"down-host": fmt.Errorf("connection refused"),
		},
	}

	c := &collect.Collector{
		Runner: runner,
		Cache:  collect.NewCache(0), // disable cache for this test
		Now:    func() time.Time { return time.Date(2026, 11, 29, 16, 0, 0, 0, time.UTC) },
	}

	servers := []inventory.ResolvedServer{
		{ID: "sovg-1", Name: "Sovg-1", SSH: inventory.SSHTarget{Host: "sovg-1"}, Enabled: true},
		{ID: "lab-cpu", Name: "Lab", SSH: inventory.SSHTarget{Host: "lab-cpu"}, Enabled: true},
		{ID: "down", Name: "Down", SSH: inventory.SSHTarget{Host: "down-host"}, Enabled: true},
	}

	snap := c.CollectFleet(context.Background(), servers)
	if len(snap.Hosts) != 3 {
		t.Fatalf("hosts = %d, want 3", len(snap.Hosts))
	}
	if runner.calls.Load() != 3 {
		t.Fatalf("ssh calls = %d, want 3", runner.calls.Load())
	}

	byID := map[string]bool{}
	for _, h := range snap.Hosts {
		byID[h.ServerID] = h.Reachable
	}
	if !byID["sovg-1"] || !byID["lab-cpu"] || byID["down"] {
		t.Fatalf("reachable map = %#v", byID)
	}
}

func TestCollectFleetUsesCache(t *testing.T) {
	t.Parallel()

	okRaw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample", "remote_ok.txt"))
	if err != nil {
		t.Fatal(err)
	}

	runner := &fakeRunner{
		out: map[string]string{"sovg-1": string(okRaw)},
	}
	c := &collect.Collector{
		Runner: runner,
		Cache:  collect.NewCache(time.Minute),
		Now:    func() time.Time { return time.Date(2026, 11, 29, 16, 0, 0, 0, time.UTC) },
	}
	servers := []inventory.ResolvedServer{
		{ID: "sovg-1", Name: "Sovg-1", SSH: inventory.SSHTarget{Host: "sovg-1"}, Enabled: true},
	}

	_ = c.CollectFleet(context.Background(), servers)
	_ = c.CollectFleet(context.Background(), servers)
	if runner.calls.Load() != 1 {
		t.Fatalf("ssh calls = %d, want 1 (second hit cached)", runner.calls.Load())
	}
}
