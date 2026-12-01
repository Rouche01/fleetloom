package collect

// remoteScript gathers host facts in one SSH round-trip.
// Sections are delimited so partial failures (especially Docker) are recoverable.
const remoteScript = `set +e
printf '%s\n' '__FLEETLOOM_HOSTNAME__'
hostname 2>/dev/null
printf '%s\n' '__FLEETLOOM_UPTIME__'
uptime 2>/dev/null
printf '%s\n' '__FLEETLOOM_NPROC__'
nproc 2>/dev/null
printf '%s\n' '__FLEETLOOM_FREE__'
free -b 2>/dev/null
printf '%s\n' '__FLEETLOOM_DF__'
df -P / 2>/dev/null
printf '%s\n' '__FLEETLOOM_DOCKER_PS__'
docker ps -a --format '{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.State}}\t{{.Status}}\t{{.Ports}}\t{{index .Labels "com.docker.compose.project"}}' 2>/dev/null
printf '%s\n' '__FLEETLOOM_DOCKER_STATS__'
docker stats --no-stream --format '{{.ID}}\t{{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}\t{{.MemPerc}}' 2>/dev/null
printf '%s\n' '__FLEETLOOM_END__'
`
