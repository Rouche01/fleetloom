package discover

import (
	"bufio"
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Rouche01/fleetloom/internal/collect"
	"github.com/Rouche01/fleetloom/internal/inventory"
)

const (
	markerUnitFiles  = "__FL_UNIT_FILES__"
	markerUnitActive = "__FL_UNIT_ACTIVE__"
	markerUnitsEnd   = "__FL_END__"
)

// Discover scope values for UnitsOptions.Scope / --scope.
const (
	ScopeOperator = "operator" // default: prefer /etc and custom paths
	ScopeSystem   = "system"   // observation: distro FragmentPaths only
	ScopeAll      = "all"      // no path/noise filter (compat with --include-all)
)

// UnitsOptions controls systemd unit discovery over SSH.
type UnitsOptions struct {
	// ServerID, when set, limits discovery to one inventory host (case-insensitive).
	ServerID string
	// IncludeAll disables FragmentPath + name noise filters (distro/snap/getty/…).
	// Deprecated alias for Scope=all; ResolveUnitsScope prefers an explicit Scope.
	IncludeAll bool
	// Scope is operator (default), system, or all. Empty uses operator unless IncludeAll.
	Scope string
	// Patterns, when non-empty, keep units whose names contain any substring (OR, case-insensitive).
	// Each entry may itself be comma-separated; empty tokens are ignored.
	Patterns []string
}

// UnitCandidate is one discovered systemd unit on a host.
type UnitCandidate struct {
	Unit            string `json:"unit"`
	UnitFileState   string `json:"unitFileState,omitempty"`
	ActiveState     string `json:"activeState,omitempty"`
	FragmentPath    string `json:"fragmentPath,omitempty"`  // systemctl show FragmentPath
	Description     string `json:"description,omitempty"`   // systemctl show Description
	Documentation   string `json:"documentation,omitempty"` // first Documentation= URL/path
	AlreadyDeclared bool   `json:"alreadyDeclared"`
	Suggested       bool   `json:"suggested"` // new + operator-eligible → --apply
	SkipReason      string `json:"skipReason,omitempty"`
}

// UnitSkip is a unit dropped before becoming a candidate (noise / invalid).
type UnitSkip struct {
	Unit   string `json:"unit"`
	Reason string `json:"reason"`
}

// UnitHostReport is discovery output for one inventory server.
type UnitHostReport struct {
	ServerID   string          `json:"serverId"`
	HostName   string          `json:"hostName,omitempty"`
	Reachable  bool            `json:"reachable"`
	Error      string          `json:"error,omitempty"`
	Candidates []UnitCandidate `json:"candidates,omitempty"`
	Skipped    []UnitSkip      `json:"skipped,omitempty"`
	SuggestedN int             `json:"suggestedCount"`
	DeclaredN  int             `json:"declaredCount"`
}

// UnitsResult is the discover units payload (CLI/JSON).
type UnitsResult struct {
	Summary     string           `json:"summary"`
	Scope       string           `json:"scope,omitempty"`
	CollectedAt time.Time        `json:"collectedAt"`
	Hosts       []UnitHostReport `json:"hosts"`
	Draft       *UnitsDraft      `json:"draft,omitempty"`
}

// UnitsDraft is a reviewable file written by --write (not servers.json).
type UnitsDraft struct {
	Version     int              `json:"version"`
	Kind        string           `json:"kind"`
	Scope       string           `json:"scope,omitempty"`
	CollectedAt time.Time        `json:"collectedAt"`
	Hosts       []UnitsDraftHost `json:"hosts"`
}

// UnitsDraftHost holds suggested expectedUnits for one existing inventory server.
type UnitsDraftHost struct {
	ServerID      string                   `json:"serverId"`
	ExpectedUnits []inventory.ExpectedUnit `json:"expectedUnits"`
	Candidates    []UnitCandidate          `json:"candidates,omitempty"`
	Skipped       []UnitSkip               `json:"skipped,omitempty"`
}

// AppliedUnit is one unit merged (or that would be merged) into inventory.
type AppliedUnit struct {
	ServerID string `json:"serverId"`
	Unit     string `json:"unit"`
}

// unitsNoisePrefixes are dropped unless scope is all.
var unitsNoisePrefixes = []string{
	"snap.",
	"systemd-",
	"getty@",
	"user@",
	"user-",
	"dbus-",
	"dracut-",
	"initrd-",
	"plymouth-",
	"systemd.",
	"emergency.",
	"rescue.",
	"sleep.",
	"suspend.",
	"hibernate.",
	"hybrid-sleep.",
	"kmod-",
	"modprobe@",
	"quotaon.",
}

