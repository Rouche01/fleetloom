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

// UnitsOptions controls systemd unit discovery over SSH.
type UnitsOptions struct {
	// ServerID, when set, limits discovery to one inventory host (case-insensitive).
	ServerID string
	// IncludeAll disables FragmentPath + name noise filters (distro/snap/getty/…).
	IncludeAll bool
	// Pattern, when set, keeps only unit names containing this substring (case-insensitive).
	Pattern string
}

// UnitCandidate is one discovered systemd unit on a host.
type UnitCandidate struct {
	Unit            string `json:"unit"`
	UnitFileState   string `json:"unitFileState,omitempty"`
	ActiveState     string `json:"activeState,omitempty"`
	FragmentPath    string `json:"fragmentPath,omitempty"` // systemctl show FragmentPath
	AlreadyDeclared bool   `json:"alreadyDeclared"`
	Suggested       bool   `json:"suggested"` // new + passed filters → eligible for --apply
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
	CollectedAt time.Time        `json:"collectedAt"`
	Hosts       []UnitHostReport `json:"hosts"`
	Draft       *UnitsDraft      `json:"draft,omitempty"`
}

// UnitsDraft is a reviewable file written by --write (not servers.json).
type UnitsDraft struct {
	Version     int              `json:"version"`
	Kind        string           `json:"kind"`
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

// unitsNoisePrefixes are dropped unless IncludeAll is set.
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

// unitsDiscoverScript lists enabled/running units and appends FragmentPath so
// Go can prefer operator units (/etc, /opt, …) over distro packages (/usr/lib).
const unitsDiscoverScript = `set +e
printf '%s\n' '__FL_UNIT_FILES__'
systemctl list-unit-files --type=service --type=timer --type=socket --state=enabled --no-legend --no-pager 2>/dev/null \
  | awk 'NF>=1 {print $1" "$2}' \
  | head -n 400 \
  | while read -r unit state; do
      [ -n "$unit" ] || continue
      path=$(systemctl show -p FragmentPath --value -- "$unit" 2>/dev/null | tr -d '\r')
      printf '%s %s %s\n' "$unit" "$state" "$path"
    done
printf '%s\n' '__FL_UNIT_ACTIVE__'
systemctl list-units --type=service --type=timer --type=socket --state=running --no-legend --no-pager 2>/dev/null \
  | awk 'NF>=3 {print $1" "$3}' \
  | head -n 400 \
  | while read -r unit active; do
      [ -n "$unit" ] || continue
      path=$(systemctl show -p FragmentPath --value -- "$unit" 2>/dev/null | tr -d '\r')
      printf '%s %s %s\n' "$unit" "$active" "$path"
    done
printf '%s\n' '__FL_END__'
exit 0
`

// DiscoverUnits probes inventory hosts over SSH for enabled/running units and
// proposes new expectedUnits candidates. It never invents hosts.
func DiscoverUnits(ctx context.Context, runner collect.Runner, servers []inventory.ResolvedServer, opts UnitsOptions, now time.Time) (*UnitsResult, error) {
	if runner == nil {
		runner = &collect.SystemSSH{Timeout: 20 * time.Second}
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}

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
		CollectedAt: now,
		Hosts:       reports,
		Draft:       buildUnitsDraft(reports, now),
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
	pattern := strings.ToLower(strings.TrimSpace(opts.Pattern))

	consider := func(unit, fileState, activeState, fragmentPath, source string) {
		unit = strings.TrimSpace(unit)
		if unit == "" {
			return
		}
		if !inventory.ValidExpectedUnitName(unit) {
			report.Skipped = append(report.Skipped, UnitSkip{Unit: unit, Reason: "invalid unit name"})
			return
		}
		if reason := noiseReason(unit, fragmentPath, opts.IncludeAll); reason != "" {
			report.Skipped = append(report.Skipped, UnitSkip{Unit: unit, Reason: reason})
			return
		}
		if pattern != "" && !strings.Contains(strings.ToLower(unit), pattern) {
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
		_ = source
	}

	for unit, meta := range enabled {
		consider(unit, meta.State, "", meta.Path, "enabled")
	}
	for unit, meta := range active {
		consider(unit, "", meta.State, meta.Path, "running")
	}

	for _, c := range seen {
		c.Suggested = !c.AlreadyDeclared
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
	State string
	Path  string
}

func noiseReason(unit, fragmentPath string, includeAll bool) string {
	if includeAll {
		return ""
	}
	if isDistroUnitPath(fragmentPath) {
		return "distro unit path (not /etc or custom)"
	}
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
		unit, state, path := parseUnitMetaLine(line)
		if unit == "" {
			continue
		}
		enabled[unit] = unitMeta{State: state, Path: path}
	}
	for _, line := range strings.Split(sections[markerUnitActive], "\n") {
		unit, state, path := parseUnitMetaLine(line)
		if unit == "" {
			continue
		}
		active[unit] = unitMeta{State: state, Path: path}
	}
	return enabled, active
}

// parseUnitMetaLine accepts "unit state [fragmentPath…]" (path may be empty).
func parseUnitMetaLine(line string) (unit, state, path string) {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return "", "", ""
	}
	unit = fields[0]
	state = fields[1]
	if len(fields) >= 3 {
		path = strings.Join(fields[2:], " ")
	}
	return unit, state, path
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

func buildUnitsDraft(reports []UnitHostReport, now time.Time) *UnitsDraft {
	draft := &UnitsDraft{
		Version:     1,
		Kind:        "fleetloom.discovered-units",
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
	var suggested, declared, unreachable int
	for _, h := range r.Hosts {
		if !h.Reachable {
			unreachable++
			continue
		}
		suggested += h.SuggestedN
		declared += h.DeclaredN
	}
	parts := []string{
		fmt.Sprintf("Probed %d host(s)", len(r.Hosts)),
	}
	if unreachable > 0 {
		parts = append(parts, fmt.Sprintf("%d unreachable", unreachable))
	}
	parts = append(parts, fmt.Sprintf("%d suggested new unit(s)", suggested))
	if declared > 0 {
		parts = append(parts, fmt.Sprintf("%d already declared", declared))
	}
	parts = append(parts, "review before --apply (discovery does not create drift by itself)")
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
