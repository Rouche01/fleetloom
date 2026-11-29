package main

import (
	"fmt"

	"github.com/richardemate/fleetloom/internal/inventory"
	"github.com/spf13/cobra"
)

func newInitCmd() *cobra.Command {
	var (
		path  string
		force bool
	)

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Create a starter servers inventory file",
		Long: `Write a starter servers.json for packaged CLI users.

Default path: ~/.config/fleetloom/servers.json
Refuses to overwrite an existing file unless --force is set.

After init, edit ssh.host / tags, or merge hosts from:
  fleetloom discover --write discovered.servers.json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			written, err := inventory.WriteStarterInventory(inventory.InitOptions{
				Path:  path,
				Force: force,
			})
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Wrote starter inventory to %s\n", written)
			fmt.Fprintln(out, "Next:")
			fmt.Fprintln(out, "  1. Edit ssh.host values to your Tailscale MagicDNS names or SSH aliases")
			fmt.Fprintln(out, "  2. Set tags / expectedServices")
			fmt.Fprintf(out, "  3. Run: fleetloom status -i %s\n", written)
			fmt.Fprintln(out, "  4. Optional: fleetloom discover --write discovered.servers.json")
			return nil
		},
	}

	cmd.Flags().StringVar(&path, "path", "", "inventory file to create (default: ~/.config/fleetloom/servers.json)")
	cmd.Flags().BoolVar(&force, "force", false, "overwrite an existing inventory file")

	return cmd
}
