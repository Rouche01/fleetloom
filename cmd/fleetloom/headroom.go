package main

import (
	"context"
	"fmt"
	"io"
	"strconv"

	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/spf13/cobra"
)

func newHeadroomCmd() *cobra.Command {
	var demoMode bool
	cmd := &cobra.Command{
		Use:   "headroom",
		Short: "Report usable capacity above constraints",
		Long:  "Show per-host and per-tag-profile headroom above configured floors, plus next-server sizing when profiles are saturated. Use --demo for a bundled sample fleet with no SSH.",
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := resolveApp(cmd, demoMode)
			if err != nil {
				return err
			}
			report, err := a.Headroom(context.Background())
			if err != nil {
				return err
			}
			return writeHeadroom(cmd.OutOrStdout(), report)
		},
	}
	cmd.Flags().BoolVar(&demoMode, "demo", false, "use bundled sample fleet (no SSH)")
	return cmd
}

func writeHeadroom(out io.Writer, report *model.HeadroomReport) error {
	return writePayload(out, report.Summary, report, func(w io.Writer) {
		headers := []string{"host", "memAboveMiB", "diskAboveGiB", "pressure"}
		rows := make([][]string, 0, len(report.Hosts))
		for _, h := range report.Hosts {
			pressure := "ok"
			if !h.Reachable {
				pressure = "unreachable"
			} else if h.UnderPressure {
				pressure = "yes"
			}
			rows = append(rows, []string{
				h.Name,
				strconv.FormatInt(h.Headroom.MemoryAboveMinMB, 10),
				fmt.Sprintf("%.1f", h.Headroom.DiskAboveMinGB),
				pressure,
			})
		}
		switch effectiveFormat() {
		case "markdown":
			writeMarkdownTable(w, headers, rows)
		default:
			writeTable(w, headers, rows)
		}
		if len(report.Profiles) > 0 {
			fmt.Fprintln(w, "Profiles:")
			for _, p := range report.Profiles {
				sat := ""
				if p.Saturated {
					sat = " SATURATED"
				}
				fmt.Fprintf(w, "  - %s (%d hosts): memAbove total=%d min=%d; diskAbove total=%.1f min=%.1f%s\n",
					p.Tag, p.HostCount, p.TotalMemoryAboveMinMB, p.MinMemoryAboveMinMB,
					p.TotalDiskAboveMinGB, p.MinDiskAboveMinGB, sat)
			}
		}
		if report.NextServer != nil && report.NextServer.Needed {
			fmt.Fprintf(w, "Next server: ≥%d MiB RAM, ≥%.0f GiB disk, ≥%d cores (%s)\n",
				report.NextServer.MinMemoryMB, report.NextServer.MinDiskGB, report.NextServer.MinCPUCores, report.NextServer.Reason)
		}
	})
}
