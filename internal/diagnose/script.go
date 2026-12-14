package diagnose

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/Rouche01/fleetloom/internal/inventory"
)

// Section markers in the diagnose SSH script output.
const (
	MarkerJournal = "__FL_JOURNAL__"
	MarkerSSHD    = "__FL_SSHD__"
	MarkerKernel  = "__FL_KERNEL__"
	MarkerDocker  = "__FL_DOCKER__" // followed by a space and container name
	MarkerUnit    = "__FL_UNIT__"   // followed by a space and unit name
	MarkerEnd     = "__FL_END__"
)

// Timing and size limits for the diagnose pull.
const (
	DefaultSince    = 6 * time.Hour
	MaxSince        = 72 * time.Hour
	MaxContainers   = 10
	MaxUnits        = 10
	CapJournalBytes = 1 << 20 // 1 MiB
	CapKernelBytes  = 256 << 10
	CapDockerBytes  = 64 << 10
	CapUnitBytes    = 64 << 10
)

// Docker-safe container name (also safe for single-quoted shell).
var containerNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

// NormalizeSince applies the default and 72h cap.
func NormalizeSince(d time.Duration) time.Duration {
	if d <= 0 {
		return DefaultSince
	}
	if d > MaxSince {
		return MaxSince
	}
	return d
}

// ValidContainerName reports whether name may be embedded in the remote script.
func ValidContainerName(name string) bool {
	return containerNameRE.MatchString(name)
}

// FormatSinceArgs returns host-relative --since values for journalctl and docker.
// Built only from a normalized duration, never from user text.
func FormatSinceArgs(d time.Duration) (journalSince, dockerSince string) {
	d = NormalizeSince(d)
	rel := formatRelative(d)
	return "-" + rel, rel
}

func formatRelative(d time.Duration) string {
	d = d.Round(time.Second)
	if d < time.Second {
		d = time.Second
	}
	if d%time.Hour == 0 {
		return fmt.Sprintf("%dh", int(d/time.Hour))
	}
	if d%time.Minute == 0 {
		return fmt.Sprintf("%dm", int(d/time.Minute))
	}
	return fmt.Sprintf("%ds", int(d/time.Second))
}

// ScriptResult is the remote script plus which containers/units were included or skipped.
type ScriptResult struct {
	Script          string
	Since           time.Duration
	Selected        []string
	Skipped         []string // invalid container names or over MaxContainers
	SelectedUnits   []string
	SkippedUnits    []string // invalid unit names or over MaxUnits
	Truncated       bool     // true when some valid container names were dropped for the cap
	TruncatedUnits  bool     // true when some valid unit names were dropped for the cap
}

// BuildScript builds a fail-soft diagnose pull script.
// Container and unit names are validated before embedding; the script always ends with exit 0.
func BuildScript(since time.Duration, containers []string, units []string) ScriptResult {
	since = NormalizeSince(since)
	journalSince, dockerSince := FormatSinceArgs(since)

	selected := make([]string, 0, MaxContainers)
	skipped := make([]string, 0)
	truncated := false
	seen := map[string]struct{}{}

	for _, name := range containers {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if !ValidContainerName(name) {
			skipped = append(skipped, name)
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		if len(selected) >= MaxContainers {
			skipped = append(skipped, name)
			truncated = true
			continue
		}
		selected = append(selected, name)
	}

	selectedUnits, skippedUnits, truncatedUnits := selectUnits(units)

	var b strings.Builder
	b.Grow(2048 + len(selected)*256 + len(selectedUnits)*256)
	b.WriteString("set +e\n")

	// Journal (warnings+), capped.
	fmt.Fprintf(&b, "printf '%%s\\n' '%s'\n", MarkerJournal)
	fmt.Fprintf(&b, "journalctl --no-pager -q -o short-iso -p warning --since %q -n 2000 2>&1 | head -c %d\n",
		journalSince, CapJournalBytes)
	b.WriteByte('\n')

	// SSH auth failures: info-level, counts only (hour buckets).
	fmt.Fprintf(&b, "printf '%%s\\n' '%s'\n", MarkerSSHD)
	fmt.Fprintf(&b, "journalctl --no-pager -q -o short-iso -u ssh -u sshd -p info --since %q 2>/dev/null \\\n", journalSince)
	b.WriteString("  | grep -E 'Failed password|Invalid user' \\\n")
	b.WriteString("  | awk '{print $1}' \\\n")
	b.WriteString("  | cut -c1-13 \\\n")
	b.WriteString("  | sort \\\n")
	b.WriteString("  | uniq -c\n")
	b.WriteByte('\n')

	// Kernel warnings via journal, falling back to dmesg.
	fmt.Fprintf(&b, "printf '%%s\\n' '%s'\n", MarkerKernel)
	fmt.Fprintf(&b, "{ journalctl --no-pager -q -o short-iso -k -p warning --since %q -n 500 2>/dev/null \\\n", journalSince)
	b.WriteString("  || dmesg -T --level=err,warn 2>&1 | tail -n 500; } ")
	fmt.Fprintf(&b, "| head -c %d\n", CapKernelBytes)
	b.WriteByte('\n')

	for _, name := range selected {
		quoted := shellSingleQuote(name)
		fmt.Fprintf(&b, "printf '%%s\\n' '%s %s'\n", MarkerDocker, name)
		fmt.Fprintf(&b, "docker inspect -f 'restartCount={{.RestartCount}}' %s 2>&1\n", quoted)
		fmt.Fprintf(&b, "docker logs --since %s --tail 200 --timestamps %s 2>&1 | head -c %d\n",
			dockerSince, quoted, CapDockerBytes)
	}

	// Declared expected units: unit-scoped journals (info+), inventory-capped only.
	for _, unit := range selectedUnits {
		quoted := shellSingleQuote(unit)
		fmt.Fprintf(&b, "printf '%%s\\n' '%s %s'\n", MarkerUnit, unit)
		fmt.Fprintf(&b, "journalctl --no-pager -q -o short-iso -u %s --since %q -n 200 2>&1 | head -c %d\n",
			quoted, journalSince, CapUnitBytes)
	}

	fmt.Fprintf(&b, "printf '%%s\\n' '%s'\n", MarkerEnd)
	b.WriteString("exit 0\n")

	return ScriptResult{
		Script:         b.String(),
		Since:          since,
		Selected:       selected,
		Skipped:        skipped,
		SelectedUnits:  selectedUnits,
		SkippedUnits:   skippedUnits,
		Truncated:      truncated,
		TruncatedUnits: truncatedUnits,
	}
}

func selectUnits(units []string) (selected, skipped []string, truncated bool) {
	selected = make([]string, 0, MaxUnits)
	skipped = make([]string, 0)
	seen := map[string]struct{}{}
	for _, name := range units {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if !ValidUnitName(name) {
			skipped = append(skipped, name)
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		if len(selected) >= MaxUnits {
			skipped = append(skipped, name)
			truncated = true
			continue
		}
		selected = append(selected, name)
	}
	return selected, skipped, truncated
}

// ValidUnitName reports whether name may be embedded in the remote diagnose script.
func ValidUnitName(name string) bool {
	return inventory.ValidExpectedUnitName(name)
}

// shellSingleQuote wraps s in single quotes for a POSIX shell.
// Only call with ValidContainerName(s); rejects names containing '.
func shellSingleQuote(s string) string {
	return "'" + s + "'"
}
