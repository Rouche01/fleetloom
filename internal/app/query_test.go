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
	"github.com/Rouche01/fleetloom/internal/telemetry"
)

type mapRunner struct {
	out map[string]string
}

func (m *mapRunner) Run(_ context.Context, target inventory.SSHTarget, _ string) (string, error) {
	raw, ok := m.out[target.Host]
	if !ok {
		return "", os.ErrNotExist
	}
	return raw, nil
}

func TestHostFindCompare(t *testing.T) {
	t.Parallel()

	okRaw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample", "remote_ok.txt"))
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
		TelemetryProviders: []telemetry.Provider{},
		Collector: &collect.Collector{
			Runner: &mapRunner{out: map[string]string{
				"vps-1":    string(okRaw),
				"home-box": string(okRaw),
			}},
			Cache: collect.NewCache(0),
			Now:   func() time.Time { return time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC) },
		},
	}

	detail, err := a.Host(context.Background(), "vps-1")
	if err != nil {
		t.Fatalf("Host: %v", err)
	}
	if detail.Summary == "" || detail.ServerID != "vps-1" {
		t.Fatalf("detail = %#v", detail)
	}
	if len(detail.ComposeGroups) == 0 {
		t.Fatal("expected compose groups")
	}

	found, err := a.Find(context.Background(), "nextcloud")
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if len(found.Matches) == 0 {
		t.Fatal("expected nextcloud matches")
	}

	cmp, err := a.Compare(context.Background(), []string{"vps-1", "home-box"})
	if err != nil {
		t.Fatalf("Compare: %v", err)
	}
	if len(cmp.Hosts) != 2 {
		t.Fatalf("hosts = %d", len(cmp.Hosts))
	}

	view, err := a.InventoryView()
	if err != nil {
		t.Fatalf("InventoryView: %v", err)
	}
	if len(view.Servers) != 2 {
		t.Fatalf("servers = %d", len(view.Servers))
	}
}
