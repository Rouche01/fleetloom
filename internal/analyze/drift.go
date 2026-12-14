package analyze

import (
	"fmt"
	"strings"
	"time"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
)

// DetectDrift compares each host's expectedServices against live containers
// and expectedUnits against observed unitStatuses.
// Container matching is case-insensitive against name, image, or Compose project.
func DetectDrift(snap model.FleetSnapshot) []model.DriftFinding {
	var out []model.DriftFinding
	for _, h := range snap.Hosts {
		if !h.Reachable {
			continue
		}
		out = append(out, detectHostDrift(h)...)
	}
	return out
}

func detectHostDrift(h model.HostFacts) []model.DriftFinding {
	var out []model.DriftFinding
	hostName := h.Name
	if hostName == "" {
		hostName = h.ServerID
	}

	for _, expected := range h.ExpectedServices {
		expected = strings.TrimSpace(expected)
		if expected == "" {
			continue
		}
		if containerMatchesExpected(expected, h.Containers) {
			continue
		}
		out = append(out, model.DriftFinding{
			ServerID: h.ServerID,
			HostName: hostName,
			Kind:     model.DriftMissingExpected,
			Target:   expected,
			Detail:   "expected service not found among container names, images, or Compose projects",
		})
	}

	for _, c := range h.Containers {
		if unhealthy, detail := ContainerUnhealthy(c); unhealthy {
			out = append(out, model.DriftFinding{
				ServerID: h.ServerID,
				HostName: hostName,
				Kind:     model.DriftUnhealthyContainer,
				Target:   containerLabel(c),
				Detail:   detail,
			})
		}
	}

	if len(h.ExpectedServices) > 0 {
		for _, c := range h.Containers {
			if !isRunning(c) {
				continue
			}
			if matchesAnyExpected(c, h.ExpectedServices) {
				continue
			}
			out = append(out, model.DriftFinding{
				ServerID: h.ServerID,
				HostName: hostName,
				Kind:     model.DriftUnexpectedRunning,
				Target:   containerLabel(c),
				Detail:   "running container does not match any expectedServices entry",
			})
		}
	}

	out = append(out, detectUnitDrift(h, hostName)...)
	out = append(out, detectUnitLivenessDrift(h, hostName)...)
	return out
}

func detectUnitDrift(h model.HostFacts, hostName string) []model.DriftFinding {
	if len(h.ExpectedUnits) == 0 {
		return nil
	}
	byUnit := make(map[string]model.UnitStatusFacts, len(h.UnitStatuses))
	for _, st := range h.UnitStatuses {
		name := strings.TrimSpace(st.Unit)
		if name == "" {
			continue
		}
		byUnit[name] = st
	}

	var out []model.DriftFinding
	for _, expected := range h.ExpectedUnits {
		expected = strings.TrimSpace(expected)
		if expected == "" {
			continue
		}
		st, ok := byUnit[expected]
		if !ok || unitMissing(st) {
			detail := "expected unit not found in collected unit statuses"
			if ok && strings.EqualFold(st.LoadState, "not-found") {
				detail = "systemctl LoadState=not-found"
			}
			out = append(out, model.DriftFinding{
				ServerID: h.ServerID,
				HostName: hostName,
				Kind:     model.DriftMissingExpectedUnit,
				Target:   expected,
				Detail:   detail,
			})
			continue
		}
		if !unitActiveEnough(st.ActiveState) {
			detail := fmt.Sprintf("ActiveState=%s", emptyFallback(st.ActiveState, "unknown"))
			if st.SubState != "" {
				detail += fmt.Sprintf(" SubState=%s", st.SubState)
			}
			out = append(out, model.DriftFinding{
				ServerID: h.ServerID,
				HostName: hostName,
				Kind:     model.DriftUnitNotActive,
				Target:   expected,
				Detail:   detail,
			})
		}
	}
	return out
}

