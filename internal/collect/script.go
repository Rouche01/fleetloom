package collect

import (
	"fmt"
	"strings"

	"github.com/Rouche01/fleetloom/internal/inventory"
)

// Cap on inventory-declared units probed per host (status poll stays bounded).
const maxExpectedUnitsCollect = 32

// Allowlisted systemctl show properties for declared expected units.
const unitShowProperties = `-p Id -p LoadState -p ActiveState -p SubState -p MainPID -p NRestarts -p ActiveEnterTimestamp`

// remoteScriptBase gathers host facts in one SSH round-trip (no END marker).
// Sections are delimited so partial failures (especially Docker) are recoverable.
// Declared unit probes are appended by BuildRemoteScript.
const remoteScriptBase = `set +e
printf '%s\n' '__FLEETLOOM_HOSTNAME__'
hostname 2>/dev/null
printf '%s\n' '__FLEETLOOM_UPTIME__'
uptime 2>/dev/null
printf '%s\n' '__FLEETLOOM_UPTIME_SEC__'
cat /proc/uptime 2>/dev/null
printf '%s\n' '__FLEETLOOM_NPROC__'
nproc 2>/dev/null
printf '%s\n' '__FLEETLOOM_FREE__'
free -b 2>/dev/null
printf '%s\n' '__FLEETLOOM_MEMORY_PSI__'
cat /proc/pressure/memory 2>/dev/null
printf '%s\n' '__FLEETLOOM_CPU_PSI__'
cat /proc/pressure/cpu 2>/dev/null
printf '%s\n' '__FLEETLOOM_DF__'
df -P -x tmpfs -x devtmpfs -x overlay -x squashfs 2>/dev/null
printf '%s\n' '__FLEETLOOM_REBOOT__'
if [ -f /var/run/reboot-required ]; then echo yes; else echo no; fi
printf '%s\n' '__FLEETLOOM_REBOOT_PKGS__'
cat /var/run/reboot-required.pkgs 2>/dev/null
printf '%s\n' '__FLEETLOOM_KERNEL__'
uname -r 2>/dev/null
printf '%s\n' '__FLEETLOOM_KERNEL_LATEST__'
ls -1 /boot/vmlinuz-* 2>/dev/null | sed 's|.*/vmlinuz-||' | sort -V | tail -n 1
printf '%s\n' '__FLEETLOOM_NEEDRESTART__'
if command -v needrestart >/dev/null 2>&1; then
  needrestart -b 2>/dev/null
fi
printf '%s\n' '__FLEETLOOM_FAILED_UNITS__'
systemctl --failed --no-legend 2>/dev/null
printf '%s\n' '__FLEETLOOM_PORTS__'
ss -tlnH 2>/dev/null
printf '%s\n' '__FLEETLOOM_GPU__'
nvidia-smi --query-gpu=name,memory.total,memory.free,utilization.gpu --format=csv,noheader,nounits 2>/dev/null
printf '%s\n' '__FLEETLOOM_DOCKER_PS__'
# Response-driven format ladder: rich (compose label) → simple (no Labels) → minimal.
# Exit 0 with empty output means daemon OK / no containers; non-zero means try next format.
_fl_ps_fmt=none
_fl_ps_out=$(docker ps -a --format '{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.State}}\t{{.Status}}\t{{.Ports}}\t{{index .Labels "com.docker.compose.project"}}' 2>/dev/null) && _fl_ps_fmt=rich
if [ "$_fl_ps_fmt" = none ]; then
  _fl_ps_out=$(docker ps -a --format '{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.State}}\t{{.Status}}\t{{.Ports}}' 2>/dev/null) && _fl_ps_fmt=simple
fi
if [ "$_fl_ps_fmt" = none ]; then
  _fl_ps_out=$(docker ps -a --format '{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.State}}\t{{.Status}}' 2>/dev/null) && _fl_ps_fmt=minimal
fi
if [ -n "$_fl_ps_out" ]; then
  printf '%s\n' "$_fl_ps_out"
fi
printf '%s\n' '__FLEETLOOM_DOCKER_PS_FMT__'
printf '%s\n' "$_fl_ps_fmt"
printf '%s\n' '__FLEETLOOM_DOCKER_STATS__'
docker stats --no-stream --format '{{.ID}}\t{{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}\t{{.MemPerc}}' 2>/dev/null
printf '%s\n' '__FLEETLOOM_DOCKER_NETWORKS__'
docker network ls --format '{{.Name}}\t{{.Driver}}' 2>/dev/null
printf '%s\n' '__FLEETLOOM_COMPOSE_DIRS__'
docker ps -a --format '{{index .Labels "com.docker.compose.project"}}\t{{index .Labels "com.docker.compose.project.working_dir"}}' 2>/dev/null
printf '%s\n' '__FLEETLOOM_CONTAINER_NETWORKS__'
for cid in $(docker ps -q 2>/dev/null); do
  docker inspect -f '{{.Name}}{{"\t"}}{{range $k, $_ := .NetworkSettings.Networks}}{{$k}} {{end}}' "$cid" 2>/dev/null
done
printf '%s\n' '__FLEETLOOM_TAILSCALE_SERVE__'
if command -v tailscale >/dev/null 2>&1; then
  if tailscale serve status 2>/dev/null | grep -qiE 'http|https|tcp|Funnel|Serve|proxy'; then
    echo yes
  else
    echo no
  fi
else
  echo no
fi
`

