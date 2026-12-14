package collect

import (
	"strings"
	"testing"

	"github.com/Rouche01/fleetloom/internal/inventory"
)

func TestRemoteScriptDockerPSLadder(t *testing.T) {
	t.Parallel()

	script := BuildRemoteScript(nil)
	if !strings.Contains(script, markerDockerPSFmt) {
		t.Fatal("remoteScript missing DOCKER_PS_FMT marker")
	}
	if !strings.Contains(script, markerUnitStatuses) {
		t.Fatal("remoteScript missing UNIT_STATUSES marker")
	}
	for _, needle := range []string{
		markerMemoryPSI,
		markerCPUPSI,
		`cat /proc/pressure/cpu 2>/dev/null`,
		`_fl_ps_fmt=rich`,
		`_fl_ps_fmt=simple`,
		`_fl_ps_fmt=minimal`,
		`{{index .Labels "com.docker.compose.project"}}`,
		`{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.State}}\t{{.Status}}\t{{.Ports}}`,
		`{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.State}}\t{{.Status}}`,
	} {
		if !strings.Contains(script, needle) {
			t.Fatalf("remoteScript missing ladder piece %q", needle)
		}
	}
}

func TestBuildRemoteScriptExpectedUnits(t *testing.T) {
	t.Parallel()

	script := BuildRemoteScript([]inventory.ExpectedUnit{
		{Unit: "relay-os-scheduler.service"},
		{Unit: "caddy"}, // invalid — skipped
		{Unit: "backup.timer"},
	})
	if !strings.Contains(script, "systemctl show --no-pager") {
		t.Fatal("expected systemctl show for declared units")
	}
	if !strings.Contains(script, "relay-os-scheduler.service") || !strings.Contains(script, "backup.timer") {
		t.Fatalf("script missing unit names:\n%s", script)
	}
	if strings.Contains(script, "'caddy'") {
		t.Fatal("invalid unit name should not be embedded")
	}
	if !strings.Contains(script, unitShowProperties) {
		t.Fatal("expected allowlisted systemctl show properties")
	}
}

func TestBuildRemoteScriptJournalLiveness(t *testing.T) {
	t.Parallel()

	script := BuildRemoteScript([]inventory.ExpectedUnit{
		{
			Unit: "relay-os-scheduler.service",
			Liveness: &inventory.UnitLiveness{
				MustMatchWithin: "15m",
				Prefixes:        []string{"[ops]"},
			},
		},
		{
			Unit: "relay-os-admin.service",
			Liveness: &inventory.UnitLiveness{
				Listen: &inventory.UnitListenProbe{Port: 8787},
			},
		},
	})
	if !strings.Contains(script, markerUnitJournals) {
		t.Fatal("missing unit journals marker")
	}
	if !strings.Contains(script, "journalctl --no-pager -q -o short-iso -u 'relay-os-scheduler.service'") {
		t.Fatalf("expected journalctl for scheduler:\n%s", script)
	}
	if strings.Contains(script, "journalctl --no-pager -q -o short-iso -u 'relay-os-admin.service'") {
		t.Fatal("listen-only unit should not pull journal")
	}
}

func TestDoctorScriptDockerFormatProbes(t *testing.T) {
	t.Parallel()

	for _, needle := range []string{
		markerDoctorDockerPSFmt,
		markerDoctorDockerStats,
		`_fl_doc_ps_fmt=rich`,
		`_fl_doc_ps_fmt=simple`,
		`_fl_doc_ps_fmt=minimal`,
		`docker stats --no-stream --format`,
	} {
		if !strings.Contains(doctorScript, needle) {
			t.Fatalf("doctorScript missing %q", needle)
		}
	}
}
