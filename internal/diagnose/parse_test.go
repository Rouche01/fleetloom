package diagnose_test

import (
	"strings"
	"testing"
	"time"

	"github.com/Rouche01/fleetloom/internal/diagnose"
)

func TestParseJournalShortISO(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		diagnose.MarkerJournal,
		`2026-12-05T02:03:00+0000 home-box kernel: Out of memory: Killed process 1234 (postgres)`,
		`2026-12-05T02:04:00+00:00 home-box systemd[1]: postgres.service: Failed with result 'exit-code'.`,
		diagnose.MarkerSSHD,
		diagnose.MarkerKernel,
		diagnose.MarkerEnd,
	}, "\n")

	got := diagnose.Parse(raw)
	if !got.EndSeen {
		t.Fatal("expected EndSeen")
	}
	if len(got.Lines) != 2 {
		t.Fatalf("lines=%d %#v", len(got.Lines), got.Lines)
	}
	if got.Lines[0].Source != diagnose.SourceJournal {
		t.Fatalf("source=%s", got.Lines[0].Source)
	}
	if !strings.Contains(got.Lines[0].Text, "Out of memory") {
		t.Fatalf("text=%q", got.Lines[0].Text)
	}
	if got.Lines[0].Time.UTC().Format(time.RFC3339) != "2026-12-05T02:03:00Z" {
		t.Fatalf("time=%v", got.Lines[0].Time)
	}
	if got.Lines[1].Unit != "postgres.service" {
		t.Fatalf("unit=%q", got.Lines[1].Unit)
	}
}

func TestParseDmesgFallback(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		diagnose.MarkerJournal,
		diagnose.MarkerSSHD,
		diagnose.MarkerKernel,
		`[Fri Dec  5 14:22:01 2026] Out of memory: Killed process 9 (nginx)`,
		`[Fri Dec 5 14:23:00 2026] EXT4-fs error (device sda1)`,
		diagnose.MarkerEnd,
	}, "\n")

	got := diagnose.Parse(raw)
	if len(got.Lines) != 2 {
		t.Fatalf("lines=%d %#v", len(got.Lines), got.Lines)
	}
	for _, ll := range got.Lines {
		if ll.Source != diagnose.SourceKernel {
			t.Fatalf("source=%s", ll.Source)
		}
		if !ll.TimeApprox {
			t.Fatal("dmesg times must be marked approximate")
		}
	}
	if got.Lines[0].Time.IsZero() {
		t.Fatal("expected parsed dmesg time")
	}
}

func TestParseDockerTimestampsAndRestartCount(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		diagnose.MarkerJournal,
		diagnose.MarkerSSHD,
		diagnose.MarkerKernel,
		diagnose.MarkerDocker + " postgres",
		`restartCount=12`,
		`2026-12-05T03:00:00.123456789Z database system is ready to accept connections`,
		`2026-12-05T03:01:00Z FATAL: connection refused`,
		diagnose.MarkerEnd,
	}, "\n")

	got := diagnose.Parse(raw)
	if got.RestartCounts["postgres"] != 12 {
		t.Fatalf("restartCounts=%v", got.RestartCounts)
	}
	if len(got.Lines) != 2 {
		t.Fatalf("lines=%d", len(got.Lines))
	}
	if got.Lines[0].Container != "postgres" || got.Lines[0].Source != diagnose.SourceDocker {
		t.Fatalf("%#v", got.Lines[0])
	}
	if !strings.Contains(got.Lines[0].Text, "ready to accept") {
		t.Fatalf("text=%q", got.Lines[0].Text)
	}
	if got.Lines[0].Time.IsZero() {
		t.Fatal("expected docker timestamp")
	}
}

func TestParseSSHDAuthBuckets(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		diagnose.MarkerJournal,
		diagnose.MarkerSSHD,
		`     12 2026-12-05T14`,
		`      3 2026-12-05T15`,
		diagnose.MarkerKernel,
		diagnose.MarkerEnd,
	}, "\n")

	got := diagnose.Parse(raw)
	if len(got.AuthBuckets) != 2 {
		t.Fatalf("buckets=%v", got.AuthBuckets)
	}
	if got.AuthBuckets[0].Hour != "2026-12-05T14" || got.AuthBuckets[0].Count != 12 {
		t.Fatalf("%#v", got.AuthBuckets[0])
	}
	if got.AuthBuckets[1].Count != 3 {
		t.Fatalf("%#v", got.AuthBuckets[1])
	}
	// Auth lines must not become LogLines (samples path).
	for _, ll := range got.Lines {
		if ll.Source == diagnose.SourceSSHD {
			t.Fatalf("sshd must not produce log lines: %#v", ll)
		}
	}
}

func TestParseMissingEndMarker(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		diagnose.MarkerJournal,
		`2026-12-05T02:03:00+0000 host No space left on device`,
		diagnose.MarkerSSHD,
		diagnose.MarkerKernel,
	}, "\n")

	got := diagnose.Parse(raw)
	if got.EndSeen {
		t.Fatal("EndSeen should be false")
	}
	if !hasIssueCode(got, "diagnose.truncated.end") {
		t.Fatalf("issues=%v", got.Issues)
	}
	if len(got.Lines) != 1 {
		t.Fatalf("still parse available lines; got %d", len(got.Lines))
	}
}

