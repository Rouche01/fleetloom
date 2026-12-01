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
	markerHostname    = "__FLEETLOOM_HOSTNAME__"
	markerUptime      = "__FLEETLOOM_UPTIME__"
	markerNproc       = "__FLEETLOOM_NPROC__"
	markerFree        = "__FLEETLOOM_FREE__"
	markerDF          = "__FLEETLOOM_DF__"
	markerDockerPS    = "__FLEETLOOM_DOCKER_PS__"
	markerDockerStats = "__FLEETLOOM_DOCKER_STATS__"
	markerEnd         = "__FLEETLOOM_END__"
)

// ParseRemoteOutput turns one remote script dump into HostFacts for a server.
func ParseRemoteOutput(server inventory.ResolvedServer, raw string, collectedAt time.Time) model.HostFacts {
	sections := splitSections(raw)
	facts := model.HostFacts{
		ServerID:         server.ID,
		Name:             server.Name,
		Tags:             append([]string(nil), server.Tags...),
		ExpectedServices: append([]string(nil), server.ExpectedServices...),
		Reachable:        true,
		CollectedAt:      collectedAt,
		Containers:       []model.ContainerFacts{},
		CollectionErrors: []string{},
	}

	if v := strings.TrimSpace(sections[markerHostname]); v != "" {
		facts.Hostname = firstLine(v)
	}

	if v := strings.TrimSpace(sections[markerUptime]); v != "" {
		if load1, load5, load15, err := parseUptime(v); err != nil {
			facts.CollectionErrors = append(facts.CollectionErrors, "uptime: "+err.Error())
		} else {
			facts.Load1, facts.Load5, facts.Load15 = load1, load5, load15
		}
	} else {
		facts.CollectionErrors = append(facts.CollectionErrors, "uptime: missing")
	}

	if v := strings.TrimSpace(sections[markerNproc]); v != "" {
		if cores, err := strconv.Atoi(firstLine(v)); err != nil {
			facts.CollectionErrors = append(facts.CollectionErrors, "nproc: "+err.Error())
		} else {
			facts.CPUCores = cores
		}
	} else {
		facts.CollectionErrors = append(facts.CollectionErrors, "nproc: missing")
	}

	if v := strings.TrimSpace(sections[markerFree]); v != "" {
		if err := parseFree(v, &facts); err != nil {
			facts.CollectionErrors = append(facts.CollectionErrors, "free: "+err.Error())
		}
	} else {
		facts.CollectionErrors = append(facts.CollectionErrors, "free: missing")
	}

	if v := strings.TrimSpace(sections[markerDF]); v != "" {
		if err := parseDF(v, &facts); err != nil {
			facts.CollectionErrors = append(facts.CollectionErrors, "df: "+err.Error())
		}
	} else {
		facts.CollectionErrors = append(facts.CollectionErrors, "df: missing")
	}

	psByID := map[string]model.ContainerFacts{}
	psSection := strings.TrimSpace(sections[markerDockerPS])
	statsSection := strings.TrimSpace(sections[markerDockerStats])
	if psSection == "" && statsSection == "" {
		facts.CollectionErrors = append(facts.CollectionErrors, "docker: no container data (daemon missing or inaccessible)")
	} else {
		if psSection != "" {
			for _, c := range parseDockerPS(psSection) {
				psByID[c.ID] = c
			}
		} else {
			facts.CollectionErrors = append(facts.CollectionErrors, "docker ps: missing")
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
			facts.CollectionErrors = append(facts.CollectionErrors, "docker stats: missing")
		}
		for _, c := range psByID {
			facts.Containers = append(facts.Containers, c)
		}
	}

	return facts
}

func splitSections(raw string) map[string]string {
	out := map[string]string{}
	markers := []string{
		markerHostname,
		markerUptime,
		markerNproc,
		markerFree,
		markerDF,
		markerDockerPS,
		markerDockerStats,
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
	var dataLine string
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "Filesystem") {
			continue
		}
		dataLine = line
		break
	}
	if dataLine == "" {
		return fmt.Errorf("no filesystem row")
	}
	fields := strings.Fields(dataLine)
	if len(fields) < 5 {
		return fmt.Errorf("unexpected df row: %q", dataLine)
	}
	// df -P: Filesystem 1024-blocks Used Available Capacity Mounted
	blocks, err := strconv.ParseFloat(fields[1], 64)
	if err != nil {
		return fmt.Errorf("blocks: %w", err)
	}
	avail, err := strconv.ParseFloat(fields[3], 64)
	if err != nil {
		return fmt.Errorf("available: %w", err)
	}
	capacity := strings.TrimSuffix(fields[4], "%")
	usedPct, err := strconv.ParseFloat(capacity, 64)
	if err != nil {
		return fmt.Errorf("capacity: %w", err)
	}
	facts.DiskTotalGB = blocks / (1024 * 1024)
	facts.DiskFreeGB = avail / (1024 * 1024)
	facts.DiskUsedPercent = usedPct
	return nil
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
