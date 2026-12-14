package diagnose_test

import (
	"strings"
	"testing"
	"time"

	"github.com/Rouche01/fleetloom/internal/diagnose"
)

func ts(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func findingByID(findings []diagnose.Finding, id string) (diagnose.Finding, bool) {
	for _, f := range findings {
		if f.ID == id {
			return f, true
		}
	}
	return diagnose.Finding{}, false
}

func TestMatchSignaturesTable(t *testing.T) {
	t.Parallel()

	cases := []struct {
		id      string
		line    diagnose.LogLine
		wantHit bool
	}{
		{"oom-kill", diagnose.LogLine{Source: diagnose.SourceKernel, Text: `Out of memory: Killed process 1234 (postgres) total-vm:2048000kB`}, true},
		{"oom-kill", diagnose.LogLine{Source: diagnose.SourceKernel, Text: `oom-kill: constraint=CONSTRAINT_NONE`}, true},
		{"oom-kill", diagnose.LogLine{Source: diagnose.SourceKernel, Text: `memory pressure high but no kill`}, false},
		{"disk-full", diagnose.LogLine{Source: diagnose.SourceJournal, Text: `write failed: No space left on device`}, true},
		{"disk-full", diagnose.LogLine{Source: diagnose.SourceDocker, Text: `ENOSPC writing layer`}, true},
		{"disk-full", diagnose.LogLine{Source: diagnose.SourceJournal, Text: `plenty of space left on device`}, false},
		{"io-error", diagnose.LogLine{Source: diagnose.SourceKernel, Text: `EXT4-fs error (device sda1): ext4_find_entry:1454`}, true},
		{"io-error", diagnose.LogLine{Source: diagnose.SourceKernel, Text: `Buffer I/O error on dev sdb`}, true},
		{"io-error", diagnose.LogLine{Source: diagnose.SourceKernel, Text: `XFS: metadata I/O error`}, true},
		{"io-error", diagnose.LogLine{Source: diagnose.SourceDocker, Text: `I/O error in app log`}, false}, // docker source not in set
		{"segfault", diagnose.LogLine{Source: diagnose.SourceKernel, Text: `nginx[9]: segfault at 0 ip 00007f8a sp 00007ffd error 4`}, true},
		{"segfault", diagnose.LogLine{Source: diagnose.SourceKernel, Text: `segment fault style typo`}, false},
		{"unit-failed", diagnose.LogLine{Source: diagnose.SourceJournal, Text: `postgres.service: Failed with result 'exit-code'.`}, true},
		{"unit-failed", diagnose.LogLine{Source: diagnose.SourceJournal, Text: `Unit caddy.service entered failed state.`}, true},
		{"unit-failed", diagnose.LogLine{Source: diagnose.SourceDocker, Text: `Failed with result exit-code`}, false},
		{"tls-error", diagnose.LogLine{Source: diagnose.SourceJournal, Text: `x509: certificate has expired or is not yet valid`}, true},
		{"tls-error", diagnose.LogLine{Source: diagnose.SourceDocker, Text: `tls: failed to verify certificate: x509:`}, true},
		{"tls-error", diagnose.LogLine{Source: diagnose.SourceJournal, Text: `certificate installed successfully`}, false},
		{"conn-refused", diagnose.LogLine{Source: diagnose.SourceDocker, Text: `dial tcp 127.0.0.1:5432: connection refused`}, true},
		{"conn-refused", diagnose.LogLine{Source: diagnose.SourceJournal, Text: `connect: ECONNREFUSED`}, true},
		{"conn-reset", diagnose.LogLine{Source: diagnose.SourceJournal, Text: `read: connection reset by peer`}, true},
		{"conn-reset", diagnose.LogLine{Source: diagnose.SourceDocker, Text: `fetch failed: ECONNRESET`}, true},
		{"conn-reset", diagnose.LogLine{Source: diagnose.SourceJournal, Text: `connection established successfully`}, false},
		{"permission-denied", diagnose.LogLine{Source: diagnose.SourceJournal, Text: `open /etc/shadow: permission denied`}, true},
		{"permission-denied", diagnose.LogLine{Source: diagnose.SourceDocker, Text: `write: EACCES`}, true},
		{"permission-denied", diagnose.LogLine{Source: diagnose.SourceJournal, Text: `user granted permission`}, false},
	}

	for _, tc := range cases {
		name := tc.id + "/" + tc.line.Text[:min(40, len(tc.line.Text))]
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			res := diagnose.Match(diagnose.MatchInput{Lines: []diagnose.LogLine{tc.line}})
			_, hit := findingByID(res.Findings, tc.id)
			if hit != tc.wantHit {
				t.Fatalf("id=%s hit=%v want=%v findings=%v other=%v", tc.id, hit, tc.wantHit, res.Findings, res.OtherWarnings)
			}
		})
	}
}

