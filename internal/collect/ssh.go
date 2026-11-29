package collect

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"time"

	"github.com/richardemate/fleetloom/internal/inventory"
)

// Runner executes a remote command against an SSH target.
type Runner interface {
	Run(ctx context.Context, target inventory.SSHTarget, command string) (string, error)
}

// SystemSSH invokes the system ssh binary so Tailscale/~/.ssh/config aliases work.
type SystemSSH struct {
	Binary  string
	Timeout time.Duration
}

// Run builds ssh argv for the target and returns combined stdout.
func (s *SystemSSH) Run(ctx context.Context, target inventory.SSHTarget, command string) (string, error) {
	binary := s.Binary
	if binary == "" {
		binary = "ssh"
	}
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	args := []string{
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=10",
		"-o", "StrictHostKeyChecking=accept-new",
	}
	if target.Port != nil {
		args = append(args, "-p", strconv.Itoa(*target.Port))
	}
	if target.IdentityFile != "" {
		args = append(args, "-i", target.IdentityFile)
	}

	dest := target.Host
	if target.User != "" {
		dest = target.User + "@" + target.Host
	}
	args = append(args, dest, command)

	cmd := exec.CommandContext(runCtx, binary, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		detail := stderr.String()
		if detail == "" {
			detail = err.Error()
		}
		if runCtx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("ssh timeout to %s: %s", dest, detail)
		}
		return "", fmt.Errorf("ssh to %s failed: %s", dest, detail)
	}
	return stdout.String(), nil
}
