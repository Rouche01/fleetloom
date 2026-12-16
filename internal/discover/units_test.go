package discover_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Rouche01/fleetloom/internal/collect"
	"github.com/Rouche01/fleetloom/internal/discover"
	"github.com/Rouche01/fleetloom/internal/inventory"
)

type unitsRunner struct {
	out map[string]string
	err map[string]error
}

func (u *unitsRunner) Run(_ context.Context, target inventory.SSHTarget, _ string) (string, error) {
	if err, ok := u.err[target.Host]; ok {
		return "", err
	}
	raw, ok := u.out[target.Host]
	if !ok {
		return "", context.Canceled
	}
	return raw, nil
}

func TestDiscoverUnitsSuggestsAppUnits(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		"__FL_UNIT_FILES__",
		"snap.lxd.daemon.service|enabled|/etc/systemd/system/snap.lxd.daemon.service|Snap daemon|",
		"relay-os-scheduler.service|enabled|/etc/systemd/system/relay-os-scheduler.service|Relay OS scheduler|",
		"ssh.service|enabled|/usr/lib/systemd/system/ssh.service|OpenSSH server daemon|man:sshd(8)",
		"cron.service|enabled|/usr/lib/systemd/system/cron.service|Regular background program processing daemon|",
		"backup.timer|enabled|/etc/systemd/system/backup.timer|Nightly backup|",
		"__FL_UNIT_ACTIVE__",
		"relay-os-scheduler.service|active|/etc/systemd/system/relay-os-scheduler.service|Relay OS scheduler|",
		"ssh.service|active|/usr/lib/systemd/system/ssh.service|OpenSSH server daemon|man:sshd(8)",
		"__FL_END__",
	}, "\n")

	runner := &unitsRunner{out: map[string]string{"home": raw}}
	servers := []inventory.ResolvedServer{{
		ID:      "home",
		Name:    "Home",
		SSH:     inventory.SSHTarget{Host: "home"},
		Enabled: true,
		ExpectedUnits: []inventory.ExpectedUnit{
			{Unit: "backup.timer"},
		},
	}}

	result, err := discover.DiscoverUnits(context.Background(), runner, servers, discover.UnitsOptions{}, time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("DiscoverUnits: %v", err)
	}
	if result.Scope != discover.ScopeOperator {
		t.Fatalf("scope = %q", result.Scope)
	}
	if len(result.Hosts) != 1 {
		t.Fatalf("hosts = %d", len(result.Hosts))
	}
	h := result.Hosts[0]
	if !h.Reachable || h.SuggestedN != 1 {
		t.Fatalf("report = %#v", h)
	}
	var suggested, declared, snapSkipped bool
	for _, c := range h.Candidates {
		if c.Unit == "relay-os-scheduler.service" && c.Suggested && c.ActiveState == "active" {
			suggested = true
			if c.Description != "Relay OS scheduler" {
				t.Fatalf("description = %q", c.Description)
			}
		}
		if c.Unit == "backup.timer" && c.AlreadyDeclared && !c.Suggested {
			declared = true
		}
	}
	var distroSkipped bool
	for _, s := range h.Skipped {
		if strings.HasPrefix(s.Unit, "snap.") || s.Unit == "ssh.service" {
			snapSkipped = true
		}
		if s.Unit == "cron.service" && strings.Contains(s.Reason, "distro") {
			distroSkipped = true
		}
	}
	if !distroSkipped {
		t.Fatalf("expected cron skipped as distro path; skipped=%#v", h.Skipped)
	}
	if !suggested || !declared || !snapSkipped {
		t.Fatalf("suggested=%v declared=%v snapSkipped=%v candidates=%#v skipped=%#v",
			suggested, declared, snapSkipped, h.Candidates, h.Skipped)
	}
	if result.Draft == nil || len(result.Draft.Hosts) != 1 {
		t.Fatalf("draft = %#v", result.Draft)
	}
	if len(result.Draft.Hosts[0].ExpectedUnits) != 1 || result.Draft.Hosts[0].ExpectedUnits[0].Unit != "relay-os-scheduler.service" {
		t.Fatalf("draft units = %#v", result.Draft.Hosts[0].ExpectedUnits)
	}
}

