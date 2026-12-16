package compose

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Rouche01/fleetloom/internal/model"
	"gopkg.in/yaml.v3"
)

var sizeRE = regexp.MustCompile(`(?i)^\s*([0-9]*\.?[0-9]+)\s*([kmgt]?i?b?)?\s*$`)

type fileDoc struct {
	Services map[string]serviceDoc `yaml:"services"`
	Volumes  map[string]any        `yaml:"volumes"`
}

type serviceDoc struct {
	Image         string     `yaml:"image"`
	MemLimit      any        `yaml:"mem_limit"`
	CPUs          any        `yaml:"cpus"`
	Ports         []any      `yaml:"ports"`
	Volumes       []any      `yaml:"volumes"`
	Deploy        *deployDoc `yaml:"deploy"`
	ContainerName string     `yaml:"container_name"`
}

type deployDoc struct {
	Resources *resourcesDoc `yaml:"resources"`
}

type resourcesDoc struct {
	Limits       *resourceLimits `yaml:"limits"`
	Reservations *resourceLimits `yaml:"reservations"`
}

type resourceLimits struct {
	Memory any `yaml:"memory"`
	CPUs   any `yaml:"cpus"`
}

// LoadWorkloadRequest reads a Compose file and builds a baseline WorkloadRequest.
func LoadWorkloadRequest(path string) (model.WorkloadRequest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return model.WorkloadRequest{}, fmt.Errorf("read compose file: %w", err)
	}
	return ParseWorkloadRequest(raw, path)
}

// ParseWorkloadRequest converts Compose YAML bytes into a WorkloadRequest.
func ParseWorkloadRequest(raw []byte, sourceName string) (model.WorkloadRequest, error) {
	var doc fileDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return model.WorkloadRequest{}, fmt.Errorf("parse compose YAML: %w", err)
	}
	if len(doc.Services) == 0 {
		return model.WorkloadRequest{}, fmt.Errorf("compose file has no services")
	}

	req := model.WorkloadRequest{
		Notes: fmt.Sprintf("from-compose:%s", sourceName),
	}

	// Prefer a stable service name: first alphabetically for determinism.
	names := make([]string, 0, len(doc.Services))
	for name := range doc.Services {
		names = append(names, name)
	}
	sort.Strings(names)
	primaryName := names[0]
	primary := doc.Services[primaryName]
	if primary.ContainerName != "" {
		req.Name = primary.ContainerName
	} else {
		req.Name = primaryName
	}

	var maxMemMB int64
	var ports []int
	var expectedCPU float64
	var cpuSources []string
	stateful := false
	publicHint := false

	for _, name := range names {
		svc := doc.Services[name]
		if mb := memoryLimitMB(svc); mb > maxMemMB {
			maxMemMB = mb
		}
		if cpus, src := serviceCPUCores(svc); cpus > 0 {
			expectedCPU += cpus
			cpuSources = append(cpuSources, name+":"+src)
		}
		for _, p := range extractPublishedPorts(svc.Ports) {
			ports = append(ports, p)
			if p == 80 || p == 443 || p == 8080 || p == 8443 {
				publicHint = true
			}
		}
		if serviceLooksStateful(svc, doc.Volumes) {
			stateful = true
		}
	}

	req.RequiredPorts = uniqueInts(ports)
	if maxMemMB > 0 {
		// Ask for a little headroom above the declared container limit.
		req.MinMemoryFreeMB = maxMemMB + 512
	}
	if expectedCPU > 0 {
		req.ExpectedCpuCores = expectedCPU
		req.Notes = fmt.Sprintf("%s; expectedCpuCores=%.2f from %s",
			req.Notes, expectedCPU, strings.Join(cpuSources, ", "))
	}
	if stateful {
		req.Stateful = true
		req.Tags = appendUnique(req.Tags, "storage-heavy")
		if req.MinDiskFreeGB == 0 {
			req.MinDiskFreeGB = 10
		}
	}
	if publicHint {
		req.Tags = appendUnique(req.Tags, "public-apps")
	}
	if maxMemMB >= 1024 || stateful {
		req.Tags = appendUnique(req.Tags, "memory-heavy")
	}
	return req, nil
}

// MergeRequest overlays explicit fields onto a compose/preset baseline.
// Non-empty explicit values win.
func MergeRequest(base, overlay model.WorkloadRequest) model.WorkloadRequest {
	out := base
	if strings.TrimSpace(overlay.Name) != "" {
		out.Name = overlay.Name
	}
	if strings.TrimSpace(overlay.Runtime) != "" {
		out.Runtime = overlay.Runtime
	}
	if len(overlay.Tags) > 0 {
		out.Tags = append([]string(nil), overlay.Tags...)
	}
	if len(overlay.RequiredTags) > 0 {
		out.RequiredTags = append([]string(nil), overlay.RequiredTags...)
	}
	if len(overlay.ForbiddenTags) > 0 {
		out.ForbiddenTags = append([]string(nil), overlay.ForbiddenTags...)
	}
	if len(overlay.AntiAffinityServices) > 0 {
		out.AntiAffinityServices = append([]string(nil), overlay.AntiAffinityServices...)
	}
	if overlay.MinMemoryFreeMB > 0 {
		out.MinMemoryFreeMB = overlay.MinMemoryFreeMB
	}
	if overlay.MinDiskFreeGB > 0 {
		out.MinDiskFreeGB = overlay.MinDiskFreeGB
	}
	if overlay.MaxLoadPerCore > 0 {
		out.MaxLoadPerCore = overlay.MaxLoadPerCore
	}
	if overlay.MinCPUCores > 0 {
		out.MinCPUCores = overlay.MinCPUCores
	}
	if overlay.ExpectedCpuCores > 0 {
		out.ExpectedCpuCores = overlay.ExpectedCpuCores
	}
	if len(overlay.RequiredPorts) > 0 {
		out.RequiredPorts = append([]int(nil), overlay.RequiredPorts...)
	}
	if overlay.NeedsGPU {
		out.NeedsGPU = true
	}
	if overlay.MinVRAMMB > 0 {
		out.MinVRAMMB = overlay.MinVRAMMB
	}
	if overlay.Stateful {
		out.Stateful = true
	}
	if strings.TrimSpace(overlay.Notes) != "" {
		out.Notes = overlay.Notes
	}
	if strings.TrimSpace(overlay.Preset) != "" {
		out.Preset = overlay.Preset
	}
	return out
}

