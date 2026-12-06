package beszel

import "fmt"

// claimTally decides which resolved matches may enrich a host. Explicit
// mappings always win; an auto match is withheld when the system is also
// explicitly claimed or auto-matched by another host, so one Hub system never
// feeds two inventory hosts.
type claimTally struct {
	explicit map[string]int
	auto     map[string]int
}

func newClaimTally(results []ResolveResult) claimTally {
	t := claimTally{explicit: map[string]int{}, auto: map[string]int{}}
	for _, r := range results {
		if !r.OK {
			continue
		}
		if r.Kind == MatchExplicit {
			t.explicit[r.System.ID]++
		} else {
			t.auto[r.System.ID]++
		}
	}
	return t
}

// conflict returns a non-empty reason when r must not be applied.
func (t claimTally) conflict(r ResolveResult) string {
	if !r.OK || r.Kind == MatchExplicit {
		return ""
	}
	id := r.System.ID
	label := systemLabel(r.System)
	switch {
	case t.explicit[id] > 0:
		return fmt.Sprintf("Hub system %s is explicitly mapped to another host", label)
	case t.auto[id] > 1:
		return fmt.Sprintf("multiple inventory hosts auto-matched Hub system %s", label)
	}
	return ""
}
