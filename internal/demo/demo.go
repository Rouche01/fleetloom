// Package demo provides a bundled offline fleet for CLI --demo mode.
package demo

import (
	"context"
	"embed"
	"fmt"
	"time"

	"github.com/Rouche01/fleetloom/internal/app"
	"github.com/Rouche01/fleetloom/internal/collect"
	"github.com/Rouche01/fleetloom/internal/diagnose"
	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/telemetry"
)

//go:embed fixtures/demo-inventory.json fixtures/remote_vps1.txt fixtures/remote_home.txt fixtures/remote_diagnose_vps1.txt
var fixtures embed.FS

const (
	banner = "demo mode: bundled sample fleet (no SSH)"
)

// Banner is printed on stderr when --demo is active.
func Banner() string {
	return banner
}

type fixtureRunner struct {
	out map[string]string
}

func (f *fixtureRunner) Run(_ context.Context, target inventory.SSHTarget, _ string) (string, error) {
	raw, ok := f.out[target.Host]
	if !ok {
		return "", fmt.Errorf("demo fixture missing for host %q", target.Host)
	}
	return raw, nil
}

// NewApp returns an App that serves the embedded sample inventory and remote
// probe fixtures. It never opens SSH connections.
func NewApp() (*app.App, error) {
	rawInv, err := fixtures.ReadFile("fixtures/demo-inventory.json")
	if err != nil {
		return nil, fmt.Errorf("demo inventory: %w", err)
	}
	inv, err := inventory.Parse(rawInv)
	if err != nil {
		return nil, fmt.Errorf("demo inventory: %w", err)
	}

	sovg, err := fixtures.ReadFile("fixtures/remote_vps1.txt")
	if err != nil {
		return nil, fmt.Errorf("demo fixture vps-1: %w", err)
	}
	home, err := fixtures.ReadFile("fixtures/remote_home.txt")
	if err != nil {
		return nil, fmt.Errorf("demo fixture home-box: %w", err)
	}
	diagVPS, err := fixtures.ReadFile("fixtures/remote_diagnose_vps1.txt")
	if err != nil {
		return nil, fmt.Errorf("demo diagnose fixture vps-1: %w", err)
	}

	return &app.App{
		Inventory:          inv,
		TelemetryProviders: []telemetry.Provider{}, // offline demo: never call a real Hub
		Collector: &collect.Collector{
			Runner: &fixtureRunner{out: map[string]string{
				"vps-1":    string(sovg),
				"home-box": string(home),
			}},
			Cache: collect.NewCache(0),
			Now:   func() time.Time { return time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC) },
		},
		DiagnosePuller: &diagnose.Puller{
			Runner: &fixtureRunner{out: map[string]string{
				"vps-1": string(diagVPS),
			}},
		},
	}, nil
}

// SampleWorkload is used by `place --demo` when the user omits workload flags.
func SampleWorkload() model.WorkloadRequest {
	return model.WorkloadRequest{
		Name:            "tokenledger",
		Tags:            []string{"cpu-heavy", "internal-only"},
		MinMemoryFreeMB: 2048,
		MinDiskFreeGB:   20,
		Notes:           "Bundled demo workload (TokenLedger-style Next.js + SQLite).",
	}
}

// SampleSystemdWorkload is a docs/demo example for opt-in systemd placement
// against the bundled fleet. Required internal-only + anti-affinity vs
// home-box jobsync.service → NeedsNewServer (illustrates unit anti-affinity).
// Not used by place --demo defaults — pass --runtime systemd explicitly.
func SampleSystemdWorkload() model.WorkloadRequest {
	return model.WorkloadRequest{
		Name:                 "relay-os-worker",
		Runtime:              model.RuntimeSystemd,
		Tags:                 []string{"internal-only"},
		RequiredTags:         []string{"internal-only"},
		MinMemoryFreeMB:      512,
		AntiAffinityServices: []string{"jobsync"},
		Notes:                "Bundled demo systemd placement (advisory only — no remote enable).",
	}
}
