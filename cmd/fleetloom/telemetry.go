package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/telemetry"
	"github.com/Rouche01/fleetloom/internal/telemetry/beszel"
	"github.com/Rouche01/fleetloom/internal/ui"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func newTelemetryCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "telemetry",
		Short: "Optional metrics Hub login and inventory mapping (Beszel)",
		Long: `Connect Fleetloom to an optional metrics Hub so status/place can use short historical windows.

Secrets are stored under ~/.config/fleetloom/ (mode 0600), never in servers.json.
MCP inherits the same file via the CLI — no Hub password required in mcp.json.

Use "telemetry map" to see how inventory hosts link to Hub systems (no SSH poll).

v1 provider: beszel. With only one provider registered, login skips a chooser.`,
	}
	cmd.AddCommand(newTelemetryLoginCmd())
	cmd.AddCommand(newTelemetryLogoutCmd())
	cmd.AddCommand(newTelemetryStatusCmd())
	cmd.AddCommand(newTelemetryMapCmd())
	return cmd
}

func newTelemetryLoginCmd() *cobra.Command {
	var (
		provider string
		url      string
		email    string
		password string
	)

	cmd := &cobra.Command{
		Use:   "login",
		Short: "Authenticate to a telemetry Hub and save local credentials",
		Long: `Verify Hub credentials and write ~/.config/fleetloom/telemetry.<provider>.json (0600).

Flags may supply fields non-interactively; missing values are prompted when stdin is a TTY.
Environment overrides (FLEETLOOM_BESZEL_*) still win at runtime over the saved file.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			name, err := telemetry.ResolveLoginProvider(provider)
			if err != nil {
				return err
			}
			switch name {
			case inventory.TelemetryProviderBeszel:
				return runBeszelLogin(cmd, url, email, password)
			default:
				return fmt.Errorf("login not implemented for provider %q", name)
			}
		},
	}

	cmd.Flags().StringVar(&provider, "provider", "", "telemetry provider (default: sole registered provider, currently beszel)")
	cmd.Flags().StringVar(&url, "url", "", "Hub base URL (Beszel)")
	cmd.Flags().StringVar(&email, "email", "", "Hub user email (Beszel)")
	cmd.Flags().StringVar(&password, "password", "", "Hub user password (Beszel); prefer a prompt when possible")
	return cmd
}

func newTelemetryLogoutCmd() *cobra.Command {
	var provider string
	cmd := &cobra.Command{
		Use:   "logout",
		Short: "Remove saved telemetry Hub credentials",
		RunE: func(cmd *cobra.Command, args []string) error {
			name, err := telemetry.ResolveLoginProvider(provider)
			if err != nil {
				return err
			}
			switch name {
			case inventory.TelemetryProviderBeszel:
				store := beszel.CredsStore{}
				path, err := store.Path()
				if err != nil {
					return err
				}
				if err := store.Clear(); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Removed Beszel Hub credentials (%s)\n", path)
				return nil
			default:
				return fmt.Errorf("logout not implemented for provider %q", name)
			}
		},
	}
	cmd.Flags().StringVar(&provider, "provider", "", "telemetry provider (default: sole registered provider, currently beszel)")
	return cmd
}

func newTelemetryStatusCmd() *cobra.Command {
	var provider string
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show whether telemetry Hub credentials are configured",
		RunE: func(cmd *cobra.Command, args []string) error {
			name, err := telemetry.ResolveLoginProvider(provider)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			switch name {
			case inventory.TelemetryProviderBeszel:
				store := beszel.CredsStore{}
				path, _ := store.Path()
				creds, enabled, err := store.Resolve()
				if err != nil {
					return err
				}
				if !enabled {
					fmt.Fprintln(out, "Beszel telemetry: off (no Hub URL in creds file or env)")
					fmt.Fprintf(out, "  login: fleetloom telemetry login\n")
					fmt.Fprintf(out, "  file:  %s\n", path)
					return nil
				}
				src := "env and/or file"
				if _, err := store.Load(); err == nil {
					src = "file (+ env overrides if set)"
				} else {
					src = "environment only"
				}
				fmt.Fprintln(out, "Beszel telemetry: configured")
				fmt.Fprintf(out, "  url:   %s\n", creds.URL)
				if creds.Email != "" {
					fmt.Fprintf(out, "  email: %s\n", creds.Email)
				}
				fmt.Fprintf(out, "  source: %s\n", src)
				fmt.Fprintf(out, "  file:   %s\n", path)
				return nil
			default:
				return fmt.Errorf("status not implemented for provider %q", name)
			}
		},
	}
	cmd.Flags().StringVar(&provider, "provider", "", "telemetry provider (default: sole registered provider, currently beszel)")
	return cmd
}

func newTelemetryMapCmd() *cobra.Command {
	var (
		provider string
		apply    bool
		dryRun   bool
	)
	cmd := &cobra.Command{
		Use:   "map",
		Short: "Show inventory ↔ Hub system mapping (no SSH)",
		Long: `List how each inventory host maps to Beszel Hub systems.

Uses Hub credentials from fleetloom telemetry login (or FLEETLOOM_BESZEL_*).
Does not SSH to hosts. Hub auth/list failures are soft: hosts are marked
hub_unavailable and the command still exits 0 when inventory loads.

When exactly one host is unmapped and one Hub system is unclaimed, the report
includes a suggested telemetry snippet. Pass --apply to write only those
suggestions into the inventory file (merge; other fields preserved). Use
--apply --dry-run to preview without writing. MCP telemetry_map stays read-only.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRun && !apply {
				return fmt.Errorf("--dry-run requires --apply")
			}
			name, err := telemetry.ResolveLoginProvider(provider)
			if err != nil {
				return err
			}
			if name != inventory.TelemetryProviderBeszel {
				return fmt.Errorf("map not implemented for provider %q", name)
			}
			report, err := buildBeszelMappingReport(cmd.Context(), inventoryPath)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()

			var applied []beszel.AppliedMapping
			if apply {
				inv, loadErr := inventory.Load(inventoryPath)
				if loadErr != nil {
					return loadErr
				}
				applied, err = beszel.ApplyReportSuggestions(inv, report)
				if err != nil {
					return err
				}
				if len(applied) == 0 {
					if effectiveFormat() == "json" {
						return writeJSON(out, mapApplyResult{
							Report:  report,
							Applied: applied,
							DryRun:  dryRun,
							Path:    inventoryPath,
						})
					}
					writeTelemetryMap(out, report)
					fmt.Fprintln(out, styleFor(out).Dim("Nothing to apply (no mapping suggestions)."))
					return nil
				}
				if !dryRun {
					if err := inventory.Save(inventoryPath, inv); err != nil {
						return err
					}
					// Refresh so text/JSON show post-apply mapping (explicit matches).
					report, err = buildBeszelMappingReport(cmd.Context(), inventoryPath)
					if err != nil {
						return err
					}
				}
			}

			if effectiveFormat() == "json" {
				if apply {
					return writeJSON(out, mapApplyResult{
						Report:  report,
						Applied: applied,
						DryRun:  dryRun,
						Path:    inventoryPath,
					})
				}
				return writeJSON(out, report)
			}
			writeTelemetryMap(out, report)
			if apply {
				writeTelemetryMapApply(out, inventoryPath, applied, dryRun)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&provider, "provider", "", "telemetry provider (default: sole registered provider, currently beszel)")
	cmd.Flags().BoolVar(&apply, "apply", false, "write suggested telemetry blocks into the inventory file")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "with --apply, show what would be written without saving")
	return cmd
}