// unitsDiscoverScript lists enabled/running units and appends FragmentPath,
// Description, and first Documentation so Go can scope and narrate facts.
// Record format: unit|state|path|description|documentation (pipes sanitized).
const unitsDiscoverScript = `set +e
printf '%s\n' '__FL_UNIT_FILES__'
systemctl list-unit-files --type=service --type=timer --type=socket --state=enabled --no-legend --no-pager 2>/dev/null \
  | awk 'NF>=1 {print $1" "$2}' \
  | head -n 400 \
  | while read -r unit state; do
      [ -n "$unit" ] || continue
      path=$(systemctl show -p FragmentPath --value -- "$unit" 2>/dev/null | tr -d '\r' | tr '|' '/')
      desc=$(systemctl show -p Description --value -- "$unit" 2>/dev/null | tr -d '\r' | tr '|\n' '  ')
      doc=$(systemctl show -p Documentation --value -- "$unit" 2>/dev/null | tr -d '\r' | awk '{print $1}' | tr '|' '/')
      printf '%s|%s|%s|%s|%s\n' "$unit" "$state" "$path" "$desc" "$doc"
    done
printf '%s\n' '__FL_UNIT_ACTIVE__'
systemctl list-units --type=service --type=timer --type=socket --state=running --no-legend --no-pager 2>/dev/null \
  | awk 'NF>=3 {print $1" "$3}' \
  | head -n 400 \
  | while read -r unit active; do
      [ -n "$unit" ] || continue
      path=$(systemctl show -p FragmentPath --value -- "$unit" 2>/dev/null | tr -d '\r' | tr '|' '/')
      desc=$(systemctl show -p Description --value -- "$unit" 2>/dev/null | tr -d '\r' | tr '|\n' '  ')
      doc=$(systemctl show -p Documentation --value -- "$unit" 2>/dev/null | tr -d '\r' | awk '{print $1}' | tr '|' '/')
      printf '%s|%s|%s|%s|%s\n' "$unit" "$active" "$path" "$desc" "$doc"
    done
printf '%s\n' '__FL_END__'
exit 0
`

// ResolveUnitsScope returns operator|system|all from Scope and IncludeAll.
// Explicit Scope wins; IncludeAll alone maps to all. Conflicting Scope+IncludeAll errors.
func ResolveUnitsScope(scope string, includeAll bool) (string, error) {
	s := strings.ToLower(strings.TrimSpace(scope))
	switch s {
	case "", ScopeOperator, ScopeSystem, ScopeAll:
	default:
		return "", fmt.Errorf("invalid scope %q (want operator, system, or all)", scope)
	}
	if includeAll {
		if s != "" && s != ScopeAll {
			return "", fmt.Errorf("--include-all conflicts with --scope %s (use --scope all)", s)
		}
		return ScopeAll, nil
	}
	if s == "" {
		return ScopeOperator, nil
	}
	return s, nil
}

// NormalizePatterns expands repeated and comma-separated pattern flags into
// lowercased non-empty substrings (OR match).
func NormalizePatterns(raw []string) []string {
	out := make([]string, 0, len(raw))
	seen := map[string]struct{}{}
	for _, r := range raw {
		for _, part := range strings.Split(r, ",") {
			p := strings.ToLower(strings.TrimSpace(part))
			if p == "" {
				continue
			}
			if _, ok := seen[p]; ok {
				continue
			}
			seen[p] = struct{}{}
			out = append(out, p)
		}
	}
	return out
}

func matchesAnyPattern(unit string, patterns []string) bool {
	if len(patterns) == 0 {
		return true
	}
	lower := strings.ToLower(unit)
	for _, p := range patterns {
		if strings.Contains(lower, p) {
			return true
		}
	}
	return false
}

// DiscoverUnits probes inventory hosts over SSH for enabled/running units and
// proposes new expectedUnits candidates. It never invents hosts.
func DiscoverUnits(ctx context.Context, runner collect.Runner, servers []inventory.ResolvedServer, opts UnitsOptions, now time.Time) (*UnitsResult, error) {
	if runner == nil {
		runner = &collect.SystemSSH{Timeout: 20 * time.Second}
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}

	scope, err := ResolveUnitsScope(opts.Scope, opts.IncludeAll)
	if err != nil {
		return nil, err
	}
	patterns := NormalizePatterns(opts.Patterns)
	opts.Scope = scope
	opts.Patterns = patterns

	filtered := filterServers(servers, opts.ServerID)
	if len(filtered) == 0 {
		if strings.TrimSpace(opts.ServerID) != "" {
			return nil, fmt.Errorf("unknown or disabled server id %q", opts.ServerID)
		}
		return nil, fmt.Errorf("no enabled servers in inventory")
	}

	reports := make([]UnitHostReport, len(filtered))
	var wg sync.WaitGroup
	for i, server := range filtered {
		wg.Add(1)
		go func(i int, server inventory.ResolvedServer) {
			defer wg.Done()
			reports[i] = discoverUnitsOne(ctx, runner, server, opts)
		}(i, server)
	}
	wg.Wait()

	sort.Slice(reports, func(i, j int) bool {
		return reports[i].ServerID < reports[j].ServerID
	})

	result := &UnitsResult{
		Scope:       scope,
		CollectedAt: now,
		Hosts:       reports,
		Draft:       buildUnitsDraft(reports, scope, now),
	}
	result.Summary = summarizeUnitsResult(result)
	return result, nil
}

