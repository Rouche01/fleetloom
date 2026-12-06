package app_test

import (
	"testing"

	"github.com/Rouche01/fleetloom/internal/app"
	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/telemetry/beszel"
)

func TestSetupRecommendationChecks(t *testing.T) {
	t.Parallel()
	mem := 2048.0
	inv := &inventory.Inventory{
		Defaults: &inventory.InventoryDefaults{
			Constraints: inventory.ResourceConstraints{MinMemoryFreeMb: &mem},
		},
	}
	servers := []inventory.ResolvedServer{
		{
			ID:               "home",
			Name:             "Home",
			SSH:              inventory.SSHTarget{Host: "192.168.1.10"},
			Tags:             nil,
			ExpectedServices: []string{"caddy"},
			DeployProfile:    &inventory.DeployProfile{Proxy: "caddy"},
		},
		{
			ID:   "vps",
			Name: "VPS",
			SSH:  inventory.SSHTarget{Host: "vps"},
			Tags: []string{"public-apps"},
		},
	}
	report := beszel.MappingReport{
		Configured: true,
		Hosts: []beszel.MappedHost{
			{ServerID: "home", State: beszel.StateMapped, Match: "name"},
			{ServerID: "vps", State: beszel.StateUnmapped, Match: "none"},
		},
	}
	checks := app.SetupRecommendationChecks(inv, servers, app.HubSetup{
		Configured: true,
		URL:        "https://hub.example",
		Report:     &report,
	})

	byID := map[string][]model.DoctorCheck{}
	for _, c := range checks {
		byID[c.ID] = append(byID[c.ID], c)
		if c.Status == model.DoctorFail {
			t.Fatalf("setup checks must not fail: %#v", c)
		}
	}
	if len(byID["setup.ssh.alias"]) != 1 || byID["setup.ssh.alias"][0].Status != model.DoctorWarn {
		t.Fatalf("ssh.alias=%#v", byID["setup.ssh.alias"])
	}
	if len(byID["setup.tags"]) != 1 || byID["setup.tags"][0].ServerID != "home" {
		t.Fatalf("tags=%#v", byID["setup.tags"])
	}
	if byID["setup.constraints"][0].Status != model.DoctorPass {
		t.Fatalf("constraints=%#v", byID["setup.constraints"])
	}
	if byID["setup.telemetry.map"][0].Status != model.DoctorWarn {
		t.Fatalf("telemetry.map=%#v", byID["setup.telemetry.map"])
	}
	if byID["setup.expectedServices"][0].Status != model.DoctorPass {
		t.Fatalf("expectedServices=%#v", byID["setup.expectedServices"])
	}
	if byID["setup.deployProfile"][0].Status != model.DoctorPass {
		t.Fatalf("deployProfile=%#v", byID["setup.deployProfile"])
	}
}

func TestSetupRecommendationChecksHubOff(t *testing.T) {
	t.Parallel()
	servers := []inventory.ResolvedServer{{
		ID:   "home",
		SSH:  inventory.SSHTarget{Host: "home"},
		Tags: []string{"storage-heavy"},
	}}
	checks := app.SetupRecommendationChecks(&inventory.Inventory{}, servers, app.HubSetup{})
	found := false
	for _, c := range checks {
		if c.ID == "setup.telemetry.hub" && c.Status == model.DoctorWarn && c.Level == model.DoctorLevelOptional {
			found = true
		}
		if c.ID == "setup.telemetry.map" {
			t.Fatalf("map check should be absent when Hub off: %#v", c)
		}
	}
	if !found {
		t.Fatalf("checks=%#v", checks)
	}
}