func TestMatchOOMTitleUsesSafeProcessName(t *testing.T) {
	t.Parallel()

	res := diagnose.Match(diagnose.MatchInput{Lines: []diagnose.LogLine{{
		Source: diagnose.SourceKernel,
		Time:   ts("2026-12-05T02:03:00Z"),
		Text:   `Out of memory: Killed process 1234 (postgres) total-vm:2048000kB`,
	}}})
	f, ok := findingByID(res.Findings, "oom-kill")
	if !ok {
		t.Fatal("missing oom-kill")
	}
	if !strings.Contains(f.Title, "postgres") {
		t.Fatalf("title=%q", f.Title)
	}
	if f.Severity != diagnose.SeverityCritical {
		t.Fatalf("severity=%s", f.Severity)
	}
	if f.Count != 1 || f.FirstSeen == nil {
		t.Fatalf("count/firstSeen: %#v", f)
	}
}

func TestMatchSamplesAreRedacted(t *testing.T) {
	t.Parallel()

	res := diagnose.Match(diagnose.MatchInput{Lines: []diagnose.LogLine{{
		Source: diagnose.SourceDocker,
		Text:   `connection refused password=hunter2 host=10.1.2.3`,
	}}})
	f, ok := findingByID(res.Findings, "conn-refused")
	if !ok {
		t.Fatal("missing conn-refused")
	}
	if len(f.Samples) != 1 {
		t.Fatalf("samples=%v", f.Samples)
	}
	if strings.Contains(f.Samples[0], "hunter2") || strings.Contains(f.Samples[0], "10.1.2.3") {
		t.Fatalf("sample leaked secrets: %q", f.Samples[0])
	}
	if !diagnose.ContainsRedaction(f.Samples[0]) {
		t.Fatalf("expected redaction markers in %q", f.Samples[0])
	}
}

func TestMatchCapsSamplesAtThree(t *testing.T) {
	t.Parallel()

	lines := make([]diagnose.LogLine, 5)
	for i := range lines {
		lines[i] = diagnose.LogLine{
			Source: diagnose.SourceJournal,
			Text:   "No space left on device",
			Time:   ts("2026-12-05T01:00:00Z").Add(time.Duration(i) * time.Minute),
		}
	}
	res := diagnose.Match(diagnose.MatchInput{Lines: lines})
	f, ok := findingByID(res.Findings, "disk-full")
	if !ok {
		t.Fatal("missing disk-full")
	}
	if f.Count != 5 {
		t.Fatalf("count=%d", f.Count)
	}
	if len(f.Samples) != diagnose.MaxSamplesPerFinding {
		t.Fatalf("samples=%d", len(f.Samples))
	}
}

func TestMatchAuthFailureCountsOnly(t *testing.T) {
	t.Parallel()

	res := diagnose.Match(diagnose.MatchInput{
		AuthBuckets: []diagnose.AuthBucket{
			{Hour: "2026-12-05T14", Count: 12},
			{Hour: "2026-12-05T15", Count: 3},
		},
		// Even if raw sshd lines sneak in, they must not become samples.
		Lines: []diagnose.LogLine{{
			Source: diagnose.SourceSSHD,
			Text:   `Failed password for root from 1.2.3.4 port 22`,
		}},
	})
	f, ok := findingByID(res.Findings, "auth-failure")
	if !ok {
		t.Fatal("missing auth-failure")
	}
	if f.Count != 15 {
		t.Fatalf("count=%d", f.Count)
	}
	if len(f.Samples) != 0 {
		t.Fatalf("auth-failure must never include samples: %v", f.Samples)
	}
	if strings.Contains(f.Title, "root") || strings.Contains(f.Hint, "root") {
		t.Fatalf("username leaked into title/hint: %#v", f)
	}
}