func unitMissing(st model.UnitStatusFacts) bool {
	return strings.EqualFold(strings.TrimSpace(st.LoadState), "not-found")
}

// unitActiveEnough treats active and activating as healthy enough for presence drift.
func unitActiveEnough(activeState string) bool {
	switch strings.ToLower(strings.TrimSpace(activeState)) {
	case "active", "activating":
		return true
	default:
		return false
	}
}

func detectUnitLivenessDrift(h model.HostFacts, hostName string) []model.DriftFinding {
	intents := h.ExpectedUnitIntents
	if len(intents) == 0 {
		return nil
	}
	byStatus := make(map[string]model.UnitStatusFacts, len(h.UnitStatuses))
	for _, st := range h.UnitStatuses {
		byStatus[strings.TrimSpace(st.Unit)] = st
	}
	byJournal := make(map[string]model.UnitJournalSnippet, len(h.UnitJournalSnippets))
	for _, sn := range h.UnitJournalSnippets {
		byJournal[strings.TrimSpace(sn.Unit)] = sn
	}
	ports := make(map[int]struct{}, len(h.ListeningPorts))
	for _, p := range h.ListeningPorts {
		ports[p] = struct{}{}
	}

	var out []model.DriftFinding
	for _, intent := range intents {
		l := intent.Liveness
		if l == nil {
			continue
		}
		unit := strings.TrimSpace(intent.Unit)
		st, hasStatus := byStatus[unit]

		if l.Listen != nil && l.Listen.Port > 0 {
			if _, ok := ports[l.Listen.Port]; !ok {
				detail := fmt.Sprintf("port %d not listening", l.Listen.Port)
				if host := strings.TrimSpace(l.Listen.Host); host != "" {
					detail = fmt.Sprintf("%s:%d not listening (port absent in ss)", host, l.Listen.Port)
				}
				out = append(out, model.DriftFinding{
					ServerID: h.ServerID,
					HostName: hostName,
					Kind:     model.DriftUnitLivenessListen,
					Target:   unit,
					Detail:   detail,
				})
			}
		}

		needles := livenessNeedles(l)
		if len(needles) == 0 {
			continue
		}
		// Journal freshness only applies when the unit looks active (zombie-active case).
		if hasStatus && !unitActiveEnough(st.ActiveState) {
			continue
		}
		if hasStatus && unitMissing(st) {
			continue
		}
		journalUnit := unit
		if ju := strings.TrimSpace(l.JournalUnit); ju != "" {
			journalUnit = ju
		}
		snippet := byJournal[journalUnit]
		within, err := inventory.ParseLivenessDuration(l.MustMatchWithin)
		if err != nil || within <= 0 {
			within = 15 * time.Minute
		}
		fresh, detail := journalFreshness(snippet.Lines, needles, h.CollectedAt, within)
		if fresh {
			continue
		}
		out = append(out, model.DriftFinding{
			ServerID: h.ServerID,
			HostName: hostName,
			Kind:     model.DriftUnitLivenessStale,
			Target:   unit,
			Detail:   detail,
		})
	}
	return out
}

