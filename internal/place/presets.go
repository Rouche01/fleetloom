package place

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Rouche01/fleetloom/internal/model"
)

// Built-in deterministic workload presets. Explicit request fields always win.
var presets = map[string]model.WorkloadRequest{
	"postgres": {
		Name:             "postgres",
		Tags:             []string{"memory-heavy", "storage-heavy"},
		MinMemoryFreeMB:  2048,
		MinDiskFreeGB:    20,
		ExpectedCpuCores: 1,
		Stateful:         true,
		Notes:            "preset:postgres",
	},
	"redis": {
		Name:             "redis",
		Tags:             []string{"memory-heavy"},
		MinMemoryFreeMB:  1024,
		MinDiskFreeGB:    5,
		ExpectedCpuCores: 0.25,
		Stateful:         true,
		Notes:            "preset:redis",
	},
	"nextcloud": {
		Name:             "nextcloud",
		Tags:             []string{"storage-heavy", "memory-heavy", "public-apps"},
		MinMemoryFreeMB:  2048,
		MinDiskFreeGB:    40,
		ExpectedCpuCores: 1,
		Stateful:         true,
		Notes:            "preset:nextcloud",
	},
	"jellyfin": {
		Name:             "jellyfin",
		Tags:             []string{"storage-heavy", "cpu-heavy", "public-apps"},
		MinMemoryFreeMB:  2048,
		MinDiskFreeGB:    50,
		ExpectedCpuCores: 2,
		Stateful:         true,
		Notes:            "preset:jellyfin",
	},
	"web-api": {
		Name:             "web-api",
		Tags:             []string{"public-apps"},
		MinMemoryFreeMB:  512,
		MinDiskFreeGB:    5,
		ExpectedCpuCores: 0.5,
		Stateful:         false,
		Notes:            "preset:web-api",
	},
}

// ApplyPreset fills empty fields on req from a named preset.
// Non-zero / non-empty fields already set on req are preserved.
func ApplyPreset(req model.WorkloadRequest, name string) (model.WorkloadRequest, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		return req, nil
	}
	preset, ok := presets[key]
	if !ok {
		keys := make([]string, 0, len(presets))
		for k := range presets {
			keys = append(keys, k)
		}
		return req, fmt.Errorf("unknown preset %q (want one of: %s)", name, strings.Join(keys, ", "))
	}
	out := preset
	if strings.TrimSpace(req.Name) != "" {
		out.Name = req.Name
	}
	if strings.TrimSpace(req.Runtime) != "" {
		out.Runtime = req.Runtime
	}
	if len(req.Tags) > 0 {
		out.Tags = append([]string(nil), req.Tags...)
	}
	if len(req.RequiredTags) > 0 {
		out.RequiredTags = append([]string(nil), req.RequiredTags...)
	}
	if len(req.ForbiddenTags) > 0 {
		out.ForbiddenTags = append([]string(nil), req.ForbiddenTags...)
	}
	if len(req.AntiAffinityServices) > 0 {
		out.AntiAffinityServices = append([]string(nil), req.AntiAffinityServices...)
	}
	if req.MinMemoryFreeMB > 0 {
		out.MinMemoryFreeMB = req.MinMemoryFreeMB
	}
	if req.MinDiskFreeGB > 0 {
		out.MinDiskFreeGB = req.MinDiskFreeGB
	}
	if req.MaxLoadPerCore > 0 {
		out.MaxLoadPerCore = req.MaxLoadPerCore
	}
	if req.MinCPUCores > 0 {
		out.MinCPUCores = req.MinCPUCores
	}
	if req.ExpectedCpuCores > 0 {
		out.ExpectedCpuCores = req.ExpectedCpuCores
	}
	if len(req.RequiredPorts) > 0 {
		out.RequiredPorts = append([]int(nil), req.RequiredPorts...)
	}
	if req.NeedsGPU {
		out.NeedsGPU = true
	}
	if req.MinVRAMMB > 0 {
		out.MinVRAMMB = req.MinVRAMMB
	}
	if req.Stateful {
		out.Stateful = true
	}
	if strings.TrimSpace(req.Notes) != "" {
		out.Notes = req.Notes
	}
	out.Preset = key
	return out, nil
}

// PresetNames returns sorted preset keys for help text.
func PresetNames() []string {
	keys := make([]string, 0, len(presets))
	for k := range presets {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
