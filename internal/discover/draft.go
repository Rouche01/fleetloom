package discover

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/richardemate/fleetloom/internal/inventory"
)

var nonID = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// Options control which Tailscale peers become draft inventory servers.
type Options struct {
	OnlineOnly     bool
	LinuxOnly      bool
	RequireSSHKeys bool
	IncludeSelf    bool
}

// DefaultOptions matches the planned discover defaults.
func DefaultOptions() Options {
	return Options{
		OnlineOnly:     true,
		LinuxOnly:      true,
		RequireSSHKeys: false,
		IncludeSelf:    false,
	}
}

// Candidate is a peer selected for the draft inventory.
type Candidate struct {
	Peer         Peer   `json:"peer"`
	ServerID     string `json:"serverId"`
	SSHHost      string `json:"sshHost"`
	SSHReachable *bool  `json:"sshReachable,omitempty"`
	ProbeError   string `json:"probeError,omitempty"`
}

// SkippedPeer explains why a peer was not drafted.
type SkippedPeer struct {
	HostName string `json:"hostName"`
	DNSName  string `json:"dnsName,omitempty"`
	OS       string `json:"os,omitempty"`
	Reason   string `json:"reason"`
}

// Result is a reviewable discover output.
type Result struct {
	Draft    inventory.Inventory `json:"draft"`
	Included []Candidate         `json:"included"`
	Skipped  []SkippedPeer       `json:"skipped"`
	Summary  string              `json:"summary"`
}

// BuildDraft filters peers and creates a starter inventory document.
func BuildDraft(peers []Peer, opts Options) Result {
	included := make([]Candidate, 0)
	skipped := make([]SkippedPeer, 0)
	seenIDs := map[string]int{}

	for _, peer := range peers {
		if reason := skipReason(peer, opts); reason != "" {
			skipped = append(skipped, SkippedPeer{
				HostName: peer.HostName,
				DNSName:  peer.DNSName,
				OS:       peer.OS,
				Reason:   reason,
			})
			continue
		}

		id := uniqueID(sanitizeID(preferName(peer)), seenIDs)
		host := preferSSHHost(peer)
		included = append(included, Candidate{
			Peer:     peer,
			ServerID: id,
			SSHHost:  host,
		})
	}

	servers := make([]inventory.ServerConfig, 0, len(included))
	for _, c := range included {
		notes := fmt.Sprintf("Discovered via Tailscale (hostname=%s, dns=%s, os=%s). Review tags/services before adopting.",
			c.Peer.HostName, c.Peer.DNSName, c.Peer.OS)
		if c.SSHReachable != nil {
			if *c.SSHReachable {
				notes += " SSH probe: ok."
			} else if c.ProbeError != "" {
				notes += " SSH probe failed: " + c.ProbeError + "."
			} else {
				notes += " SSH probe failed."
			}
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

	minDisk := 15.0
	minMem := 1024.0
	maxLoad := 0.85
	maxDiskPct := 85.0

	draft := inventory.Inventory{
		Version: 1,
		Defaults: &inventory.InventoryDefaults{
			SSHUser: "root",
			Constraints: inventory.ResourceConstraints{
				MinDiskFreeGb:      &minDisk,
				MinMemoryFreeMb:    &minMem,
				MaxCpuLoadPerCore:  &maxLoad,
				MaxDiskUsedPercent: &maxDiskPct,
			},
		},
		Servers: servers,
	}

	summary := fmt.Sprintf("Discovered %d candidate server(s); skipped %d peer(s). Review tags before adopting.",
		len(included), len(skipped))

	return Result{
		Draft:    draft,
		Included: included,
		Skipped:  skipped,
		Summary:  summary,
	}
}

func skipReason(peer Peer, opts Options) string {
	if peer.Self && !opts.IncludeSelf {
		return "self device"
	}
	if opts.OnlineOnly && !peer.Online {
		return "offline"
	}
	if opts.LinuxOnly && !strings.EqualFold(peer.OS, "linux") {
		return fmt.Sprintf("os %q (linux-only filter)", peer.OS)
	}
	if opts.RequireSSHKeys && len(peer.SSHHostKeys) == 0 {
		return "no Tailscale SSH host keys advertised"
	}
	if preferSSHHost(peer) == "" {
		return "missing hostname/dns name"
	}
	return ""
}

func preferName(peer Peer) string {
	if short := MagicDNSShortName(peer.DNSName); short != "" {
		return short
	}
	return peer.HostName
}

func preferSSHHost(peer Peer) string {
	if short := MagicDNSShortName(peer.DNSName); short != "" {
		return short
	}
	return strings.TrimSpace(peer.HostName)
}

func displayName(peer Peer) string {
	if peer.HostName != "" {
		return peer.HostName
	}
	return preferName(peer)
}

func sanitizeID(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "server"
	}
	id := nonID.ReplaceAllString(raw, "-")
	id = strings.Trim(id, "-._")
	if id == "" {
		return "server"
	}
	if matched, _ := regexp.MatchString(`(?i)^[a-z0-9]`, id); !matched {
		id = "s-" + id
	}
	return id
}

func uniqueID(base string, seen map[string]int) string {
	key := strings.ToLower(base)
	n := seen[key]
	seen[key] = n + 1
	if n == 0 {
		return base
	}
	return fmt.Sprintf("%s-%d", base, n+1)
}
