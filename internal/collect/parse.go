package collect

import (
	"bufio"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
)

const (
	markerHostname          = "__FLEETLOOM_HOSTNAME__"
	markerUptime            = "__FLEETLOOM_UPTIME__"
	markerUptimeSec         = "__FLEETLOOM_UPTIME_SEC__"
	markerNproc             = "__FLEETLOOM_NPROC__"
	markerFree              = "__FLEETLOOM_FREE__"
	markerMemoryPSI         = "__FLEETLOOM_MEMORY_PSI__"
	markerCPUPSI            = "__FLEETLOOM_CPU_PSI__"
	markerDF                = "__FLEETLOOM_DF__"
	markerReboot            = "__FLEETLOOM_REBOOT__"
	markerRebootPkgs        = "__FLEETLOOM_REBOOT_PKGS__"
	markerKernel            = "__FLEETLOOM_KERNEL__"
	markerKernelLatest      = "__FLEETLOOM_KERNEL_LATEST__"
	markerNeedrestart       = "__FLEETLOOM_NEEDRESTART__"
	markerFailedUnits       = "__FLEETLOOM_FAILED_UNITS__"
	markerUnitStatuses      = "__FLEETLOOM_UNIT_STATUSES__"
	markerUnitJournals      = "__FLEETLOOM_UNIT_JOURNALS__"
	markerPorts             = "__FLEETLOOM_PORTS__"
	markerGPU               = "__FLEETLOOM_GPU__"
	markerDockerPS          = "__FLEETLOOM_DOCKER_PS__"
	markerDockerPSFmt       = "__FLEETLOOM_DOCKER_PS_FMT__"
	markerDockerStats       = "__FLEETLOOM_DOCKER_STATS__"
	markerDockerNetworks    = "__FLEETLOOM_DOCKER_NETWORKS__"
	markerComposeDirs       = "__FLEETLOOM_COMPOSE_DIRS__"
	markerContainerNetworks = "__FLEETLOOM_CONTAINER_NETWORKS__"
	markerTailscaleServe    = "__FLEETLOOM_TAILSCALE_SERVE__"
	markerDoctorTools       = "__FLEETLOOM_DOCTOR_TOOLS__"
	markerDoctorDocker      = "__FLEETLOOM_DOCTOR_DOCKER__"
	markerDoctorDockerPSFmt = "__FLEETLOOM_DOCTOR_DOCKER_PS_FMT__"
	markerDoctorDockerStats = "__FLEETLOOM_DOCTOR_DOCKER_STATS__"
	markerEnd               = "__FLEETLOOM_END__"
)

