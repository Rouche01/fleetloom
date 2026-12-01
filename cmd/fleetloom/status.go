package main

import (
	"context"
	"fmt"

	"github.com/Rouche01/fleetloom/internal/app"
	"github.com/spf13/cobra"
)

func newStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Summarize fleet health",
		Long:  "Poll enabled servers over SSH and print a plain-English fleet summary. Use --json for structured facts.",
		RunE: func(cmd *cobra.Command, args []string) error {
			a := app.NewWithCacheTTL(inventoryPath, cacheDuration())
			result, err := a.Status(context.Background())
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if jsonOutput {
				return writeJSON(out, result)
			}
			writeHumanSummary(out, result.Summary)
			for _, h := range result.Snapshot.Hosts {
				state := "ok"
				if !h.Reachable {
					state = "unreachable"
				} else if len(h.CollectionErrors) > 0 {
					state = "degraded"
				}
				fmt.Fprintf(out, "  - %s (%s): memAvail=%dMiB diskFree=%.1fGiB load1=%.2f cores=%d containers=%d\n",
					h.Name, state, h.MemoryAvailMB, h.DiskFreeGB, h.Load1, h.CPUCores, len(h.Containers))
			}
			if len(result.Drift) > 0 {
				fmt.Fprintln(out, "Drift:")
				for _, d := range result.Drift {
					fmt.Fprintf(out, "  - [%s] %s (%s): %s\n", d.Kind, d.Target, d.HostName, d.Detail)
				}
			}
			if len(result.Policies) > 0 {
				fmt.Fprintln(out, "Policies:")
				for _, p := range result.Policies {
					fmt.Fprintf(out, "  - [%s] %s (%s): %s\n", p.Kind, p.PolicyID, p.HostName, p.Detail)
				}
			}
			return nil
		},
	}
}
