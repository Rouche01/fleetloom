package inventory

import "strings"

// Well-known capability / role tags for placement and summaries.
var KnownServerTags = map[string]struct{}{
	"storage-heavy": {},
	"cpu-heavy":     {},
	"memory-heavy":  {},
	"public-apps":   {},
	"internal-only": {},
	"gpu":           {},
}

// Policy rule types.
const (
	PolicyForbidHostTags = "forbid_host_tags"
	PolicyAntiAffinity   = "anti_affinity"
)

// ResourceConstraints are headroom thresholds for the placement engine.
// Nil pointer fields mean "unset" so defaults can merge cleanly.
type ResourceConstraints struct {
	MinDiskFreeGb      *float64 `json:"minDiskFreeGb,omitempty"`
	MinMemoryFreeMb    *float64 `json:"minMemoryFreeMb,omitempty"`
	MaxCpuLoadPerCore  *float64 `json:"maxCpuLoadPerCore,omitempty"`
	MaxDiskUsedPercent *float64 `json:"maxDiskUsedPercent,omitempty"`
}

// SSHTarget describes how Fleetloom reaches a host.
// Prefer SSH config / Tailscale aliases in Host over raw IPs.
type SSHTarget struct {
	Host         string `json:"host"`
	User         string `json:"user,omitempty"`
	Port         *int   `json:"port,omitempty"`
	IdentityFile string `json:"identityFile,omitempty"`
}

// DeployProfile pins host deployment conventions when auto-detection is ambiguous.
type DeployProfile struct {
	StacksDir    string `json:"stacksDir,omitempty"`
	Proxy        string `json:"proxy,omitempty"`
	ProxyNetwork string `json:"proxyNetwork,omitempty"`
	DomainSuffix string `json:"domainSuffix,omitempty"`
	Notes        string `json:"notes,omitempty"`
}

// Telemetry provider ids accepted in inventory (v1: Beszel Hub only).
const TelemetryProviderBeszel = "beszel"

// KnownTelemetryProviders is the controlled set of telemetry.provider values.
var KnownTelemetryProviders = map[string]struct{}{
	TelemetryProviderBeszel: {},
}

// TelemetryConfig maps a host to an optional external metrics provider.
// Secrets stay in env; this block only names the provider and provider-native system id.
type TelemetryConfig struct {
	Provider string `json:"provider"`
	System   string `json:"system,omitempty"`
}

// UnitListenProbe checks that host:port is listening (status poll uses ss ports).
type UnitListenProbe struct {
	Host string `json:"host,omitempty"`
	Port int    `json:"port"`
}

// UnitLiveness is optional app-responsiveness intent for an expected unit.
type UnitLiveness struct {
	// JournalUnit overrides which unit's journal to read (defaults to ExpectedUnit.Unit).
	JournalUnit string `json:"journalUnit,omitempty"`
	// MustMatchWithin is a Go duration string (e.g. "15m") for journal freshness.
	MustMatchWithin string `json:"mustMatchWithin,omitempty"`
	// Prefixes are stable log markers the app emits (e.g. "[ops]").
	Prefixes []string `json:"prefixes,omitempty"`
	// Patterns are additional substrings (kept small; prefer prefixes).
	Patterns []string `json:"patterns,omitempty"`
	// Profile selects a built-in prefix pack (e.g. "generic-heartbeat").
	Profile string `json:"profile,omitempty"`
	// Listen requires a TCP listen on host:port (host optional; port checked via ss).
	Listen *UnitListenProbe `json:"listen,omitempty"`
}

// UnitDiagnose declares app log prefixes/hints for diagnose (not Go catalog IDs).
type UnitDiagnose struct {
	// Prefixes are stable log markers (e.g. "[telegram-adapter]").
	Prefixes []string `json:"prefixes,omitempty"`
	// ErrorHints elevate a finding when seen with a prefix (or alone if prefixes empty).
	ErrorHints []string `json:"errorHints,omitempty"`
}