func memoryLimitMB(svc serviceDoc) int64 {
	if svc.Deploy != nil && svc.Deploy.Resources != nil && svc.Deploy.Resources.Limits != nil {
		if mb := parseByteSizeToMB(svc.Deploy.Resources.Limits.Memory); mb > 0 {
			return mb
		}
	}
	return parseByteSizeToMB(svc.MemLimit)
}

// serviceCPUCores returns steady-state CPU demand for one service and which
// Compose field supplied it. Preference: reservations.cpus → limits.cpus → cpus.
func serviceCPUCores(svc serviceDoc) (float64, string) {
	if svc.Deploy != nil && svc.Deploy.Resources != nil {
		if svc.Deploy.Resources.Reservations != nil {
			if cpus := parseCPUCount(svc.Deploy.Resources.Reservations.CPUs); cpus > 0 {
				return cpus, "reservations.cpus"
			}
		}
		if svc.Deploy.Resources.Limits != nil {
			if cpus := parseCPUCount(svc.Deploy.Resources.Limits.CPUs); cpus > 0 {
				return cpus, "limits.cpus"
			}
		}
	}
	if cpus := parseCPUCount(svc.CPUs); cpus > 0 {
		return cpus, "cpus"
	}
	return 0, ""
}

func parseCPUCount(v any) float64 {
	switch t := v.(type) {
	case nil:
		return 0
	case int:
		if t <= 0 {
			return 0
		}
		return float64(t)
	case int64:
		if t <= 0 {
			return 0
		}
		return float64(t)
	case float64:
		if t <= 0 {
			return 0
		}
		return t
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return 0
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || f <= 0 {
			return 0
		}
		return f
	default:
		return 0
	}
}

func parseByteSizeToMB(v any) int64 {
	switch t := v.(type) {
	case nil:
		return 0
	case int:
		return int64(t) / (1024 * 1024)
	case int64:
		return t / (1024 * 1024)
	case float64:
		return int64(t) / (1024 * 1024)
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return 0
		}
		m := sizeRE.FindStringSubmatch(s)
		if m == nil {
			return 0
		}
		num, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			return 0
		}
		unit := strings.ToLower(m[2])
		switch unit {
		case "", "b":
			return int64(num / (1024 * 1024))
		case "k", "kb", "ki", "kib":
			return int64(num / 1024)
		case "m", "mb", "mi", "mib":
			return int64(num)
		case "g", "gb", "gi", "gib":
			return int64(num * 1024)
		case "t", "tb", "ti", "tib":
			return int64(num * 1024 * 1024)
		default:
			return int64(num)
		}
	default:
		return 0
	}
}

func extractPublishedPorts(ports []any) []int {
	var out []int
	for _, p := range ports {
		switch t := p.(type) {
		case int:
			out = append(out, t)
		case int64:
			out = append(out, int(t))
		case float64:
			out = append(out, int(t))
		case string:
			out = append(out, parsePortMapping(t)...)
		case map[string]any:
			if pub, ok := t["published"]; ok {
				out = append(out, extractPublishedPorts([]any{pub})...)
			}
			if target, ok := t["target"]; ok && len(out) == 0 {
				out = append(out, extractPublishedPorts([]any{target})...)
			}
		}
	}
	return out
}

func parsePortMapping(s string) []int {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	// Examples: "8080:80", "127.0.0.1:8080:80", "80", "80/tcp"
	s = strings.Split(s, "/")[0]
	parts := strings.Split(s, ":")
	hostPart := parts[0]
	if len(parts) >= 2 {
		hostPart = parts[len(parts)-2]
	}
	if strings.Contains(hostPart, ".") || strings.Contains(hostPart, "[") {
		// IP-only segment; published port is last-but one already handled.
		if len(parts) >= 3 {
			hostPart = parts[len(parts)-2]
		}
	}
	n, err := strconv.Atoi(hostPart)
	if err != nil {
		return nil
	}
	return []int{n}
}

func serviceLooksStateful(svc serviceDoc, namedVolumes map[string]any) bool {
	for _, v := range svc.Volumes {
		switch t := v.(type) {
		case string:
			name := strings.Split(t, ":")[0]
			if namedVolumes != nil {
				if _, ok := namedVolumes[name]; ok {
					return true
				}
			}
			// Named volume without top-level volumes block still looks persistent
			// if it does not start with . or /
			if name != "" && !strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "/") {
				return true
			}
		case map[string]any:
			if typ, _ := t["type"].(string); typ == "volume" {
				return true
			}
			if src, _ := t["source"].(string); src != "" {
				if namedVolumes != nil {
					if _, ok := namedVolumes[src]; ok {
						return true
					}
				}
			}
		}
	}
	return false
}

func appendUnique(items []string, add string) []string {
	for _, item := range items {
		if item == add {
			return items
		}
	}
	return append(items, add)
}

func uniqueInts(in []int) []int {
	seen := map[int]struct{}{}
	var out []int
	for _, v := range in {
		if v <= 0 {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}