// ParseRemoteOutput turns one remote script dump into HostFacts for a server.
func ParseRemoteOutput(server inventory.ResolvedServer, raw string, collectedAt time.Time) model.HostFacts {
	sections := splitSections(raw)
	expectedUnits, intents := expectedUnitIntentFromServer(server)

	facts := model.HostFacts{
		ServerID:            server.ID,
		Name:                server.Name,
		Tags:                append([]string(nil), server.Tags...),
		ExpectedServices:    append([]string(nil), server.ExpectedServices...),
		ExpectedUnits:       expectedUnits,
		ExpectedUnitIntents: intents,
		UnitStatuses:        []model.UnitStatusFacts{},
		UnitJournalSnippets: []model.UnitJournalSnippet{},
		StorageMount:        strings.TrimSpace(server.StorageMount),
		Reachable:           true,
		CollectedAt:         collectedAt,
		Mounts:              []model.MountFacts{},
		FailedUnits:         []string{},
		ListeningPorts:      []int{},
		GPUs:                []model.GPUFacts{},
		Containers:          []model.ContainerFacts{},
		DockerNetworks:      []string{},
		ComposeStackDirs:    []model.ComposeStackDir{},
		Proxies:             []model.ProxyFacts{},
		ContainerNetworks:   map[string][]string{},
	}

	if v := strings.TrimSpace(sections[markerHostname]); v != "" {
		facts.Hostname = firstLine(v)
	}

	if v := strings.TrimSpace(sections[markerUptime]); v != "" {
		if load1, load5, load15, err := parseUptime(v); err != nil {
			issueUptimeParse(&facts, err)
		} else {
			facts.Load1, facts.Load5, facts.Load15 = load1, load5, load15
		}
	} else {
		issueUptimeMissing(&facts)
	}

	if v := strings.TrimSpace(sections[markerNproc]); v != "" {
		if cores, err := strconv.Atoi(firstLine(v)); err != nil {
			issueNprocParse(&facts, err)
		} else {
			facts.CPUCores = cores
		}
	} else {
		issueNprocMissing(&facts)
	}

	if v := strings.TrimSpace(sections[markerFree]); v != "" {
		if err := parseFree(v, &facts); err != nil {
			issueFreeParse(&facts, err)
		}
	} else {
		issueFreeMissing(&facts)
	}

	if v := strings.TrimSpace(sections[markerMemoryPSI]); v != "" {
		if psi, err := parsePSI(v); err != nil {
			issueMemoryPSIParse(&facts, err)
		} else {
			facts.MemoryPSI = psi
		}
	}

	if v := strings.TrimSpace(sections[markerCPUPSI]); v != "" {
		if psi, err := parsePSI(v); err != nil {
			issueCPUPSIParse(&facts, err)
		} else {
			facts.CPUPSI = psi
		}
	}

	if v := strings.TrimSpace(sections[markerUptimeSec]); v != "" {
		if sec, err := parseUptimeSeconds(v); err != nil {
			issueUptimeSecParse(&facts, err)
		} else {
			facts.UptimeSeconds = sec
		}
	}

	if v := strings.TrimSpace(sections[markerDF]); v != "" {
		if err := parseDF(v, &facts); err != nil {
			issueDFParse(&facts, err)
		} else {
			applyPrimaryDisk(&facts)
		}
	} else {
		issueDFMissing(&facts)
	}

	if v := strings.TrimSpace(sections[markerReboot]); v != "" {
		facts.RebootRequired = strings.EqualFold(firstLine(v), "yes")
	}

	if v := strings.TrimSpace(sections[markerRebootPkgs]); v != "" {
		facts.RebootPackages = parseLineList(v)
	}

	if v := strings.TrimSpace(sections[markerKernel]); v != "" {
		facts.KernelRunning = firstLine(v)
	}
	if v := strings.TrimSpace(sections[markerKernelLatest]); v != "" {
		facts.KernelInstalledLatest = firstLine(v)
	}
	if facts.KernelRunning != "" && facts.KernelInstalledLatest != "" &&
		facts.KernelRunning != facts.KernelInstalledLatest {
		facts.KernelUpdatePending = true
	}

	if v := strings.TrimSpace(sections[markerNeedrestart]); v != "" {
		facts.ServiceRestartsSuggested = parseNeedrestartServices(v)
	}

	if v := strings.TrimSpace(sections[markerFailedUnits]); v != "" {
		facts.FailedUnits = parseFailedUnits(v)
	}

	if _, ok := sections[markerUnitStatuses]; ok {
		facts.UnitStatuses = parseUnitStatuses(sections[markerUnitStatuses])
	} else if len(expectedUnits) > 0 {
		issueUnitStatusesMissing(&facts)
	}

	if _, ok := sections[markerUnitJournals]; ok {
		facts.UnitJournalSnippets = parseUnitJournals(sections[markerUnitJournals])
	}

	if v := strings.TrimSpace(sections[markerPorts]); v != "" {
		facts.ListeningPorts = parseListeningPorts(v)
	}

	if v := strings.TrimSpace(sections[markerGPU]); v != "" {
		facts.GPUs = parseGPUs(v)
	}

	psByID := map[string]model.ContainerFacts{}
	psSection := strings.TrimSpace(sections[markerDockerPS])
	psFmt := strings.ToLower(strings.TrimSpace(firstLine(sections[markerDockerPSFmt])))
	switch psFmt {
	case "rich", "simple", "minimal", "none":
		facts.DockerPSFormat = psFmt
	}
	statsSection := strings.TrimSpace(sections[markerDockerStats])
	if psSection == "" && statsSection == "" {
		switch facts.DockerPSFormat {
		case "rich", "simple", "minimal":
			// Ladder succeeded with empty output → daemon OK, no containers.
			issueDockerEmpty(&facts)
		default:
			issueDockerUnavailable(&facts)
		}
	} else {
		if psSection != "" {
			for _, c := range parseDockerPS(psSection) {
				psByID[c.ID] = c
			}
			switch facts.DockerPSFormat {
			case "simple", "minimal":
				issueDockerPSFormatDegraded(&facts)
			}
		} else {
			issueDockerPSMissing(&facts)
		}
		if statsSection != "" {
			for _, c := range parseDockerStats(statsSection) {
				base, ok := psByID[c.ID]
				if !ok {
					// Stats may use truncated IDs; try prefix match.
					base, ok = findByIDPrefix(psByID, c.ID)
				}
				if ok {
					base.CPUPercent = c.CPUPercent
					base.MemoryUsedMB = c.MemoryUsedMB
					base.MemoryLimitMB = c.MemoryLimitMB
					base.MemoryPercent = c.MemoryPercent
					if base.Name == "" {
						base.Name = c.Name
					}
					psByID[base.ID] = base
				} else {
					psByID[c.ID] = c
				}
			}
		} else {
			issueDockerStatsMissing(&facts)
		}
		for _, c := range psByID {
			facts.Containers = append(facts.Containers, c)
		}
	}

	if v := strings.TrimSpace(sections[markerDockerNetworks]); v != "" {
		facts.DockerNetworks = parseDockerNetworks(v)
	}

	if v := strings.TrimSpace(sections[markerComposeDirs]); v != "" {
		facts.ComposeStackDirs = parseComposeDirs(v)
	}

	if v := strings.TrimSpace(sections[markerContainerNetworks]); v != "" {
		facts.ContainerNetworks = parseContainerNetworks(v)
	}

	if v := strings.TrimSpace(sections[markerTailscaleServe]); v != "" {
		facts.TailscaleServe = strings.EqualFold(firstLine(v), "yes")
	}

	facts.Proxies = detectProxies(facts)
	return facts
}

