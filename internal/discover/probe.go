package discover

import (
	"context"
	"fmt"
	"os/exec"
	"time"

	"github.com/richardemate/fleetloom/internal/collect"
	"github.com/richardemate/fleetloom/internal/inventory"
)

// ProbeSSH attempts a quick BatchMode SSH command against each candidate.
// Failures are recorded on the candidate; they do not remove it from the draft.
func ProbeSSH(ctx context.Context, result *Result, user string, timeout time.Duration) {
	if result == nil {
		return
	}
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	if user == "" {
		user = "root"
	}

	runner := &collect.SystemSSH{Timeout: timeout}
	for i := range result.Included {
		c := &result.Included[i]
		target := inventory.SSHTarget{
			Host: c.SSHHost,
			User: user,
		}
		_, err := runner.Run(ctx, target, "true")
		ok := err == nil
		c.SSHReachable = &ok
		if err != nil {
			c.ProbeError = err.Error()
		}
	}

	servers := make([]inventory.ServerConfig, 0, len(result.Included))
	for _, c := range result.Included {
		notes := fmt.Sprintf("Discovered via Tailscale (hostname=%s, dns=%s, os=%s). Review tags/services before adopting.",
			c.Peer.HostName, c.Peer.DNSName, c.Peer.OS)
		switch {
		case c.SSHReachable != nil && *c.SSHReachable:
			notes += " SSH probe: ok."
		case c.ProbeError != "":
			notes += " SSH probe failed: " + c.ProbeError + "."
		case c.SSHReachable != nil:
			notes += " SSH probe failed."
		}
		servers = append(servers, inventory.ServerConfig{
			ID:               c.ServerID,
			Name:             displayName(c.Peer),
			SSH:              inventory.SSHTarget{Host: c.SSHHost},
			Tags:             []string{},
			ExpectedServices: []string{},
			Notes:            notes,
			Enabled:          true,
		})
	}
	result.Draft.Servers = servers
}

// ProbeAvailable reports whether an ssh binary exists.
func ProbeAvailable() bool {
	_, err := exec.LookPath("ssh")
	return err == nil
}
