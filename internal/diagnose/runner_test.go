package diagnose_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Rouche01/fleetloom/internal/diagnose"
	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
)

type fakeRunner struct {
	out string
	err error
	cmd string
}

func (f *fakeRunner) Run(_ context.Context, _ inventory.SSHTarget, command string) (string, error) {
	f.cmd = command
	return f.out, f.err
}

func TestUnhealthyContainerNames(t *testing.T) {
	t.Parallel()

	facts := model.HostFacts{
		Containers: []model.ContainerFacts{
			{Name: "ok", State: "running", Status: "Up 2 hours"},
			{Name: "postgres", State: "restarting", Status: "Restarting"},
			{Name: "/api", State: "exited", Status: "Exited (1)"},
			{Name: "web", State: "running", Status: "Up 1 hour (unhealthy)"},
			{Name: "postgres", State: "restarting", Status: "Restarting"}, // dedupe
		},
	}
	got := diagnose.UnhealthyContainerNames(facts)
	want := []string{"postgres", "api", "web"}
	if len(got) != len(want) {
		t.Fatalf("got=%v want=%v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got=%v want=%v", got, want)
		}
	}
}

func TestPullParsesFixture(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		diagnose.MarkerJournal,
		`2026-12-05T02:03:00+0000 host Out of memory: Killed process 1 (x)`,
		diagnose.MarkerSSHD,
		`      2 2026-12-05T02`,
		diagnose.MarkerKernel,
		diagnose.MarkerDocker + " postgres",
		`restartCount=9`,
		`2026-12-05T02:10:00Z server is ready`,
		diagnose.MarkerEnd,
	}, "\n")

	runner := &fakeRunner{out: raw}
	p := &diagnose.Puller{Runner: runner}
	res, err := p.Pull(context.Background(), inventory.SSHTarget{Host: "demo"}, 6*time.Hour, []string{"postgres"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(runner.cmd, diagnose.MarkerJournal) || !strings.Contains(runner.cmd, "exit 0") {
		t.Fatalf("expected diagnose script, got %q", runner.cmd[:min(80, len(runner.cmd))])
	}
	if !res.Parse.EndSeen {
		t.Fatal("expected EndSeen")
	}
	match := diagnose.Match(res.Parse.MatchInput())
	if _, ok := findingByID(match.Findings, "oom-kill"); !ok {
		t.Fatalf("findings=%v", match.Findings)
	}
	if _, ok := findingByID(match.Findings, "restart-loop"); !ok {
		t.Fatalf("findings=%v", match.Findings)
	}
}

func TestPullSSHHardFailure(t *testing.T) {
	t.Parallel()

	p := &diagnose.Puller{Runner: &fakeRunner{err: errors.New("connection refused")}}
	_, err := p.Pull(context.Background(), inventory.SSHTarget{Host: "down"}, time.Hour, nil, nil)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestPullOutputTruncatedStillParses(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		diagnose.MarkerJournal,
		`2026-12-05T02:03:00+0000 host No space left on device`,
		diagnose.MarkerSSHD,
		diagnose.MarkerKernel,
		// no end marker — typical when the stream is cut
	}, "\n")

	p := &diagnose.Puller{Runner: &fakeRunner{out: raw, err: diagnose.ErrOutputTruncated}}
	res, err := p.Pull(context.Background(), inventory.SSHTarget{Host: "demo"}, time.Hour, nil, nil)
	if err != nil {
		t.Fatalf("truncation must not hard-fail Pull: %v", err)
	}
	if !hasIssueCode(res.Parse, "diagnose.truncated.output") {
		t.Fatalf("issues=%v", res.Parse.Issues)
	}
	if !hasIssueCode(res.Parse, "diagnose.truncated.end") {
		t.Fatalf("expected missing end issue; issues=%v", res.Parse.Issues)
	}
	if len(res.Parse.Lines) != 1 {
		t.Fatalf("lines=%d", len(res.Parse.Lines))
	}
}

func TestPullReportsSkippedContainers(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		diagnose.MarkerJournal,
		diagnose.MarkerSSHD,
		diagnose.MarkerKernel,
		diagnose.MarkerEnd,
	}, "\n")

	p := &diagnose.Puller{Runner: &fakeRunner{out: raw}}
	res, err := p.Pull(context.Background(), inventory.SSHTarget{Host: "demo"}, time.Hour, []string{"ok", "bad;rm"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !hasIssueCode(res.Parse, "diagnose.container.skipped") {
		t.Fatalf("issues=%v", res.Parse.Issues)
	}
	if len(res.Script.Selected) != 1 || res.Script.Selected[0] != "ok" {
		t.Fatalf("script selected=%v", res.Script.Selected)
	}
}