func splitSections(raw string) map[string]string {
	out := map[string]string{}
	markers := []string{
		markerHostname,
		markerUptime,
		markerUptimeSec,
		markerNproc,
		markerFree,
		markerMemoryPSI,
		markerCPUPSI,
		markerDF,
		markerReboot,
		markerRebootPkgs,
		markerKernel,
		markerKernelLatest,
		markerNeedrestart,
		markerFailedUnits,
		markerUnitStatuses,
		markerUnitJournals,
		markerPorts,
		markerGPU,
		markerDockerPS,
		markerDockerPSFmt,
		markerDockerStats,
		markerDockerNetworks,
		markerComposeDirs,
		markerContainerNetworks,
		markerTailscaleServe,
		markerDoctorTools,
		markerDoctorDocker,
		markerDoctorDockerPSFmt,
		markerDoctorDockerStats,
		markerEnd,
	}

	current := ""
	var b strings.Builder
	scanner := bufio.NewScanner(strings.NewReader(raw))
	// Allow long docker lines.
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if isMarker(line, markers) {
			if current != "" {
				out[current] = strings.TrimSuffix(b.String(), "\n")
			}
			current = strings.TrimSpace(line)
			b.Reset()
			continue
		}
		if current == "" || current == markerEnd {
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	if current != "" && current != markerEnd {
		out[current] = strings.TrimSuffix(b.String(), "\n")
	}
	return out
}

func isMarker(line string, markers []string) bool {
	trimmed := strings.TrimSpace(line)
	for _, m := range markers {
		if trimmed == m {
			return true
		}
	}
	return false
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}

func parseUptime(raw string) (float64, float64, float64, error) {
	line := firstLine(raw)
	idx := strings.LastIndex(line, "load average:")
	if idx < 0 {
		idx = strings.LastIndex(line, "load averages:")
	}
	if idx < 0 {
		return 0, 0, 0, fmt.Errorf("no load average in %q", line)
	}
	part := strings.TrimSpace(line[idx:])
	part = strings.TrimPrefix(part, "load average:")
	part = strings.TrimPrefix(part, "load averages:")
	part = strings.TrimSpace(part)
	fields := strings.Split(part, ",")
	if len(fields) < 3 {
		return 0, 0, 0, fmt.Errorf("expected 3 load averages in %q", part)
	}
	load1, err := strconv.ParseFloat(strings.TrimSpace(fields[0]), 64)
	if err != nil {
		return 0, 0, 0, err
	}
	load5, err := strconv.ParseFloat(strings.TrimSpace(fields[1]), 64)
	if err != nil {
		return 0, 0, 0, err
	}
	load15, err := strconv.ParseFloat(strings.TrimSpace(fields[2]), 64)
	if err != nil {
		return 0, 0, 0, err
	}
	return load1, load5, load15, nil
}

func parsePSI(raw string) (*model.PSIFacts, error) {
	psi := &model.PSIFacts{}
	saw := false
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		kind := strings.ToLower(fields[0])
		if kind != "some" && kind != "full" {
			continue
		}
		avgs := map[string]float64{}
		for _, field := range fields[1:] {
			key, val, ok := strings.Cut(field, "=")
			if !ok {
				continue
			}
			f, err := strconv.ParseFloat(val, 64)
			if err != nil {
				return nil, fmt.Errorf("psi %s %s: %w", kind, key, err)
			}
			avgs[key] = f
		}
		_, has10 := avgs["avg10"]
		_, has60 := avgs["avg60"]
		_, has300 := avgs["avg300"]
		if !has10 && !has60 && !has300 {
			return nil, fmt.Errorf("psi %s: missing avg fields", kind)
		}
		switch kind {
		case "some":
			psi.SomeAvg10 = avgs["avg10"]
			psi.SomeAvg60 = avgs["avg60"]
			psi.SomeAvg300 = avgs["avg300"]
			saw = true
		case "full":
			psi.FullAvg10 = avgs["avg10"]
			psi.FullAvg60 = avgs["avg60"]
			psi.FullAvg300 = avgs["avg300"]
			saw = true
		}
	}
	if !saw {
		return nil, fmt.Errorf("no some/full lines found")
	}
	return psi, nil
}

