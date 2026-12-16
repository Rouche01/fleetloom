package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Rouche01/fleetloom/internal/compose"
	"github.com/Rouche01/fleetloom/internal/demo"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/place"
	"github.com/Rouche01/fleetloom/internal/teach"
	"github.com/spf13/cobra"
)

func newPlaceCmd() *cobra.Command {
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
		explain          bool
		planFile         string
		advise           bool
		hostID           string
		demoMode         bool
	)

	cmd := &cobra.Command{
		Use:   "place",
		Short: "Recommend a host for a workload",
		Long: `Score enabled servers for a structured WorkloadRequest and recommend a host.

Provide fields via flags, --preset, --from-compose, and/or --request-file.
Docker is the default runtime; use --runtime systemd for opt-in host-unit placement (advisory only — no remote systemctl).
--runtime systemd cannot be combined with --from-compose or Docker presets.
Use --plan with a JSON array of WorkloadRequest objects for sequential what-if placement.
Use --advise for a host-grounded deployment brief after placement (or with --host).
Use --demo for a bundled sample fleet with no SSH (defaults to a TokenLedger-style Docker workload when flags are omitted).
Natural-language intent should be reduced to these fields first (for example by Cursor).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := resolveApp(cmd, demoMode)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()

			if planFile != "" {
				if advise {
					return fmt.Errorf("--advise cannot be combined with --plan (use advise-deploy per workload)")
				}
				reqs, err := loadPlanRequests(planFile)
				if err != nil {
					return err
				}
				for i := range reqs {
					if err := model.ValidateWorkloadRequest(&reqs[i], model.WorkloadSourceOpts{}); err != nil {
						return fmt.Errorf("plan workload[%d]: %w", i, err)
					}
				}
				result, err := a.PlaceBatch(context.Background(), reqs)
				if err != nil {
					return err
				}
				if effectiveFormat() == "json" {
					return writeJSON(out, result)
				}
				writeHumanSummary(out, result.Summary)
				s := styleFor(out)
				for i, step := range result.Steps {
					fmt.Fprintf(out, "%s %s\n", s.Accent(fmt.Sprintf("Step %d:", i+1)), step.Summary)
					printCandidates(out, step, explain)
				}
				return nil
			}

			in := placeBuildInput{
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
			}
			req, err := buildWorkloadRequest(in)
			if err != nil {
				if demoMode && strings.TrimSpace(name) == "" && requestFile == "" && fromCompose == "" && preset == "" && planFile == "" {
					req = demo.SampleWorkload()
				} else {
					return err
				}
			}

			if advise {
				brief, err := a.AdviseDeploy(context.Background(), req, hostID)
				if err != nil {
					return err
				}
				if teachMode {
					brief.TeachNotes = teach.ForDeploy(*brief)
				}
				return writeDeployBrief(out, brief)
			}

			decision, err := a.Place(context.Background(), req)
			if err != nil {
				return err
			}
			if teachMode {
				decision.TeachNotes = teach.ForPlacement(*decision)
			}

			if effectiveFormat() == "json" {
				return writeJSON(out, decision)
			}

			writeHumanSummary(out, decision.Summary)
			printCandidates(out, *decision, explain)
			writeTeachNotes(out, decision.TeachNotes)
			if decision.NeedsNewServer {
				s := styleFor(out)
				fmt.Fprintln(out, "  "+s.Warn("recommendation: add a new server"))
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "workload name (required unless --request-file/--from-compose/--preset sets it)")
	cmd.Flags().StringVar(&runtime, "runtime", "", "placement runtime: docker (default) or systemd (opt-in; not with --from-compose/preset)")
	cmd.Flags().StringSliceVar(&tags, "tag", nil, "workload tag (repeatable), e.g. storage-heavy")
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
	cmd.Flags().BoolVar(&stateful, "stateful", false, "prefer hosts with more memory headroom")
	cmd.Flags().StringVar(&notes, "notes", "", "optional notes for the request")
	cmd.Flags().StringVar(&requestFile, "request-file", "", "JSON file containing a WorkloadRequest")
	cmd.Flags().StringVar(&fromCompose, "from-compose", "", "docker-compose.yml / compose.yaml to infer a WorkloadRequest")
	cmd.Flags().StringVar(&preset, "preset", "", "workload preset ("+strings.Join(place.PresetNames(), ", ")+")")
	cmd.Flags().BoolVar(&explain, "explain", false, "print auditable score breakdown factors")
	cmd.Flags().StringVar(&planFile, "plan", "", "JSON array (or {workloads:[...]}) of WorkloadRequest for batch what-if placement")
	cmd.Flags().BoolVar(&advise, "advise", false, "emit a host-grounded deployment brief instead of placement-only output")
	cmd.Flags().StringVar(&hostID, "host", "", "with --advise, pin the brief to this server id")
	cmd.Flags().BoolVar(&demoMode, "demo", false, "use bundled sample fleet (no SSH); default workload if flags omitted")

	return cmd
}

func printCandidates(out io.Writer, decision model.PlacementDecision, explain bool) {
	s := styleFor(out)
	for _, c := range decision.Candidates {
		mark := " "
		if c.ServerID == decision.RecommendedServerID {
			mark = s.Success("*")
		}
		status := "eligible"
		if !c.Eligible {
			status = "rejected"
		}
		fmt.Fprintf(out, "  %s %s score=%.1f (%s)\n", mark, s.Bold(c.Name), c.Score, colorStatus(s, status))
		for _, reason := range c.RejectReasons {
			fmt.Fprintf(out, "      %s %s\n", s.Error("reject:"), reason)
		}
		for _, pro := range c.Pros {
			fmt.Fprintf(out, "      %s %s\n", s.Success("+"), pro)
		}
		for _, con := range c.Cons {
			fmt.Fprintf(out, "      %s %s\n", s.Warn("-"), con)
		}
		if explain {
			for _, f := range c.ScoreBreakdown {
				fmt.Fprintf(out, "      %s %+.1f %s\n", s.Dim(fmt.Sprintf("explain[%s]:", f.Category)), f.Delta, f.Reason)
			}
		}
	}
}

type placeBuildInput struct {
	Name             string
	Runtime          string
	Tags             []string
	RequiredTags     []string
	ForbiddenTags    []string
	AntiAffinity     []string
	MinRAMMB         int64
	MinDiskGB        float64
	MaxLoadPerCore   float64
	MinCPUCores      int
	ExpectedCpuCores float64
	RequiredPorts    []int
	NeedsGPU         bool
	MinVRAMMB        int64
	Stateful         bool
	Notes            string
	RequestFile      string
	FromCompose      string
	Preset           string
}

func buildWorkloadRequest(in placeBuildInput) (model.WorkloadRequest, error) {
	req := model.WorkloadRequest{}

	if in.RequestFile != "" {
		raw, err := os.ReadFile(in.RequestFile)
		if err != nil {
			return req, fmt.Errorf("read request file: %w", err)
		}
		if err := json.Unmarshal(raw, &req); err != nil {
			return req, fmt.Errorf("parse request file: %w", err)
		}
	}

	if in.FromCompose != "" {
		composed, err := compose.LoadWorkloadRequest(in.FromCompose)
		if err != nil {
			return req, err
		}
		req = compose.MergeRequest(composed, req)
	}

	if strings.TrimSpace(in.Preset) != "" || strings.TrimSpace(req.Preset) != "" {
		presetName := in.Preset
		if presetName == "" {
			presetName = req.Preset
		}
		var err error
		req, err = place.ApplyPreset(req, presetName)
		if err != nil {
			return req, err
		}
	}

	overlay := model.WorkloadRequest{
		Name:                 in.Name,
		Runtime:              in.Runtime,
		Tags:                 in.Tags,
		RequiredTags:         in.RequiredTags,
		ForbiddenTags:        in.ForbiddenTags,
		AntiAffinityServices: in.AntiAffinity,
		MinMemoryFreeMB:      in.MinRAMMB,
		MinDiskFreeGB:        in.MinDiskGB,
		MaxLoadPerCore:       in.MaxLoadPerCore,
		MinCPUCores:          in.MinCPUCores,
		ExpectedCpuCores:     in.ExpectedCpuCores,
		RequiredPorts:        in.RequiredPorts,
		NeedsGPU:             in.NeedsGPU,
		MinVRAMMB:            in.MinVRAMMB,
		Stateful:             in.Stateful,
		Notes:                in.Notes,
	}
	req = compose.MergeRequest(req, overlay)

	if strings.TrimSpace(req.Name) == "" {
		return req, fmt.Errorf("--name is required (or set name via --request-file/--from-compose/--preset)")
	}
	if err := model.ValidateWorkloadRequest(&req, model.WorkloadSourceOpts{FromCompose: in.FromCompose != ""}); err != nil {
		return req, err
	}
	return req, nil
}

func loadPlanRequests(path string) ([]model.WorkloadRequest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read plan file: %w", err)
	}
	var arr []model.WorkloadRequest
	if err := json.Unmarshal(raw, &arr); err == nil {
		if len(arr) == 0 {
			return nil, fmt.Errorf("plan file contains no workloads")
		}
		return arr, nil
	}
	var obj struct {
		Workloads []model.WorkloadRequest `json:"workloads"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, fmt.Errorf("parse plan file: expected JSON array or {\"workloads\":[...]}")
	}
	if len(obj.Workloads) == 0 {
		return nil, fmt.Errorf("plan file contains no workloads")
	}
	return obj.Workloads, nil
}
