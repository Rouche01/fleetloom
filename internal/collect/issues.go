package collect

import (
	"fmt"

	"github.com/Rouche01/fleetloom/internal/model"
)

// Stable collection issue codes (component.topic). Keep in sync with doctor where applicable.
const (
	codeUptimeMissing       = "uptime.missing"
	codeUptimeParse         = "uptime.parse"
	codeNprocMissing        = "nproc.missing"
	codeNprocParse          = "nproc.parse"
	codeFreeMissing         = "free.missing"
	codeFreeParse           = "free.parse"
	codeMemoryPSIParse      = "memory.psi.parse"
	codeCPUPSIParse         = "cpu.psi.parse"
	codeUptimeSecParse      = "uptime.sec.parse"
	codeDFMissing           = "disk.df.missing"
	codeDFParse             = "disk.df.parse"
	codeStorageMount        = "storageMount.not_found"
	codeDockerUnavailable   = "docker.unavailable"
	codeDockerEmpty         = "docker.empty"
	codeDockerPS            = "docker.ps"
	codeDockerStats         = "docker.stats"
	codeDockerPSFormat      = "docker.ps.format"
	codeSSHUnreachable      = "ssh.unreachable"
	codeUnitStatusesMissing = "unit.statuses.missing"
)

// Shared remediation hints (collection issues + doctor checks).
const (
	hintDockerUnavailable   = "Install Docker (or ensure the SSH user can run docker info / docker ps). Start dockerd or add the user to the docker group, then re-login."
	hintDockerPS            = "Check that docker ps -a --format works for the SSH user (try without Go template Labels if needed)"
	hintDockerStats         = "Check that docker stats --no-stream --format works for the SSH user"
	hintDockerPSFormat      = "Upgrade the Docker CLI if you need compose labels from docker ps; Fleetloom falls back to simpler formats automatically"
	hintSSHUnreachable      = "Check Tailscale/SSH alias, user, IdentityFile, and that BatchMode SSH works without a password prompt; run fleetloom doctor"
	hintUnitStatusesMissing = "upgrade CLI or re-run status; unit section is appended for expectedUnits"
)

func appendIssue(facts *model.HostFacts, code string, severity model.CollectionIssueSeverity, message, impact, hint, detail string) {
	facts.AppendCollectionIssue(model.NewCollectionIssue(code, severity, message, impact, hint, detail))
}

func issueUptimeMissing(facts *model.HostFacts) {
	appendIssue(facts, codeUptimeMissing, model.CollectionSeverityError,
		"uptime output missing",
		"Load averages unavailable; pressure and placement load signals are degraded",
		"Ensure uptime is installed and visible to the SSH user",
		"")
}

func issueUptimeParse(facts *model.HostFacts, err error) {
	appendIssue(facts, codeUptimeParse, model.CollectionSeverityError,
		"could not parse uptime output",
		"Load averages unavailable; pressure and placement load signals are degraded",
		"Check that uptime prints a standard load average line",
		err.Error())
}

func issueNprocMissing(facts *model.HostFacts) {
	appendIssue(facts, codeNprocMissing, model.CollectionSeverityError,
		"nproc output missing",
		"CPU core count unknown; per-core load signals are degraded",
		"Install coreutils (nproc) on the host",
		"")
}

func issueNprocParse(facts *model.HostFacts, err error) {
	appendIssue(facts, codeNprocParse, model.CollectionSeverityError,
		"could not parse nproc output",
		"CPU core count unknown; per-core load signals are degraded",
		"Ensure nproc prints a single integer",
		err.Error())
}

func issueFreeMissing(facts *model.HostFacts) {
	appendIssue(facts, codeFreeMissing, model.CollectionSeverityError,
		"free output missing",
		"Memory and swap capacity facts are unavailable",
		"Install procps (free) on the host, then run fleetloom doctor",
		"")
}

func issueFreeParse(facts *model.HostFacts, err error) {
	appendIssue(facts, codeFreeParse, model.CollectionSeverityError,
		"could not parse free output",
		"Memory and swap capacity facts are unavailable",
		"Ensure free -b works for the SSH user",
		err.Error())
}

