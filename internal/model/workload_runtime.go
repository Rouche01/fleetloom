package model

import (
	"fmt"
	"strings"
)

// WorkloadSourceOpts carries tool-only inputs that are not WorkloadRequest fields
// but affect runtime combo validation (e.g. --from-compose / composePath).
type WorkloadSourceOpts struct {
	FromCompose bool
}

// CanonicalRuntime normalizes runtime to "" (unset/docker-default), RuntimeDocker, or RuntimeSystemd.
func CanonicalRuntime(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "":
		return "", nil
	case RuntimeDocker:
		return RuntimeDocker, nil
	case RuntimeSystemd:
		return RuntimeSystemd, nil
	default:
		return "", fmt.Errorf("runtime must be %q or %q (got %q)", RuntimeDocker, RuntimeSystemd, strings.TrimSpace(s))
	}
}

// EffectiveRuntime returns RuntimeDocker when unset.
func EffectiveRuntime(req WorkloadRequest) string {
	canon, err := CanonicalRuntime(req.Runtime)
	if err != nil || canon == "" {
		return RuntimeDocker
	}
	return canon
}

// IsSystemdRuntime reports whether the request opted into systemd placement.
func IsSystemdRuntime(req WorkloadRequest) bool {
	return EffectiveRuntime(req) == RuntimeSystemd
}

// ValidateWorkloadRequest checks runtime enum and Docker-only combos.
//
// Matrix (systemd opt-in):
//   - runtime unset / docker — current Docker placement path
//   - runtime systemd — reject --from-compose / composePath and Docker presets
//   - capacity/tag/port/GPU/anti-affinity fields remain valid for both runtimes
func ValidateWorkloadRequest(req *WorkloadRequest, opts WorkloadSourceOpts) error {
	if req == nil {
		return fmt.Errorf("workload request is required")
	}
	canon, err := CanonicalRuntime(req.Runtime)
	if err != nil {
		return err
	}
	req.Runtime = canon

	if !IsSystemdRuntime(*req) {
		return nil
	}
	if opts.FromCompose {
		return fmt.Errorf("runtime %q cannot be combined with --from-compose / composePath (Compose is Docker-only)", RuntimeSystemd)
	}
	if strings.TrimSpace(req.Preset) != "" {
		return fmt.Errorf("runtime %q cannot be combined with preset %q (presets are Docker-only)", RuntimeSystemd, strings.TrimSpace(req.Preset))
	}
	return nil
}
