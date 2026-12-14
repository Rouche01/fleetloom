package inventory_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rouche01/fleetloom/internal/inventory"
)

func TestParseAcceptsExample(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join("..", "..", "servers.example.json"))
	if err != nil {
		t.Fatalf("read example: %v", err)
	}

	inv, err := inventory.Parse(raw)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if inv.Version != 1 {
		t.Fatalf("version = %d, want 1", inv.Version)
	}
	if len(inv.Servers) != 2 {
		t.Fatalf("servers len = %d, want 2", len(inv.Servers))
	}
	got := inv.Servers[0].Tags
	if !containsString(got, "public-apps") || !containsString(got, "storage-heavy") {
		t.Fatalf("tags = %#v, want public-apps and storage-heavy", got)
	}
	if !inv.Servers[0].Enabled {
		t.Fatal("first server enabled = false, want true (default)")
	}
}

func TestParseRejectsDuplicateIDs(t *testing.T) {
	t.Parallel()

	_, err := inventory.Parse([]byte(`{
		"version": 1,
		"servers": [
			{"id": "a", "ssh": {"host": "a"}},
			{"id": "A", "ssh": {"host": "b"}}
		]
	}`))
	if err == nil {
		t.Fatal("expected error")
	}
	if _, ok := err.(*inventory.Error); !ok {
		t.Fatalf("error type = %T, want *inventory.Error", err)
	}
	if !strings.Contains(strings.ToLower(err.Error()), "duplicate server id") {
		t.Fatalf("error = %q, want duplicate server id", err.Error())
	}
}

func TestParseRejectsUnknownTagsAndExtraKeys(t *testing.T) {
	t.Parallel()

	_, err := inventory.Parse([]byte(`{
		"version": 1,
		"servers": [
			{
				"id": "a",
				"ssh": {"host": "a"},
				"tags": ["mystery"],
				"unexpected": true
			}
		]
	}`))
	if err == nil {
		t.Fatal("expected error")
	}
	if _, ok := err.(*inventory.Error); !ok {
		t.Fatalf("error type = %T, want *inventory.Error", err)
	}
}

func TestParseRejectsInvalidJSON(t *testing.T) {
	t.Parallel()

	_, err := inventory.Parse([]byte("{"))
	if err == nil {
		t.Fatal("expected error")
	}
	if _, ok := err.(*inventory.Error); !ok {
		t.Fatalf("error type = %T, want *inventory.Error", err)
	}
}

