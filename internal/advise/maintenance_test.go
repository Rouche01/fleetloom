package advise_test

import (
	"testing"

	"github.com/Rouche01/fleetloom/internal/advise"
	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
)

func TestBuildMaintenanceReportActions(t *testing.T) {
	t.Parallel()

	servers := []inventory.ResolvedServer{
		{ID: "home-thinkpad", Name: "home-thinkpad"},
		{ID: "sovg-1", Name: "Sovg-1"},
	}
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{
		{
			ServerID:                 "home-thinkpad",
			Name:                     "home-thinkpad",
			Reachable:                true,
			RebootRequired:           true,
			RebootPackages:           []string{"linux-image-6.8.0-50-generic", "libc6"},
			KernelRunning:            "6.8.0-40-generic",
			KernelInstalledLatest:    "6.8.0-50-generic",
			KernelUpdatePending:      true,
			UptimeSeconds:            12 * 86400,
			FailedUnits:              []string{"foo.service"},
			ServiceRestartsSuggested: []string{"docker.service"},
			SwapUsedMB:               718,
			SwapTotalMB:              8192,
			MemoryAvailMB:            4800,
		},
		{
			ServerID:              "sovg-1",
			Name:                  "Sovg-1",
			Reachable:             true,
			KernelRunning:         "6.8.0-40-generic",
			KernelInstalledLatest: "6.8.0-40-generic",
		},
	}}

	report := advise.BuildMaintenanceReport(servers, snap)
	if len(report.Hosts) != 2 {
		t.Fatalf("hosts = %d", len(report.Hosts))
	}

	var thinkpad model.HostMaintenanceRow
	for _, h := range report.Hosts {
		if h.ServerID == "home-thinkpad" {
			thinkpad = h
		}
	}
	if len(thinkpad.Actions) != 3 {
		t.Fatalf("actions = %#v", thinkpad.Actions)
	}
	kinds := map[string]string{}
	for _, a := range thinkpad.Actions {
		kinds[a.Kind] = a.Priority
	}
	if kinds[model.MaintenanceActionReboot] != model.MaintenancePriorityRecommended {
		t.Fatalf("reboot action = %#v", thinkpad.Actions)
	}
	if kinds[model.MaintenanceActionFixUnits] != model.MaintenancePriorityRecommended {
		t.Fatalf("fix-units missing: %#v", thinkpad.Actions)
	}
	if kinds[model.MaintenanceActionRestartServices] != model.MaintenancePriorityOptional {
		t.Fatalf("restart-services missing: %#v", thinkpad.Actions)
	}

	for _, h := range report.Hosts {
		if h.ServerID == "sovg-1" && len(h.Actions) != 0 {
			t.Fatalf("clean host should have no actions: %#v", h.Actions)
		}
	}
}

func TestBuildMaintenanceReportRestartUnit(t *testing.T) {
	t.Parallel()

	servers := []inventory.ResolvedServer{{ID: "home", Name: "Home"}}
	snap := &model.FleetSnapshot{Hosts: []model.HostFacts{{
		ServerID:      "home",
		Name:          "Home",
		Reachable:     true,
		ExpectedUnits: []string{"app.service"},
		UnitStatuses: []model.UnitStatusFacts{{
			Unit:        "app.service",
			LoadState:   "loaded",
			ActiveState: "inactive",
		}},
	}}}

	report := advise.BuildMaintenanceReport(servers, snap)
	if len(report.Hosts) != 1 {
		t.Fatalf("hosts=%d", len(report.Hosts))
	}
	var restart *model.MaintenanceAction
	for i := range report.Hosts[0].Actions {
		a := &report.Hosts[0].Actions[i]
		if a.Kind == model.MaintenanceActionRestartUnit {
			restart = a
			break
		}
	}
	if restart == nil {
		t.Fatalf("actions=%#v", report.Hosts[0].Actions)
	}
	if restart.Unit != "app.service" || restart.Command != "systemctl restart app.service" {
		t.Fatalf("restart=%#v", restart)
	}
}