func livenessNeedles(l *model.UnitLivenessIntent) []string {
	if l == nil {
		return nil
	}
	var out []string
	for _, p := range l.Prefixes {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	for _, p := range l.Patterns {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	if pack, ok := inventory.KnownLivenessProfiles[strings.TrimSpace(l.Profile)]; ok {
		out = append(out, pack...)
	}
	return out
}

func journalFreshness(lines []string, needles []string, collectedAt time.Time, within time.Duration) (fresh bool, detail string) {
	if collectedAt.IsZero() {
		collectedAt = time.Now().UTC()
	}
	var lastMatch time.Time
	matched := false
	for _, line := range lines {
		if !lineMatchesNeedles(line, needles) {
			continue
		}
		matched = true
		if ts, ok := parseJournalShortISO(line); ok {
			if ts.After(lastMatch) {
				lastMatch = ts
			}
		}
	}
	if !matched {
		return false, "no recent journal line matched declared liveness prefixes/patterns"
	}
	if lastMatch.IsZero() {
		// Matched in the capped window but could not parse timestamps — treat as fresh.
		return true, ""
	}
	age := collectedAt.Sub(lastMatch)
	if age <= within {
		return true, ""
	}
	return false, fmt.Sprintf("last matching journal line age %s exceeds mustMatchWithin %s", age.Round(time.Second), within)
}

func lineMatchesNeedles(line string, needles []string) bool {
	for _, n := range needles {
		if n != "" && strings.Contains(line, n) {
			return true
		}
	}
	return false
}

// parseJournalShortISO parses the leading timestamp from journalctl -o short-iso.
// Examples: 2026-12-13T10:00:00+0100 or 2026-12-13T10:00:00Z
func parseJournalShortISO(line string) (time.Time, bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return time.Time{}, false
	}
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return time.Time{}, false
	}
	raw := fields[0]
	layouts := []string{
		"2006-01-02T15:04:05-0700",
		"2006-01-02T15:04:05Z07:00",
		time.RFC3339,
		"2006-01-02T15:04:05Z",
	}
	for _, layout := range layouts {
		if ts, err := time.Parse(layout, raw); err == nil {
			return ts, true
		}
	}
	return time.Time{}, false
}

func containerMatchesExpected(expected string, containers []model.ContainerFacts) bool {
	for _, c := range containers {
		if matchesExpected(expected, c) {
			return true
		}
	}
	return false
}

func matchesAnyExpected(c model.ContainerFacts, expected []string) bool {
	for _, e := range expected {
		if matchesExpected(e, c) {
			return true
		}
	}
	return false
}

func matchesExpected(expected string, c model.ContainerFacts) bool {
	e := strings.ToLower(strings.TrimSpace(expected))
	if e == "" {
		return false
	}
	if strings.Contains(strings.ToLower(c.Name), e) {
		return true
	}
	if strings.Contains(strings.ToLower(c.Image), e) {
		return true
	}
	if strings.Contains(strings.ToLower(c.ComposeProject), e) {
		return true
	}
	return false
}

// ContainerUnhealthy reports whether a container looks unhealthy for drift and diagnose.
// Matches restarting, exited/dead, and healthcheck-unhealthy containers.
func ContainerUnhealthy(c model.ContainerFacts) (bool, string) {
	state := strings.ToLower(strings.TrimSpace(c.State))
	status := strings.ToLower(strings.TrimSpace(c.Status))
	switch state {
	case "exited", "dead":
		return true, fmt.Sprintf("state=%s status=%s", emptyFallback(c.State, "unknown"), emptyFallback(c.Status, "n/a"))
	case "restarting":
		return true, fmt.Sprintf("state=restarting status=%s", emptyFallback(c.Status, "n/a"))
	}
	if strings.Contains(status, "(unhealthy)") || strings.HasSuffix(status, "unhealthy") {
		return true, fmt.Sprintf("healthcheck reported unhealthy (%s)", c.Status)
	}
	// Legacy Status-only rows without State.
	if state == "" {
		if strings.HasPrefix(status, "exited") || strings.HasPrefix(status, "dead") || strings.HasPrefix(status, "restarting") {
			return true, fmt.Sprintf("status=%s", c.Status)
		}
	}
	return false, ""
}

func isRunning(c model.ContainerFacts) bool {
	state := strings.ToLower(strings.TrimSpace(c.State))
	if state == "running" {
		return true
	}
	if state == "" && strings.HasPrefix(strings.ToLower(strings.TrimSpace(c.Status)), "up") {
		return true
	}
	return false
}

func containerLabel(c model.ContainerFacts) string {
	if c.Name != "" {
		return c.Name
	}
	if c.ID != "" {
		return c.ID
	}
	return c.Image
}

func emptyFallback(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}
