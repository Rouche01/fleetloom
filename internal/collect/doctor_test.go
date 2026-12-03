package collect_test

import (
	"context"
	"testing"

	"github.com/Rouche01/fleetloom/internal/collect"
	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
)

func TestProbeDoctorOK(t *testing.T) {
	t.Parallel()

	runner := &fakeRunner{
		out: map[string]string{
			"sovg-1": `__FLEETLOOM_DOCTOR_TOOLS__
free=ok
df=ok
nproc=ok
docker=ok
__FLEETLOOM_DOCTOR_DOCKER__
ok
__FLEETLOOM_DOCTOR_DOCKER_PS_FMT__
rich
__FLEETLOOM_DOCTOR_DOCKER_STATS__
ok
__FLEETLOOM_END__
`,
		},
	}
	c := &collect.Collector{Runner: runner, Cache: collect.NewCache(0)}
	server := inventory.ResolvedServer{
		ID:   "sovg-1",
		Name: "Sovg-1",
		SSH:  inventory.SSHTarget{Host: "sovg-1"},
	}
	probe := c.ProbeDoctor(context.Background(), server)
	if probe.RawError != "" {
		t.Fatalf("unexpected error: %s", probe.RawError)
	}
	if !probe.DockerOK || !probe.ToolsOK["free"] || !probe.DockerStatsOK || probe.DockerPSFormat != "rich" {
		t.Fatalf("probe = %#v", probe)
	}
	checks := collect.HostDoctorChecks(server, probe)
	for _, ch := range checks {
		if ch.Status == model.DoctorFail || ch.Status == model.DoctorWarn {
			t.Fatalf("unexpected non-pass: %#v", ch)
		}
	}
}

func TestHostDoctorChecksSSHFailure(t *testing.T) {
	t.Parallel()

	checks := collect.HostDoctorChecks(
		inventory.ResolvedServer{ID: "down", Name: "Down"},
		collect.DoctorProbe{RawError: "connection refused", LatencyMS: 12},
	)
	if len(checks) != 1 || checks[0].Status != model.DoctorFail {
		t.Fatalf("checks = %#v", checks)
	}
	if checks[0].ID != "ssh.unreachable" || checks[0].Hint == "" {
		t.Fatalf("expected ssh.unreachable with hint, got %#v", checks[0])
	}
}

func TestHostDoctorChecksDockerFormatFallback(t *testing.T) {
	t.Parallel()

	server := inventory.ResolvedServer{ID: "lab", Name: "Lab"}
	checks := collect.HostDoctorChecks(server, collect.DoctorProbe{
		ToolsOK:        map[string]bool{"free": true, "df": true, "nproc": true, "docker": true},
		DockerPresent:  true,
		DockerOK:       true,
		DockerPSFormat: "simple",
		DockerStatsOK:  true,
	})
	found := false
	for _, ch := range checks {
		if ch.ID == "docker.ps.format" && ch.Status == model.DoctorWarn && ch.Hint != "" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected docker.ps.format warn, got %#v", checks)
	}
}

func TestHostDoctorChecksDockerPSFormatsFail(t *testing.T) {
	t.Parallel()

	server := inventory.ResolvedServer{ID: "lab", Name: "Lab"}
	checks := collect.HostDoctorChecks(server, collect.DoctorProbe{
		ToolsOK:        map[string]bool{"free": true, "df": true, "nproc": true, "docker": true},
		DockerPresent:  true,
		DockerOK:       true,
		DockerPSFormat: "none",
		DockerStatsOK:  true,
	})
	found := false
	for _, ch := range checks {
		if ch.ID == "docker.ps" && ch.Status == model.DoctorWarn && ch.Hint != "" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected docker.ps warn when formats fail, got %#v", checks)
	}
}

func TestHostDoctorChecksDockerStatsFail(t *testing.T) {
	t.Parallel()

	server := inventory.ResolvedServer{ID: "lab", Name: "Lab"}
	checks := collect.HostDoctorChecks(server, collect.DoctorProbe{
		ToolsOK:        map[string]bool{"free": true, "df": true, "nproc": true, "docker": true},
		DockerPresent:  true,
		DockerOK:       true,
		DockerPSFormat: "rich",
		DockerStatsOK:  false,
	})
	found := false
	for _, ch := range checks {
		if ch.ID == "docker.stats" && ch.Status == model.DoctorWarn && ch.Hint != "" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected docker.stats warn, got %#v", checks)
	}
}