func parseFree(raw string, facts *model.HostFacts) error {
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(strings.ToLower(line), "total") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		label := strings.TrimSuffix(strings.ToLower(fields[0]), ":")
		switch label {
		case "mem":
			total, err := strconv.ParseInt(fields[1], 10, 64)
			if err != nil {
				return fmt.Errorf("mem total: %w", err)
			}
			used, err := strconv.ParseInt(fields[2], 10, 64)
			if err != nil {
				return fmt.Errorf("mem used: %w", err)
			}
			facts.MemoryTotalMB = bytesToMB(total)
			facts.MemoryUsedMB = bytesToMB(used)
			// Prefer "available" column when present (index 6 on modern free -b).
			if len(fields) >= 7 {
				avail, err := strconv.ParseInt(fields[6], 10, 64)
				if err != nil {
					return fmt.Errorf("mem available: %w", err)
				}
				facts.MemoryAvailMB = bytesToMB(avail)
			} else {
				free, err := strconv.ParseInt(fields[3], 10, 64)
				if err != nil {
					return fmt.Errorf("mem free: %w", err)
				}
				facts.MemoryAvailMB = bytesToMB(free)
			}
		case "swap":
			total, err := strconv.ParseInt(fields[1], 10, 64)
			if err != nil {
				return fmt.Errorf("swap total: %w", err)
			}
			used, err := strconv.ParseInt(fields[2], 10, 64)
			if err != nil {
				return fmt.Errorf("swap used: %w", err)
			}
			facts.SwapTotalMB = bytesToMB(total)
			facts.SwapUsedMB = bytesToMB(used)
		}
	}
	if facts.MemoryTotalMB == 0 {
		return fmt.Errorf("no Mem: line found")
	}
	return nil
}

