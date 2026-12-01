package main

import (
	"context"
	"fmt"
	"io"

	"github.com/Rouche01/fleetloom/internal/app"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/spf13/cobra"
)

func newRebalanceCmd() *cobra.Command {
	var includeStateful bool

	cmd := &cobra.Command{
		Use:   "rebalance",
		Short: "Suggest one advisory container move",
		Long:  "Find a pressured host and recommend a single read-only move that relieves the most pressure. Never executes changes.",
		RunE: func(cmd *cobra.Command, args []string) error {
			a := app.NewWithCacheTTL(inventoryPath, cacheDuration())
			result, err := a.Rebalance(context.Background(), includeStateful)
			if err != nil {
				return err
			}
			return writeRebalance(cmd.OutOrStdout(), result)
		},
	}
	cmd.Flags().BoolVar(&includeStateful, "include-stateful", false, "allow suggesting moves of likely-stateful services")
	return cmd
}

func writeRebalance(out io.Writer, result *model.RebalanceResult) error {
	return writePayload(out, result.Summary, result, func(w io.Writer) {
		if len(result.StressedHosts) > 0 {
			fmt.Fprintf(w, "Stressed hosts: %v\n", result.StressedHosts)
		}
		fmt.Fprintf(w, "Candidates considered: %d\n", result.CandidatesConsidered)
		if result.Suggestion != nil {
			s := result.Suggestion
			fmt.Fprintf(w, "Suggestion: move %s  %s → %s  (relief %.1f)\n",
				s.ContainerName, s.FromHostName, s.ToHostName, s.PressureRelief)
			fmt.Fprintf(w, "  reason: %s\n", s.Reason)
			fmt.Fprintln(w, "  note: advisory only — Fleetloom does not move containers")
		}
	})
}
