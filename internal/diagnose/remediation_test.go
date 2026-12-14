package diagnose_test

import (
	"testing"
	"time"

	"github.com/Rouche01/fleetloom/internal/diagnose"
	"github.com/Rouche01/fleetloom/internal/model"
)

func TestRemediationActionsFromSilentFinding(t *testing.T) {
	t.Parallel()

	actions := diagnose.RemediationActions([]diagnose.Finding{{
		ID:   "unit-active-silent",
		Unit: "relay-os-scheduler.service",
	}}, model.HostFacts{})
	if len(actions) != 1 {
		t.Fatalf("actions=%#v", actions)
	}
	a := actions[0]
	if a.Kind != model.MaintenanceActionRestartUnit || a.Unit != "relay-os-scheduler.service" {
		t.Fatalf("action=%#v", a)
	}
	if a.Command != "systemctl restart relay-os-scheduler.service" {
		t.Fatalf("command=%q", a.Command)
	}
}

func TestRemediationActionsFromLivenessDrift(t *testing.T) {
	t.Parallel()

	collected := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	facts := model.HostFacts{
		ServerID:      "home",
		CollectedAt:   collected,
		ExpectedUnits: []string{"app.service"},
		ExpectedUnitIntents: []model.ExpectedUnitIntent{{
			Unit: "app.service",
			Liveness: &model.UnitLivenessIntent{
				MustMatchWithin: "15m",
				Prefixes:        []string{"[ops]"},
			},
		}},
		UnitStatuses: []model.UnitStatusFacts{{
			Unit:        "app.service",
			LoadState:   "loaded",
			ActiveState: "active",
		}},
		UnitJournalSnippets: []model.UnitJournalSnippet{{
			Unit:  "app.service",
			Lines: []string{"2026-12-14T10:00:00+0000 host started without prefix"},
		}},
	}
	actions := diagnose.RemediationActions(nil, facts)
	if len(actions) != 1 || actions[0].Unit != "app.service" {
		t.Fatalf("actions=%#v", actions)
	}
}

func TestRemediationActionsDedupesUnit(t *testing.T) {
	t.Parallel()

	actions := diagnose.RemediationActions([]diagnose.Finding{
		{ID: "unit-active-silent", Unit: "app.service"},
		{ID: "inventory-log-match", Unit: "app.service"},
	}, model.HostFacts{})
	if len(actions) != 1 {
		t.Fatalf("actions=%#v", actions)
	}
}