func parseDF(raw string, facts *model.HostFacts) error {
	scanner := bufio.NewScanner(strings.NewReader(raw))
	var mounts []model.MountFacts
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "Filesystem") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 6 {
			continue
		}
		// df -P: Filesystem 1024-blocks Used Available Capacity Mounted on
		blocks, err := strconv.ParseFloat(fields[1], 64)
		if err != nil {
			continue
		}
		avail, err := strconv.ParseFloat(fields[3], 64)
		if err != nil {
			continue
		}
		capacity := strings.TrimSuffix(fields[4], "%")
		usedPct, err := strconv.ParseFloat(capacity, 64)
		if err != nil {
			continue
		}
		mountPoint := fields[len(fields)-1]
		mounts = append(mounts, model.MountFacts{
			Filesystem:  fields[0],
			MountPoint:  mountPoint,
			TotalGB:     blocks / (1024 * 1024),
			FreeGB:      avail / (1024 * 1024),
			UsedPercent: usedPct,
		})
	}
	if len(mounts) == 0 {
		return fmt.Errorf("no filesystem row")
	}
	facts.Mounts = mounts
	return nil
}

func applyPrimaryDisk(facts *model.HostFacts) {
	if len(facts.Mounts) == 0 {
		return
	}
	chosen := facts.Mounts[0]
	if prefer := strings.TrimSpace(facts.StorageMount); prefer != "" {
		found := false
		for _, m := range facts.Mounts {
			if m.MountPoint == prefer {
				chosen = m
				found = true
				break
			}
		}
		if !found {
			issueStorageMountNotFound(facts, prefer)
			for _, m := range facts.Mounts {
				if m.MountPoint == "/" {
					chosen = m
					found = true
					break
				}
			}
			if !found {
				chosen = facts.Mounts[0]
			}
		}
	} else {
		for _, m := range facts.Mounts {
			if m.MountPoint == "/" {
				chosen = m
				break
			}
		}
	}
	facts.DiskTotalGB = chosen.TotalGB
	facts.DiskFreeGB = chosen.FreeGB
	facts.DiskUsedPercent = chosen.UsedPercent
}

func parseUptimeSeconds(raw string) (float64, error) {
	line := firstLine(raw)
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return 0, fmt.Errorf("empty /proc/uptime")
	}
	sec, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0, err
	}
	return sec, nil
}

func expectedUnitIntentFromServer(server inventory.ResolvedServer) ([]string, []model.ExpectedUnitIntent) {
	names := make([]string, 0, len(server.ExpectedUnits))
	intents := make([]model.ExpectedUnitIntent, 0, len(server.ExpectedUnits))
	for _, u := range server.ExpectedUnits {
		name := strings.TrimSpace(u.Unit)
		if name == "" {
			continue
		}
		names = append(names, name)
		intent := model.ExpectedUnitIntent{Unit: name}
		if u.Liveness != nil {
			intent.Liveness = &model.UnitLivenessIntent{
				JournalUnit:     strings.TrimSpace(u.Liveness.JournalUnit),
				MustMatchWithin: strings.TrimSpace(u.Liveness.MustMatchWithin),
				Prefixes:        append([]string(nil), u.Liveness.Prefixes...),
				Patterns:        append([]string(nil), u.Liveness.Patterns...),
				Profile:         strings.TrimSpace(u.Liveness.Profile),
			}
			if u.Liveness.Listen != nil {
				intent.Liveness.Listen = &model.UnitListenIntent{
					Host: strings.TrimSpace(u.Liveness.Listen.Host),
					Port: u.Liveness.Listen.Port,
				}
			}
		}
		intents = append(intents, intent)
	}
	return names, intents
}

