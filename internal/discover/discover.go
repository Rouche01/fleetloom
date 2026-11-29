package discover

import (
	"context"
	"fmt"
	"time"
)

// Service discovers Tailscale peers and builds a reviewable inventory draft.
type Service struct {
	Status StatusRunner
}

// New creates a discover service using the system tailscale binary.
func New() *Service {
	return &Service{Status: &SystemTailscale{}}
}

// Run loads Tailscale status, filters peers, and optionally probes SSH.
func (s *Service) Run(ctx context.Context, opts Options, probeSSH bool, sshUser string, probeTimeout time.Duration) (Result, error) {
	runner := s.Status
	if runner == nil {
		runner = &SystemTailscale{}
	}
	raw, err := runner.StatusJSON(ctx)
	if err != nil {
		return Result{}, err
	}
	peers, err := ParseStatusJSON(raw)
	if err != nil {
		return Result{}, err
	}
	if len(peers) == 0 {
		return Result{}, fmt.Errorf("no Tailscale peers found in status output")
	}

	result := BuildDraft(peers, opts)
	if probeSSH {
		ProbeSSH(ctx, &result, sshUser, probeTimeout)
		reachable := 0
		for _, c := range result.Included {
			if c.SSHReachable != nil && *c.SSHReachable {
				reachable++
			}
		}
		result.Summary = fmt.Sprintf(
			"Discovered %d candidate server(s) (%d SSH-reachable); skipped %d peer(s). Review tags before adopting.",
			len(result.Included), reachable, len(result.Skipped),
		)
	}
	return result, nil
}
