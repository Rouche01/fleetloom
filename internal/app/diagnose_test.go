package app_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Rouche01/fleetloom/internal/app"
	"github.com/Rouche01/fleetloom/internal/collect"
	"github.com/Rouche01/fleetloom/internal/diagnose"
	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/telemetry"
)

type diagFakeRunner struct {
	out map[string]string
}

func (f *diagFakeRunner) Run(_ context.Context, target inventory.SSHTarget, _ string) (string, error) {
	raw, ok := f.out[target.Host]
	if !ok {
		return "", context.Canceled
	}
	return raw, nil
}

func TestDiagnoseEndToEndWithFixtures(t *testing.T) {
	t.Parallel()

	statusOut := strings.Join([]string{
		"__FLEETLOOM_HOSTNAME__",
		"vps-1",
		"__FLEETLOOM_UPTIME__",
		" 14:22:01 up 1 day,  0:10,  1 user,  load average: 0.40, 0.38, 0.35",
		"__FLEETLOOM_UPTIME_SEC__",
		"90000.0 100000.0",
		"__FLEETLOOM_NPROC__",
		"4",
		"__FLEETLOOM_FREE__",
		"               total        used        free      shared  buff/cache   available",
		"Mem:     8589934592  4000000000  1000000000           0  3589934592  4000000000",
		"Swap:              0           0           0",
		"__FLEETLOOM_MEMORY_PSI__",
		"__FLEETLOOM_DF__",
		"Filesystem     1024-blocks      Used Available Capacity Mounted on",
		"/dev/sda1       104857600  52428800  52428800      50% /",
		"__FLEETLOOM_REBOOT__",
		"no",
		"__FLEETLOOM_REBOOT_PKGS__",
		"__FLEETLOOM_KERNEL__",
		"6.1.0",
		"__FLEETLOOM_KERNEL_LATEST__",
		"6.1.0",
		"__FLEETLOOM_NEEDRESTART__",
		"__FLEETLOOM_FAILED_UNITS__",
		"__FLEETLOOM_PORTS__",
		"__FLEETLOOM_GPU__",
		"__FLEETLOOM_DOCKER_PS__",
		"abc\tpostgres\tpostgres:16\trestarting\tRestarting (1) 5 seconds ago\t\t",
		"__FLEETLOOM_DOCKER_PS_FMT__",
		"rich",
		"__FLEETLOOM_DOCKER_STATS__",
		"__FLEETLOOM_DOCKER_NETWORKS__",
		"__FLEETLOOM_COMPOSE_DIRS__",
		"__FLEETLOOM_CONTAINER_NETWORKS__",
		"__FLEETLOOM_TAILSCALE_SERVE__",
		"no",
		"__FLEETLOOM_END__",
	}, "\n")

	diagOut := strings.Join([]string{
		diagnose.MarkerJournal,
		`2026-12-05T02:03:00+0000 vps-1 kernel: Out of memory: Killed process 1234 (postgres)`,
		`2026-12-05T02:10:00+0000 vps-1 app: No space left on device`,
		diagnose.MarkerSSHD,
		`      2 2026-12-05T02`,
		diagnose.MarkerKernel,
		diagnose.MarkerDocker + " postgres",
		`restartCount=9`,
		`2026-12-05T02:11:00Z database system is ready to accept connections`,
		diagnose.MarkerEnd,
	}, "\n")

	mem := 1024.0
	inv := &inventory.Inventory{
		Version: 1,
		Servers: []inventory.ServerConfig{{
			ID:   "vps-1",
			Name: "Public VPS",
			SSH:  inventory.SSHTarget{Host: "vps-1", User: "demo"},
			Constraints: inventory.ResourceConstraints{
				MinMemoryFreeMb: &mem,
			},
		}},
	}

	a := &app.App{
		Inventory:          inv,
		TelemetryProviders: []telemetry.Provider{},
		Collector: &collect.Collector{
			Runner: &diagFakeRunner{out: map[string]string{"vps-1": statusOut}},
			Cache:  collect.NewCache(0),
			Now:    func() time.Time { return time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC) },
		},
		DiagnosePuller: &diagnose.Puller{
			Runner: &diagFakeRunner{out: map[string]string{"vps-1": diagOut}},
		},
	}

	report, err := a.Diagnose(context.Background(), "vps-1", 6*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if report.Summary == "" {
		t.Fatal("empty summary")
	}
	if report.Context.MemoryAvailMB == 0 {
		t.Fatalf("context=%#v", report.Context)
	}
	found := map[string]bool{}
	for _, f := range report.Findings {
		found[f.ID] = true
	}
	for _, id := range []string{"oom-kill", "disk-full", "auth-failure", "restart-loop"} {
		if !found[id] {
			t.Fatalf("missing %s in %#v; summary=%q", id, report.Findings, report.Summary)
		}
	}
	if len(report.Context.ContainersDiagnosed) != 1 || report.Context.ContainersDiagnosed[0] != "postgres" {
		t.Fatalf("containers=%v", report.Context.ContainersDiagnosed)
	}
}

func TestDiagnoseUnknownServer(t *testing.T) {
	t.Parallel()

	a := &app.App{Inventory: &inventory.Inventory{Version: 1}}
	_, err := a.Diagnose(context.Background(), "missing", 0)
	if err == nil || !strings.Contains(err.Error(), "unknown server") {
		t.Fatalf("err=%v", err)
	}
}
