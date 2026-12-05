package diagnose_test

import (
	"testing"
	"time"

	"github.com/Rouche01/fleetloom/internal/diagnose"
	"github.com/Rouche01/fleetloom/internal/model"
)

func TestBuildReportContextAndFindings(t *testing.T) {
	t.Parallel()

	first := time.Date(2026, 12, 5, 2, 3, 0, 0, time.UTC)
	last := time.Date(2026, 12, 5, 2, 41, 0, 0, time.UTC)
	match := diagnose.MatchResult{
		Findings: []diagnose.Finding{{
			ID:        "oom-kill",
			Severity:  diagnose.SeverityCritical,
			Title:     "postgres was OOM-killed (2×)",
			Count:     2,
			FirstSeen: &first,
			LastSeen:  &last,
			Sources:   []string{diagnose.SourceKernel},
			Samples:   []string{"Out of memory: Killed process 1 (postgres)"},
			Hint:      "Check memory headroom",
		}},
		OtherWarnings: diagnose.OtherWarnings{Count: 3, Top: []diagnose.NameCount{{Name: "cron.service", Count: 3}}},
	}
	facts := model.HostFacts{
		ServerID:      "vps-1",
		Name:          "Public VPS",
		Reachable:     true,
		CPUCores:      4,
		Load1:         0.4,
		Load5:         2.0,
		MemoryAvailMB: 380,
		DiskFreeGB:    12,
		FailedUnits:   []string{"caddy.service"},
		CollectedAt:   time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC),
	}
	report := diagnose.BuildReport(diagnose.ReportInput{
		ServerID: "vps-1",
		HostName: "Public VPS",
		Since:    6 * time.Hour,
		Facts:    facts,
		Parse: diagnose.ParseResult{
			Issues: []model.CollectionIssue{{
				Code: "diagnose.truncated.journal", Severity: model.CollectionSeverityInfo, Message: "truncated",
			}},
		},
		Match:    match,
		Selected: []string{"postgres"},
	})

	if report.Since != "6h" || report.ServerID != "vps-1" {
		t.Fatalf("%#v", report)
	}
	if len(report.Findings) != 1 || report.Findings[0].Title != "postgres was OOM-killed (2×)" {
		t.Fatalf("findings=%v", report.Findings)
	}
	if report.Context.MemoryAvailMB != 380 || report.Context.SustainedLoadWindow != "load5" {
		t.Fatalf("context=%#v", report.Context)
	}
	if report.Context.SustainedLoadPerCore != 0.5 {
		t.Fatalf("sustained=%v", report.Context.SustainedLoadPerCore)
	}
	if report.OtherWarnings.Count != 3 {
		t.Fatalf("other=%v", report.OtherWarnings)
	}
	if !diagnose.HasTruncation(report.Issues) {
		t.Fatal("expected truncation")
	}
	if len(report.Context.ContainersDiagnosed) != 1 || report.Context.ContainersDiagnosed[0] != "postgres" {
		t.Fatalf("containers=%v", report.Context.ContainersDiagnosed)
	}
}