type mapApplyResult struct {
	Report  beszel.MappingReport    `json:"report"`
	Applied []beszel.AppliedMapping `json:"applied"`
	DryRun  bool                    `json:"dryRun"`
	Path    string                  `json:"path"`
}

func buildBeszelMappingReport(ctx context.Context, invPath string) (beszel.MappingReport, error) {
	inv, err := inventory.Load(invPath)
	if err != nil {
		return beszel.MappingReport{}, err
	}
	servers := inventory.ResolveEnabledServers(inv)
	return beszel.LoadMappingReport(ctx, servers, beszel.CredsStore{}), nil
}

func writeTelemetryMap(w io.Writer, report beszel.MappingReport) {
	s := styleFor(w)
	if !report.Configured && report.HubError != "" {
		fmt.Fprintln(w, s.Warn("Beszel telemetry: credentials unreadable"))
		fmt.Fprintf(w, "  error: %s\n", s.Dim(report.HubError))
		fmt.Fprintf(w, "  fix:   fleetloom telemetry login (rewrites the creds file)\n")
	} else if !report.Configured {
		fmt.Fprintln(w, s.Warn("Beszel telemetry: off"))
		fmt.Fprintf(w, "  login: fleetloom telemetry login\n")
	} else if report.HubError != "" {
		fmt.Fprintln(w, s.Warn("Beszel telemetry: configured but Hub unreachable"))
		if report.HubURL != "" {
			fmt.Fprintf(w, "  url:   %s\n", report.HubURL)
		}
		fmt.Fprintf(w, "  error: %s\n", s.Dim(report.HubError))
	} else {
		fmt.Fprintln(w, s.Success("Beszel telemetry: configured"))
		if report.HubURL != "" {
			fmt.Fprintf(w, "  url:   %s\n", report.HubURL)
		}
		fmt.Fprintf(w, "  systems: %d\n", len(report.Systems))
	}

	fmt.Fprintln(w, s.Accent("Hosts:"))
	if len(report.Hosts) == 0 {
		fmt.Fprintln(w, s.Dim("  (no enabled inventory hosts)"))
	}
	var suggestions []beszel.MappedHost
	for _, h := range report.Hosts {
		label := h.Name
		if label == "" {
			label = h.ServerID
		}
		state := colorMapState(s, h.State)
		line := fmt.Sprintf("  - [%s] %s", state, s.Bold(label))
		if h.Name != "" && h.Name != h.ServerID {
			line += fmt.Sprintf(" (%s)", h.ServerID)
		}
		if h.Match != "" && h.Match != "none" && h.State == beszel.StateMapped {
			line += fmt.Sprintf(" via %s", h.Match)
		}
		if h.SystemName != "" || h.SystemID != "" {
			sys := h.SystemName
			if sys == "" {
				sys = h.SystemID
			}
			line += fmt.Sprintf(" → %s", sys)
		}
		fmt.Fprintln(w, line)
		if h.Reason != "" {
			fmt.Fprintf(w, "      %s\n", s.Dim(h.Reason))
		}
		if h.Suggestion != "" {
			suggestions = append(suggestions, h)
		}
	}

	if len(suggestions) > 0 {
		fmt.Fprintln(w, s.Accent("Suggestions (use --apply to write; MCP stays read-only):"))
		for _, h := range suggestions {
			fmt.Fprintf(w, "  %s:\n", s.Bold(h.ServerID))
			fmt.Fprintf(w, "    %s\n", h.Suggestion)
		}
	}
}