// ExpectedUnit is a declared systemd unit for drift / liveness intent.
// Kept separate from ExpectedServices (Docker) so names like "caddy" stay unambiguous.
type ExpectedUnit struct {
	Unit     string        `json:"unit"`
	Liveness *UnitLiveness `json:"liveness,omitempty"`
	Diagnose *UnitDiagnose `json:"diagnose,omitempty"`
}

// KnownLivenessProfiles are built-in journal prefix packs.
var KnownLivenessProfiles = map[string][]string{
	"generic-heartbeat": {"heartbeat", "alive", "health ok", "ready"},
}

// ServerConfig is one inventory entry before defaults are applied.
type ServerConfig struct {
	ID               string              `json:"id"`
	Name             string              `json:"name,omitempty"`
	SSH              SSHTarget           `json:"ssh"`
	Tags             []string            `json:"tags,omitempty"`
	ExpectedServices []string            `json:"expectedServices,omitempty"`
	ExpectedUnits    []ExpectedUnit      `json:"expectedUnits,omitempty"`
	StorageMount     string              `json:"storageMount,omitempty"`
	DeployProfile    *DeployProfile      `json:"deployProfile,omitempty"`
	Telemetry        *TelemetryConfig    `json:"telemetry,omitempty"`
	Constraints      ResourceConstraints `json:"constraints,omitempty"`
	Notes            string              `json:"notes,omitempty"`
	Enabled          bool                `json:"enabled"`
}

// InventoryDefaults are fleet-wide SSH and constraint defaults.
type InventoryDefaults struct {
	SSHUser             string              `json:"sshUser,omitempty"`
	SSHPort             *int                `json:"sshPort,omitempty"`
	Constraints         ResourceConstraints `json:"constraints,omitempty"`
	CustomTags          []string            `json:"customTags,omitempty"`
	MemoryHeavyServices []string            `json:"memoryHeavyServices,omitempty"`
}

// PolicyRule is a declarative fleet placement / audit rule.
//
// Types:
//   - forbid_host_tags: when a workload has any whenWorkloadTags (or always if empty),
//     reject hosts that have any forbidHostTags.
//   - anti_affinity: when a workload has any whenWorkloadTags (or always if empty),
//     reject hosts already running any antiAffinityServices.
type PolicyRule struct {
	ID                   string   `json:"id,omitempty"`
	Type                 string   `json:"type"`
	WhenWorkloadTags     []string `json:"whenWorkloadTags,omitempty"`
	ForbidHostTags       []string `json:"forbidHostTags,omitempty"`
	AntiAffinityServices []string `json:"antiAffinityServices,omitempty"`
}

// Inventory is the versioned servers.json document.
type Inventory struct {
	Version  int                `json:"version"`
	Defaults *InventoryDefaults `json:"defaults,omitempty"`
	Policies []PolicyRule       `json:"policies,omitempty"`
	Servers  []ServerConfig     `json:"servers"`
}

// ResolvedServer is a server with fleet defaults applied.
type ResolvedServer struct {
	ID               string
	Name             string
	SSH              SSHTarget
	Tags             []string
	ExpectedServices []string
	ExpectedUnits    []ExpectedUnit
	StorageMount     string
	DeployProfile    *DeployProfile
	Telemetry        *TelemetryConfig
	Constraints      ResourceConstraints
	Notes            string
	Enabled          bool
}

// AllowedTags returns known tags plus any customTags from defaults.
func (inv *Inventory) AllowedTags() map[string]struct{} {
	out := make(map[string]struct{}, len(KnownServerTags)+4)
	for k := range KnownServerTags {
		out[k] = struct{}{}
	}
	if inv != nil && inv.Defaults != nil {
		for _, t := range inv.Defaults.CustomTags {
			t = strings.ToLower(strings.TrimSpace(t))
			if t != "" {
				out[t] = struct{}{}
			}
		}
	}
	return out
}

// MemoryHeavyServices returns configured overrides or nil for scorer defaults.
func (inv *Inventory) MemoryHeavyServices() []string {
	if inv == nil || inv.Defaults == nil || len(inv.Defaults.MemoryHeavyServices) == 0 {
		return nil
	}
	out := make([]string, 0, len(inv.Defaults.MemoryHeavyServices))
	for _, s := range inv.Defaults.MemoryHeavyServices {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