func parseUnitJournals(raw string) []model.UnitJournalSnippet {
	out := []model.UnitJournalSnippet{}
	var cur *model.UnitJournalSnippet
	flush := func() {
		if cur == nil {
			return
		}
		out = append(out, *cur)
		cur = nil
	}
	scanner := bufio.NewScanner(strings.NewReader(raw))
	scanner.Buffer(make([]byte, 0, 64*1024), 256*1024)
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			flush()
			continue
		}
		if strings.HasPrefix(trimmed, "UNIT ") {
			flush()
			name := strings.TrimSpace(strings.TrimPrefix(trimmed, "UNIT "))
			cur = &model.UnitJournalSnippet{Unit: name, Lines: []string{}}
			continue
		}
		if cur == nil {
			continue
		}
		if len(cur.Lines) >= maxUnitJournalLines {
			continue
		}
		// Cap line length so status JSON stays bounded.
		if len(line) > 240 {
			line = line[:240]
		}
		cur.Lines = append(cur.Lines, line)
	}
	flush()
	return out
}

func parseUnitStatuses(raw string) []model.UnitStatusFacts {
	out := []model.UnitStatusFacts{}
	var cur *model.UnitStatusFacts
	flush := func() {
		if cur == nil {
			return
		}
		out = append(out, *cur)
		cur = nil
	}
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			flush()
			continue
		}
		if strings.HasPrefix(line, "UNIT ") {
			flush()
			name := strings.TrimSpace(strings.TrimPrefix(line, "UNIT "))
			cur = &model.UnitStatusFacts{Unit: name}
			continue
		}
		if cur == nil {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch key {
		case "Id":
			cur.ID = val
		case "LoadState":
			cur.LoadState = val
		case "ActiveState":
			cur.ActiveState = val
		case "SubState":
			cur.SubState = val
		case "MainPID":
			if n, err := strconv.Atoi(val); err == nil {
				cur.MainPID = n
			}
		case "NRestarts":
			if n, err := strconv.Atoi(val); err == nil {
				cur.NRestarts = n
			}
		case "ActiveEnterTimestamp":
			cur.ActiveEnterTimestamp = val
		}
	}
	flush()
	return out
}

func parseFailedUnits(raw string) []string {
	var out []string
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		out = append(out, fields[0])
	}
	return out
}

func parseLineList(raw string) []string {
	var out []string
	seen := map[string]struct{}{}
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if _, ok := seen[line]; ok {
			continue
		}
		seen[line] = struct{}{}
		out = append(out, line)
	}
	return out
}

func parseNeedrestartServices(raw string) []string {
	var out []string
	seen := map[string]struct{}{}
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(key), "NEEDRESTART-SVC") {
			continue
		}
		svc := strings.TrimSpace(val)
		if svc == "" {
			continue
		}
		if _, exists := seen[svc]; exists {
			continue
		}
		seen[svc] = struct{}{}
		out = append(out, svc)
	}
	return out
}

func parseListeningPorts(raw string) []int {
	seen := map[int]struct{}{}
	var out []int
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		// ss -tlnH: State Recv-Q Send-Q Local Address:Port Peer...
		local := fields[3]
		port := portFromLocalAddr(local)
		if port <= 0 {
			continue
		}
		if _, ok := seen[port]; ok {
			continue
		}
		seen[port] = struct{}{}
		out = append(out, port)
	}
	return out
}

