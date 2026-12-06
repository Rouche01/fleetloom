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
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func newTelemetryCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "telemetry",
		Short: "Optional metrics Hub login (Beszel) for fact enrichment",
		Long: `Connect Fleetloom to an optional metrics Hub so status/place can use short historical windows.

Secrets are stored under ~/.config/fleetloom/ (mode 0600), never in servers.json.
MCP inherits the same file via the CLI — no Hub password required in mcp.json.

v1 provider: beszel. With only one provider registered, login skips a chooser.`,
	}
	cmd.AddCommand(newTelemetryLoginCmd())
	cmd.AddCommand(newTelemetryLogoutCmd())
	cmd.AddCommand(newTelemetryStatusCmd())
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
	fmt.Fprintln(cmd.OutOrStdout(), "Map hosts in servers.json with optional telemetry.provider / telemetry.system, or rely on name auto-match.")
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
