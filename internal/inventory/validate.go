package inventory

import (
	"fmt"
	"regexp"
	"strings"
	"time"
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

// SuggestUnitName turns a workload name into a .service unit suitable for
// expectedUnits / placement advice. Already-valid unit names are returned as-is.
func SuggestUnitName(workloadName string) string {
	name := strings.TrimSpace(workloadName)
	if ValidExpectedUnitName(name) {
		return name
	}
	base := strings.ToLower(name)
	var b strings.Builder
	for _, r := range base {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-' || r == '_' || r == '.' || r == '@' || r == ':':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	base = strings.Trim(b.String(), "-.")
	for _, suf := range []string{".service", ".timer", ".socket"} {
		if strings.HasSuffix(base, suf) {
			base = strings.TrimSuffix(base, suf)
			break
		}
	}
	if base == "" {
		base = "app"
	}
	if base[0] >= '0' && base[0] <= '9' {
		base = "u-" + base
	}
	candidate := base + ".service"
	if ValidExpectedUnitName(candidate) {
		return candidate
	}
	return candidate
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
		if err := validateUnitLiveness(eu.Liveness, fmt.Sprintf("%s.expectedUnits.%d.liveness", prefix, ui)); err != nil {
			return err
		}
		if err := validateUnitDiagnose(eu.Diagnose, fmt.Sprintf("%s.expectedUnits.%d.diagnose", prefix, ui)); err != nil {
			return err
		}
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

const (
	maxLivenessPrefixes = 16
	maxLivenessPatterns = 16
	maxLivenessTokenLen = 64
)

func validateUnitLiveness(l *UnitLiveness, prefix string) error {
	if l == nil {
		return nil
	}
	if ju := strings.TrimSpace(l.JournalUnit); ju != "" && !expectedUnitPattern.MatchString(ju) {
		return inventoryErrorf("invalid inventory: %s.journalUnit: must be a .service, .timer, or .socket unit name", prefix)
	}
	if d := strings.TrimSpace(l.MustMatchWithin); d != "" {
		if _, err := parseLivenessDuration(d); err != nil {
			return inventoryErrorf("invalid inventory: %s.mustMatchWithin: %v", prefix, err)
		}
	}
	if err := validateLivenessTokens(l.Prefixes, prefix+".prefixes", maxLivenessPrefixes); err != nil {
		return err
	}
	if err := validateLivenessTokens(l.Patterns, prefix+".patterns", maxLivenessPatterns); err != nil {
		return err
	}
	if p := strings.TrimSpace(l.Profile); p != "" {
		if _, ok := KnownLivenessProfiles[p]; !ok {
			return inventoryErrorf("invalid inventory: %s.profile: unknown liveness profile %q", prefix, p)
		}
	}
	hasJournal := len(l.Prefixes) > 0 || len(l.Patterns) > 0 || strings.TrimSpace(l.Profile) != ""
	if hasJournal && strings.TrimSpace(l.MustMatchWithin) == "" {
		return inventoryErrorf("invalid inventory: %s.mustMatchWithin: required when prefixes, patterns, or profile are set", prefix)
	}
	if l.Listen != nil {
		if l.Listen.Port < 1 || l.Listen.Port > 65535 {
			return inventoryErrorf("invalid inventory: %s.listen.port: must be between 1 and 65535", prefix)
		}
		if l.Listen.Host != "" && strings.TrimSpace(l.Listen.Host) == "" {
			return inventoryErrorf("invalid inventory: %s.listen.host: must not be empty when set", prefix)
		}
	}
	if !hasJournal && l.Listen == nil {
		return inventoryErrorf("invalid inventory: %s: set listen and/or journal prefixes/patterns/profile", prefix)
	}
	return nil
}

func validateLivenessTokens(items []string, prefix string, max int) error {
	if len(items) > max {
		return inventoryErrorf("invalid inventory: %s: at most %d entries", prefix, max)
	}
	for i, raw := range items {
		s := strings.TrimSpace(raw)
		if s == "" {
			return inventoryErrorf("invalid inventory: %s.%d: must not be empty", prefix, i)
		}
		if len(s) > maxLivenessTokenLen {
			return inventoryErrorf("invalid inventory: %s.%d: must be at most %d characters", prefix, i, maxLivenessTokenLen)
		}
	}
	return nil
}

// parseLivenessDuration accepts Go durations (e.g. 15m, 1h) capped at 24h.
func parseLivenessDuration(raw string) (time.Duration, error) {
	d, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil {
		return 0, fmt.Errorf("must be a duration like 15m or 1h")
	}
	if d <= 0 {
		return 0, fmt.Errorf("must be > 0")
	}
	if d > 24*time.Hour {
		return 0, fmt.Errorf("must be at most 24h")
	}
	return d, nil
}

// ParseLivenessDuration is the exported helper for collect/analyze.
func ParseLivenessDuration(raw string) (time.Duration, error) {
	return parseLivenessDuration(raw)
}

func validateUnitDiagnose(d *UnitDiagnose, prefix string) error {
	if d == nil {
		return nil
	}
	if err := validateLivenessTokens(d.Prefixes, prefix+".prefixes", maxLivenessPrefixes); err != nil {
		return err
	}
	if err := validateLivenessTokens(d.ErrorHints, prefix+".errorHints", maxLivenessPatterns); err != nil {
		return err
	}
	if len(d.Prefixes) == 0 && len(d.ErrorHints) == 0 {
		return inventoryErrorf("invalid inventory: %s: set prefixes and/or errorHints", prefix)
	}
	return nil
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