func portFromLocalAddr(addr string) int {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return 0
	}
	// Handle [::]:443 and 0.0.0.0:80 and *:22
	if i := strings.LastIndex(addr, ":"); i >= 0 && i+1 < len(addr) {
		p, err := strconv.Atoi(addr[i+1:])
		if err != nil {
			return 0
		}
		return p
	}
	return 0
}

func parseGPUs(raw string) []model.GPUFacts {
	var out []model.GPUFacts
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		parts := strings.Split(line, ",")
		if len(parts) < 4 {
			continue
		}
		name := strings.TrimSpace(parts[0])
		total, _ := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		free, _ := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
		util, _ := strconv.ParseFloat(strings.TrimSpace(parts[3]), 64)
		out = append(out, model.GPUFacts{
			Name:               name,
			VRAMTotalMB:        int64(total),
			VRAMFreeMB:         int64(free),
			UtilizationPercent: util,
		})
	}
	return out
}

func parseDockerPS(raw string) []model.ContainerFacts {
	var out []model.ContainerFacts
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			continue
		}
		c := model.ContainerFacts{
			ID:   strings.TrimSpace(parts[0]),
			Name: strings.TrimSpace(parts[1]),
		}
		if len(parts) > 2 {
			c.Image = strings.TrimSpace(parts[2])
		}
		switch {
		case len(parts) >= 5:
			// docker ps -a: ID Names Image State Status [Ports] [ComposeProject]
			c.State = strings.TrimSpace(parts[3])
			c.Status = strings.TrimSpace(parts[4])
			if len(parts) > 5 {
				c.Ports = strings.TrimSpace(parts[5])
			}
			if len(parts) > 6 {
				c.ComposeProject = strings.TrimSpace(parts[6])
			}
		case len(parts) > 3:
			// Legacy 4-field format: ID Names Image Status
			c.Status = strings.TrimSpace(parts[3])
			c.State = deriveStateFromStatus(c.Status)
		}
		if c.State == "" && c.Status != "" {
			c.State = deriveStateFromStatus(c.Status)
		}
		out = append(out, c)
	}
	return out
}

func deriveStateFromStatus(status string) string {
	s := strings.ToLower(strings.TrimSpace(status))
	switch {
	case strings.HasPrefix(s, "up"):
		return "running"
	case strings.HasPrefix(s, "exited"):
		return "exited"
	case strings.HasPrefix(s, "restarting"):
		return "restarting"
	case strings.HasPrefix(s, "created"):
		return "created"
	case strings.HasPrefix(s, "paused"):
		return "paused"
	case strings.HasPrefix(s, "dead"):
		return "dead"
	case strings.HasPrefix(s, "removing"):
		return "removing"
	default:
		return ""
	}
}

func parseDockerStats(raw string) []model.ContainerFacts {
	var out []model.ContainerFacts
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 5 {
			continue
		}
		cpu, _ := parsePercent(parts[2])
		usedMB, limitMB := parseMemUsage(parts[3])
		memPct, _ := parsePercent(parts[4])
		out = append(out, model.ContainerFacts{
			ID:            strings.TrimSpace(parts[0]),
			Name:          strings.TrimSpace(parts[1]),
			CPUPercent:    cpu,
			MemoryUsedMB:  usedMB,
			MemoryLimitMB: limitMB,
			MemoryPercent: memPct,
		})
	}
	return out
}

func parsePercent(s string) (float64, error) {
	return strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(s, "%")), 64)
}

func parseMemUsage(s string) (usedMB, limitMB float64) {
	// e.g. "123.4MiB / 2GiB"
	parts := strings.Split(s, "/")
	if len(parts) == 0 {
		return 0, 0
	}
	usedMB = parseByteSizeToMB(strings.TrimSpace(parts[0]))
	if len(parts) > 1 {
		limitMB = parseByteSizeToMB(strings.TrimSpace(parts[1]))
	}
	return usedMB, limitMB
}

