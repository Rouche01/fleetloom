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
	fmt.Fprintln(w, "Collection issues:")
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
			fmt.Fprintf(w, "  - %s [%s] %s: %s\n", label, issue.Severity, issue.Code, msg)
			if impact := strings.TrimSpace(issue.Impact); impact != "" {
				fmt.Fprintf(w, "      impact: %s\n", impact)
			}
			if hint := summarize.FormatIssueHintLine(issue); hint != "" {
				fmt.Fprintf(w, "      %s\n", hint)
			}
		}
	}
}
