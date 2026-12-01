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
	if !probe.DockerOK || !probe.ToolsOK["free"] {
		t.Fatalf("probe = %#v", probe)
	}
	checks := collect.HostDoctorChecks(server, probe)
	for _, ch := range checks {
		if ch.Status == model.DoctorFail {
			t.Fatalf("unexpected fail: %#v", ch)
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
}