func issueMemoryPSIParse(facts *model.HostFacts, err error) {
	appendIssue(facts, codeMemoryPSIParse, model.CollectionSeverityInfo,
		"could not parse memory PSI",
		"Pressure detection falls back to MemAvailable only",
		"",
		err.Error())
}

func issueCPUPSIParse(facts *model.HostFacts, err error) {
	appendIssue(facts, codeCPUPSIParse, model.CollectionSeverityInfo,
		"could not parse CPU PSI",
		"CPU contention detection falls back to load averages only",
		"",
		err.Error())
}

func issueUptimeSecParse(facts *model.HostFacts, err error) {
	appendIssue(facts, codeUptimeSecParse, model.CollectionSeverityInfo,
		"could not parse /proc/uptime",
		"Host uptime seconds unavailable (non-blocking)",
		"",
		err.Error())
}

func issueDFMissing(facts *model.HostFacts) {
	appendIssue(facts, codeDFMissing, model.CollectionSeverityError,
		"df output missing",
		"Disk capacity facts are unavailable",
		"Ensure df is installed and readable for the SSH user",
		"")
}

func issueDFParse(facts *model.HostFacts, err error) {
	appendIssue(facts, codeDFParse, model.CollectionSeverityError,
		"could not parse df output",
		"Disk capacity facts are unavailable",
		"Ensure df -P works for the SSH user",
		err.Error())
}

func issueStorageMountNotFound(facts *model.HostFacts, prefer string) {
	appendIssue(facts, codeStorageMount, model.CollectionSeverityWarn,
		fmt.Sprintf("configured storageMount %q not found in df output; using fallback mount", prefer),
		"Primary disk metrics may not match the intended volume",
		"Fix storageMount in servers.json to a mount point present in df, or clear it to use /",
		prefer)
}

func issueDockerUnavailable(facts *model.HostFacts) {
	appendIssue(facts, codeDockerUnavailable, model.CollectionSeverityError,
		"no container data (daemon missing or inaccessible)",
		"Container inventory, service drift, and per-service CPU/mem advice are unavailable",
		hintDockerUnavailable,
		facts.DockerPSFormat)
}

func issueDockerEmpty(facts *model.HostFacts) {
	appendIssue(facts, codeDockerEmpty, model.CollectionSeverityInfo,
		"Docker reachable but no containers reported",
		"Host capacity facts are intact; there is nothing to list for services yet",
		"",
		facts.DockerPSFormat)
}

func issueDockerPSMissing(facts *model.HostFacts) {
	appendIssue(facts, codeDockerPS, model.CollectionSeverityWarn,
		"docker ps data missing; using docker stats only",
		"Container identity (image/state/ports/compose) may be incomplete; CPU/mem still collected",
		hintDockerPS,
		facts.DockerPSFormat)
}

func issueDockerStatsMissing(facts *model.HostFacts) {
	appendIssue(facts, codeDockerStats, model.CollectionSeverityWarn,
		"docker stats data missing; using docker ps only",
		"No live per-container CPU/mem; identity and state still collected",
		hintDockerStats,
		facts.DockerPSFormat)
}

func issueDockerPSFormatDegraded(facts *model.HostFacts) {
	appendIssue(facts, codeDockerPSFormat, model.CollectionSeverityInfo,
		fmt.Sprintf("docker ps used %s format (rich format unavailable)", facts.DockerPSFormat),
		"Compose project labels may be missing; container identity and stats still collected",
		hintDockerPSFormat,
		facts.DockerPSFormat)
}

func issueUnitStatusesMissing(facts *model.HostFacts) {
	appendIssue(facts, codeUnitStatusesMissing, model.CollectionSeverityInfo,
		"expected unit status section missing from remote output",
		"declared systemd units were not probed",
		hintUnitStatusesMissing,
		"")
}

func issueSSHUnreachable(facts *model.HostFacts, detail string) {
	appendIssue(facts, codeSSHUnreachable, model.CollectionSeverityError,
		"SSH poll failed",
		"No live facts for this host",
		hintSSHUnreachable,
		detail)
}
