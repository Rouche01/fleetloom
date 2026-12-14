package main

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Rouche01/fleetloom/internal/diagnose"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/spf13/cobra"
)

func newDiagnoseCmd() *cobra.Command {
	var (
		since    time.Duration
		demoMode bool
	)

	cmd := &cobra.Command{
		Use:   "diagnose <server-id>",
		Short: "On-demand log insights for one host (read-only)",
		Long: `Pull a capped, time-boxed slice of journal/kernel/docker logs over SSH, match deterministic signatures, and print redacted findings.

Never stores logs, never disables redaction, and never changes the host. Use --demo for a bundled sample pull with no SSH.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := resolveApp(cmd, demoMode)
			if err != nil {
				return err
			}
			report, err := a.Diagnose(context.Background(), args[0], since)
			if err != nil {
				return err
			}
			return writeDiagnose(cmd.OutOrStdout(), report)
		},
	}
	cmd.Flags().DurationVar(&since, "since", diagnose.DefaultSince, "how far back to pull logs (capped at 72h)")
	cmd.Flags().BoolVar(&demoMode, "demo", false, "use bundled sample fleet and diagnose fixture (no SSH)")
	return cmd
}

func writeDiagnose(out io.Writer, report *model.DiagnoseReport) error {
	return writePayload(out, report.Summary, report, func(w io.Writer) {
		s := styleFor(w)
		fmt.Fprintf(w, "%s=%s since=%s findings=%d otherWarnings=%d issues=%d\n",
			s.Bold("host"), report.HostName, report.Since, len(report.Findings), report.OtherWarnings.Count, len(report.Issues))
		if report.Context.Reachable {
			fmt.Fprintf(w, "%s memAvail=%dMiB diskFree=%.1fGiB sustained=%s/core=%.2f (load1=%.2f load5=%.2f)\n",
				s.Dim("context:"),
				report.Context.MemoryAvailMB, report.Context.DiskFreeGB,
				report.Context.SustainedLoadWindow, report.Context.SustainedLoadPerCore,
				report.Context.Load1PerCore, report.Context.Load5PerCore)
		}
		if len(report.Context.ContainersDiagnosed) > 0 {
			fmt.Fprintf(w, "%s %s\n", s.Dim("containers:"), strings.Join(report.Context.ContainersDiagnosed, ", "))
		}
		if len(report.Context.UnitsDiagnosed) > 0 {
			fmt.Fprintf(w, "%s %s\n", s.Dim("units:"), strings.Join(report.Context.UnitsDiagnosed, ", "))
		}
		for _, f := range report.Findings {
			fmt.Fprintf(w, "- [%s/%s] %s\n", colorStatus(s, f.Severity), f.ID, s.Bold(f.Title))
			if f.Hint != "" {
				fmt.Fprintf(w, "    %s\n", s.Dim("hint: "+f.Hint))
			}
			for _, sample := range f.Samples {
				fmt.Fprintf(w, "    %s\n", s.Dim("sample: "+sample))
			}
		}
		for _, a := range report.Actions {
			fmt.Fprintf(w, "- [%s/%s] %s\n", colorStatus(s, a.Priority), a.Kind, s.Bold(a.Reason))
			if a.Command != "" {
				fmt.Fprintf(w, "    %s\n", s.Dim("run: "+a.Command))
			}
		}
		if report.OtherWarnings.Count > 0 {
			fmt.Fprintf(w, "%s %d", s.Warn("other warnings:"), report.OtherWarnings.Count)
			if len(report.OtherWarnings.Top) > 0 {
				parts := make([]string, 0, len(report.OtherWarnings.Top))
				for _, n := range report.OtherWarnings.Top {
					parts = append(parts, fmt.Sprintf("%s×%d", n.Name, n.Count))
				}
				fmt.Fprintf(w, " (top: %s)", strings.Join(parts, ", "))
			}
			fmt.Fprintln(w)
		}
		for _, iss := range report.Issues {
			fmt.Fprintf(w, "%s [%s] %s", s.Warn("issue"), iss.Code, iss.Message)
			if iss.Hint != "" {
				fmt.Fprintf(w, " — %s", s.Dim(iss.Hint))
			}
			fmt.Fprintln(w)
		}
	})
}
