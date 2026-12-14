package diagnose_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Rouche01/fleetloom/internal/diagnose"
)

func TestNormalizeSince(t *testing.T) {
	t.Parallel()
	if got := diagnose.NormalizeSince(0); got != diagnose.DefaultSince {
		t.Fatalf("zero → %v, want default", got)
	}
	if got := diagnose.NormalizeSince(-time.Hour); got != diagnose.DefaultSince {
		t.Fatalf("negative → %v", got)
	}
	if got := diagnose.NormalizeSince(100 * time.Hour); got != diagnose.MaxSince {
		t.Fatalf("over max → %v, want %v", got, diagnose.MaxSince)
	}
	if got := diagnose.NormalizeSince(3 * time.Hour); got != 3*time.Hour {
		t.Fatalf("3h → %v", got)
	}
}

func TestFormatSinceArgsRelative(t *testing.T) {
	t.Parallel()
	cases := []struct {
		d           time.Duration
		wantJournal string
		wantDocker  string
	}{
		{6 * time.Hour, "-6h", "6h"},
		{90 * time.Minute, "-90m", "90m"},
		{45 * time.Second, "-45s", "45s"},
		{0, "-6h", "6h"},                 // default
		{100 * time.Hour, "-72h", "72h"}, // capped
	}
	for _, tc := range cases {
		j, d := diagnose.FormatSinceArgs(tc.d)
		if j != tc.wantJournal || d != tc.wantDocker {
			t.Fatalf("%v → journal=%q docker=%q, want %q %q", tc.d, j, d, tc.wantJournal, tc.wantDocker)
		}
	}
}

func TestValidContainerName(t *testing.T) {
	t.Parallel()
	ok := []string{"postgres", "api_1", "my-app.web", "A", "caddy2"}
	bad := []string{"", "has space", "evil;rm", "x$(reboot)", "../../etc", "name'quote", "-leading", ".dot"}
	for _, n := range ok {
		if !diagnose.ValidContainerName(n) {
			t.Errorf("expected valid: %q", n)
		}
	}
	for _, n := range bad {
		if diagnose.ValidContainerName(n) {
			t.Errorf("expected invalid: %q", n)
		}
	}
}

func TestBuildScriptMarkersAndExit(t *testing.T) {
	t.Parallel()

	res := diagnose.BuildScript(6*time.Hour, []string{"postgres", "caddy"}, nil)
	script := res.Script

	for _, marker := range []string{
		diagnose.MarkerJournal,
		diagnose.MarkerSSHD,
		diagnose.MarkerKernel,
		diagnose.MarkerEnd,
	} {
		if !strings.Contains(script, marker) {
			t.Fatalf("missing marker %s", marker)
		}
	}
	if !strings.Contains(script, diagnose.MarkerDocker+" postgres") {
		t.Fatal("missing docker section for postgres")
	}
	if !strings.Contains(script, diagnose.MarkerDocker+" caddy") {
		t.Fatal("missing docker section for caddy")
	}
	if !strings.HasSuffix(strings.TrimSpace(script), "exit 0") {
		t.Fatalf("script must end with exit 0:\n%s", script)
	}
	if !strings.HasPrefix(script, "set +e\n") {
		t.Fatal("expected set +e")
	}
	if !strings.Contains(script, "restartCount=") {
		t.Fatal("expected docker inspect restartCount")
	}
	if !strings.Contains(script, "head -c") {
		t.Fatal("expected per-section head -c caps")
	}
}

func TestBuildScriptUsesRelativeSince(t *testing.T) {
	t.Parallel()

	res := diagnose.BuildScript(12*time.Hour, nil, nil)
	if strings.Contains(res.Script, "2026-") || strings.Contains(res.Script, "T00:") {
		t.Fatalf("absolute timestamps must not appear:\n%s", res.Script)
	}
	if !strings.Contains(res.Script, `"-12h"`) {
		t.Fatalf("expected journalctl relative -12h:\n%s", res.Script)
	}
	if !strings.Contains(res.Script, "Failed password|Invalid user") {
		t.Fatal("expected sshd grep pattern")
	}
}

func TestBuildScriptRejectsUnsafeNames(t *testing.T) {
	t.Parallel()

	res := diagnose.BuildScript(0, []string{
		"postgres",
		"evil; rm -rf /",
		"ok_app",
		"bad$(reboot)",
		"name'quote",
	}, nil)
	if len(res.Selected) != 2 || res.Selected[0] != "postgres" || res.Selected[1] != "ok_app" {
		t.Fatalf("selected=%v", res.Selected)
	}
	if len(res.Skipped) != 3 {
		t.Fatalf("skipped=%v", res.Skipped)
	}
	if strings.Contains(res.Script, "rm -rf") || strings.Contains(res.Script, "$(reboot)") || strings.Contains(res.Script, "name'quote") {
		t.Fatalf("unsafe text leaked into script:\n%s", res.Script)
	}
	if strings.Contains(res.Script, diagnose.MarkerDocker+" evil") {
		t.Fatal("unsafe name must not get a docker section")
	}
}

