package main

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/Rouche01/fleetloom/internal/app"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/spf13/cobra"
)

func newCompareCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "compare <server-id> <server-id> [server-id...]",
		Short: "Compare hosts side by side",
		Long:  "Compare capacity, headroom, tags, and active stacks across two or more servers.",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			a := app.NewWithCacheTTL(inventoryPath, cacheDuration())
			result, err := a.Compare(context.Background(), args)
			if err != nil {
				return err
			}
			return writeCompare(cmd.OutOrStdout(), result)
		},
	}
}

func writeCompare(out io.Writer, result *model.CompareResult) error {
	return writePayload(out, result.Summary, result, func(w io.Writer) {
		headers := []string{"host", "reachable", "memMiB", "diskGiB", "cores", "load1", "cpuPsi", "containers", "stacks"}
		rows := make([][]string, 0, len(result.Hosts))
		for _, h := range result.Hosts {
			cpuPsi := "-"
			if psi := h.CPUPSI; psi != nil {
				cpuPsi = fmt.Sprintf("%.1f/%.1f", psi.SomeAvg10, psi.SomeAvg60)
			}
			rows = append(rows, []string{
				h.Name,
				strconv.FormatBool(h.Reachable),
				strconv.FormatInt(h.MemoryAvailMB, 10),
				fmt.Sprintf("%.1f", h.DiskFreeGB),
				strconv.Itoa(h.CPUCores),
				fmt.Sprintf("%.2f", h.Load1),
				cpuPsi,
				strconv.Itoa(h.ContainerCount),
				strings.Join(h.ActiveStacks, ","),
			})
		}
		switch effectiveFormat() {
		case "markdown":
			writeMarkdownTable(w, headers, rows)
		case "table":
			writeTable(w, headers, rows)
		default:
			writeTable(w, headers, rows)
		}
	})
}
