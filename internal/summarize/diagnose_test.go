package summarize_test

import (
	"strings"
	"testing"
	"time"

	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/summarize"
)

func TestDiagnoseSummaryWithFindings(t *testing.T) {
	t.Parallel()

	first := time.Date(2026, 12, 5, 2, 3, 0, 0, time.UTC)
	last := time.Date(2026, 12, 5, 2, 41, 0, 0, time.UTC)
	summary := summarize.Diagnose(model.DiagnoseReport{
		ServerID: "vps-1",
		HostName: "Public VPS",
		Since:    "6h",
		Findings: []model.DiagnoseFinding{{
			ID:        "oom-kill",
			Title:     "postgres was OOM-killed (2×)",
			Count:     2,
			FirstSeen: &first,
			LastSeen:  &last,
		}},
		Context: model.DiagnoseContext{
			Reachable:     true,
			MemoryAvailMB: 380,
		},
		Issues: []model.CollectionIssue{{Code: "diagnose.truncated.journal"}},
	})
	if !strings.Contains(strings.ToLower(summary), "oom-killed") {
		t.Fatalf("summary=%q", summary)
	}
	if !strings.Contains(summary, "380 MiB") {
		t.Fatalf("summary=%q", summary)
	}
	if !strings.Contains(summary, "lower bounds") {
		t.Fatalf("expected truncation note: %q", summary)
	}
	if !strings.HasSuffix(summary, ".") {
		t.Fatalf("summary=%q", summary)
	}
}

func TestDiagnoseSummaryUnreachable(t *testing.T) {
	t.Parallel()

	summary := summarize.Diagnose(model.DiagnoseReport{
		ServerID: "down",
		HostName: "Down",
		Context:  model.DiagnoseContext{Reachable: false},
	})
	if !strings.Contains(strings.ToLower(summary), "unreachable") {
		t.Fatalf("summary=%q", summary)
	}
}

func TestDiagnoseSummaryNoFindings(t *testing.T) {
	t.Parallel()

	summary := summarize.Diagnose(model.DiagnoseReport{
		ServerID: "ok",
		HostName: "Ok",
		Since:    "6h",
		Context:  model.DiagnoseContext{Reachable: true, MemoryAvailMB: 2048},
	})
	if !strings.Contains(summary, "no matching diagnose signatures") {
		t.Fatalf("summary=%q", summary)
	}
}
