package main

import (
	"fmt"
	"os"
	"time"

	"github.com/Rouche01/fleetloom/internal/collect"
	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/spf13/cobra"
)

// Set via GoReleaser ldflags on release builds; keep defaults for local/dev.
var (
	version = "0.1.0-dev"
	commit  = "none"
)

var (
	inventoryPath string
	jsonOutput    bool
	outputFormat  string
	cacheTTL      time.Duration
	noCache       bool
	teachMode     bool
	jsonLDOutput  bool
)

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "fleetloom",
		Short: "Plain-English fleet awareness for SSH-reachable hosts",
		Long: `Fleetloom polls SSH-reachable hosts (Tailscale optional), summarizes health, and recommends where to place workloads.

Remote access is read-only: Fleetloom runs probe commands over ssh and never installs software, uploads files, or changes services on your hosts.
Details: https://fleetloom.theemate.com/docs/safety/
Feedback: https://github.com/Rouche01/fleetloom/discussions/1`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.PersistentFlags().StringVarP(
		&inventoryPath,
		"inventory",
		"i",
		inventory.ResolveDefaultInventoryPath(),
		"path to servers inventory JSON (defaults to ~/.config/fleetloom/servers.json if present, else ./servers.json)",
	)
	root.PersistentFlags().BoolVar(&jsonOutput, "json", false, "emit machine-readable JSON (alias for --format json)")
	root.PersistentFlags().StringVar(&outputFormat, "format", "text", "output format: text|table|markdown|json")
	root.PersistentFlags().DurationVar(
		&cacheTTL,
		"cache-ttl",
		collect.DefaultCacheTTL(),
		"reuse fleet snapshots from ~/.cache/fleetloom for this duration (0 disables)",
	)
	root.PersistentFlags().BoolVar(&noCache, "no-cache", false, "bypass the short-TTL snapshot cache")
	root.PersistentFlags().BoolVar(&teachMode, "teach", false, "emit short concept notes for signals in the output (status/place/host/advise-deploy); docs: https://fleetloom.theemate.com/docs/learn/")
	root.PersistentFlags().BoolVar(&jsonLDOutput, "jsonld", false, "when emitting JSON, add @context pointing at the Fleetloom JSON-LD context (field names unchanged)")

	root.AddCommand(newVersionCmd())
	root.AddCommand(newInitCmd())
	root.AddCommand(newStatusCmd())
	root.AddCommand(newHostCmd())
	root.AddCommand(newFindCmd())
	root.AddCommand(newCompareCmd())
	root.AddCommand(newInventoryCmd())
	root.AddCommand(newHeadroomCmd())
	root.AddCommand(newRebalanceCmd())
	root.AddCommand(newAdviseDeployCmd())
	root.AddCommand(newDoctorCmd())
	root.AddCommand(newMaintenanceCmd())
	root.AddCommand(newDiagnoseCmd())
	root.AddCommand(newTelemetryCmd())
	root.AddCommand(newPlaceCmd())
	root.AddCommand(newListServersCmd())
	root.AddCommand(newDiscoverCmd())

	return root
}

func cacheDuration() time.Duration {
	if noCache {
		return 0
	}
	return cacheTTL
}

func execute() int {
	root := newRootCmd()
	if err := root.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "fleetloom: %v\n", err)
		return 1
	}
	return 0
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the fleetloom version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Fprint(cmd.OutOrStdout(), formatVersionLine(version, commit))
		},
	}
}

func formatVersionLine(ver, rev string) string {
	if rev == "" || rev == "none" {
		return fmt.Sprintf("fleetloom %s\n", ver)
	}
	return fmt.Sprintf("fleetloom %s (%s)\n", ver, rev)
}
