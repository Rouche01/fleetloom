package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/summarize"
)

// writeCollectionIssues prints warn/error collection issues with hints (generic; any code).
func writeCollectionIssues(w io.Writer, hosts []model.HostFacts) {
	any := false
	for _, h := range hosts {
		if len(summarize.DegradingIssues(h)) > 0 {
			any = true
			break
		}
	}
	if !any {
		return
	}
	s := styleFor(w)
	fmt.Fprintln(w, s.Accent("Collection issues:"))
	for _, h := range hosts {
		label := h.Name
		if label == "" {
			label = h.ServerID
		}
		for _, issue := range summarize.DegradingIssues(h) {
			msg := strings.TrimSpace(issue.Message)
			if msg == "" {
				msg = summarize.FormatIssueBrief(issue)
			}
			sev := string(issue.Severity)
			switch issue.Severity {
			case model.CollectionSeverityError:
				sev = s.Error(sev)
			case model.CollectionSeverityWarn:
				sev = s.Warn(sev)
			default:
				sev = s.Dim(sev)
			}
			fmt.Fprintf(w, "  - %s [%s] %s: %s\n", s.Bold(label), sev, issue.Code, msg)
			if impact := strings.TrimSpace(issue.Impact); impact != "" {
				fmt.Fprintf(w, "      %s\n", s.Dim("impact: "+impact))
			}
			if hint := summarize.FormatIssueHintLine(issue); hint != "" {
				fmt.Fprintf(w, "      %s\n", s.Dim(hint))
			}
		}
	}
}