func writeTelemetryMapApply(w io.Writer, path string, applied []beszel.AppliedMapping, dryRun bool) {
	s := styleFor(w)
	if dryRun {
		fmt.Fprintln(w, s.Accent("Would apply (dry-run; not written):"))
	} else {
		fmt.Fprintln(w, s.Success("Applied:"))
	}
	fmt.Fprintf(w, "  path: %s\n", path)
	for _, a := range applied {
		fmt.Fprintf(w, "  - %s → telemetry.system=%q\n", s.Bold(a.ServerID), a.System)
	}
}

func colorMapState(s ui.Style, state string) string {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case beszel.StateMapped:
		return s.Success(state)
	case beszel.StateUnmapped, beszel.StateSkipped, beszel.StateHubUnavailable:
		return s.Warn(state)
	case beszel.StateConflict:
		return s.Error(state)
	default:
		return colorStatus(s, state)
	}
}

func runBeszelLogin(cmd *cobra.Command, url, email, password string) error {
	in := cmd.InOrStdin()
	errOut := cmd.ErrOrStderr()

	var err error
	url, err = ensurePrompt(url, "Beszel Hub URL (e.g. https://beszel.example:8090): ", in, errOut, false)
	if err != nil {
		return err
	}
	email, err = ensurePrompt(email, "Email: ", in, errOut, false)
	if err != nil {
		return err
	}
	password, err = ensurePrompt(password, "Password: ", in, errOut, true)
	if err != nil {
		return err
	}

	store := beszel.CredsStore{}
	path, err := beszel.Login(context.Background(), store, beszel.Creds{
		Provider: inventory.TelemetryProviderBeszel,
		URL:      url,
		Email:    email,
		Password: password,
	}, beszel.LoginOptions{})
	if err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Logged in to Beszel Hub.\nCredentials saved to %s (mode 0600).\n", path)
	fmt.Fprintln(cmd.OutOrStdout(), "Map hosts with fleetloom telemetry map, or set servers[].telemetry.system / rely on name auto-match.")
	return nil
}

func ensurePrompt(value, prompt string, in io.Reader, errOut io.Writer, secret bool) (string, error) {
	value = strings.TrimSpace(value)
	if value != "" {
		return value, nil
	}
	if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		fmt.Fprint(errOut, prompt)
		if secret {
			raw, err := term.ReadPassword(int(f.Fd()))
			fmt.Fprintln(errOut)
			if err != nil {
				return "", fmt.Errorf("read password: %w", err)
			}
			value = strings.TrimSpace(string(raw))
		} else {
			line, err := bufio.NewReader(in).ReadString('\n')
			if err != nil && len(strings.TrimSpace(line)) == 0 {
				return "", fmt.Errorf("read input: %w", err)
			}
			value = strings.TrimSpace(line)
		}
		if value == "" {
			return "", fmt.Errorf("value required")
		}
		return value, nil
	}
	// Non-TTY stdin: try /dev/tty for interactive prompts (common when piping).
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err == nil {
		defer tty.Close()
		if term.IsTerminal(int(tty.Fd())) {
			fmt.Fprint(errOut, prompt)
			if secret {
				raw, err := term.ReadPassword(int(tty.Fd()))
				fmt.Fprintln(errOut)
				if err != nil {
					return "", fmt.Errorf("read password: %w", err)
				}
				value = strings.TrimSpace(string(raw))
			} else {
				line, err := bufio.NewReader(tty).ReadString('\n')
				if err != nil && len(strings.TrimSpace(line)) == 0 {
					return "", fmt.Errorf("read input: %w", err)
				}
				value = strings.TrimSpace(line)
			}
			if value == "" {
				return "", fmt.Errorf("value required")
			}
			return value, nil
		}
	}
	return "", fmt.Errorf("missing required field (pass --url/--email/--password or run in a terminal)")
}
