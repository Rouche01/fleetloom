package diagnose

import (
	"strings"

	"github.com/Rouche01/fleetloom/internal/analyze"
	"github.com/Rouche01/fleetloom/internal/model"
)

// UnhealthyContainerNames returns container names diagnose should pull logs for.
// Uses the same unhealthy rules as drift (restarting, exited/dead, healthcheck).
func UnhealthyContainerNames(facts model.HostFacts) []string {
	if len(facts.Containers) == 0 {
		return nil
	}
	names := make([]string, 0, len(facts.Containers))
	seen := map[string]struct{}{}
	for _, c := range facts.Containers {
		ok, _ := analyze.ContainerUnhealthy(c)
		if !ok {
			continue
		}
		name := strings.TrimSpace(c.Name)
		name = strings.TrimPrefix(name, "/")
		if name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	return names
}
