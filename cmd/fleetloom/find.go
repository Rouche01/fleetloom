package main

import (
	"context"
	"fmt"
	"io"

	"github.com/Rouche01/fleetloom/internal/app"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/spf13/cobra"
)

func newFindCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "find <query>",
		Short: "Find a service across the fleet",
		Long:  "Locate containers/services by name, image, Compose project, expected service, or published port.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a := app.NewWithCacheTTL(inventoryPath, cacheDuration())
			result, err := a.Find(context.Background(), args[0])
			if err != nil {
				return err
			}
			return writeFind(cmd.OutOrStdout(), result)
		},
	}
}

func writeFind(out io.Writer, result *model.FindResult) error {
	return writePayload(out, result.Summary, result, func(w io.Writer) {
		if len(result.Matches) == 0 {
			return
		}
		headers := []string{"host", "type", "match"}
		rows := make([][]string, 0, len(result.Matches))
		for _, m := range result.Matches {
			rows = append(rows, []string{m.HostName, m.MatchType, m.Match})
		}
		switch effectiveFormat() {
		case "markdown":
			writeMarkdownTable(w, headers, rows)
		case "table":
			writeTable(w, headers, rows)
		default:
			for _, m := range result.Matches {
				fmt.Fprintf(w, "  - %s [%s] %s\n", m.HostName, m.MatchType, m.Match)
			}
		}
	})
}
