package inventory_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Rouche01/fleetloom/internal/inventory"
)

func TestSaveRoundTrip(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "servers.json")
	inv := &inventory.Inventory{
		Version: 1,
		Servers: []inventory.ServerConfig{
			{
				ID:      "home-thinkpad",
				Name:    "richard-ThinkPad-E480",
				SSH:     inventory.SSHTarget{Host: "thinkpad"},
				Enabled: true,
				Telemetry: &inventory.TelemetryConfig{
					Provider: inventory.TelemetryProviderBeszel,
					System:   "home-server",
				},
			},
		},
	}
	if err := inventory.Save(path, inv); err != nil {
		t.Fatal(err)
	}
	got, err := inventory.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Servers[0].Telemetry == nil || got.Servers[0].Telemetry.System != "home-server" {
		t.Fatalf("%#v", got.Servers[0])
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 || raw[len(raw)-1] != '\n' {
		t.Fatalf("expected trailing newline")
	}
}
