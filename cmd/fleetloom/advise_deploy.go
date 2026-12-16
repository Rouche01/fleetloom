package main

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/Rouche01/fleetloom/internal/app"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/place"
	"github.com/Rouche01/fleetloom/internal/teach"
	"github.com/spf13/cobra"
)

func newAdviseDeployCmd() *cobra.Command {
	var (
		name             string
		runtime          string
		tags             []string
		requiredTags     []string
		forbiddenTags    []string
		antiAffinity     []string
		minRAMMB         int64
		minDiskGB        float64
		maxLoadPerCore   float64
		minCPUCores      int
		expectedCpuCores float64
		requiredPorts    []int
		needsGPU         bool
		minVRAMMB        int64
		stateful         bool
		notes            string
		requestFile      string
		fromCompose      string
		preset           string
		hostID           string
	)

	cmd := &cobra.Command{
		Use:   "advise-deploy",
		Short: "Host-grounded deployment brief (read-only)",
		Long: `Combine placement (or --host) with live host conventions into a factual deploy brief.

Docker (default): reverse-proxy / Compose networking, stack path, memory guardrail, and checklist.
Systemd (--runtime systemd): suggested unit name, host-port advice, operator systemctl checklist,
and suggested expectedUnits — never runs systemctl or uploads unit files over SSH.

Never executes deploys — apply changes on the host yourself.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			req, err := buildWorkloadRequest(placeBuildInput{
				Name:             name,
				Runtime:          runtime,
				Tags:             tags,
				RequiredTags:     requiredTags,
				ForbiddenTags:    forbiddenTags,
				AntiAffinity:     antiAffinity,
				MinRAMMB:         minRAMMB,
				MinDiskGB:        minDiskGB,
				MaxLoadPerCore:   maxLoadPerCore,
				MinCPUCores:      minCPUCores,
				ExpectedCpuCores: expectedCpuCores,
				RequiredPorts:    requiredPorts,
				NeedsGPU:         needsGPU,
				MinVRAMMB:        minVRAMMB,
				Stateful:         stateful,
				Notes:            notes,
				RequestFile:      requestFile,
				FromCompose:      fromCompose,
				Preset:           preset,
			})
			if err != nil {
				return err
			}

			a := app.NewWithCacheTTL(inventoryPath, cacheDuration())
			brief, err := a.AdviseDeploy(context.Background(), req, hostID)
			if err != nil {
				return err
			}
			if teachMode {
				brief.TeachNotes = teach.ForDeploy(*brief)
			}
			return writeDeployBrief(cmd.OutOrStdout(), brief)
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "workload name (required unless --request-file/--from-compose/--preset sets it)")
	cmd.Flags().StringVar(&runtime, "runtime", "", "placement runtime: docker (default) or systemd (opt-in; not with --from-compose/preset)")
	cmd.Flags().StringSliceVar(&tags, "tag", nil, "workload tag (repeatable)")
	cmd.Flags().StringSliceVar(&requiredTags, "required-tag", nil, "hard-required host tag (repeatable)")
	cmd.Flags().StringSliceVar(&forbiddenTags, "forbidden-tag", nil, "hard-forbidden host tag (repeatable)")
	cmd.Flags().StringSliceVar(&antiAffinity, "anti-affinity", nil, "reject hosts already running this service (repeatable)")
	cmd.Flags().Int64Var(&minRAMMB, "min-ram-mb", 0, "minimum available memory in MiB")
	cmd.Flags().Float64Var(&minDiskGB, "min-disk-gb", 0, "minimum free disk in GiB")
	cmd.Flags().Float64Var(&maxLoadPerCore, "max-load-per-core", 0, "maximum sustained load per CPU core (load5, fallback load1)")
	cmd.Flags().IntVar(&minCPUCores, "min-cpu-cores", 0, "minimum host CPU cores")
	cmd.Flags().Float64Var(&expectedCpuCores, "expected-cpu-cores", 0, "steady-state CPU cores the workload is expected to keep busy (projects post-placement load; distinct from --min-cpu-cores)")
	cmd.Flags().IntSliceVar(&requiredPorts, "require-port", nil, "published/host port that must be free (repeatable)")
	cmd.Flags().BoolVar(&needsGPU, "needs-gpu", false, "require a GPU-capable host")
	cmd.Flags().Int64Var(&minVRAMMB, "min-vram-mb", 0, "minimum free GPU VRAM in MiB")
	cmd.Flags().BoolVar(&stateful, "stateful", false, "stateful workload (backup checklist)")
	cmd.Flags().StringVar(&notes, "notes", "", "optional notes for the request")
	cmd.Flags().StringVar(&requestFile, "request-file", "", "JSON file containing a WorkloadRequest")
	cmd.Flags().StringVar(&fromCompose, "from-compose", "", "docker-compose.yml / compose.yaml to infer a WorkloadRequest")
	cmd.Flags().StringVar(&preset, "preset", "", "workload preset ("+strings.Join(place.PresetNames(), ", ")+")")
	cmd.Flags().StringVar(&hostID, "host", "", "pin advice to this inventory server id (skip placement)")

	return cmd
}

func writeDeployBrief(out io.Writer, brief *model.DeploymentBrief) error {
	return writePayload(out, brief.Summary, brief, func(w io.Writer) {
		if brief.ServerID == "" {
			if brief.PlacementSummary != "" {
				fmt.Fprintln(w, brief.PlacementSummary)
			}
			for _, item := range brief.Checklist {
				fmt.Fprintf(w, "  - %s\n", item)
			}
			writeTeachNotes(w, brief.TeachNotes)
			return
		}
		fmt.Fprintf(w, "Host: %s (%s)\n", brief.HostName, brief.ServerID)
		if brief.PlacementSummary != "" {
			fmt.Fprintf(w, "Placement: %s\n", brief.PlacementSummary)
		}
		fmt.Fprintf(w, "Networking: %s — %s\n", brief.Networking.Strategy, brief.Networking.Detail)
		if brief.Networking.AttachNetwork != "" {
			fmt.Fprintf(w, "  attach network: %s\n", brief.Networking.AttachNetwork)
		}
		if brief.Networking.DomainHint != "" {
			fmt.Fprintf(w, "  domain hint: %s\n", brief.Networking.DomainHint)
		}
		if brief.SuggestedUnit != "" {
			fmt.Fprintf(w, "Suggested unit: %s\n", brief.SuggestedUnit)
		}
		if brief.StackPath != "" {
			fmt.Fprintf(w, "Stack path: %s\n", brief.StackPath)
		}
		if brief.StorageTarget != "" {
			fmt.Fprintf(w, "Storage: %s\n", brief.StorageTarget)
		}
		if brief.SuggestedMemoryLimitMB > 0 {
			fmt.Fprintf(w, "Suggested mem_limit: %s MiB\n", strconv.FormatInt(brief.SuggestedMemoryLimitMB, 10))
		}
		if len(brief.SuggestedExpectedUnits) > 0 {
			fmt.Fprintln(w, "Suggested expectedUnits:")
			for _, u := range brief.SuggestedExpectedUnits {
				fmt.Fprintf(w, "  - %s\n", u.Unit)
			}
		}
		if brief.Topology.Proxy != "" && brief.SuggestedUnit == "" {
			fmt.Fprintf(w, "Proxy: %s (%s)\n", brief.Topology.Proxy, brief.Topology.ProxySource)
		}
		for _, note := range brief.Notes {
			fmt.Fprintf(w, "Note: %s\n", note)
		}
		if len(brief.Checklist) > 0 {
			fmt.Fprintln(w, "Checklist:")
			for _, item := range brief.Checklist {
				fmt.Fprintf(w, "  - %s\n", item)
			}
		}
		writeTeachNotes(w, brief.TeachNotes)
	})
}