func filterServers(servers []inventory.ResolvedServer, serverID string) []inventory.ResolvedServer {
	needle := strings.ToLower(strings.TrimSpace(serverID))
	out := make([]inventory.ResolvedServer, 0, len(servers))
	for _, s := range servers {
		if !s.Enabled {
			continue
		}
		if needle != "" && strings.ToLower(s.ID) != needle {
			continue
		}
		out = append(out, s)
	}
	return out
}

func discoverUnitsOne(ctx context.Context, runner collect.Runner, server inventory.ResolvedServer, opts UnitsOptions) UnitHostReport {
	name := server.Name
	if name == "" {
		name = server.ID
	}
	report := UnitHostReport{
		ServerID:   server.ID,
		HostName:   name,
		Candidates: []UnitCandidate{},
		Skipped:    []UnitSkip{},
	}

	declared := make(map[string]struct{}, len(server.ExpectedUnits))
	for _, u := range server.ExpectedUnits {
		if n := strings.TrimSpace(u.Unit); n != "" {
			declared[n] = struct{}{}
			report.DeclaredN++
		}
	}

	raw, err := runner.Run(ctx, server.SSH, unitsDiscoverScript)
	if err != nil {
		report.Error = err.Error()
		return report
	}
	report.Reachable = true

	enabled, active := parseUnitsDiscoverOutput(raw)
	seen := make(map[string]*UnitCandidate)
	patterns := opts.Patterns
	scope := opts.Scope
	if scope == "" {
		scope = ScopeOperator
	}

	consider := func(unit, fileState, activeState, fragmentPath, description, documentation, source string) {
		unit = strings.TrimSpace(unit)
		if unit == "" {
			return
		}
		if !inventory.ValidExpectedUnitName(unit) {
			report.Skipped = append(report.Skipped, UnitSkip{Unit: unit, Reason: "invalid unit name"})
			return
		}
		if reason := scopeSkipReason(unit, fragmentPath, scope); reason != "" {
			report.Skipped = append(report.Skipped, UnitSkip{Unit: unit, Reason: reason})
			return
		}
		if !matchesAnyPattern(unit, patterns) {
			report.Skipped = append(report.Skipped, UnitSkip{Unit: unit, Reason: "pattern mismatch"})
			return
		}
		cur, ok := seen[unit]
		if !ok {
			_, already := declared[unit]
			cur = &UnitCandidate{
				Unit:            unit,
				AlreadyDeclared: already,
			}
			seen[unit] = cur
		}
		if fileState != "" {
			cur.UnitFileState = fileState
		}
		if activeState != "" {
			cur.ActiveState = activeState
		}
		if fragmentPath != "" {
			cur.FragmentPath = fragmentPath
		}
		if description != "" {
			cur.Description = description
		}
		if documentation != "" {
			cur.Documentation = documentation
		}
		_ = source
	}

	for unit, meta := range enabled {
		consider(unit, meta.State, "", meta.Path, meta.Description, meta.Documentation, "enabled")
	}
	for unit, meta := range active {
		consider(unit, "", meta.State, meta.Path, meta.Description, meta.Documentation, "running")
	}

	for _, c := range seen {
		c.Suggested = !c.AlreadyDeclared && operatorEligible(c.Unit, c.FragmentPath) && scope != ScopeSystem
		if c.Suggested {
			report.SuggestedN++
		}
		report.Candidates = append(report.Candidates, *c)
	}
	sort.Slice(report.Candidates, func(i, j int) bool {
		return report.Candidates[i].Unit < report.Candidates[j].Unit
	})
	sort.Slice(report.Skipped, func(i, j int) bool {
		return report.Skipped[i].Unit < report.Skipped[j].Unit
	})
	return report
}

type unitMeta struct {
	State         string
	Path          string
	Description   string
	Documentation string
}

