package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Rouche01/fleetloom/internal/app"
	"github.com/Rouche01/fleetloom/internal/collect"
	"github.com/Rouche01/fleetloom/internal/discover"
	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/spf13/cobra"
)

func newDiscoverUnitsCmd() *cobra.Command {
	var (
		serverID   string
		writePath  string
		force      bool
		apply      bool
		dryRun     bool
		includeAll bool
		scope      string
		patterns   []string
	)

	cmd := &cobra.Command{
		Use:   "units",
		Short: "Discover systemd units for inventory expectedUnits",
		Long: `Probe inventory hosts over SSH for enabled/running systemd units and propose expectedUnits.

By default (--scope operator) keeps operator/custom units (FragmentPath under /etc, /opt, …)
and drops distro packages (/usr/lib/systemd, /lib/systemd) plus a small name denylist.
Use --scope system for observation-only distro units (never --apply).
Use --scope all or --include-all to list everything; --apply still merges only operator-eligible units.

Narrow with --pattern (repeatable and/or comma-separated OR match), e.g.
  --pattern relay-os --pattern directus
  --pattern relay-os,directus

Use --write for a reviewable draft JSON (does not touch servers.json). Pass --apply to
merge only suggested new units into the inventory file. Use --apply --dry-run to preview.

Discovery never invents drift by itself — only inventory expectedUnits drive status probes.
MCP list_host_units is read-only observation; agents must not apply — point operators at this CLI.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRun && !apply {
				return fmt.Errorf("--dry-run requires --apply")
			}
			if writePath != "" && apply {
				return fmt.Errorf("use --write or --apply, not both in one run (write a draft, review, then --apply)")
			}

			resolvedScope, err := discover.ResolveUnitsScope(scope, includeAll)
			if err != nil {
				return err
			}
			if apply && resolvedScope == discover.ScopeSystem {
				return fmt.Errorf("--apply is not allowed with --scope system (observation only)")
			}

			path := effectiveInventoryPath()
			a := app.New(path)
			inv, err := inventory.Load(path)
			if err != nil {
				return err
			}
			servers := inventory.ResolveEnabledServers(inv)
			result, err := discover.DiscoverUnits(
				context.Background(),
				discoverUnitsRunner(a),
				servers,
				discover.UnitsOptions{
					ServerID:   serverID,
					IncludeAll: includeAll,
					Scope:      scope,
					Patterns:   patterns,
				},
				time.Now().UTC(),
			)
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()

			if apply {
				applied, applyErr := discover.ApplyUnitsSuggestions(inv, result)
				if applyErr != nil {
					return applyErr
				}
				if len(applied) == 0 {
					if effectiveFormat() == "json" {
						return writeJSON(out, unitsApplyResult{
							Result:  result,
							Applied: applied,
							DryRun:  dryRun,
							Path:    path,
						})
					}
					writeDiscoverUnits(out, result)
					fmt.Fprintln(out, styleFor(out).Dim("Nothing to apply (no suggested new units)."))
					return nil
				}
				if !dryRun {
					if err := inventory.Save(path, inv); err != nil {
						return err
					}
				}
				if effectiveFormat() == "json" {
					return writeJSON(out, unitsApplyResult{
						Result:  result,
						Applied: applied,
						DryRun:  dryRun,
						Path:    path,
					})
				}
				writeDiscoverUnits(out, result)
				writeDiscoverUnitsApply(out, path, applied, dryRun)
				return nil
			}

			if effectiveFormat() == "json" {
				if err := writeJSON(out, result); err != nil {
					return err
				}
			} else {
				writeDiscoverUnits(out, result)
			}

			if writePath == "" {
				if effectiveFormat() != "json" {
					if result.Scope == discover.ScopeSystem {
						fmt.Fprintln(out, "Tip: system scope is observation only — do not merge into expectedUnits. Use --scope operator to suggest app units.")
					} else {
						fmt.Fprintln(out, "Tip: write a draft with --write discovered.units.json, or merge with --apply --dry-run.")
					}
				}
				return nil
			}
			return writeUnitsDraft(writePath, force, result)
		},
	}

	cmd.Flags().StringVar(&serverID, "server", "", "limit discovery to one inventory server id")
	cmd.Flags().StringVar(&writePath, "write", "", "write reviewable draft JSON to this path")
	cmd.Flags().BoolVar(&force, "force", false, "allow overwriting an existing draft file")
	cmd.Flags().BoolVar(&apply, "apply", false, "merge suggested units into inventory expectedUnits")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "with --apply, show what would be written without saving")
	cmd.Flags().BoolVar(&includeAll, "include-all", false, "alias for --scope all (list distro/system units too)")
	cmd.Flags().StringVar(&scope, "scope", "", "operator (default), system (observe distro only), or all")
	cmd.Flags().StringSliceVar(&patterns, "pattern", nil, "keep unit names containing this substring (repeatable; commas OR-match)")
	return cmd
}

type unitsApplyResult struct {
	Result  *discover.UnitsResult  `json:"result"`
	Applied []discover.AppliedUnit `json:"applied"`
	DryRun  bool                   `json:"dryRun"`
	Path    string                 `json:"path"`
}

func effectiveInventoryPath() string {
	if inventoryPath != "" {
		return inventoryPath
	}
	return "servers.json"
}

func discoverUnitsRunner(a *app.App) collect.Runner {
	if a != nil && a.Collector != nil && a.Collector.Runner != nil {
		return a.Collector.Runner
	}
	return &collect.SystemSSH{Timeout: 20 * time.Second}
}

func writeDiscoverUnits(w io.Writer, result *discover.UnitsResult) {
	s := styleFor(w)
	writeHumanSummary(w, result.Summary)
	for _, h := range result.Hosts {
		title := h.HostName
		if title == "" {
			title = h.ServerID
		}
		fmt.Fprintf(w, "%s (%s)\n", s.Bold(title), h.ServerID)
		if !h.Reachable {
			fmt.Fprintf(w, "  %s %s\n", s.Error("unreachable"), s.Dim(h.Error))
			continue
		}
		var suggested, declared, observed []discover.UnitCandidate
		for _, c := range h.Candidates {
			if c.Suggested {
				suggested = append(suggested, c)
			} else if c.AlreadyDeclared {
				declared = append(declared, c)
			} else {
				observed = append(observed, c)
			}
		}
		if result.Scope == discover.ScopeSystem {
			if len(h.Candidates) > 0 {
				fmt.Fprintln(w, s.Accent("  Observed (system):"))
				for _, c := range h.Candidates {
					writeUnitCandidateLine(w, c)
				}
			} else {
				fmt.Fprintln(w, s.Dim("  Observed (system): none"))
			}
		} else {
			if len(suggested) > 0 {
				fmt.Fprintln(w, s.Accent("  Suggested (new):"))
				for _, c := range suggested {
					writeUnitCandidateLine(w, c)
				}
			} else {
				fmt.Fprintln(w, s.Dim("  Suggested (new): none"))
			}
			if len(declared) > 0 {
				fmt.Fprintln(w, s.Dim("  Already declared:"))
				for _, c := range declared {
					writeUnitCandidateLine(w, c)
				}
			}
			if len(observed) > 0 && result.Scope == discover.ScopeAll {
				fmt.Fprintln(w, s.Dim("  Observed (not suggested):"))
				for _, c := range observed {
					writeUnitCandidateLine(w, c)
				}
			}
		}
		if len(h.Skipped) > 0 && len(h.Skipped) <= 12 {
			fmt.Fprintln(w, s.Dim("  Skipped:"))
			for _, sk := range h.Skipped {
				fmt.Fprintf(w, "    - %s (%s)\n", sk.Unit, sk.Reason)
			}
		} else if len(h.Skipped) > 12 {
			fmt.Fprintf(w, "  %s %d units (noise/invalid/pattern/scope)\n", s.Dim("Skipped:"), len(h.Skipped))
		}
	}
}

func writeUnitCandidateLine(w io.Writer, c discover.UnitCandidate) {
	fmt.Fprintf(w, "    - %s", c.Unit)
	if c.UnitFileState != "" {
		fmt.Fprintf(w, "  file=%s", c.UnitFileState)
	}
	if c.ActiveState != "" {
		fmt.Fprintf(w, "  active=%s", c.ActiveState)
	}
	if c.Description != "" {
		fmt.Fprintf(w, "  — %s", c.Description)
	}
	fmt.Fprintln(w)
}

func writeDiscoverUnitsApply(w io.Writer, path string, applied []discover.AppliedUnit, dryRun bool) {
	s := styleFor(w)
	verb := "Applied"
	if dryRun {
		verb = "Would apply"
	}
	fmt.Fprintf(w, "%s %d unit(s) into %s:\n", s.Accent(verb), len(applied), path)
	for _, a := range applied {
		fmt.Fprintf(w, "  - %s → %s\n", a.ServerID, a.Unit)
	}
}

func writeUnitsDraft(path string, force bool, result *discover.UnitsResult) error {
	clean := filepath.Clean(path)
	base := strings.ToLower(filepath.Base(clean))
	if base == "servers.json" && !force {
		return fmt.Errorf("refusing to write %s without --force (use --apply to merge into inventory)", path)
	}
	if _, err := os.Stat(clean); err == nil && !force {
		return fmt.Errorf("refusing to overwrite existing file %s without --force", path)
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(clean), 0o755); err != nil && filepath.Dir(clean) != "." {
		return fmt.Errorf("create parent dir: %w", err)
	}
	draft := result.Draft
	if draft == nil {
		draft = &discover.UnitsDraft{Version: 1, Kind: "fleetloom.discovered-units"}
	}
	raw, err := json.MarshalIndent(draft, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := os.WriteFile(clean, raw, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "Wrote unit discovery draft to %s\n", clean)
	if result.Scope == discover.ScopeSystem {
		fmt.Fprintln(os.Stdout, "Note: observation draft (fleetloom.observed-units) — do not merge into expectedUnits without operator intent.")
	} else {
		fmt.Fprintln(os.Stdout, "Next: review suggested expectedUnits, then fleetloom discover units --apply (or merge by hand).")
	}
	return nil
}
