package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/Rouche01/fleetloom/internal/jsonld"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/ui"
)

// styleFor returns TTY-gated styling for text/table human output only.
// JSON and markdown stay plain.
func styleFor(w io.Writer) ui.Style {
	switch effectiveFormat() {
	case "json", "markdown":
		return ui.Style{}
	default:
		return ui.For(w)
	}
}

// colorStatus paints common status / severity tokens.
func colorStatus(s ui.Style, status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "ok", "pass", "eligible", "none":
		return s.Success(status)
	case "warn", "warning", "degraded", "pending", "yes", "high", "medium":
		return s.Warn(status)
	case "error", "fail", "unreachable", "rejected", "critical":
		return s.Error(status)
	default:
		return status
	}
}

func writeJSON(w io.Writer, v any) error {
	if jsonLDOutput {
		raw, err := jsonld.EncodeIndent(v)
		if err != nil {
			return err
		}
		_, err = w.Write(raw)
		return err
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func writeHumanSummary(w io.Writer, summary string) {
	s := styleFor(w)
	fmt.Fprintln(w, s.Bold(summary))
}

func effectiveFormat() string {
	if jsonOutput {
		return "json"
	}
	f := strings.ToLower(strings.TrimSpace(outputFormat))
	switch f {
	case "", "text":
		return "text"
	case "table", "markdown", "json":
		return f
	default:
		return "text"
	}
}

func writePayload(w io.Writer, summary string, v any, textBody func(io.Writer)) error {
	switch effectiveFormat() {
	case "json":
		return writeJSON(w, v)
	case "markdown":
		fmt.Fprintf(w, "## Summary\n\n%s\n\n", summary)
		textBody(w)
		return nil
	default: // text, table (table details left to callers via textBody)
		writeHumanSummary(w, summary)
		textBody(w)
		return nil
	}
}

func writeTable(w io.Writer, headers []string, rows [][]string) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, strings.Join(headers, "\t"))
	for _, row := range rows {
		fmt.Fprintln(tw, strings.Join(row, "\t"))
	}
	_ = tw.Flush()
}

func writeMarkdownTable(w io.Writer, headers []string, rows [][]string) {
	fmt.Fprintf(w, "| %s |\n", strings.Join(headers, " | "))
	sep := make([]string, len(headers))
	for i := range sep {
		sep[i] = "---"
	}
	fmt.Fprintf(w, "| %s |\n", strings.Join(sep, " | "))
	for _, row := range rows {
		fmt.Fprintf(w, "| %s |\n", strings.Join(row, " | "))
	}
}

func writeTeachNotes(w io.Writer, notes []model.TeachNote) {
	if len(notes) == 0 {
		return
	}
	s := styleFor(w)
	fmt.Fprintln(w, s.Accent("Teach:"))
	for _, n := range notes {
		fmt.Fprintf(w, "  - [%s] %s\n    %s\n", s.Bold(n.Topic), n.Trigger, s.Dim(n.Explanation))
	}
}