func TestBuildScriptCapsContainers(t *testing.T) {
	t.Parallel()

	names := make([]string, diagnose.MaxContainers+3)
	for i := range names {
		names[i] = fmt.Sprintf("c%d", i)
	}
	res := diagnose.BuildScript(time.Hour, names, nil)
	if len(res.Selected) != diagnose.MaxContainers {
		t.Fatalf("selected=%d, want %d", len(res.Selected), diagnose.MaxContainers)
	}
	if !res.Truncated {
		t.Fatal("expected Truncated")
	}
	if len(res.Skipped) != 3 {
		t.Fatalf("skipped=%v", res.Skipped)
	}
	for i := 0; i < diagnose.MaxContainers; i++ {
		want := diagnose.MarkerDocker + " " + names[i]
		if !strings.Contains(res.Script, want) {
			t.Fatalf("missing %s", want)
		}
	}
	overflow := diagnose.MarkerDocker + " " + names[diagnose.MaxContainers]
	if strings.Contains(res.Script, overflow) {
		t.Fatal("overflow container must not appear")
	}
}

func TestBuildScriptDedupesContainers(t *testing.T) {
	t.Parallel()

	res := diagnose.BuildScript(time.Hour, []string{"api", "api", "api"}, nil)
	if len(res.Selected) != 1 || res.Selected[0] != "api" {
		t.Fatalf("selected=%v", res.Selected)
	}
	if strings.Count(res.Script, diagnose.MarkerDocker+" api") != 1 {
		t.Fatalf("expected one docker section:\n%s", res.Script)
	}
}

func TestBuildScriptQuotesContainerNames(t *testing.T) {
	t.Parallel()

	res := diagnose.BuildScript(time.Hour, []string{"my-app.web"}, nil)
	if !strings.Contains(res.Script, "docker inspect -f 'restartCount={{.RestartCount}}' 'my-app.web'") {
		t.Fatalf("expected single-quoted name:\n%s", res.Script)
	}
	if !strings.Contains(res.Script, "docker logs --since 1h --tail 200 --timestamps 'my-app.web'") {
		t.Fatalf("expected quoted docker logs:\n%s", res.Script)
	}
}

func TestBuildScriptSectionCaps(t *testing.T) {
	t.Parallel()

	res := diagnose.BuildScript(time.Hour, []string{"x"}, nil)
	if !strings.Contains(res.Script, fmt.Sprintf("head -c %d", diagnose.CapJournalBytes)) {
		t.Fatal("missing journal cap")
	}
	if !strings.Contains(res.Script, fmt.Sprintf("head -c %d", diagnose.CapKernelBytes)) {
		t.Fatal("missing kernel cap")
	}
	if !strings.Contains(res.Script, fmt.Sprintf("head -c %d", diagnose.CapDockerBytes)) {
		t.Fatal("missing docker cap")
	}
}

func TestBuildScriptUnitSections(t *testing.T) {
	t.Parallel()

	res := diagnose.BuildScript(time.Hour, nil, []string{
		"relay-os-scheduler.service",
		"evil;rm",
		"relay-os-admin.service",
		"relay-os-scheduler.service",
	})
	if len(res.SelectedUnits) != 2 {
		t.Fatalf("selectedUnits=%v", res.SelectedUnits)
	}
	if len(res.SkippedUnits) != 1 || res.SkippedUnits[0] != "evil;rm" {
		t.Fatalf("skippedUnits=%v", res.SkippedUnits)
	}
	want := diagnose.MarkerUnit + " relay-os-scheduler.service"
	if !strings.Contains(res.Script, want) {
		t.Fatalf("missing unit marker:\n%s", res.Script)
	}
	if !strings.Contains(res.Script, "journalctl --no-pager -q -o short-iso -u 'relay-os-scheduler.service'") {
		t.Fatalf("expected unit journalctl:\n%s", res.Script)
	}
	if strings.Contains(res.Script, "evil") {
		t.Fatal("unsafe unit leaked")
	}
	if !strings.Contains(res.Script, fmt.Sprintf("head -c %d", diagnose.CapUnitBytes)) {
		t.Fatal("missing unit cap")
	}
}
