package main

import (
	"context"
	"fmt"
	"io"

	"github.com/Rouche01/fleetloom/internal/app"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/ui"
	"github.com/spf13/cobra"
)

func newDoctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Diagnose inventory, SSH, host tooling, and setup recommendations",
		Long:  "Validate servers.json, probe each enabled host for SSH/tools/Docker, and report inventory setup recommendations (tags, telemetry mapping, …).",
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
			writeDoctorChecks(out, result.Checks)
			return nil
		},
	}
}

func writeDoctorChecks(out io.Writer, checks []model.DoctorCheck) {
	s := styleFor(out)
	required, recommended, optional := partitionDoctorChecks(checks)

	writeDoctorSection(out, s, "Required checks", required, false)
	writeDoctorSection(out, s, "Recommended", recommended, false)
	writeDoctorSection(out, s, "Nice to have", optional, true)
}

func partitionDoctorChecks(checks []model.DoctorCheck) (required, recommended, optional []model.DoctorCheck) {
	for _, c := range checks {
		switch c.EffectiveLevel() {
		case model.DoctorLevelRecommended:
			recommended = append(recommended, c)
		case model.DoctorLevelOptional:
			optional = append(optional, c)
		default:
			required = append(required, c)
		}
	}
	return required, recommended, optional
}

func writeDoctorSection(out io.Writer, s ui.Style, title string, checks []model.DoctorCheck, hidePassing bool) {
	visible := checks
	if hidePassing {
		visible = nil
		for _, c := range checks {
			if c.Status != model.DoctorPass {
				visible = append(visible, c)
			}
		}
	}
	if len(visible) == 0 {
		return
	}
	fmt.Fprintln(out, s.Accent(title+":"))
	for _, c := range visible {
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
}