// remoteScript is the baseline probe with no declared units (tests / docs).
var remoteScript = BuildRemoteScript(nil)

// Cap on journal lines pulled per unit for liveness (status poll stays small).
const maxUnitJournalLines = 20

// BuildRemoteScript returns the capacity probe, optionally probing inventory-declared
// systemd units via allowlisted systemctl show (never a fleet-wide list-units dump).
// Units with journal liveness also get a capped journalctl -u slice.
func BuildRemoteScript(units []inventory.ExpectedUnit) string {
	selected := selectUnitsForCollect(units)
	journalUnits := selectJournalUnitsForCollect(units)
	var b strings.Builder
	b.Grow(len(remoteScriptBase) + 256 + len(selected)*180 + len(journalUnits)*120)
	b.WriteString(remoteScriptBase)
	fmt.Fprintf(&b, "printf '%%s\\n' '%s'\n", markerUnitStatuses)
	for _, unit := range selected {
		quoted := shellSingleQuote(unit)
		fmt.Fprintf(&b, "printf 'UNIT %%s\\n' %s\n", quoted)
		fmt.Fprintf(&b, "systemctl show --no-pager %s -- %s 2>/dev/null\n", unitShowProperties, quoted)
		b.WriteString("printf '\\n'\n")
	}
	fmt.Fprintf(&b, "printf '%%s\\n' '%s'\n", markerUnitJournals)
	for _, unit := range journalUnits {
		quoted := shellSingleQuote(unit)
		fmt.Fprintf(&b, "printf 'UNIT %%s\\n' %s\n", quoted)
		fmt.Fprintf(&b, "journalctl --no-pager -q -o short-iso -u %s -n %d 2>/dev/null\n", quoted, maxUnitJournalLines)
		b.WriteString("printf '\\n'\n")
	}
	fmt.Fprintf(&b, "printf '%%s\\n' '%s'\n", markerEnd)
	return b.String()
}

func selectUnitsForCollect(units []inventory.ExpectedUnit) []string {
	out := make([]string, 0, len(units))
	seen := make(map[string]struct{}, len(units))
	for _, u := range units {
		name := strings.TrimSpace(u.Unit)
		if !inventory.ValidExpectedUnitName(name) {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
		if len(out) >= maxExpectedUnitsCollect {
			break
		}
	}
	return out
}

func selectJournalUnitsForCollect(units []inventory.ExpectedUnit) []string {
	out := make([]string, 0, len(units))
	seen := make(map[string]struct{}, len(units))
	for _, u := range units {
		if !unitNeedsJournalCollect(u) {
			continue
		}
		name := strings.TrimSpace(u.Unit)
		if u.Liveness != nil {
			if ju := strings.TrimSpace(u.Liveness.JournalUnit); ju != "" {
				name = ju
			}
		}
		if !inventory.ValidExpectedUnitName(name) {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
		if len(out) >= maxExpectedUnitsCollect {
			break
		}
	}
	return out
}

func unitNeedsJournalCollect(u inventory.ExpectedUnit) bool {
	l := u.Liveness
	if l == nil {
		return false
	}
	return len(l.Prefixes) > 0 || len(l.Patterns) > 0 || strings.TrimSpace(l.Profile) != ""
}

// shellSingleQuote wraps s in single quotes for a POSIX shell.
// Only call with ValidExpectedUnitName(s); unit names never contain '.
func shellSingleQuote(s string) string {
	return "'" + s + "'"
}

// doctorScript is a lightweight connectivity / tooling probe (fail-soft).
const doctorScript = `set +e
printf '%s\n' '__FLEETLOOM_DOCTOR_TOOLS__'
command -v free >/dev/null 2>&1 && echo free=ok || echo free=missing
command -v df >/dev/null 2>&1 && echo df=ok || echo df=missing
command -v nproc >/dev/null 2>&1 && echo nproc=ok || echo nproc=missing
command -v docker >/dev/null 2>&1 && echo docker=ok || echo docker=missing
printf '%s\n' '__FLEETLOOM_DOCTOR_DOCKER__'
docker info >/dev/null 2>&1 && echo ok || echo fail
printf '%s\n' '__FLEETLOOM_DOCTOR_DOCKER_PS_FMT__'
_fl_doc_ps_fmt=none
docker ps -a --format '{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.State}}\t{{.Status}}\t{{.Ports}}\t{{index .Labels "com.docker.compose.project"}}' >/dev/null 2>&1 && _fl_doc_ps_fmt=rich
if [ "$_fl_doc_ps_fmt" = none ]; then
  docker ps -a --format '{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.State}}\t{{.Status}}\t{{.Ports}}' >/dev/null 2>&1 && _fl_doc_ps_fmt=simple
fi
if [ "$_fl_doc_ps_fmt" = none ]; then
  docker ps -a --format '{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.State}}\t{{.Status}}' >/dev/null 2>&1 && _fl_doc_ps_fmt=minimal
fi
printf '%s\n' "$_fl_doc_ps_fmt"
printf '%s\n' '__FLEETLOOM_DOCTOR_DOCKER_STATS__'
docker stats --no-stream --format '{{.ID}}\t{{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}\t{{.MemPerc}}' >/dev/null 2>&1 && echo ok || echo fail
printf '%s\n' '__FLEETLOOM_END__'
`