func TestMatchRestartLoopFromRestartCount(t *testing.T) {
	t.Parallel()

	res := diagnose.Match(diagnose.MatchInput{
		RestartCounts: map[string]int{"postgres": diagnose.RestartCountThreshold},
	})
	f, ok := findingByID(res.Findings, "restart-loop")
	if !ok {
		t.Fatal("missing restart-loop")
	}
	if !strings.Contains(f.Title, "postgres") {
		t.Fatalf("title=%q", f.Title)
	}
	if f.Count < diagnose.RestartCountThreshold {
		t.Fatalf("count=%d", f.Count)
	}
}

func TestMatchRestartLoopFromStartLines(t *testing.T) {
	t.Parallel()

	lines := make([]diagnose.LogLine, diagnose.StartLineThreshold)
	for i := range lines {
		lines[i] = diagnose.LogLine{
			Source:    diagnose.SourceDocker,
			Container: "api",
			Time:      ts("2026-12-05T03:00:00Z").Add(time.Duration(i) * time.Minute),
			Text:      "server is ready to accept connections",
		}
	}
	res := diagnose.Match(diagnose.MatchInput{Lines: lines})
	f, ok := findingByID(res.Findings, "restart-loop")
	if !ok {
		t.Fatal("missing restart-loop from start lines")
	}
	if !strings.Contains(f.Title, "api") {
		t.Fatalf("title=%q", f.Title)
	}
}

func TestMatchRestartBelowThresholdIgnored(t *testing.T) {
	t.Parallel()

	res := diagnose.Match(diagnose.MatchInput{
		RestartCounts: map[string]int{"api": diagnose.RestartCountThreshold - 1},
		Lines: []diagnose.LogLine{{
			Source:    diagnose.SourceDocker,
			Container: "api",
			Text:      "server is ready",
		}},
	})
	if _, ok := findingByID(res.Findings, "restart-loop"); ok {
		t.Fatal("low restart count + few start lines must not trigger")
	}
}

func TestMatchSortsByFirstSeen(t *testing.T) {
	t.Parallel()

	res := diagnose.Match(diagnose.MatchInput{Lines: []diagnose.LogLine{
		{Source: diagnose.SourceJournal, Time: ts("2026-12-05T04:00:00Z"), Text: "permission denied"},
		{Source: diagnose.SourceKernel, Time: ts("2026-12-05T02:00:00Z"), Text: "Out of memory: Killed process 1 (x)"},
		{Source: diagnose.SourceJournal, Time: ts("2026-12-05T03:00:00Z"), Text: "No space left on device"},
	}})
	if len(res.Findings) < 3 {
		t.Fatalf("findings=%v", res.Findings)
	}
	if res.Findings[0].ID != "oom-kill" || res.Findings[1].ID != "disk-full" || res.Findings[2].ID != "permission-denied" {
		t.Fatalf("order=%v %v %v", res.Findings[0].ID, res.Findings[1].ID, res.Findings[2].ID)
	}
}

func TestMatchOtherWarnings(t *testing.T) {
	t.Parallel()

	res := diagnose.Match(diagnose.MatchInput{Lines: []diagnose.LogLine{
		{Source: diagnose.SourceJournal, Unit: "cron.service", Text: "weird cron warning one"},
		{Source: diagnose.SourceJournal, Unit: "cron.service", Text: "weird cron warning two"},
		{Source: diagnose.SourceJournal, Unit: "ntp.service", Text: "clock skew notice"},
		{Source: diagnose.SourceKernel, Text: "Out of memory: Killed process 1 (x)"},
	}})
	if res.OtherWarnings.Count != 3 {
		t.Fatalf("other count=%d", res.OtherWarnings.Count)
	}
	if len(res.OtherWarnings.Top) == 0 || res.OtherWarnings.Top[0].Name != "cron.service" || res.OtherWarnings.Top[0].Count != 2 {
		t.Fatalf("top=%v", res.OtherWarnings.Top)
	}
	if _, ok := findingByID(res.Findings, "oom-kill"); !ok {
		t.Fatal("expected oom finding alongside other warnings")
	}
}

