package beszel_test

import (
	"strings"
	"testing"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/telemetry/beszel"
)

func TestBuildMappingReportMappedByName(t *testing.T) {
	t.Parallel()
	report := beszel.BuildMappingReport(beszel.ReportInput{
		Configured:  true,
		HubURL:      "https://hub.example",
		ResolveHost: func(string) string { return "" },
		Systems: []beszel.System{
			{ID: "sys_home", Name: "home", Host: "192.168.1.10", Status: "up"},
			{ID: "sys_vps", Name: "vps-1", Status: "up"},
		},
		Servers: []inventory.ResolvedServer{
			{ID: "home", Name: "Home Lab"},
			{ID: "vps-1", Name: "VPS"},
		},
	})
	if !report.Configured || report.HubURL != "https://hub.example" {
		t.Fatalf("meta: %#v", report)
	}
	if len(report.Hosts) != 2 {
		t.Fatalf("hosts=%d", len(report.Hosts))
	}
	for _, h := range report.Hosts {
		if h.State != beszel.StateMapped || h.Match != string(beszel.MatchName) {
			t.Fatalf("host=%#v", h)
		}
		if h.Suggestion != "" {
			t.Fatalf("unexpected suggestion: %#v", h)
		}
	}
	byID := map[string]beszel.MappedSystem{}
	for _, s := range report.Systems {
		byID[s.ID] = s
	}
	if byID["sys_home"].ClaimedBy != "home" || byID["sys_vps"].ClaimedBy != "vps-1" {
		t.Fatalf("systems=%#v", report.Systems)
	}
}

func TestBuildMappingReportEliminationSuggestion(t *testing.T) {
	t.Parallel()
	// Mirrors the ThinkPad case: sovg matches by name; home-server left alone.
	report := beszel.BuildMappingReport(beszel.ReportInput{
		Configured:  true,
		ResolveHost: func(string) string { return "" },
		Systems: []beszel.System{
			{ID: "w3fn", Name: "home-server", Host: "/beszel_socket/beszel.sock", Status: "up"},
			{ID: "qn7f", Name: "sovg-server", Host: "sovg-server.tail988bc1.ts.net", Status: "up"},
		},
		Servers: []inventory.ResolvedServer{
			{ID: "sovg-server", Name: "sovg-server", SSH: inventory.SSHTarget{Host: "sovg-server"}},
			{ID: "home-thinkpad", Name: "richard-ThinkPad-E480", SSH: inventory.SSHTarget{Host: "thinkpad"}},
		},
	})
	var thinkpad *beszel.MappedHost
	for i := range report.Hosts {
		if report.Hosts[i].ServerID == "home-thinkpad" {
			thinkpad = &report.Hosts[i]
		}
	}
	if thinkpad == nil {
		t.Fatal("missing thinkpad host")
	}
	if thinkpad.State != beszel.StateUnmapped {
		t.Fatalf("thinkpad=%#v", thinkpad)
	}
	want := `"telemetry": { "provider": "beszel", "system": "home-server" }`
	if thinkpad.Suggestion != want {
		t.Fatalf("suggestion=%q want %q", thinkpad.Suggestion, want)
	}
	if thinkpad.SuggestedSystem != "home-server" {
		t.Fatalf("suggestedSystem=%q", thinkpad.SuggestedSystem)
	}
	if !strings.Contains(thinkpad.Reason, "home-server") {
		t.Fatalf("reason=%q", thinkpad.Reason)
	}
	for _, s := range report.Systems {
		if s.ID == "w3fn" && s.ClaimedBy != "" {
			t.Fatalf("home-server should be unclaimed: %#v", s)
		}
		if s.ID == "qn7f" && s.ClaimedBy != "sovg-server" {
			t.Fatalf("sovg claimedBy=%q", s.ClaimedBy)
		}
	}
}

func TestBuildMappingReportNoSuggestionWhenAmbiguous(t *testing.T) {
	t.Parallel()
	report := beszel.BuildMappingReport(beszel.ReportInput{
		Configured:  true,
		ResolveHost: func(string) string { return "" },
		Systems: []beszel.System{
			{ID: "a", Name: "alpha"},
			{ID: "b", Name: "beta"},
		},
		Servers: []inventory.ResolvedServer{
			{ID: "one"},
			{ID: "two"},
		},
	})
	for _, h := range report.Hosts {
		if h.State != beszel.StateUnmapped || h.Suggestion != "" {
			t.Fatalf("host=%#v", h)
		}
		if !strings.Contains(h.Reason, "alpha") || !strings.Contains(h.Reason, "beta") {
			t.Fatalf("expected unclaimed list in reason: %q", h.Reason)
		}
	}
}

