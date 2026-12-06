package main

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/Rouche01/fleetloom/internal/app"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/spf13/cobra"
)

func newMaintenanceCmd() *cobra.Command {
	var serverID string

	cmd := &cobra.Command{
		Use:     "maintenance",
		Aliases: []string{"maint"},
		Short:   "Report pending host maintenance (read-only)",
		Long:    "Show reboot-required packages, kernel drift, failed systemd units, and optional needrestart service hints. Never reboots or restarts services.",
		RunE: func(cmd *cobra.Command, args []string) error {
			a := app.NewWithCacheTTL(inventoryPath, cacheDuration())
			report, err := a.Maintenance(context.Background(), serverID)
			if err != nil {
				return err
			}
			return writeMaintenance(cmd.OutOrStdout(), report)
		},
	}
	cmd.Flags().StringVar(&serverID, "server", "", "limit report to one inventory server id")
	return cmd
}

func writeMaintenance(out io.Writer, report *model.MaintenanceReport) error {
	return writePayload(out, report.Summary, report, func(w io.Writer) {
		headers := []string{"host", "reboot", "kernel", "failedUnits", "restarts", "actions"}
		rows := make([][]string, 0, len(report.Hosts))
		for _, h := range report.Hosts {
			reboot := "no"
			if !h.Reachable {
				reboot = "-"
			} else if h.RebootRequired {
				reboot = "yes"
			}
			kernel := "-"
			if !h.Reachable {
				kernel = "-"
			} else if h.KernelUpdatePending {
				kernel = "pending"
			} else if h.KernelRunning != "" {
				kernel = "ok"
			}
			failed := "0"
			if !h.Reachable {
				failed = "-"
			} else {
				failed = fmt.Sprintf("%d", len(h.FailedUnits))
			}
			restarts := "0"
			if !h.Reachable {
				restarts = "-"
			} else {
				restarts = fmt.Sprintf("%d", len(h.ServiceRestartsSuggested))
			}
			actionKinds := make([]string, 0, len(h.Actions))
			for _, a := range h.Actions {
				actionKinds = append(actionKinds, a.Kind)
			}
			actions := strings.Join(actionKinds, ",")
			if actions == "" {
				if !h.Reachable {
					actions = "unreachable"
				} else {
					actions = "none"
				}
			}
			rows = append(rows, []string{h.Name, reboot, kernel, failed, restarts, actions})
		}
		s := styleFor(w)
		switch effectiveFormat() {
		case "markdown":
			writeMarkdownTable(w, headers, rows)
		default:
			writeTable(w, headers, rows)
		}
		for _, h := range report.Hosts {
			if len(h.Actions) == 0 {
				continue
			}
			fmt.Fprintf(w, "%s:\n", s.Bold(h.Name))
			for _, a := range h.Actions {
				fmt.Fprintf(w, "  - [%s/%s] %s\n", colorStatus(s, a.Priority), a.Kind, a.Reason)
			}
		}
	})
}