func TestMatchTitleHintNeverEmbedRawLine(t *testing.T) {
	t.Parallel()

	secret := "password=hunter2"
	res := diagnose.Match(diagnose.MatchInput{Lines: []diagnose.LogLine{{
		Source: diagnose.SourceJournal,
		Text:   "permission denied reading config " + secret,
	}}})
	f, ok := findingByID(res.Findings, "permission-denied")
	if !ok {
		t.Fatal("missing finding")
	}
	if strings.Contains(f.Title, "hunter2") || strings.Contains(f.Hint, "hunter2") {
		t.Fatalf("secret in title/hint: %#v", f)
	}
}

func TestMatchInventoryLogMatch(t *testing.T) {
	t.Parallel()

	res := diagnose.Match(diagnose.MatchInput{
		Lines: []diagnose.LogLine{{
			Source: diagnose.SourceJournal,
			Unit:   "relay-os-scheduler.service",
			Time:   ts("2026-12-13T10:00:00Z"),
			Text:   `[telegram-adapter] poll error: ECONNRESET`,
		}},
		InventoryRules: []diagnose.InventoryLogRule{{
			Unit:       "relay-os-scheduler.service",
			Prefixes:   []string{"[telegram-adapter]"},
			ErrorHints: []string{"ECONNRESET", "poll error"},
		}},
	})
	f, ok := findingByID(res.Findings, "inventory-log-match")
	if !ok {
		t.Fatalf("findings=%v", res.Findings)
	}
	if !strings.Contains(f.Title, "[telegram-adapter]") {
		t.Fatalf("title=%q", f.Title)
	}
	if f.ID == "telegram-poll-error" {
		t.Fatal("must not invent app-specific finding ids")
	}
}

func TestMatchInventoryRequiresHintWhenDeclared(t *testing.T) {
	t.Parallel()

	res := diagnose.Match(diagnose.MatchInput{
		Lines: []diagnose.LogLine{{
			Source: diagnose.SourceJournal,
			Unit:   "app.service",
			Text:   `[ops] heartbeat ok`,
		}},
		InventoryRules: []diagnose.InventoryLogRule{{
			Unit:       "app.service",
			Prefixes:   []string{"[ops]"},
			ErrorHints: []string{"ECONNRESET"},
		}},
	})
	if _, ok := findingByID(res.Findings, "inventory-log-match"); ok {
		t.Fatal("prefix without errorHint must not elevate")
	}
}

func TestMatchUnitActiveSilent(t *testing.T) {
	t.Parallel()

	res := diagnose.Match(diagnose.MatchInput{
		Lines: []diagnose.LogLine{{
			Source: diagnose.SourceJournal,
			Unit:   "relay-os-scheduler.service",
			Text:   `Started relay-os-scheduler.service`,
		}},
		SilentUnits: []diagnose.SilentUnitProbe{{
			Unit:     "relay-os-scheduler.service",
			Prefixes: []string{"[ops]", "[telegram-adapter]"},
		}},
	})
	if _, ok := findingByID(res.Findings, "unit-active-silent"); !ok {
		t.Fatalf("findings=%v", res.Findings)
	}
}

func TestMatchUnitActiveSilentWhenPrefixPresent(t *testing.T) {
	t.Parallel()

	res := diagnose.Match(diagnose.MatchInput{
		Lines: []diagnose.LogLine{{
			Source: diagnose.SourceJournal,
			Unit:   "relay-os-scheduler.service",
			Text:   `[ops] tick`,
		}},
		SilentUnits: []diagnose.SilentUnitProbe{{
			Unit:     "relay-os-scheduler.service",
			Prefixes: []string{"[ops]"},
		}},
	})
	if _, ok := findingByID(res.Findings, "unit-active-silent"); ok {
		t.Fatal("prefix hit must suppress silent finding")
	}
}