func TestResolveServerMergesDefaults(t *testing.T) {
	t.Parallel()

	inv, err := inventory.Parse([]byte(`{
		"version": 1,
		"defaults": {
			"sshUser": "root",
			"sshPort": 22,
			"constraints": {
				"minDiskFreeGb": 10,
				"minMemoryFreeMb": 512
			}
		},
		"servers": [
			{
				"id": "box",
				"ssh": {"host": "box"},
				"constraints": {"minMemoryFreeMb": 2048},
				"enabled": false
			}
		]
	}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	resolved := inventory.ResolveServer(inv.Servers[0], inv)
	if resolved.Name != "box" {
		t.Fatalf("name = %q, want box", resolved.Name)
	}
	if resolved.SSH.User != "root" {
		t.Fatalf("ssh.user = %q, want root", resolved.SSH.User)
	}
	if resolved.SSH.Port == nil || *resolved.SSH.Port != 22 {
		t.Fatalf("ssh.port = %#v, want 22", resolved.SSH.Port)
	}
	if resolved.Constraints.MinDiskFreeGb == nil || *resolved.Constraints.MinDiskFreeGb != 10 {
		t.Fatalf("minDiskFreeGb = %#v, want 10", resolved.Constraints.MinDiskFreeGb)
	}
	if resolved.Constraints.MinMemoryFreeMb == nil || *resolved.Constraints.MinMemoryFreeMb != 2048 {
		t.Fatalf("minMemoryFreeMb = %#v, want 2048", resolved.Constraints.MinMemoryFreeMb)
	}
	if len(inventory.ResolveEnabledServers(inv)) != 0 {
		t.Fatal("expected no enabled servers")
	}
}

func TestFindServerCaseInsensitive(t *testing.T) {
	t.Parallel()

	inv, err := inventory.Parse([]byte(`{
		"version": 1,
		"servers": [{"id": "vps-1", "ssh": {"host": "vps-1"}}]
	}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	got, ok := inventory.FindServer(inv, "VPS-1")
	if !ok {
		t.Fatal("expected to find VPS-1")
	}
	if got.ID != "vps-1" {
		t.Fatalf("id = %q, want vps-1", got.ID)
	}
	if _, ok := inventory.FindServer(inv, "missing"); ok {
		t.Fatal("expected missing lookup to fail")
	}
}

func TestParseAcceptsTelemetryMapping(t *testing.T) {
	t.Parallel()

	inv, err := inventory.Parse([]byte(`{
		"version": 1,
		"servers": [{
			"id": "home",
			"ssh": {"host": "home"},
			"telemetry": {"provider": "beszel", "system": "home"}
		}]
	}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	tel := inv.Servers[0].Telemetry
	if tel == nil || tel.Provider != "beszel" || tel.System != "home" {
		t.Fatalf("telemetry = %#v, want beszel/home", tel)
	}
	resolved := inventory.ResolveServer(inv.Servers[0], inv)
	if resolved.Telemetry == nil || resolved.Telemetry.Provider != "beszel" || resolved.Telemetry.System != "home" {
		t.Fatalf("resolved telemetry = %#v", resolved.Telemetry)
	}
}

func TestParseRejectsUnknownTelemetryProvider(t *testing.T) {
	t.Parallel()

	_, err := inventory.Parse([]byte(`{
		"version": 1,
		"servers": [{
			"id": "home",
			"ssh": {"host": "home"},
			"telemetry": {"provider": "netdata", "system": "home"}
		}]
	}`))
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "unknown telemetry provider") {
		t.Fatalf("error = %q, want unknown telemetry provider", err.Error())
	}
}

func TestParseRejectsTelemetryWithoutProvider(t *testing.T) {
	t.Parallel()

	_, err := inventory.Parse([]byte(`{
		"version": 1,
		"servers": [{
			"id": "home",
			"ssh": {"host": "home"},
			"telemetry": {"system": "home"}
		}]
	}`))
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "provider") {
		t.Fatalf("error = %q, want provider required", err.Error())
	}
}

func TestParseAcceptsExpectedUnits(t *testing.T) {
	t.Parallel()

	inv, err := inventory.Parse([]byte(`{
		"version": 1,
		"servers": [{
			"id": "home",
			"ssh": {"host": "home"},
			"expectedServices": ["caddy"],
			"expectedUnits": [
				{"unit": "relay-os-scheduler.service"},
				{"unit": "backup.timer"},
				{"unit": "app@instance.socket"}
			]
		}]
	}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	units := inv.Servers[0].ExpectedUnits
	if len(units) != 3 {
		t.Fatalf("expectedUnits len = %d, want 3", len(units))
	}
	if units[0].Unit != "relay-os-scheduler.service" {
		t.Fatalf("unit[0] = %q", units[0].Unit)
	}
	resolved := inventory.ResolveServer(inv.Servers[0], inv)
	if len(resolved.ExpectedUnits) != 3 || resolved.ExpectedUnits[1].Unit != "backup.timer" {
		t.Fatalf("resolved expectedUnits = %#v", resolved.ExpectedUnits)
	}
	if len(resolved.ExpectedServices) != 1 || resolved.ExpectedServices[0] != "caddy" {
		t.Fatalf("expectedServices should remain Docker-only: %#v", resolved.ExpectedServices)
	}
}

func TestParseRejectsInvalidExpectedUnit(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		unit string
		want string
	}{
		{name: "empty", unit: "", want: "must not be empty"},
		{name: "docker-style", unit: "caddy", want: ".service, .timer, or .socket"},
		{name: "wrong-suffix", unit: "foo.mount", want: ".service, .timer, or .socket"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			raw := `{
				"version": 1,
				"servers": [{
					"id": "home",
					"ssh": {"host": "home"},
					"expectedUnits": [{"unit": "` + tc.unit + `"}]
				}]
			}`
			_, err := inventory.Parse([]byte(raw))
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.want)
			}
		})
	}
}

