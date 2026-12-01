package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/Rouche01/fleetloom/internal/app"
	"github.com/spf13/cobra"
)

func newListServersCmd() *cobra.Command {
	var live bool

	cmd := &cobra.Command{
		Use:   "list-servers",
		Short: "List configured servers",
		Long:  "List inventory servers, tags, and notes. Use --live to enrich with a capacity poll.",
		RunE: func(cmd *cobra.Command, args []string) error {
			a := app.NewWithCacheTTL(inventoryPath, cacheDuration())
			result, err := a.ListServers(context.Background(), live)
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if effectiveFormat() == "json" {
				return writeJSON(out, result)
			}

			writeHumanSummary(out, result.Summary)
			for _, s := range result.Servers {
				enabled := "enabled"
				if !s.Enabled {
					enabled = "disabled"
				}
				tags := "-"
				if len(s.Tags) > 0 {
					tags = strings.Join(s.Tags, ",")
				}
				line := fmt.Sprintf("  - %s [%s] ssh=%s tags=%s", s.Name, enabled, s.SSHHost, tags)
				if s.Reachable != nil {
					if *s.Reachable {
						line += fmt.Sprintf(" reachable=true memAvail=%dMiB diskFree=%.1fGiB",
							valueOrZero(s.MemoryAvailMB), valueOrZeroFloat(s.DiskFreeGB))
					} else {
						line += " reachable=false"
					}
				}
				fmt.Fprintln(out, line)
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&live, "live", false, "poll hosts and include last-known capacity")
	return cmd
}

func valueOrZero(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}

func valueOrZeroFloat(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}
