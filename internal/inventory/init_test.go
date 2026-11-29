package inventory_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/richardemate/fleetloom/internal/inventory"
)

func TestWriteStarterInventory(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "fleetloom", "servers.json")

	written, err := inventory.WriteStarterInventory(inventory.InitOptions{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if written != path {
		t.Fatalf("written = %q, want %q", written, path)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	inv, err := inventory.Parse(raw)
	if err != nil {
		t.Fatalf("Parse starter: %v", err)
	}
	if inv.Version != 1 || len(inv.Servers) < 1 {
		t.Fatalf("unexpected inventory: %#v", inv)
	}

	_, err = inventory.WriteStarterInventory(inventory.InitOptions{Path: path})
	if err == nil {
		t.Fatal("expected refuse overwrite without force")
	}

	if _, err := inventory.WriteStarterInventory(inventory.InitOptions{Path: path, Force: true}); err != nil {
		t.Fatalf("force overwrite: %v", err)
	}
}

func TestStarterInventoryJSONParses(t *testing.T) {
	t.Parallel()

	if _, err := inventory.Parse(inventory.StarterInventoryJSON()); err != nil {
		t.Fatal(err)
	}
}
