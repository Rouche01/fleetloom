package analyze

import (
	"fmt"
	"strings"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
)

// AuditPolicies checks live hosts against declarative fleet policies.
func AuditPolicies(servers []inventory.ResolvedServer, snap model.FleetSnapshot, policies []inventory.PolicyRule) []model.PolicyFinding {
	if len(policies) == 0 {
		return nil
	}
	byID := map[string]inventory.ResolvedServer{}
	for _, s := range servers {
		byID[s.ID] = s
	}
	var out []model.PolicyFinding
	for _, h := range snap.Hosts {
		if !h.Reachable {
			continue
		}
		server, ok := byID[h.ServerID]
		tags := h.Tags
		if ok && len(server.Tags) > 0 {
			tags = server.Tags
		}
		tagSet := toLowerSet(tags)
		hostName := h.Name
		if hostName == "" {
			hostName = h.ServerID
		}
		for _, policy := range policies {
			id := policy.ID
			if id == "" {
				id = policy.Type
			}
			switch policy.Type {
			case inventory.PolicyForbidHostTags:
				// Mis-tagged host: carries both a workload role tag and a forbidden host tag.
				for _, when := range policy.WhenWorkloadTags {
					when = strings.ToLower(strings.TrimSpace(when))
					if when == "" {
						continue
					}
					if _, ok := tagSet[when]; !ok {
						continue
					}
					for _, forbid := range policy.ForbidHostTags {
						forbid = strings.ToLower(strings.TrimSpace(forbid))
						if _, ok := tagSet[forbid]; ok {
							out = append(out, model.PolicyFinding{
								ServerID: h.ServerID,
								HostName: hostName,
								PolicyID: id,
								Kind:     model.PolicyHostTagConflict,
								Detail:   fmt.Sprintf("host has both %q and forbidden tag %q", when, forbid),
							})
						}
					}
				}
			case inventory.PolicyAntiAffinity:
				var present []string
				for _, svc := range policy.AntiAffinityServices {
					if hostRuns(h, svc) {
						present = append(present, svc)
					}
				}
				if len(present) >= 2 {
					out = append(out, model.PolicyFinding{
						ServerID: h.ServerID,
						HostName: hostName,
						PolicyID: id,
						Kind:     model.PolicyAntiAffinity,
						Detail:   fmt.Sprintf("co-located anti-affinity services: %s", strings.Join(present, ", ")),
					})
				}
			}
		}
	}
	return out
}

func hostRuns(h model.HostFacts, needle string) bool {
	n := strings.ToLower(strings.TrimSpace(needle))
	if n == "" {
		return false
	}
	for _, s := range h.ExpectedServices {
		if strings.Contains(strings.ToLower(s), n) {
			return true
		}
	}
	for _, c := range h.Containers {
		if strings.Contains(strings.ToLower(c.Name), n) ||
			strings.Contains(strings.ToLower(c.Image), n) ||
			strings.Contains(strings.ToLower(c.ComposeProject), n) {
			return true
		}
	}
	return false
}

func toLowerSet(items []string) map[string]struct{} {
	out := make(map[string]struct{}, len(items))
	for _, item := range items {
		out[strings.ToLower(strings.TrimSpace(item))] = struct{}{}
	}
	return out
}
