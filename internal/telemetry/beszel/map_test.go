package beszel_test

import (
	"testing"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/telemetry/beszel"
)

func TestResolveSystemExplicit(t *testing.T) {
	t.Parallel()
	systems := []beszel.System{
		{ID: "sys_home", Name: "home"},
		{ID: "sys_vps", Name: "vps-1"},
	}
	server := inventory.ResolvedServer{
		ID:   "box",
		Name: "box",
		Telemetry: &inventory.TelemetryConfig{
			Provider: "beszel",
			System:   "home",
		},
	}
	got, ok := beszel.ResolveSystem(server, systems)
	if !ok || got.ID != "sys_home" {
		t.Fatalf("got=%#v ok=%v", got, ok)
	}

	server.Telemetry.System = "sys_vps"
	got, ok = beszel.ResolveSystem(server, systems)
	if !ok || got.Name != "vps-1" {
		t.Fatalf("got=%#v ok=%v", got, ok)
	}
}

func TestResolveSystemAutoMatch(t *testing.T) {
	t.Parallel()
	systems := []beszel.System{
		{ID: "sys_home", Name: "home"},
		{ID: "sys_vps", Name: "vps-1"},
	}
	server := inventory.ResolvedServer{ID: "home", Name: "Home Lab"}
	got, ok := beszel.ResolveSystem(server, systems)
	if !ok || got.ID != "sys_home" {
		t.Fatalf("got=%#v ok=%v", got, ok)
	}
}

func TestResolveSystemAmbiguousOrMissing(t *testing.T) {
	t.Parallel()
	systems := []beszel.System{
		{ID: "a", Name: "dup"},
		{ID: "b", Name: "dup"},
	}
	server := inventory.ResolvedServer{
		ID: "x",
		Telemetry: &inventory.TelemetryConfig{
			Provider: "beszel",
			System:   "dup",
		},
	}
	if _, ok := beszel.ResolveSystem(server, systems); ok {
		t.Fatal("expected ambiguous explicit match to fail")
	}

	server = inventory.ResolvedServer{ID: "missing", Name: "missing"}
	if _, ok := beszel.ResolveSystem(server, []beszel.System{{ID: "a", Name: "other"}}); ok {
		t.Fatal("expected missing auto-match to fail")
	}
}

func TestResolveSystemSkipsOtherProvider(t *testing.T) {
	t.Parallel()
	server := inventory.ResolvedServer{
		ID: "home",
		Telemetry: &inventory.TelemetryConfig{
			Provider: "netdata",
			System:   "home",
		},
	}
	if _, ok := beszel.ResolveSystem(server, []beszel.System{{ID: "1", Name: "home"}}); ok {
		t.Fatal("expected non-beszel provider to skip")
	}
}
