package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Rouche01/fleetloom/internal/discover"
	"github.com/spf13/cobra"
)

func newDiscoverCmd() *cobra.Command {
	var (
		writePath      string
		force          bool
		probeSSH       bool
		sshUser        string
		includeOffline bool
		includeAllOS   bool
		includeSelf    bool
		requireSSHKeys bool
	)

	cmd := &cobra.Command{
		Use:   "discover",
		Short: "Draft inventory from Tailscale peers",
		Long: `Discover likely workload hosts from Tailscale and emit a reviewable inventory draft.

By default this prints a human summary. Use --write to save a draft JSON file.
Never silently overwrites servers.json — writing that path requires --force.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := discover.DefaultOptions()
			opts.OnlineOnly = !includeOffline
			opts.LinuxOnly = !includeAllOS
			opts.IncludeSelf = includeSelf
			opts.RequireSSHKeys = requireSSHKeys

			svc := discover.New()
			result, err := svc.Run(context.Background(), opts, probeSSH, sshUser, 8*time.Second)
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if effectiveFormat() == "json" {
				if err := writeJSON(out, result); err != nil {
					return err
				}
			} else {
				writeHumanSummary(out, result.Summary)
				if len(result.Included) > 0 {
					fmt.Fprintln(out, "Candidates:")
					for _, c := range result.Included {
						line := fmt.Sprintf("  - %s  ssh=%s  os=%s", c.ServerID, c.SSHHost, c.Peer.OS)
						if c.SSHReachable != nil {
							if *c.SSHReachable {
								line += "  sshProbe=ok"
							} else {
								line += "  sshProbe=fail"
							}
						}
						fmt.Fprintln(out, line)
					}
				}
				if len(result.Skipped) > 0 {
					fmt.Fprintln(out, "Skipped:")
					for _, s := range result.Skipped {
						name := s.HostName
						if name == "" {
							name = s.DNSName
						}
						fmt.Fprintf(out, "  - %s (%s)\n", name, s.Reason)
					}
				}
			}

			if writePath == "" {
				if effectiveFormat() != "json" {
					fmt.Fprintln(out, "Tip: write a draft with --write discovered.servers.json (review before replacing servers.json).")
				}
				return nil
			}
			return writeDiscoverDraft(writePath, force, result)
		},
	}

	cmd.Flags().StringVar(&writePath, "write", "", "write draft inventory JSON to this path")
	cmd.Flags().BoolVar(&force, "force", false, "allow overwriting an existing file (required to write servers.json)")
	cmd.Flags().BoolVar(&probeSSH, "probe-ssh", false, "probe SSH reachability for candidates (user defaults to root)")
	cmd.Flags().StringVar(&sshUser, "ssh-user", "root", "SSH user for --probe-ssh")
	cmd.Flags().BoolVar(&includeOffline, "include-offline", false, "include offline Tailscale peers")
	cmd.Flags().BoolVar(&includeAllOS, "include-all-os", false, "include non-linux peers")
	cmd.Flags().BoolVar(&includeSelf, "include-self", false, "include this device")
	cmd.Flags().BoolVar(&requireSSHKeys, "require-ssh-keys", false, "only include peers advertising Tailscale SSH host keys")

	cmd.AddCommand(newDiscoverUnitsCmd())
	return cmd
}

func writeDiscoverDraft(path string, force bool, result discover.Result) error {
	clean := filepath.Clean(path)
	base := strings.ToLower(filepath.Base(clean))
	if base == "servers.json" && !force {
		return fmt.Errorf("refusing to write %s without --force (review the draft path first)", path)
	}
	if _, err := os.Stat(clean); err == nil && !force {
		return fmt.Errorf("refusing to overwrite existing file %s without --force", path)
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(clean), 0o755); err != nil && filepath.Dir(clean) != "." {
		return fmt.Errorf("create parent dir: %w", err)
	}

	raw, err := json.MarshalIndent(result.Draft, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := os.WriteFile(clean, raw, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "Wrote draft inventory to %s\n", clean)
	fmt.Fprintln(os.Stdout, "Next: edit tags/expectedServices, then copy or merge into your active servers.json.")
	return nil
}
