package main

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/Rouche01/fleetloom/internal/app"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/teach"
	"github.com/spf13/cobra"
)

func newStatusCmd() *cobra.Command {
	var (
		watchEvery time.Duration
		demoMode   bool
	)

	cmd := &cobra.Command{
		Use:   "status",
		Short: "Summarize fleet health",
		Long:  "Poll enabled servers over SSH and print a plain-English fleet summary. Use --format json for structured facts. Use --demo for a bundled sample fleet with no SSH.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if demoMode && watchEvery > 0 {
				return fmt.Errorf("--demo cannot be combined with --watch")
			}
			out := cmd.OutOrStdout()
			return runWatch(watchEvery, func() error {
				var a *app.App
				var err error
				if demoMode {
					a, err = resolveApp(cmd, true)
				} else {
					a = app.NewWithCacheTTL(inventoryPath, cacheDurationForWatch(watchEvery > 0))
				}
				if err != nil {
					return err
				}
				result, err := a.Status(context.Background())
				if err != nil {
					return err
				}
				if teachMode {
					result.TeachNotes = teach.ForStatus(*result)
				}
				return writeStatus(out, result)
			})
		},
	}
	cmd.Flags().DurationVar(&watchEvery, "watch", 0, "refresh fleet status every duration (bypasses cache)")
	cmd.Flags().BoolVar(&demoMode, "demo", false, "use bundled sample fleet (no SSH)")
	return cmd
}

func writeStatus(out io.Writer, result *model.FleetStatus) error {
	return writePayload(out, result.Summary, result, func(w io.Writer) {
		s := styleFor(w)
		headers := []string{"host", "state", "memMiB", "diskGiB", "load1", "cores", "containers"}
		rows := make([][]string, 0, len(result.Snapshot.Hosts))
		for _, h := range result.Snapshot.Hosts {
			state := "ok"
			if !h.Reachable {
				state = "unreachable"
			} else if h.CollectionDegraded() {
				state = "degraded"
			}
			rows = append(rows, []string{
				h.Name,
				state,
				strconv.FormatInt(h.MemoryAvailMB, 10),
				fmt.Sprintf("%.1f", h.DiskFreeGB),
				fmt.Sprintf("%.2f", h.Load1),
				strconv.Itoa(h.CPUCores),
				strconv.Itoa(len(h.Containers)),
			})
		}
		switch effectiveFormat() {
		case "markdown":
			writeMarkdownTable(w, headers, rows)
		case "table":
			writeTable(w, headers, rows)
		default:
			for _, row := range rows {
				fmt.Fprintf(w, "  - %s (%s): memAvail=%sMiB diskFree=%sGiB load1=%s cores=%s containers=%s\n",
					s.Bold(row[0]), colorStatus(s, row[1]), row[2], row[3], row[4], row[5], row[6])
			}
		}
		writeCollectionIssues(w, result.Snapshot.Hosts)
		if len(result.Drift) > 0 {
			fmt.Fprintln(w, s.Accent("Drift:"))
			for _, d := range result.Drift {
				fmt.Fprintf(w, "  - [%s] %s (%s): %s\n", s.Warn(d.Kind), d.Target, d.HostName, d.Detail)
			}
		}
		if len(result.Policies) > 0 {
			fmt.Fprintln(w, s.Accent("Policies:"))
			for _, p := range result.Policies {
				fmt.Fprintf(w, "  - [%s] %s (%s): %s\n", s.Warn(p.Kind), p.PolicyID, p.HostName, p.Detail)
			}
		}
		writeTeachNotes(w, result.TeachNotes)
	})
}
