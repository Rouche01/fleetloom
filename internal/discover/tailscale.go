package discover

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Peer is the subset of tailscale status --json we need.
type Peer struct {
	HostName    string
	DNSName     string
	OS          string
	Online      bool
	SSHHostKeys []string
	Self        bool
}

type statusJSON struct {
	Self *peerJSON            `json:"Self"`
	Peer map[string]*peerJSON `json:"Peer"`
}

type peerJSON struct {
	HostName    string   `json:"HostName"`
	DNSName     string   `json:"DNSName"`
	OS          string   `json:"OS"`
	Online      bool     `json:"Online"`
	SSHHostKeys []string `json:"sshHostKeys"`
}

// StatusRunner loads Tailscale status JSON.
type StatusRunner interface {
	StatusJSON(ctx context.Context) ([]byte, error)
}

// SystemTailscale runs `tailscale status --json`.
type SystemTailscale struct {
	Binary  string
	Timeout time.Duration
}

func (s *SystemTailscale) StatusJSON(ctx context.Context) ([]byte, error) {
	binary := s.Binary
	if binary == "" {
		binary = "tailscale"
	}
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, binary, "status", "--json")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = err.Error()
		}
		return nil, fmt.Errorf("tailscale status --json failed: %s", detail)
	}
	return stdout.Bytes(), nil
}

// ParseStatusJSON converts Tailscale status output into peers (including Self).
func ParseStatusJSON(raw []byte) ([]Peer, error) {
	var status statusJSON
	if err := json.Unmarshal(raw, &status); err != nil {
		return nil, fmt.Errorf("parse tailscale status JSON: %w", err)
	}

	out := make([]Peer, 0, 1+len(status.Peer))
	if status.Self != nil {
		out = append(out, peerFromJSON(status.Self, true))
	}
	for _, p := range status.Peer {
		if p == nil {
			continue
		}
		out = append(out, peerFromJSON(p, false))
	}
	return out, nil
}

func peerFromJSON(p *peerJSON, self bool) Peer {
	return Peer{
		HostName:    strings.TrimSpace(p.HostName),
		DNSName:     strings.TrimSuffix(strings.TrimSpace(p.DNSName), "."),
		OS:          strings.TrimSpace(p.OS),
		Online:      p.Online,
		SSHHostKeys: append([]string(nil), p.SSHHostKeys...),
		Self:        self,
	}
}

// MagicDNSShortName returns the first DNS label, e.g. home-thinkpad.
func MagicDNSShortName(dnsName string) string {
	dnsName = strings.TrimSuffix(strings.TrimSpace(dnsName), ".")
	if dnsName == "" {
		return ""
	}
	if i := strings.IndexByte(dnsName, '.'); i >= 0 {
		return dnsName[:i]
	}
	return dnsName
}