// operatorEligible is true for units we may suggest into expectedUnits (non-distro, non-noise).
func operatorEligible(unit, fragmentPath string) bool {
	return scopeSkipReason(unit, fragmentPath, ScopeOperator) == ""
}

func scopeSkipReason(unit, fragmentPath, scope string) string {
	switch scope {
	case ScopeAll:
		return ""
	case ScopeSystem:
		if !isDistroUnitPath(fragmentPath) {
			return "not a distro unit path (system scope)"
		}
		return ""
	default: // operator
		if isDistroUnitPath(fragmentPath) {
			return "distro unit path (not /etc or custom)"
		}
		return noiseNameReason(unit)
	}
}

func noiseNameReason(unit string) string {
	lower := strings.ToLower(unit)
	for _, p := range unitsNoisePrefixes {
		if strings.HasPrefix(lower, p) {
			return "system/noise filter"
		}
	}
	// Bare well-known units (when FragmentPath is empty or unusual).
	switch lower {
	case "dbus.service", "dbus.socket", "sshd.service", "ssh.service",
		"cron.service", "crond.service", "rsyslog.service", "syslog.service",
		"networkmanager.service", "systemd-resolved.service", "systemd-timesyncd.service",
		"polkit.service", "udisks2.service", "accounts-daemon.service",
		"bluetooth.service", "cups.service", "cupsd.service", "modemmanager.service",
		"avahi-daemon.service", "wpa_supplicant.service", "apparmor.service",
		"ufw.service", "firewalld.service", "containerd.service", "docker.service":
		return "system/noise filter"
	}
	return ""
}

// isDistroUnitPath reports packaged/generator unit files we should not suggest
// as app expectedUnits. Operator units typically live under /etc/systemd/system
// or a custom path (/opt, /home, …).
func isDistroUnitPath(path string) bool {
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	lower := strings.ToLower(path)
	prefixes := []string{
		"/usr/lib/systemd/",
		"/lib/systemd/",
		"/run/systemd/generator",
		"/run/systemd/transient/",
		"/run/systemd/system.control/",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(lower, p) {
			return true
		}
	}
	return false
}

func parseUnitsDiscoverOutput(raw string) (enabled map[string]unitMeta, active map[string]unitMeta) {
	enabled = map[string]unitMeta{}
	active = map[string]unitMeta{}
	sections := splitUnitDiscoverSections(raw)
	for _, line := range strings.Split(sections[markerUnitFiles], "\n") {
		unit, state, path, desc, doc := parseUnitMetaLine(line)
		if unit == "" {
			continue
		}
		enabled[unit] = unitMeta{State: state, Path: path, Description: desc, Documentation: doc}
	}
	for _, line := range strings.Split(sections[markerUnitActive], "\n") {
		unit, state, path, desc, doc := parseUnitMetaLine(line)
		if unit == "" {
			continue
		}
		active[unit] = unitMeta{State: state, Path: path, Description: desc, Documentation: doc}
	}
	return enabled, active
}

// parseUnitMetaLine accepts pipe records "unit|state|path|desc|doc" or legacy
// "unit state [fragmentPath…]" (path may be empty; no description).
func parseUnitMetaLine(line string) (unit, state, path, desc, doc string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return "", "", "", "", ""
	}
	if strings.Contains(line, "|") {
		parts := strings.SplitN(line, "|", 5)
		if len(parts) < 2 {
			return "", "", "", "", ""
		}
		unit = strings.TrimSpace(parts[0])
		state = strings.TrimSpace(parts[1])
		if len(parts) >= 3 {
			path = strings.TrimSpace(parts[2])
		}
		if len(parts) >= 4 {
			desc = strings.TrimSpace(parts[3])
		}
		if len(parts) >= 5 {
			doc = strings.TrimSpace(parts[4])
		}
		return unit, state, path, desc, doc
	}
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return "", "", "", "", ""
	}
	unit = fields[0]
	state = fields[1]
	if len(fields) >= 3 {
		path = strings.Join(fields[2:], " ")
	}
	return unit, state, path, "", ""
}

