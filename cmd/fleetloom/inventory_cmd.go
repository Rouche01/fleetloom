package main

import (
	"fmt"

	"github.com/Rouche01/fleetloom/internal/app"
	"github.com/spf13/cobra"
)

func newInventoryCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "inventory",
		Short: "Show sanitized inventory (no secret paths)",
		Long:  "Print resolved inventory metadata without SSH identity file paths. Used by MCP fleetloom://inventory.",
		RunE: func(cmd *cobra.Command, args []string) error {
			a := app.New(inventoryPath)
			view, err := a.InventoryView()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if effectiveFormat() == "json" {
				return writeJSON(out, view)
			}
			writeHumanSummary(out, view.Summary)
			for _, s := range view.Servers {
				enabled := "enabled"
				if !s.Enabled {
					enabled = "disabled"
				}
				fmt.Fprintf(out, "  - %s (%s) ssh=%s tags=%v\n", s.Name, enabled, s.SSHHost, s.Tags)
			}
			return nil
		},
	}
}