func TestBuildMappingReportConflict(t *testing.T) {
	t.Parallel()
	report := beszel.BuildMappingReport(beszel.ReportInput{
		Configured:  true,
		ResolveHost: func(string) string { return "" },
		Systems:     []beszel.System{{ID: "sys_home", Name: "home"}},
		Servers: []inventory.ResolvedServer{
			{ID: "home", Name: "a"},
			{ID: "lab-b", Name: "home"},
		},
	})
	for _, h := range report.Hosts {
		if h.State != beszel.StateConflict {
			t.Fatalf("host=%#v", h)
		}
		if h.SystemID != "sys_home" || h.Match != string(beszel.MatchName) {
			t.Fatalf("host=%#v", h)
		}
	}
	if report.Systems[0].ClaimedBy != "" {
		t.Fatalf("conflict should leave system unclaimed for enrichment: %#v", report.Systems[0])
	}
}

func TestBuildMappingReportExplicitClaimBlocksAutoMatch(t *testing.T) {
	t.Parallel()
	report := beszel.BuildMappingReport(beszel.ReportInput{
		Configured:  true,
		ResolveHost: func(string) string { return "" },
		Systems:     []beszel.System{{ID: "sys_home", Name: "home"}},
		Servers: []inventory.ResolvedServer{
			{ID: "pinned", Telemetry: &inventory.TelemetryConfig{Provider: "beszel", System: "home"}},
			{ID: "home", Name: "a"},
		},
	})
	pinned, auto := report.Hosts[0], report.Hosts[1]
	if pinned.State != beszel.StateMapped || pinned.Match != string(beszel.MatchExplicit) {
		t.Fatalf("pinned=%#v", pinned)
	}
	if auto.State != beszel.StateConflict || !strings.Contains(auto.Reason, "explicitly mapped") {
		t.Fatalf("auto=%#v", auto)
	}
	if report.Systems[0].ClaimedBy != "pinned" {
		t.Fatalf("system should be claimed by explicit host: %#v", report.Systems[0])
	}
}

func TestBuildMappingReportSkippedAndHubOff(t *testing.T) {
	t.Parallel()
	report := beszel.BuildMappingReport(beszel.ReportInput{
		Configured: false,
		Servers: []inventory.ResolvedServer{
			{
				ID: "netdata-box",
				Telemetry: &inventory.TelemetryConfig{
					Provider: "netdata",
					System:   "x",
				},
			},
			{ID: "home"},
		},
	})
	if report.Configured {
		t.Fatal("expected configured=false")
	}
	byID := map[string]beszel.MappedHost{}
	for _, h := range report.Hosts {
		byID[h.ServerID] = h
	}
	if byID["netdata-box"].State != beszel.StateSkipped {
		t.Fatalf("%#v", byID["netdata-box"])
	}
	if byID["home"].State != beszel.StateHubUnavailable {
		t.Fatalf("%#v", byID["home"])
	}
}

func TestBuildMappingReportHubError(t *testing.T) {
	t.Parallel()
	report := beszel.BuildMappingReport(beszel.ReportInput{
		Configured: true,
		HubURL:     "https://hub.example",
		HubError:   "tls: certificate verify failed",
		Servers:    []inventory.ResolvedServer{{ID: "home"}},
		Systems:    []beszel.System{{ID: "sys", Name: "home"}},
	})
	if report.Hosts[0].State != beszel.StateHubUnavailable {
		t.Fatalf("%#v", report.Hosts[0])
	}
	if !strings.Contains(report.Hosts[0].Reason, "certificate") {
		t.Fatalf("reason=%q", report.Hosts[0].Reason)
	}
}

func TestBuildMappingReportExplicitAndHostMatch(t *testing.T) {
	t.Parallel()
	report := beszel.BuildMappingReport(beszel.ReportInput{
		Configured: true,
		ResolveHost: func(alias string) string {
			if alias == "tp" {
				return "thinkpad.tail988bc1.ts.net"
			}
			return ""
		},
		Systems: []beszel.System{
			{ID: "sys_pin", Name: "pinned-name"},
			{ID: "sys_tp", Name: "home-server", Host: "thinkpad.tail988bc1.ts.net"},
		},
		Servers: []inventory.ResolvedServer{
			{
				ID: "box",
				Telemetry: &inventory.TelemetryConfig{
					Provider: "beszel",
					System:   "pinned-name",
				},
			},
			{ID: "thinkpad", SSH: inventory.SSHTarget{Host: "tp"}},
		},
	})
	byID := map[string]beszel.MappedHost{}
	for _, h := range report.Hosts {
		byID[h.ServerID] = h
	}
	if byID["box"].State != beszel.StateMapped || byID["box"].Match != string(beszel.MatchExplicit) {
		t.Fatalf("box=%#v", byID["box"])
	}
	if byID["thinkpad"].State != beszel.StateMapped || byID["thinkpad"].Match != string(beszel.MatchHost) {
		t.Fatalf("thinkpad=%#v", byID["thinkpad"])
	}
}
