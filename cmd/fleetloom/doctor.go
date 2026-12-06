package main

import (
	"context"
	"fmt"

	"github.com/Rouche01/fleetloom/internal/app"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/spf13/cobra"
)

func newDoctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Diagnose inventory, SSH, and host tooling",
		Long:  "Validate servers.json and probe each enabled host for SSH reachability, required tools, and Docker access.",
		RunE: func(cmd *cobra.Command, args []string) error {
			a := app.NewWithCacheTTL(inventoryPath, cacheDuration())
			result, err := a.Doctor(context.Background())
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if effectiveFormat() == "json" {
				return writeJSON(out, result)
			}
			writeHumanSummary(out, result.Summary)
			s := styleFor(out)
			for _, c := range result.Checks {
				status := colorStatus(s, c.Status)
				line := fmt.Sprintf("  - [%s] %s: %s", status, c.ID, c.Message)
				if c.ServerID != "" {
					line = fmt.Sprintf("  - [%s] %s/%s: %s", status, s.Bold(c.ServerID), c.ID, c.Message)
				}
				if c.LatencyMS > 0 && c.ID == "ssh" {
					line += fmt.Sprintf(" (%dms)", c.LatencyMS)
				}
				fmt.Fprintln(out, line)
				if c.Hint != "" && c.Status != model.DoctorPass {
					fmt.Fprintf(out, "      %s\n", s.Dim("hint: "+c.Hint))
				}
			}
			return nil
		},
	}
}
