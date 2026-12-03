package summarize

import (
	"fmt"
	"strings"

	"github.com/Rouche01/fleetloom/internal/model"
)

// DegradingIssues returns warn/error collection issues (info is omitted from degrade UX).
func DegradingIssues(h model.HostFacts) []model.CollectionIssue {
	if len(h.CollectionIssues) == 0 {
		return nil
	}
	out := make([]model.CollectionIssue, 0, len(h.CollectionIssues))
	for _, issue := range h.CollectionIssues {
		switch issue.Severity {
		case model.CollectionSeverityWarn, model.CollectionSeverityError:
			out = append(out, issue)
		}
	}
	return out
}

// PrimaryDegradingIssue picks the first error, else first warn.
func PrimaryDegradingIssue(h model.HostFacts) (model.CollectionIssue, bool) {
	var warn model.CollectionIssue
	var hasWarn bool
	for _, issue := range DegradingIssues(h) {
		if issue.Severity == model.CollectionSeverityError {
			return issue, true
		}
		if !hasWarn {
			warn = issue
			hasWarn = true
		}
	}
	return warn, hasWarn
}

// FormatIssueBrief is a one-line user-facing issue without hint.
func FormatIssueBrief(issue model.CollectionIssue) string {
	msg := strings.TrimSpace(issue.Message)
	if msg == "" {
		msg = strings.TrimSpace(issue.Code)
	}
	if issue.Code != "" && msg != "" && !strings.HasPrefix(msg, issue.Code) {
		return issue.Code + ": " + msg
	}
	return msg
}

// FormatIssueHintLine returns "hint: …" when present.
func FormatIssueHintLine(issue model.CollectionIssue) string {
	hint := strings.TrimSpace(issue.Hint)
	if hint == "" {
		return ""
	}
	return "hint: " + hint
}

// collectionDegradeSummary adds plain-English degrade notes for the fleet blurb.
func collectionDegradeSummary(hosts []model.HostFacts) string {
	type row struct {
		label string
		issue model.CollectionIssue
	}
	var rows []row
	for _, h := range hosts {
		if !h.Reachable {
			continue
		}
		issue, ok := PrimaryDegradingIssue(h)
		if !ok {
			continue
		}
		rows = append(rows, row{label: displayName(h), issue: issue})
	}
	if len(rows) == 0 {
		return ""
	}
	if len(rows) == 1 {
		brief := FormatIssueBrief(rows[0].issue)
		hint := strings.TrimSpace(rows[0].issue.Hint)
		if hint != "" {
			return fmt.Sprintf("%s is degraded (%s; %s)", rows[0].label, brief, hint)
		}
		return fmt.Sprintf("%s is degraded (%s)", rows[0].label, brief)
	}
	labels := make([]string, 0, len(rows))
	for _, r := range rows {
		labels = append(labels, r.label)
	}
	return fmt.Sprintf("%s have collection issues (see status details)", joinNames(labels))
}