func parseByteSizeToMB(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "--" {
		return 0
	}
	units := []struct {
		suffix string
		mult   float64
	}{
		{"GiB", 1024},
		{"GB", 1000},
		{"MiB", 1},
		{"MB", 1},
		{"KiB", 1.0 / 1024},
		{"KB", 1.0 / 1000},
		{"B", 1.0 / (1024 * 1024)},
	}
	for _, u := range units {
		if strings.HasSuffix(s, u.suffix) {
			num := strings.TrimSpace(strings.TrimSuffix(s, u.suffix))
			v, err := strconv.ParseFloat(num, 64)
			if err != nil {
				return 0
			}
			return v * u.mult
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return v
}

func bytesToMB(b int64) int64 {
	return b / (1024 * 1024)
}

func findByIDPrefix(byID map[string]model.ContainerFacts, id string) (model.ContainerFacts, bool) {
	for k, v := range byID {
		if strings.HasPrefix(k, id) || strings.HasPrefix(id, k) {
			return v, true
		}
	}
	return model.ContainerFacts{}, false
}

func parseDockerNetworks(raw string) []string {
	seen := map[string]struct{}{}
	var out []string
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.FieldsFunc(line, func(r rune) bool { return r == '\t' })
		if len(fields) == 0 {
			continue
		}
		name := strings.TrimSpace(fields[0])
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out
}

func parseComposeDirs(raw string) []model.ComposeStackDir {
	seen := map[string]struct{}{}
	var out []model.ComposeStackDir
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) < 2 {
			continue
		}
		project := strings.TrimSpace(parts[0])
		path := strings.TrimSpace(parts[1])
		if project == "" || path == "" {
			continue
		}
		key := project + "\x00" + path
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, model.ComposeStackDir{Project: project, Path: path})
	}
	return out
}

func parseContainerNetworks(raw string) map[string][]string {
	out := map[string][]string{}
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) < 1 {
			continue
		}
		name := strings.TrimPrefix(strings.TrimSpace(parts[0]), "/")
		if name == "" {
			continue
		}
		var nets []string
		if len(parts) > 1 {
			for _, n := range strings.Fields(parts[1]) {
				n = strings.TrimSpace(n)
				if n == "" {
					continue
				}
				nets = append(nets, n)
			}
		}
		out[name] = nets
	}
	return out
}

func detectProxies(facts model.HostFacts) []model.ProxyFacts {
	var out []model.ProxyFacts
	seen := map[string]struct{}{}
	for _, c := range facts.Containers {
		if !strings.EqualFold(c.State, "running") && !strings.HasPrefix(strings.ToLower(c.Status), "up") {
			continue
		}
		kind := classifyProxy(c.Name, c.Image)
		if kind == "" {
			continue
		}
		key := kind + ":" + c.Name
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		nets := facts.ContainerNetworks[c.Name]
		out = append(out, model.ProxyFacts{
			Kind:          kind,
			Source:        "container",
			ContainerName: c.Name,
			Image:         c.Image,
			Networks:      append([]string(nil), nets...),
		})
	}
	if facts.TailscaleServe {
		if _, ok := seen["tailscale-serve:"]; !ok {
			out = append(out, model.ProxyFacts{
				Kind:   "tailscale-serve",
				Source: "tailscale",
			})
		}
	}
	return out
}

func classifyProxy(name, image string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	img := strings.ToLower(strings.TrimSpace(image))
	combined := n + " " + img
	switch {
	case strings.Contains(combined, "nginx-proxy-manager") || strings.Contains(combined, "jc21/nginx-proxy-manager"):
		return "nginx-proxy-manager"
	case strings.Contains(combined, "nginx-proxy"):
		return "nginx-proxy-manager"
	case strings.Contains(combined, "traefik"):
		return "traefik"
	case strings.Contains(combined, "caddy"):
		return "caddy"
	case n == "nginx" || strings.HasSuffix(img, "/nginx") || strings.HasPrefix(img, "nginx:") || img == "nginx":
		return "nginx"
	default:
		return ""
	}
}