func TestParseJournalTruncation(t *testing.T) {
	t.Parallel()

	// head -c cuts mid-stream; a section at/over the cap must be flagged.
	body := strings.Repeat("x", diagnose.CapJournalBytes)
	raw := strings.Join([]string{
		diagnose.MarkerJournal,
		body,
		diagnose.MarkerSSHD,
		diagnose.MarkerKernel,
		diagnose.MarkerEnd,
	}, "\n")

	got := diagnose.Parse(raw)
	if !got.EndSeen {
		t.Fatalf("expected to reach end marker; issues=%v", got.Issues)
	}
	if !hasIssueCode(got, "diagnose.truncated.journal") {
		t.Fatalf("issues=%v", got.Issues)
	}
}

func TestParseJournalPermission(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		diagnose.MarkerJournal,
		`Hint: You are currently not seeing messages from other users. Users in groups 'adm', 'systemd-journal' can see all messages.`,
		`2026-12-05T02:03:00+0000 host myapp.service: permission denied reading config`,
		diagnose.MarkerSSHD,
		diagnose.MarkerKernel,
		diagnose.MarkerEnd,
	}, "\n")

	got := diagnose.Parse(raw)
	if !hasIssueCode(got, "diagnose.journal.permission") {
		t.Fatalf("issues=%v", got.Issues)
	}
	if len(got.Lines) != 1 {
		t.Fatalf("expected real journal line still parsed; lines=%d", len(got.Lines))
	}
}

func TestParseDmesgPermission(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		diagnose.MarkerJournal,
		diagnose.MarkerSSHD,
		diagnose.MarkerKernel,
		`dmesg: read kernel buffer failed: Operation not permitted`,
		diagnose.MarkerEnd,
	}, "\n")

	got := diagnose.Parse(raw)
	if !hasIssueCode(got, "diagnose.kernel.permission") {
		t.Fatalf("issues=%v", got.Issues)
	}
	if len(got.Lines) != 0 {
		t.Fatalf("lines=%v", got.Lines)
	}
}

func TestParseDockerUnavailable(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		diagnose.MarkerJournal,
		diagnose.MarkerSSHD,
		diagnose.MarkerKernel,
		diagnose.MarkerDocker + " api",
		`Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?`,
		diagnose.MarkerEnd,
	}, "\n")

	got := diagnose.Parse(raw)
	if !hasIssueCode(got, "diagnose.docker.unavailable") {
		t.Fatalf("issues=%v", got.Issues)
	}
	if len(got.RestartCounts) != 0 {
		t.Fatalf("restartCounts=%v", got.RestartCounts)
	}
}

func TestParseSkipsUnsafeDockerMarker(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		diagnose.MarkerJournal,
		diagnose.MarkerSSHD,
		diagnose.MarkerKernel,
		diagnose.MarkerDocker + " evil;rm",
		`restartCount=99`,
		`should not parse`,
		diagnose.MarkerEnd,
	}, "\n")

	got := diagnose.Parse(raw)
	if len(got.RestartCounts) != 0 || len(got.Lines) != 0 {
		t.Fatalf("unsafe docker section must be ignored: %#v", got)
	}
}

func TestParseToMatchInput(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		diagnose.MarkerJournal,
		`2026-12-05T02:03:00+0000 host Out of memory: Killed process 1 (x)`,
		diagnose.MarkerSSHD,
		`      4 2026-12-05T02`,
		diagnose.MarkerKernel,
		diagnose.MarkerDocker + " api",
		`restartCount=8`,
		`2026-12-05T02:10:00Z server is ready`,
		diagnose.MarkerEnd,
	}, "\n")

	parsed := diagnose.Parse(raw)
	res := diagnose.Match(parsed.MatchInput())
	if _, ok := findingByID(res.Findings, "oom-kill"); !ok {
		t.Fatalf("findings=%v", res.Findings)
	}
	if _, ok := findingByID(res.Findings, "auth-failure"); !ok {
		t.Fatalf("findings=%v", res.Findings)
	}
	if _, ok := findingByID(res.Findings, "restart-loop"); !ok {
		t.Fatalf("expected restart-loop from RestartCount=8; findings=%v", res.Findings)
	}
}

func TestParseUnitSection(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		diagnose.MarkerJournal,
		diagnose.MarkerSSHD,
		diagnose.MarkerKernel,
		diagnose.MarkerUnit + " relay-os-scheduler.service",
		`2026-12-13T10:00:00+0000 host [telegram-adapter] poll error: ECONNRESET`,
		`2026-12-13T10:01:00+0000 host [ops] tick`,
		diagnose.MarkerEnd,
	}, "\n")

	got := diagnose.Parse(raw)
	if len(got.Lines) != 2 {
		t.Fatalf("lines=%d %#v", len(got.Lines), got.Lines)
	}
	for _, line := range got.Lines {
		if line.Unit != "relay-os-scheduler.service" {
			t.Fatalf("unit=%q line=%#v", line.Unit, line)
		}
		if line.Source != diagnose.SourceJournal {
			t.Fatalf("source=%s", line.Source)
		}
	}
}

func hasIssueCode(got diagnose.ParseResult, code string) bool {
	for _, iss := range got.Issues {
		if iss.Code == code {
			return true
		}
	}
	return false
}