func TestApplyUnitsSuggestions(t *testing.T) {
	t.Parallel()

	inv := &inventory.Inventory{
		Version: 1,
		Servers: []inventory.ServerConfig{
			{
				ID:            "home",
				SSH:           inventory.SSHTarget{Host: "home"},
				Enabled:       true,
				ExpectedUnits: []inventory.ExpectedUnit{{Unit: "keep.service"}},
			},
		},
	}
	result := &discover.UnitsResult{
		Scope: discover.ScopeOperator,
		Hosts: []discover.UnitHostReport{{
			ServerID: "home",
			Candidates: []discover.UnitCandidate{
				{Unit: "keep.service", AlreadyDeclared: true, Suggested: false},
				{Unit: "new.service", Suggested: true},
				{Unit: "also.service", Suggested: true},
			},
		}},
	}
	applied, err := discover.ApplyUnitsSuggestions(inv, result)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(applied) != 2 {
		t.Fatalf("applied = %#v", applied)
	}
	units := inv.Servers[0].ExpectedUnits
	if len(units) != 3 {
		t.Fatalf("expectedUnits = %#v", units)
	}
	got := map[string]bool{}
	for _, u := range units {
		got[u.Unit] = true
	}
	if !got["keep.service"] || !got["new.service"] || !got["also.service"] {
		t.Fatalf("units = %#v", units)
	}
}

func TestApplyUnitsSuggestionsRefusesSystemScope(t *testing.T) {
	t.Parallel()
	inv := &inventory.Inventory{Version: 1, Servers: []inventory.ServerConfig{{ID: "home", Enabled: true}}}
	_, err := discover.ApplyUnitsSuggestions(inv, &discover.UnitsResult{
		Scope: discover.ScopeSystem,
		Hosts: []discover.UnitHostReport{{
			ServerID:   "home",
			Candidates: []discover.UnitCandidate{{Unit: "ssh.service", Suggested: true}},
		}},
	})
	if err == nil || !strings.Contains(err.Error(), "observation only") {
		t.Fatalf("err = %v", err)
	}
}

