package inventory

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	serverIDPattern     = regexp.MustCompile(`(?i)^[a-z0-9][a-z0-9._-]*$`)
	expectedUnitPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:_.@\\-]*\.(service|timer|socket)$`)
)

// ValidExpectedUnitName reports whether s is a safe systemd unit name for
// inventory and for embedding in the read-only collect script.
func ValidExpectedUnitName(s string) bool {
	return expectedUnitPattern.MatchString(strings.TrimSpace(s))
}

func validate(inv *Inventory) error {
	if inv.Version != 1 {
		return inventoryErrorf("invalid inventory: version: must be 1")
	}
	if len(inv.Servers) < 1 {
		return inventoryErrorf("invalid inventory: servers: must contain at least one server")
	}
	if inv.Defaults != nil {
		if err := validateDefaults(inv.Defaults); err != nil {
			return err
		}
	}
	if err := validatePolicies(inv.Policies); err != nil {
		return err
	}

	allowed := inv.AllowedTags()
	seen := make(map[string]struct{}, len(inv.Servers))
	for i, server := range inv.Servers {
		if err := validateServer(server, i, allowed); err != nil {
			return err
		}
		key := strings.ToLower(server.ID)
		if _, ok := seen[key]; ok {
			return inventoryErrorf("invalid inventory: servers.%d.id: duplicate server id: %s", i, server.ID)
		}
		seen[key] = struct{}{}
	}
	return nil
}

func validateDefaults(d *InventoryDefaults) error {
	if d.SSHUser != "" && strings.TrimSpace(d.SSHUser) == "" {
		return inventoryErrorf("invalid inventory: defaults.sshUser: must not be empty")
	}
	if d.SSHPort != nil {
		if *d.SSHPort < 1 || *d.SSHPort > 65535 {
			return inventoryErrorf("invalid inventory: defaults.sshPort: must be between 1 and 65535")
		}
	}
	for i, tag := range d.CustomTags {
		if strings.TrimSpace(tag) == "" {
			return inventoryErrorf("invalid inventory: defaults.customTags.%d: must not be empty", i)
		}
	}
	for i, svc := range d.MemoryHeavyServices {
		if strings.TrimSpace(svc) == "" {
			return inventoryErrorf("invalid inventory: defaults.memoryHeavyServices.%d: must not be empty", i)
		}
	}
	return validateConstraints(d.Constraints, "defaults.constraints")
}

func validatePolicies(policies []PolicyRule) error {
	for i, p := range policies {
		prefix := fmt.Sprintf("policies.%d", i)
		switch p.Type {
		case PolicyForbidHostTags:
			if len(p.ForbidHostTags) == 0 {
				return inventoryErrorf("invalid inventory: %s.forbidHostTags: required for type %s", prefix, p.Type)
			}
		case PolicyAntiAffinity:
			if len(p.AntiAffinityServices) == 0 {
				return inventoryErrorf("invalid inventory: %s.antiAffinityServices: required for type %s", prefix, p.Type)
			}
		default:
			return inventoryErrorf("invalid inventory: %s.type: unknown policy type %q", prefix, p.Type)
		}
	}
	return nil
}

func validateServer(server ServerConfig, index int, allowed map[string]struct{}) error {
	prefix := fmt.Sprintf("servers.%d", index)

	if server.ID == "" || !serverIDPattern.MatchString(server.ID) {
		return inventoryErrorf("invalid inventory: %s.id: id must be alphanumeric with . _ -", prefix)
	}
	if server.Name != "" && strings.TrimSpace(server.Name) == "" {
		return inventoryErrorf("invalid inventory: %s.name: must not be empty when set", prefix)
	}
	if strings.TrimSpace(server.SSH.Host) == "" {
		return inventoryErrorf("invalid inventory: %s.ssh.host: is required", prefix)
	}
	if server.SSH.User != "" && strings.TrimSpace(server.SSH.User) == "" {
		return inventoryErrorf("invalid inventory: %s.ssh.user: must not be empty when set", prefix)
	}
	if server.SSH.Port != nil {
		if *server.SSH.Port < 1 || *server.SSH.Port > 65535 {
			return inventoryErrorf("invalid inventory: %s.ssh.port: must be between 1 and 65535", prefix)
		}
	}
	if server.SSH.IdentityFile != "" && strings.TrimSpace(server.SSH.IdentityFile) == "" {
		return inventoryErrorf("invalid inventory: %s.ssh.identityFile: must not be empty when set", prefix)
	}

	for ti, tag := range server.Tags {
		if _, ok := allowed[tag]; !ok {
			return inventoryErrorf("invalid inventory: %s.tags.%d: unknown tag %q", prefix, ti, tag)
		}
	}
	for si, svc := range server.ExpectedServices {
		if strings.TrimSpace(svc) == "" {
			return inventoryErrorf("invalid inventory: %s.expectedServices.%d: must not be empty", prefix, si)
		}
	}
	seenUnits := make(map[string]struct{}, len(server.ExpectedUnits))
	for ui, eu := range server.ExpectedUnits {
		unit := strings.TrimSpace(eu.Unit)
		if unit == "" {
			return inventoryErrorf("invalid inventory: %s.expectedUnits.%d.unit: must not be empty", prefix, ui)
		}
		if !expectedUnitPattern.MatchString(unit) {
			return inventoryErrorf("invalid inventory: %s.expectedUnits.%d.unit: must be a .service, .timer, or .socket unit name", prefix, ui)
		}
		if _, ok := seenUnits[unit]; ok {
			return inventoryErrorf("invalid inventory: %s.expectedUnits.%d.unit: duplicate unit %q", prefix, ui, unit)
		}
		seenUnits[unit] = struct{}{}
	}
	if mount := strings.TrimSpace(server.StorageMount); mount != "" {
		if !strings.HasPrefix(mount, "/") {
			return inventoryErrorf("invalid inventory: %s.storageMount: must be an absolute path", prefix)
		}
	}
	if err := validateDeployProfile(server.DeployProfile, prefix+".deployProfile"); err != nil {
		return err
	}
	if err := validateTelemetry(server.Telemetry, prefix+".telemetry"); err != nil {
		return err
	}

	return validateConstraints(server.Constraints, prefix+".constraints")
}

func validateDeployProfile(p *DeployProfile, prefix string) error {
	if p == nil {
		return nil
	}
	if dir := strings.TrimSpace(p.StacksDir); dir != "" && !strings.HasPrefix(dir, "/") {
		return inventoryErrorf("invalid inventory: %s.stacksDir: must be an absolute path", prefix)
	}
	return nil
}

func validateTelemetry(t *TelemetryConfig, prefix string) error {
	if t == nil {
		return nil
	}
	provider := strings.TrimSpace(t.Provider)
	if provider == "" {
		return inventoryErrorf("invalid inventory: %s.provider: is required", prefix)
	}
	if _, ok := KnownTelemetryProviders[provider]; !ok {
		return inventoryErrorf("invalid inventory: %s.provider: unknown telemetry provider %q", prefix, provider)
	}
	if t.System != "" && strings.TrimSpace(t.System) == "" {
		return inventoryErrorf("invalid inventory: %s.system: must not be empty when set", prefix)
	}
	return nil
}

func validateConstraints(c ResourceConstraints, prefix string) error {
	if c.MinDiskFreeGb != nil && *c.MinDiskFreeGb < 0 {
		return inventoryErrorf("invalid inventory: %s.minDiskFreeGb: must be >= 0", prefix)
	}
	if c.MinMemoryFreeMb != nil && *c.MinMemoryFreeMb < 0 {
		return inventoryErrorf("invalid inventory: %s.minMemoryFreeMb: must be >= 0", prefix)
	}
	if c.MaxCpuLoadPerCore != nil && *c.MaxCpuLoadPerCore <= 0 {
		return inventoryErrorf("invalid inventory: %s.maxCpuLoadPerCore: must be > 0", prefix)
	}
	if c.MaxDiskUsedPercent != nil {
		v := *c.MaxDiskUsedPercent
		if v < 0 || v > 100 {
			return inventoryErrorf("invalid inventory: %s.maxDiskUsedPercent: must be between 0 and 100", prefix)
		}
	}
	return nil
}
