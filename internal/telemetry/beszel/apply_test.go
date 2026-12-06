package beszel_test

import (
	"testing"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/telemetry/beszel"
)

func TestApplyReportSuggestions(t *testing.T) {
	t.Parallel()
	inv := &inventory.Inventory{
		Version: 1,
		Servers: []inventory.ServerConfig{
			{ID: "sovg-server", SSH: inventory.SSHTarget{Host: "sovg"}, Enabled: true},
			{ID: "home-thinkpad", SSH: inventory.SSHTarget{Host: "tp"}, Enabled: true},
		},
	}
	report := beszel.MappingReport{
		Hosts: []beszel.MappedHost{
			{ServerID: "sovg-server", State: beszel.StateMapped},
			{
				ServerID:        "home-thinkpad",
				State:           beszel.StateUnmapped,
				SuggestedSystem: "home-server",
				Suggestion:      `"telemetry": { "provider": "beszel", "system": "home-server" }`,
			},
		},
	}
	applied, err := beszel.ApplyReportSuggestions(inv, report)
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != 1 || applied[0].ServerID != "home-thinkpad" || applied[0].System != "home-server" {
		t.Fatalf("applied=%#v", applied)
	}
	tel := inv.Servers[1].Telemetry
	if tel == nil || tel.Provider != "beszel" || tel.System != "home-server" {
		t.Fatalf("telemetry=%#v", tel)
	}
	if inv.Servers[0].Telemetry != nil {
		t.Fatalf("mapped host should be untouched: %#v", inv.Servers[0])
	}
}

func TestApplyReportSuggestionsRefusesForeignProvider(t *testing.T) {
	t.Parallel()
	inv := &inventory.Inventory{
		Version: 1,
		Servers: []inventory.ServerConfig{
			{
				ID:        "home-thinkpad",
				SSH:       inventory.SSHTarget{Host: "tp"},
				Enabled:   true,
				Telemetry: &inventory.TelemetryConfig{Provider: "netdata"},
			},
		},
	}
	report := beszel.MappingReport{
		Hosts: []beszel.MappedHost{{
			ServerID:        "home-thinkpad",
			SuggestedSystem: "home-server",
		}},
	}
	_, err := beszel.ApplyReportSuggestions(inv, report)
	if err == nil {
		t.Fatal("expected error")
	}
}