func TestParseAcceptsExpectedUnitLiveness(t *testing.T) {
	t.Parallel()

	inv, err := inventory.Parse([]byte(`{
		"version": 1,
		"servers": [{
			"id": "home",
			"ssh": {"host": "home"},
			"expectedUnits": [{
				"unit": "relay-os-scheduler.service",
				"liveness": {
					"mustMatchWithin": "15m",
					"prefixes": ["[ops]"],
					"listen": {"host": "127.0.0.1", "port": 8787}
				}
			}]
		}]
	}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	l := inv.Servers[0].ExpectedUnits[0].Liveness
	if l == nil || l.MustMatchWithin != "15m" || len(l.Prefixes) != 1 || l.Listen == nil || l.Listen.Port != 8787 {
		t.Fatalf("liveness = %#v", l)
	}
}

func TestParseAcceptsExpectedUnitDiagnose(t *testing.T) {
	t.Parallel()

	inv, err := inventory.Parse([]byte(`{
		"version": 1,
		"servers": [{
			"id": "home",
			"ssh": {"host": "home"},
			"expectedUnits": [{
				"unit": "relay-os-scheduler.service",
				"diagnose": {
					"prefixes": ["[telegram-adapter]", "[ops]"],
					"errorHints": ["ECONNRESET", "poll error"]
				}
			}]
		}]
	}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	d := inv.Servers[0].ExpectedUnits[0].Diagnose
	if d == nil || len(d.Prefixes) != 2 || len(d.ErrorHints) != 2 {
		t.Fatalf("diagnose = %#v", d)
	}
}

func TestParseRejectsEmptyUnitDiagnose(t *testing.T) {
	t.Parallel()

	_, err := inventory.Parse([]byte(`{
		"version": 1,
		"servers": [{
			"id": "home",
			"ssh": {"host": "home"},
			"expectedUnits": [{
				"unit": "app.service",
				"diagnose": {}
			}]
		}]
	}`))
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "prefixes") {
		t.Fatalf("err = %v", err)
	}
}

func TestParseRejectsLivenessWithoutWindow(t *testing.T) {
	t.Parallel()

	_, err := inventory.Parse([]byte(`{
		"version": 1,
		"servers": [{
			"id": "home",
			"ssh": {"host": "home"},
			"expectedUnits": [{
				"unit": "app.service",
				"liveness": {"prefixes": ["[ops]"]}
			}]
		}]
	}`))
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "mustMatchWithin") {
		t.Fatalf("error = %q", err.Error())
	}
}

func TestParseRejectsDuplicateExpectedUnit(t *testing.T) {
	t.Parallel()

	_, err := inventory.Parse([]byte(`{
		"version": 1,
		"servers": [{
			"id": "home",
			"ssh": {"host": "home"},
			"expectedUnits": [
				{"unit": "app.service"},
				{"unit": "app.service"}
			]
		}]
	}`))
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "duplicate unit") {
		t.Fatalf("error = %q, want duplicate unit", err.Error())
	}
}

func containsString(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func TestLoadFromDisk(t *testing.T) {
	t.Parallel()

	inv, err := inventory.Load(filepath.Join("..", "..", "servers.example.json"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(inv.Servers) != 2 {
		t.Fatalf("servers len = %d, want 2", len(inv.Servers))
	}
}