func splitUnitDiscoverSections(raw string) map[string]string {
	out := map[string]string{}
	markers := []string{markerUnitFiles, markerUnitActive, markerUnitsEnd}
	current := ""
	var b strings.Builder
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		isMarker := false
		for _, m := range markers {
			if trimmed == m {
				if current != "" {
					out[current] = strings.TrimSuffix(b.String(), "\n")
				}
				current = m
				b.Reset()
				isMarker = true
				break
			}
		}
		if isMarker || current == "" || current == markerUnitsEnd {
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	if current != "" && current != markerUnitsEnd {
		out[current] = strings.TrimSuffix(b.String(), "\n")
	}
	return out
}

func buildUnitsDraft(reports []UnitHostReport, scope string, now time.Time) *UnitsDraft {
	kind := "fleetloom.discovered-units"
	if scope == ScopeSystem {
		kind = "fleetloom.observed-units"
	}
	draft := &UnitsDraft{
		Version:     1,
		Kind:        kind,
		Scope:       scope,
		CollectedAt: now,
		Hosts:       make([]UnitsDraftHost, 0, len(reports)),
	}
	for _, h := range reports {
		if !h.Reachable {
			continue
		}
		dh := UnitsDraftHost{
			ServerID:      h.ServerID,
			ExpectedUnits: []inventory.ExpectedUnit{},
			Candidates:    append([]UnitCandidate(nil), h.Candidates...),
			Skipped:       append([]UnitSkip(nil), h.Skipped...),
		}
		for _, c := range h.Candidates {
			if !c.Suggested {
				continue
			}
			dh.ExpectedUnits = append(dh.ExpectedUnits, inventory.ExpectedUnit{Unit: c.Unit})
		}
		if len(dh.ExpectedUnits) == 0 && len(dh.Candidates) == 0 {
			continue
		}
		draft.Hosts = append(draft.Hosts, dh)
	}
	return draft
}

func summarizeUnitsResult(r *UnitsResult) string {
	if r == nil || len(r.Hosts) == 0 {
		return "No hosts probed for systemd units."
	}
	var suggested, declared, unreachable, observed int
	for _, h := range r.Hosts {
		if !h.Reachable {
			unreachable++
			continue
		}
		suggested += h.SuggestedN
		declared += h.DeclaredN
		observed += len(h.Candidates)
	}
	parts := []string{
		fmt.Sprintf("Probed %d host(s)", len(r.Hosts)),
	}
	if r.Scope != "" {
		parts = append(parts, "scope="+r.Scope)
	}
	if unreachable > 0 {
		parts = append(parts, fmt.Sprintf("%d unreachable", unreachable))
	}
	if r.Scope == ScopeSystem {
		parts = append(parts, fmt.Sprintf("%d observed unit(s)", observed))
		parts = append(parts, "observation only (not for --apply / expectedUnits)")
	} else {
		parts = append(parts, fmt.Sprintf("%d suggested new unit(s)", suggested))
		if declared > 0 {
			parts = append(parts, fmt.Sprintf("%d already declared", declared))
		}
		parts = append(parts, "review before --apply (discovery does not create drift by itself)")
	}
	return strings.Join(parts, "; ") + "."
}

// ApplyUnitsSuggestions merges Suggested candidates into inventory expectedUnits.
// Never invents hosts. Idempotent for units already declared.
func ApplyUnitsSuggestions(inv *inventory.Inventory, result *UnitsResult) ([]AppliedUnit, error) {
	if inv == nil {
		return nil, fmt.Errorf("inventory is nil")
	}
	if result == nil {
		return nil, fmt.Errorf("units result is nil")
	}
	if strings.EqualFold(strings.TrimSpace(result.Scope), ScopeSystem) {
		return nil, fmt.Errorf("--apply is not allowed with --scope system (observation only; declare operator units instead)")
	}
	byID := make(map[string]int, len(inv.Servers))
	for i, s := range inv.Servers {
		byID[s.ID] = i
	}

	var applied []AppliedUnit
	for _, h := range result.Hosts {
		idx, ok := byID[h.ServerID]
		if !ok {
			return nil, fmt.Errorf("suggestion targets unknown inventory server %q", h.ServerID)
		}
		existing := make(map[string]struct{}, len(inv.Servers[idx].ExpectedUnits))
		for _, u := range inv.Servers[idx].ExpectedUnits {
			if n := strings.TrimSpace(u.Unit); n != "" {
				existing[n] = struct{}{}
			}
		}
		for _, c := range h.Candidates {
			if !c.Suggested {
				continue
			}
			unit := strings.TrimSpace(c.Unit)
			if !inventory.ValidExpectedUnitName(unit) {
				continue
			}
			if _, ok := existing[unit]; ok {
				applied = append(applied, AppliedUnit{ServerID: h.ServerID, Unit: unit})
				continue
			}
			inv.Servers[idx].ExpectedUnits = append(inv.Servers[idx].ExpectedUnits, inventory.ExpectedUnit{Unit: unit})
			existing[unit] = struct{}{}
			applied = append(applied, AppliedUnit{ServerID: h.ServerID, Unit: unit})
		}
	}
	return applied, nil
}
