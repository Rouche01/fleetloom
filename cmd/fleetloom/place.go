package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/Rouche01/fleetloom/internal/app"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/spf13/cobra"
)

func newPlaceCmd() *cobra.Command {
	var (
		name           string
		tags           []string
		minRAMMB       int64
		minDiskGB      float64
		maxLoadPerCore float64
		stateful       bool
		notes          string
		requestFile    string
	)

	cmd := &cobra.Command{
		Use:   "place",
		Short: "Recommend a host for a workload",
		Long: `Score enabled servers for a structured WorkloadRequest and recommend a host.

Provide fields via flags, or pass a JSON request with --request-file.
Natural-language intent should be reduced to these fields first (for example by Cursor).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			req, err := buildWorkloadRequest(name, tags, minRAMMB, minDiskGB, maxLoadPerCore, stateful, notes, requestFile)
			if err != nil {
				return err
			}

			a := app.NewWithCacheTTL(inventoryPath, cacheDuration())
			decision, err := a.Place(context.Background(), req)
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if jsonOutput {
				return writeJSON(out, decision)
			}

			writeHumanSummary(out, decision.Summary)
			for _, c := range decision.Candidates {
				mark := " "
				if c.ServerID == decision.RecommendedServerID {
					mark = "*"
				}
				status := "eligible"
				if !c.Eligible {
					status = "rejected"
				}
				fmt.Fprintf(out, "  %s %s score=%.1f (%s)\n", mark, c.Name, c.Score, status)
				for _, reason := range c.RejectReasons {
					fmt.Fprintf(out, "      reject: %s\n", reason)
				}
				for _, pro := range c.Pros {
					fmt.Fprintf(out, "      + %s\n", pro)
				}
				for _, con := range c.Cons {
					fmt.Fprintf(out, "      - %s\n", con)
				}
			}
			if decision.NeedsNewServer {
				fmt.Fprintln(out, "  recommendation: add a new server")
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "workload name (required unless --request-file sets it)")
	cmd.Flags().StringSliceVar(&tags, "tag", nil, "workload tag (repeatable), e.g. storage-heavy")
	cmd.Flags().Int64Var(&minRAMMB, "min-ram-mb", 0, "minimum available memory in MiB")
	cmd.Flags().Float64Var(&minDiskGB, "min-disk-gb", 0, "minimum free disk in GiB")
	cmd.Flags().Float64Var(&maxLoadPerCore, "max-load-per-core", 0, "maximum 1-minute load per CPU core")
	cmd.Flags().BoolVar(&stateful, "stateful", false, "prefer hosts with more memory headroom")
	cmd.Flags().StringVar(&notes, "notes", "", "optional notes for the request")
	cmd.Flags().StringVar(&requestFile, "request-file", "", "JSON file containing a WorkloadRequest")

	return cmd
}

func buildWorkloadRequest(
	name string,
	tags []string,
	minRAMMB int64,
	minDiskGB float64,
	maxLoadPerCore float64,
	stateful bool,
	notes string,
	requestFile string,
) (model.WorkloadRequest, error) {
	req := model.WorkloadRequest{}
	if requestFile != "" {
		raw, err := os.ReadFile(requestFile)
		if err != nil {
			return req, fmt.Errorf("read request file: %w", err)
		}
		if err := json.Unmarshal(raw, &req); err != nil {
			return req, fmt.Errorf("parse request file: %w", err)
		}
	}

	if strings.TrimSpace(name) != "" {
		req.Name = name
	}
	if len(tags) > 0 {
		req.Tags = tags
	}
	if minRAMMB > 0 {
		req.MinMemoryFreeMB = minRAMMB
	}
	if minDiskGB > 0 {
		req.MinDiskFreeGB = minDiskGB
	}
	if maxLoadPerCore > 0 {
		req.MaxLoadPerCore = maxLoadPerCore
	}
	if stateful {
		req.Stateful = true
	}
	if strings.TrimSpace(notes) != "" {
		req.Notes = notes
	}

	if strings.TrimSpace(req.Name) == "" {
		return req, fmt.Errorf("--name is required (or set name in --request-file)")
	}
	return req, nil
}
