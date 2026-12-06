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

func TestResolveSystemExplicitCaseFold(t *testing.T) {
	t.Parallel()
	systems := []beszel.System{{ID: "sys_home", Name: "Home"}}
	server := inventory.ResolvedServer{
		ID: "box",
		Telemetry: &inventory.TelemetryConfig{
			Provider: "beszel",
			System:   "home",
		},
	}
	r := beszel.ResolveSystemWith(server, systems, beszel.ResolveOptions{
		ResolveHost: func(string) string { return "" },
	})
	if !r.OK || r.Kind != beszel.MatchExplicit || r.System.ID != "sys_home" {
		t.Fatalf("got=%#v", r)
	}
}

func TestResolveSystemExactBeatsCaseFold(t *testing.T) {
	t.Parallel()
	// Exact "home" must win over a second system that only EqualFold-matches.
	systems := []beszel.System{
		{ID: "exact", Name: "home"},
		{ID: "fold", Name: "HOME-other"},
	}
	server := inventory.ResolvedServer{ID: "home", Name: "lab"}
	r := beszel.ResolveSystemWith(server, systems, beszel.ResolveOptions{
		ResolveHost: func(string) string { return "" },
	})
	if !r.OK || r.System.ID != "exact" || r.Kind != beszel.MatchName {
		t.Fatalf("got=%#v", r)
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

func TestResolveSystemAutoNameCaseFold(t *testing.T) {
	t.Parallel()
	systems := []beszel.System{{ID: "sys_home", Name: "Home"}}
	server := inventory.ResolvedServer{ID: "home", Name: "Home Lab"}
	r := beszel.ResolveSystemWith(server, systems, beszel.ResolveOptions{
		ResolveHost: func(string) string { return "" },
	})
	if !r.OK || r.Kind != beszel.MatchName || r.System.ID != "sys_home" {
		t.Fatalf("got=%#v", r)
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

func TestResolveSystemAmbiguousCaseFold(t *testing.T) {
	t.Parallel()
	systems := []beszel.System{
		{ID: "a", Name: "Home"},
		{ID: "b", Name: "home"},
	}
	server := inventory.ResolvedServer{ID: "home", Name: "lab"}
	// Exact matches both? "home" == "home" is one exact; "Home" is fold-only.
	// Exact pass hits only id b (Name "home"); should succeed on exact.
	r := beszel.ResolveSystemWith(server, systems, beszel.ResolveOptions{
		ResolveHost: func(string) string { return "" },
	})
	if !r.OK || r.System.ID != "b" {
		t.Fatalf("expected exact home to win, got %#v", r)
	}

	// No exact; two fold hits → fail.
	systems = []beszel.System{
		{ID: "a", Name: "HOME"},
		{ID: "b", Name: "Home"},
	}
	server = inventory.ResolvedServer{ID: "home", Name: "lab"}
	r = beszel.ResolveSystemWith(server, systems, beszel.ResolveOptions{
		ResolveHost: func(string) string { return "" },
	})
	if r.OK {
		t.Fatalf("expected ambiguous casefold to fail, got %#v", r)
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

func TestResolveSystemHostSSHAlias(t *testing.T) {
	t.Parallel()
	systems := []beszel.System{{
		ID:   "sys_tp",
		Name: "home-server",
		Host: "thinkpad.tail988bc1.ts.net",
	}}
	server := inventory.ResolvedServer{
		ID:   "home-thinkpad",
		Name: "richard-ThinkPad-E480",
		SSH:  inventory.SSHTarget{Host: "thinkpad"},
	}
	r := beszel.ResolveSystemWith(server, systems, beszel.ResolveOptions{
		ResolveHost: func(alias string) string {
			if alias == "thinkpad" {
				return "thinkpad.tail988bc1.ts.net"
			}
			return ""
		},
	})
	if !r.OK || r.Kind != beszel.MatchHost || r.System.ID != "sys_tp" {
		t.Fatalf("got=%#v", r)
	}
}

func TestResolveSystemHostShortLabel(t *testing.T) {
	t.Parallel()
	systems := []beszel.System{{
		ID:   "sys_vps",
		Name: "Public VPS",
		Host: "sovg-server.tail988bc1.ts.net",
	}}
	server := inventory.ResolvedServer{
		ID:  "sovg-server",
		SSH: inventory.SSHTarget{Host: "other-alias"},
	}
	r := beszel.ResolveSystemWith(server, systems, beszel.ResolveOptions{
		ResolveHost: func(string) string { return "" },
	})
	if !r.OK || r.Kind != beszel.MatchHost || r.System.ID != "sys_vps" {
		t.Fatalf("got=%#v", r)
	}
}

func TestResolveSystemHostSkipsSocket(t *testing.T) {
	t.Parallel()
	systems := []beszel.System{{
		ID:   "sys_local",
		Name: "home-server",
		Host: "/beszel_socket/beszel.sock",
	}}
	server := inventory.ResolvedServer{
		ID:  "home-thinkpad",
		SSH: inventory.SSHTarget{Host: "/beszel_socket/beszel.sock"},
	}
	r := beszel.ResolveSystemWith(server, systems, beszel.ResolveOptions{
		ResolveHost: func(string) string { return "" },
	})
	if r.OK {
		t.Fatalf("expected socket path skip, got %#v", r)
	}
}

func TestResolveSystemHostAmbiguous(t *testing.T) {
	t.Parallel()
	systems := []beszel.System{
		{ID: "a", Name: "one", Host: "box.example.com"},
		{ID: "b", Name: "two", Host: "box.example.com"},
	}
	server := inventory.ResolvedServer{
		ID:  "box",
		SSH: inventory.SSHTarget{Host: "box.example.com"},
	}
	r := beszel.ResolveSystemWith(server, systems, beszel.ResolveOptions{
		ResolveHost: func(string) string { return "" },
	})
	if r.OK {
		t.Fatalf("expected ambiguous host match to fail, got %#v", r)
	}
}
