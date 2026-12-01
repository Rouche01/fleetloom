package collect

// remoteScript gathers host facts in one SSH round-trip.
// Sections are delimited so partial failures (especially Docker) are recoverable.
const remoteScript = `set +e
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
printf '%s\n' '__FLEETLOOM_DF__'
df -P -x tmpfs -x devtmpfs -x overlay -x squashfs 2>/dev/null
printf '%s\n' '__FLEETLOOM_REBOOT__'
if [ -f /var/run/reboot-required ]; then echo yes; else echo no; fi
printf '%s\n' '__FLEETLOOM_FAILED_UNITS__'
systemctl --failed --no-legend 2>/dev/null
printf '%s\n' '__FLEETLOOM_PORTS__'
ss -tlnH 2>/dev/null
printf '%s\n' '__FLEETLOOM_GPU__'
nvidia-smi --query-gpu=name,memory.total,memory.free,utilization.gpu --format=csv,noheader,nounits 2>/dev/null
printf '%s\n' '__FLEETLOOM_DOCKER_PS__'
docker ps -a --format '{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.State}}\t{{.Status}}\t{{.Ports}}\t{{index .Labels "com.docker.compose.project"}}' 2>/dev/null
printf '%s\n' '__FLEETLOOM_DOCKER_STATS__'
docker stats --no-stream --format '{{.ID}}\t{{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}\t{{.MemPerc}}' 2>/dev/null
printf '%s\n' '__FLEETLOOM_END__'
`

// doctorScript is a lightweight connectivity / tooling probe (fail-soft).
const doctorScript = `set +e
printf '%s\n' '__FLEETLOOM_DOCTOR_TOOLS__'
command -v free >/dev/null 2>&1 && echo free=ok || echo free=missing
command -v df >/dev/null 2>&1 && echo df=ok || echo df=missing
command -v nproc >/dev/null 2>&1 && echo nproc=ok || echo nproc=missing
command -v docker >/dev/null 2>&1 && echo docker=ok || echo docker=missing
printf '%s\n' '__FLEETLOOM_DOCTOR_DOCKER__'
docker info >/dev/null 2>&1 && echo ok || echo fail
printf '%s\n' '__FLEETLOOM_END__'
`