func TestDiscoverUnitsPatternAndIncludeAll(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		"__FL_UNIT_FILES__",
		"ssh.service|enabled|/usr/lib/systemd/system/ssh.service|OpenSSH|",
		"relay-os-admin.service|enabled|/etc/systemd/system/relay-os-admin.service|Relay admin|",
		"other.service|enabled|/etc/systemd/system/other.service|Other|",
		"__FL_UNIT_ACTIVE__",
		"__FL_END__",
	}, "\n")
	runner := &unitsRunner{out: map[string]string{"box": raw}}
	servers := []inventory.ResolvedServer{{
		ID: "box", Name: "Box", SSH: inventory.SSHTarget{Host: "box"}, Enabled: true,
	}}

	result, err := discover.DiscoverUnits(context.Background(), runner, servers, discover.UnitsOptions{
		Patterns: []string{"relay-os"},
	}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if result.Hosts[0].SuggestedN != 1 || result.Hosts[0].Candidates[0].Unit != "relay-os-admin.service" {
		t.Fatalf("pattern filter: %#v", result.Hosts[0])
	}

	// Default: distro path ssh skipped; /etc units kept.
	def, err := discover.DiscoverUnits(context.Background(), runner, servers, discover.UnitsOptions{}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if def.Hosts[0].SuggestedN != 2 {
		t.Fatalf("default suggested=%d candidates=%#v skipped=%#v",
			def.Hosts[0].SuggestedN, def.Hosts[0].Candidates, def.Hosts[0].Skipped)
	}

	all, err := discover.DiscoverUnits(context.Background(), runner, servers, discover.UnitsOptions{
		IncludeAll: true,
	}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if all.Scope != discover.ScopeAll {
		t.Fatalf("include-all scope = %q", all.Scope)
	}
	if all.Hosts[0].SuggestedN < 2 {
		t.Fatalf("include-all suggested=%d candidates=%#v", all.Hosts[0].SuggestedN, all.Hosts[0].Candidates)
	}
	// ssh is distro → visible under all, but not Suggested for apply.
	var sshSeen, sshSuggested bool
	for _, c := range all.Hosts[0].Candidates {
		if c.Unit == "ssh.service" {
			sshSeen = true
			sshSuggested = c.Suggested
		}
	}
	if !sshSeen || sshSuggested {
		t.Fatalf("ssh under all: seen=%v suggested=%v candidates=%#v", sshSeen, sshSuggested, all.Hosts[0].Candidates)
	}
}

func TestDiscoverUnitsMultiPattern(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		"__FL_UNIT_FILES__",
		"relay-os-admin.service|enabled|/etc/systemd/system/relay-os-admin.service|Relay|",
		"directus.service|enabled|/etc/systemd/system/directus.service|Directus|",
		"other.service|enabled|/etc/systemd/system/other.service|Other|",
		"__FL_UNIT_ACTIVE__",
		"__FL_END__",
	}, "\n")
	runner := &unitsRunner{out: map[string]string{"box": raw}}
	servers := []inventory.ResolvedServer{{
		ID: "box", Name: "Box", SSH: inventory.SSHTarget{Host: "box"}, Enabled: true,
	}}

	result, err := discover.DiscoverUnits(context.Background(), runner, servers, discover.UnitsOptions{
		Patterns: []string{"relay-os", "directus"},
	}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if result.Hosts[0].SuggestedN != 2 {
		t.Fatalf("multi pattern suggested=%d %#v", result.Hosts[0].SuggestedN, result.Hosts[0].Candidates)
	}

	comma, err := discover.DiscoverUnits(context.Background(), runner, servers, discover.UnitsOptions{
		Patterns: []string{"relay-os, directus"},
	}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if comma.Hosts[0].SuggestedN != 2 {
		t.Fatalf("comma patterns suggested=%d", comma.Hosts[0].SuggestedN)
	}
}

func TestDiscoverUnitsSystemScope(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		"__FL_UNIT_FILES__",
		"ssh.service|enabled|/usr/lib/systemd/system/ssh.service|OpenSSH server daemon|man:sshd(8)",
		"relay-os-admin.service|enabled|/etc/systemd/system/relay-os-admin.service|Relay admin|",
		"__FL_UNIT_ACTIVE__",
		"__FL_END__",
	}, "\n")
	runner := &unitsRunner{out: map[string]string{"box": raw}}
	servers := []inventory.ResolvedServer{{
		ID: "box", Name: "Box", SSH: inventory.SSHTarget{Host: "box"}, Enabled: true,
	}}

	result, err := discover.DiscoverUnits(context.Background(), runner, servers, discover.UnitsOptions{
		Scope: discover.ScopeSystem,
	}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if result.Scope != discover.ScopeSystem {
		t.Fatalf("scope = %q", result.Scope)
	}
	if result.Draft == nil || result.Draft.Kind != "fleetloom.observed-units" {
		t.Fatalf("draft = %#v", result.Draft)
	}
	h := result.Hosts[0]
	if h.SuggestedN != 0 {
		t.Fatalf("system scope must not suggest: %#v", h)
	}
	if len(h.Candidates) != 1 || h.Candidates[0].Unit != "ssh.service" {
		t.Fatalf("system candidates = %#v", h.Candidates)
	}
	if h.Candidates[0].Description != "OpenSSH server daemon" {
		t.Fatalf("description = %q", h.Candidates[0].Description)
	}
	if h.Candidates[0].Documentation != "man:sshd(8)" {
		t.Fatalf("documentation = %q", h.Candidates[0].Documentation)
	}
}

func TestResolveUnitsScope(t *testing.T) {
	t.Parallel()
	got, err := discover.ResolveUnitsScope("", false)
	if err != nil || got != discover.ScopeOperator {
		t.Fatalf("default: %q %v", got, err)
	}
	got, err = discover.ResolveUnitsScope("", true)
	if err != nil || got != discover.ScopeAll {
		t.Fatalf("include-all: %q %v", got, err)
	}
	_, err = discover.ResolveUnitsScope("system", true)
	if err == nil {
		t.Fatal("expected conflict")
	}
	_, err = discover.ResolveUnitsScope("weird", false)
	if err == nil {
		t.Fatal("expected invalid")
	}
}

func TestNormalizePatterns(t *testing.T) {
	t.Parallel()
	got := discover.NormalizePatterns([]string{"relay-os", " directus,relay-os ", "", "Other"})
	if len(got) != 3 || got[0] != "relay-os" || got[1] != "directus" || got[2] != "other" {
		t.Fatalf("got %#v", got)
	}
}

var _ collect.Runner = (*unitsRunner)(nil)
