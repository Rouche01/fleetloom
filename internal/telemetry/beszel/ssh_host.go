package beszel

import (
	"bytes"
	"os/exec"
	"strings"
	"time"
)

const sshGTimeout = 3 * time.Second

// DefaultSSHHostResolver runs `ssh -G <alias>` locally and returns the
// configured HostName. It does not open a remote connection. On any error
// it returns "".
func DefaultSSHHostResolver(sshHost string) string {
	sshHost = strings.TrimSpace(sshHost)
	if sshHost == "" {
		return ""
	}
	cmd := exec.Command("ssh", "-G", sshHost)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = nil
	done := make(chan error, 1)
	go func() { done <- cmd.Run() }()
	select {
	case err := <-done:
		if err != nil {
			return ""
		}
	case <-time.After(sshGTimeout):
		_ = cmd.Process.Kill()
		return ""
	}
	return parseSSHGHostname(out.String())
}

func parseSSHGHostname(out string) string {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		const prefix = "hostname "
		if len(line) >= len(prefix) && strings.EqualFold(line[:len(prefix)], prefix) {
			return strings.TrimSpace(line[len(prefix):])
		}
	}
	return ""
}
