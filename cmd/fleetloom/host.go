package main

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Rouche01/fleetloom/internal/app"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/teach"
	"github.com/spf13/cobra"
)

func newHostCmd() *cobra.Command {
	var watchEvery time.Duration

	cmd := &cobra.Command{
		Use:   "host <server-id>",
		Short: "Deep-dive one host",
		Long:  "Show mounts, swap, containers by Compose project, drift, headroom, and constraints for one server.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			return runWatch(watchEvery, func() error {
				a := app.NewWithCacheTTL(inventoryPath, cacheDurationForWatch(watchEvery > 0))
				detail, err := a.Host(context.Background(), args[0])
				if err != nil {
					return err
				}
				if teachMode {
					detail.TeachNotes = teach.ForHost(*detail)
				}
				return writeHost(out, detail)
			})
		},
	}
	cmd.Flags().DurationVar(&watchEvery, "watch", 0, "refresh this host view every duration (bypasses cache)")
	return cmd
}

func writeHost(out io.Writer, detail *model.HostDetail) error {
	return writePayload(out, detail.Summary, detail, func(w io.Writer) {
		s := styleFor(w)
		reach := s.Success("true")
		if !detail.Facts.Reachable {
			reach = s.Error("false")
		}
		fmt.Fprintf(w, "%s %s (%s) ssh=%s reachable=%s\n",
			s.Accent("Host:"), s.Bold(detail.Name), detail.ServerID, detail.SSHHost, reach)
		if len(detail.Tags) > 0 {
			fmt.Fprintf(w, "%s %s\n", s.Dim("Tags:"), strings.Join(detail.Tags, ", "))
		}
		fmt.Fprintf(w, "%s memAvail=%dMiB diskFree=%.1fGiB load1=%.2f cores=%d swap=%d/%dMiB\n",
			s.Accent("Capacity:"),
			detail.Facts.MemoryAvailMB, detail.Facts.DiskFreeGB, detail.Facts.Load1, detail.Facts.CPUCores,
			detail.Facts.SwapUsedMB, detail.Facts.SwapTotalMB)
		if psi := detail.Facts.MemoryPSI; psi != nil {
			fmt.Fprintf(w, "%s some.avg10=%.2f avg60=%.2f  full.avg10=%.2f avg60=%.2f\n",
				s.Dim("Memory PSI:"),
				psi.SomeAvg10, psi.SomeAvg60, psi.FullAvg10, psi.FullAvg60)
		}
		if psi := detail.Facts.CPUPSI; psi != nil {
			fmt.Fprintf(w, "%s some.avg10=%.2f avg60=%.2f\n",
				s.Dim("CPU PSI:"),
				psi.SomeAvg10, psi.SomeAvg60)
		}
		fmt.Fprintf(w, "%s mem %+dMiB above floor, disk %+.1fGiB above floor\n",
			s.Accent("Headroom:"),
			detail.Headroom.MemoryAboveMinMB, detail.Headroom.DiskAboveMinGB)
		if len(detail.Facts.Mounts) > 0 {
			fmt.Fprintln(w, s.Accent("Mounts:"))
			for _, m := range detail.Facts.Mounts {
				used := fmt.Sprintf("%.0f%% used", m.UsedPercent)
				if m.UsedPercent >= 90 {
					used = s.Error(used)
				} else if m.UsedPercent >= 80 {
					used = s.Warn(used)
				}
				fmt.Fprintf(w, "  - %s: %.1fGiB free (%s)\n", m.MountPoint, m.FreeGB, used)
			}
		}
		if len(detail.Facts.UnitStatuses) > 0 || len(detail.Facts.ExpectedUnits) > 0 {
			fmt.Fprintln(w, s.Accent("Expected units:"))
			byUnit := make(map[string]model.UnitStatusFacts, len(detail.Facts.UnitStatuses))
			for _, st := range detail.Facts.UnitStatuses {
				byUnit[st.Unit] = st
			}
			seen := map[string]struct{}{}
			for _, name := range detail.Facts.ExpectedUnits {
				seen[name] = struct{}{}
				st, ok := byUnit[name]
				if !ok {
					fmt.Fprintf(w, "  - %s %s\n", name, s.Error("missing"))
					continue
				}
				state := st.ActiveState
				switch strings.ToLower(st.ActiveState) {
				case "active", "activating":
					state = s.Success(st.ActiveState)
				case "failed", "inactive", "deactivating":
					state = s.Error(st.ActiveState)
				default:
					if st.ActiveState != "" {
						state = s.Warn(st.ActiveState)
					} else {
						state = s.Warn("unknown")
					}
				}
				extra := st.SubState
				if strings.EqualFold(st.LoadState, "not-found") {
					extra = "not-found"
					state = s.Error("missing")
				}
				if extra != "" {
					fmt.Fprintf(w, "  - %s state=%s %s\n", name, state, s.Dim(extra))
				} else {
					fmt.Fprintf(w, "  - %s state=%s\n", name, state)
				}
			}
			for _, st := range detail.Facts.UnitStatuses {
				if _, ok := seen[st.Unit]; ok {
					continue
				}
				fmt.Fprintf(w, "  - %s state=%s %s\n", st.Unit, st.ActiveState, s.Dim("(observed)"))
			}
		}
		if len(detail.ComposeGroups) > 0 {
			fmt.Fprintln(w, s.Accent("Containers by Compose project:"))
			for _, g := range detail.ComposeGroups {
				fmt.Fprintf(w, "  [%s]\n", s.Bold(g.Project))
				for _, c := range g.Containers {
					state := c.State
					switch strings.ToLower(c.State) {
					case "running":
						state = s.Success(c.State)
					case "exited", "dead":
						state = s.Error(c.State)
					case "restarting", "paused":
						state = s.Warn(c.State)
					}
					fmt.Fprintf(w, "    - %s state=%s status=%s\n", c.Name, state, s.Dim(c.Status))
				}
			}
		}
		writeCollectionIssues(w, []model.HostFacts{detail.Facts})
		if len(detail.Drift) > 0 {
			fmt.Fprintln(w, s.Accent("Drift:"))
			for _, d := range detail.Drift {
				fmt.Fprintf(w, "  - [%s] %s: %s\n", s.Warn(d.Kind), d.Target, d.Detail)
			}
		}
		writeTeachNotes(w, detail.TeachNotes)
	})
}
