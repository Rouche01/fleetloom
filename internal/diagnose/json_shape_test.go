package diagnose_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Rouche01/fleetloom/internal/diagnose"
	"github.com/Rouche01/fleetloom/internal/model"
)

// Stable MCP/CLI JSON field names for diagnose_host — bump carefully.
func TestDiagnoseReportJSONShape(t *testing.T) {
	t.Parallel()

	first := time.Date(2026, 12, 5, 2, 3, 0, 0, time.UTC)
	report := diagnose.BuildReport(diagnose.ReportInput{
		ServerID: "vps-1",
		HostName: "Public VPS",
		Since:    6 * time.Hour,
		Facts: model.HostFacts{
			ServerID:      "vps-1",
			Name:          "Public VPS",
			Reachable:     true,
			CPUCores:      4,
			Load1:         0.4,
			Load5:         0.8,
			MemoryAvailMB: 1024,
			DiskFreeGB:    20,
			CollectedAt:   first,
		},
		Parse: diagnose.ParseResult{
			Issues: []model.CollectionIssue{
				model.NewCollectionIssue("diagnose.truncated.end", model.CollectionSeverityWarn, "truncated", "", "", ""),
			},
		},
		Match: diagnose.MatchResult{
			Findings: []diagnose.Finding{{
				ID:        "oom-kill",
				Severity:  diagnose.SeverityCritical,
				Title:     "OOM killer ran (1×)",
				Count:     1,
				FirstSeen: &first,
				Sources:   []string{diagnose.SourceKernel},
				Samples:   []string{"Out of memory: Killed process 1 (x)"},
				Hint:      "Check memory",
			}},
			OtherWarnings: diagnose.OtherWarnings{Count: 1, Top: []diagnose.NameCount{{Name: "cron.service", Count: 1}}},
		},
		Selected:      []string{"postgres"},
		SelectedUnits: []string{"caddy.service"},
	})
	report.Summary = "test summary."

	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"summary", "serverId", "hostName", "since", "findings", "otherWarnings", "issues", "context",
	} {
		if _, ok := top[key]; !ok {
			t.Fatalf("missing top-level key %q in %s", key, raw)
		}
	}

	var findings []map[string]json.RawMessage
	if err := json.Unmarshal(top["findings"], &findings); err != nil || len(findings) != 1 {
		t.Fatalf("findings: %v %s", err, top["findings"])
	}
	for _, key := range []string{"id", "severity", "title", "count", "firstSeen", "sources", "samples", "hint"} {
		if _, ok := findings[0][key]; !ok {
			t.Fatalf("finding missing %q in %s", key, top["findings"])
		}
	}

	var ctx map[string]json.RawMessage
	if err := json.Unmarshal(top["context"], &ctx); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"reachable", "memoryAvailMb", "diskFreeGb", "load1PerCore", "load5PerCore",
		"sustainedLoadPerCore", "sustainedLoadWindow", "snapshotAt", "containersDiagnosed", "unitsDiagnosed",
	} {
		if _, ok := ctx[key]; !ok {
			t.Fatalf("context missing %q in %s", key, top["context"])
		}
	}
}
