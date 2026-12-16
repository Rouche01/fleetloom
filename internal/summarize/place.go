package summarize

import (
	"fmt"
	"strings"

	"github.com/Rouche01/fleetloom/internal/model"
)

// Placement turns a scored decision into a short recommendation sentence.
func Placement(decision model.PlacementDecision) string {
	name := decision.Request.Name
	if name == "" {
		name = "the workload"
	}

	if decision.NeedsNewServer || decision.RecommendedServerID == "" {
		reasons := []string{}
		for _, c := range decision.Candidates {
			if len(c.RejectReasons) > 0 {
				reasons = append(reasons, fmt.Sprintf("%s (%s)", c.Name, strings.Join(c.RejectReasons, "; ")))
			}
		}
		msg := fmt.Sprintf("No current host is a good fit for %s; consider adding a new server", name)
		if len(reasons) > 0 {
			msg += " — " + strings.Join(reasons, "; ")
		}
		return msg + "."
	}

	var best *model.PlacementCandidate
	for i := range decision.Candidates {
		if decision.Candidates[i].ServerID == decision.RecommendedServerID {
			best = &decision.Candidates[i]
			break
		}
	}
	if best == nil {
		return fmt.Sprintf("Deploy %s to %s.", name, decision.RecommendedServerID)
	}

	verb := "Deploy"
	if model.IsSystemdRuntime(decision.Request) {
		verb = "Place systemd unit"
	}
	msg := fmt.Sprintf("%s %s to %s", verb, name, best.Name)
	why := []string{}
	why = append(why, best.Pros...)
	// Mention a rejected/lower alternative when useful.
	for _, c := range decision.Candidates {
		if c.ServerID == best.ServerID {
			continue
		}
		if !c.Eligible && len(c.RejectReasons) > 0 {
			why = append(why, fmt.Sprintf("not %s because %s", c.Name, c.RejectReasons[0]))
			break
		}
		if c.Eligible && len(c.Cons) > 0 && len(best.Pros) > 0 {
			why = append(why, fmt.Sprintf("preferable to %s (%s)", c.Name, c.Cons[0]))
			break
		}
	}
	if len(why) > 0 {
		msg += " because " + strings.Join(why, "; ")
	}
	return msg + "."
}

// ListServers summarizes configured hosts.
func ListServers(servers []model.ServerListing) string {
	if len(servers) == 0 {
		return "No servers are configured."
	}
	enabled := 0
	for _, s := range servers {
		if s.Enabled {
			enabled++
		}
	}
	return fmt.Sprintf("%d server(s) configured (%d enabled).", len(servers), enabled)
}
