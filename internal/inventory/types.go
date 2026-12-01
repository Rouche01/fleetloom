package inventory

// Well-known capability / role tags for placement and summaries.
var KnownServerTags = map[string]struct{}{
	"storage-heavy": {},
	"cpu-heavy":     {},
	"memory-heavy":  {},
	"public-apps":   {},
	"internal-only": {},
}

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

// ServerConfig is one inventory entry before defaults are applied.
type ServerConfig struct {
	ID               string              `json:"id"`
	Name             string              `json:"name,omitempty"`
	SSH              SSHTarget           `json:"ssh"`
	Tags             []string            `json:"tags,omitempty"`
	ExpectedServices []string            `json:"expectedServices,omitempty"`
	StorageMount     string              `json:"storageMount,omitempty"`
	Constraints      ResourceConstraints `json:"constraints,omitempty"`
	Notes            string              `json:"notes,omitempty"`
	Enabled          bool                `json:"enabled"`
}

// InventoryDefaults are fleet-wide SSH and constraint defaults.
type InventoryDefaults struct {
	SSHUser     string              `json:"sshUser,omitempty"`
	SSHPort     *int                `json:"sshPort,omitempty"`
	Constraints ResourceConstraints `json:"constraints,omitempty"`
}

// Inventory is the versioned servers.json document.
type Inventory struct {
	Version  int                `json:"version"`
	Defaults *InventoryDefaults `json:"defaults,omitempty"`
	Servers  []ServerConfig     `json:"servers"`
}

// ResolvedServer is a server with fleet defaults applied.
type ResolvedServer struct {
	ID               string
	Name             string
	SSH              SSHTarget
	Tags             []string
	ExpectedServices []string
	StorageMount     string
	Constraints      ResourceConstraints
	Notes            string
	Enabled          bool
}
