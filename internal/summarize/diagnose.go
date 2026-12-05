package summarize

import (
	"fmt"
	"strings"
	"time"

	"github.com/Rouche01/fleetloom/internal/model"
)

// Diagnose builds a short plain-English summary of a diagnose report.
func Diagnose(r model.DiagnoseReport) string {
	label := r.HostName
	if label == "" {
		label = r.ServerID
	}
	if label == "" {
		label = "host"
	}

	if !r.Context.Reachable {
		return capitalize(fmt.Sprintf("%s is unreachable; no logs were collected.", label))
	}

	var parts []string
	if len(r.Findings) == 0 {
		parts = append(parts, fmt.Sprintf("%s has no matching diagnose signatures in the last %s", label, orSince(r.Since)))
	} else {
		// Lead with the first few findings (already sorted by firstSeen).
		n := len(r.Findings)
		if n > 3 {
			n = 3
		}
		bits := make([]string, 0, n)
		for i := 0; i < n; i++ {
			bits = append(bits, findingPhrase(r.Findings[i]))
		}
		phrase := strings.Join(bits, "; ")
		if len(r.Findings) > 3 {
			phrase += fmt.Sprintf("; +%d more finding(s)", len(r.Findings)-3)
		}
		parts = append(parts, phrase)
	}

	if r.Context.MemoryAvailMB > 0 {
		parts = append(parts, fmt.Sprintf("memory available is %d MiB now", r.Context.MemoryAvailMB))
	}
	if r.Context.SustainedLoadPerCore > 0 {
		parts = append(parts, fmt.Sprintf("sustained %s/core is %.2f",
			orWindow(r.Context.SustainedLoadWindow), r.Context.SustainedLoadPerCore))
	}
	if len(r.Context.FailedUnits) > 0 {
		parts = append(parts, fmt.Sprintf("%d failed systemd unit(s)", len(r.Context.FailedUnits)))
	}
	if r.OtherWarnings.Count > 0 {
		parts = append(parts, fmt.Sprintf("%d other warning line(s)", r.OtherWarnings.Count))
	}
	if hasDiagnoseTruncation(r.Issues) {
		parts = append(parts, "counts are lower bounds because the log pull was truncated")
	}

	return capitalize(strings.Join(parts, "; ")) + "."
}

func findingPhrase(f model.DiagnoseFinding) string {
	title := strings.TrimSpace(f.Title)
	if title == "" {
		title = f.ID
	}
	// Prefer title as-is (already includes counts); add time span when useful.
	span := timeSpan(f.FirstSeen, f.LastSeen, f.TimeApprox)
	if span == "" {
		return title
	}
	return title + " " + span
}

func timeSpan(first, last *time.Time, approx bool) string {
	if first == nil {
		return ""
	}
	a := first.UTC().Format("15:04")
	suffix := ""
	if approx {
		suffix = " (approx)"
	}
	if last == nil || last.Equal(*first) {
		return fmt.Sprintf("at %s%s", a, suffix)
	}
	b := last.UTC().Format("15:04")
	if first.UTC().Format("2006-01-02") != last.UTC().Format("2006-01-02") {
		a = first.UTC().Format("Jan 2 15:04")
		b = last.UTC().Format("Jan 2 15:04")
	}
	return fmt.Sprintf("between %s and %s%s", a, b, suffix)
}

func orSince(s string) string {
	if strings.TrimSpace(s) == "" {
		return "6h"
	}
	return s
}

func orWindow(s string) string {
	if strings.TrimSpace(s) == "" {
		return "load5"
	}
	return s
}

func hasDiagnoseTruncation(issues []model.CollectionIssue) bool {
	for _, iss := range issues {
		if strings.HasPrefix(iss.Code, "diagnose.truncated.") {
			return true
		}
	}
	return false
}
