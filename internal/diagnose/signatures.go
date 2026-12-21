package diagnose

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

type signature struct {
	id        string
	severity  string
	sourceSet map[string]struct{} // empty = any non-sshd source
	pattern   *regexp.Regexp
	hint      string
	// safeName pulls a display name from the raw line for the title only.
	// Must return only trusted short tokens (process/unit/container-like).
	safeName func(raw string) string
	title    func(name string, count int) string
}

func sources(list ...string) map[string]struct{} {
	m := make(map[string]struct{}, len(list))
	for _, s := range list {
		m[s] = struct{}{}
	}
	return m
}

var (
	reOOMProcess = regexp.MustCompile(`(?i)Killed process\s+\d+\s+\(([^)]+)\)`)
	reUnitName   = regexp.MustCompile(`(?i)\b([a-zA-Z0-9:_.@\\-]+\.service)\b`)
	reSafeToken  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.@+-]{0,63}$`)
	reStartLine  = regexp.MustCompile(`(?i)\b(?:started|listening on|ready to accept|server (?:is )?ready|booted)\b`)
	reRestarting = regexp.MustCompile(`(?i)\brestarting\b`)
)

func safeToken(s string) string {
	s = strings.TrimSpace(s)
	if reSafeToken.MatchString(s) {
		return s
	}
	return ""
}

var catalog = []signature{
	{
		id:        "oom-kill",
		severity:  SeverityCritical,
		sourceSet: sources(SourceKernel, SourceJournal, SourceDocker),
		pattern:   regexp.MustCompile(`(?i)Out of memory:\s*Killed process|\boom-kill\b|\boom_reaper\b`),
		hint:      "Check memory headroom and recent deploys; consider raising limits or moving the workload.",
		safeName: func(raw string) string {
			if m := reOOMProcess.FindStringSubmatch(raw); len(m) == 2 {
				return safeToken(m[1])
			}
			return ""
		},
		title: func(name string, count int) string {
			if name != "" {
				return fmt.Sprintf("%s was OOM-killed (%d×)", name, count)
			}
			return fmt.Sprintf("OOM killer ran (%d×)", count)
		},
	},
	{
		id:        "disk-full",
		severity:  SeverityCritical,
		sourceSet: sources(SourceKernel, SourceJournal, SourceDocker),
		pattern:   regexp.MustCompile(`(?i)No space left on device|ENOSPC`),
		hint:      "Free disk on the full mount, then restart services that failed writes.",
		title: func(_ string, count int) string {
			return fmt.Sprintf("Disk full errors (%d×)", count)
		},
	},
	{
		id:        "io-error",
		severity:  SeverityCritical,
		sourceSet: sources(SourceKernel, SourceJournal),
		pattern:   regexp.MustCompile(`(?i)\bI/O error\b|EXT4-fs error|XFS:\s*.*\berror\b|Buffer I/O error`),
		hint:      "Check the disk and filesystem (smartctl, dmesg); back up before fsck if needed.",
		title: func(_ string, count int) string {
			return fmt.Sprintf("Storage I/O errors (%d×)", count)
		},
	},
	{
		id:        "segfault",
		severity:  SeverityWarn,
		sourceSet: sources(SourceKernel, SourceJournal),
		pattern:   regexp.MustCompile(`(?i)\bsegfault at\b`),
		hint:      "A process crashed; check recent package updates and core dumps if enabled.",
		title: func(_ string, count int) string {
			return fmt.Sprintf("Segmentation faults (%d×)", count)
		},
	},
	{
		id:        "unit-failed",
		severity:  SeverityWarn,
		sourceSet: sources(SourceJournal),
		pattern:   regexp.MustCompile(`(?i)Failed with result|entered failed state|Unit .+ failed`),
		hint:      "Inspect the failed unit with systemctl status and journalctl -u.",
		safeName: func(raw string) string {
			if m := reUnitName.FindStringSubmatch(raw); len(m) == 2 {
				return safeToken(m[1])
			}
			return ""
		},
		title: func(name string, count int) string {
			if name != "" {
				return fmt.Sprintf("Unit %s failed (%d×)", name, count)
			}
			return fmt.Sprintf("Systemd unit failures (%d×)", count)
		},
	},
	{
		id:        "tls-error",
		severity:  SeverityWarn,
		sourceSet: sources(SourceJournal, SourceDocker),
		pattern:   regexp.MustCompile(`(?i)certificate (?:has )?expired|x509:\s|SSL.*(handshake|verify) failed|tls:\s*failed to verify`),
		hint:      "Renew or replace the certificate; check system clock and CA bundle.",
		title: func(_ string, count int) string {
			return fmt.Sprintf("TLS/certificate errors (%d×)", count)
		},
	},
	{
		id:        "conn-refused",
		severity:  SeverityInfo,
		sourceSet: sources(SourceJournal, SourceDocker),
		pattern:   regexp.MustCompile(`(?i)connection refused|ECONNREFUSED`),
		hint:      "A dependency may be down or listening on the wrong host/port.",
		title: func(_ string, count int) string {
			return fmt.Sprintf("Connection refused (%d×)", count)
		},
	},
	{
		id:        "conn-reset",
		severity:  SeverityInfo,
		sourceSet: sources(SourceJournal, SourceDocker),
		pattern:   regexp.MustCompile(`(?i)connection reset by peer|ECONNRESET|fetch failed.*network|network\s*(?:error|reset)|socket hang up`),
		hint:      "Outbound connectivity may be flaky or a peer closed the socket; restart if the process looks wedged.",
		title: func(_ string, count int) string {
			return fmt.Sprintf("Connection reset / network fetch errors (%d×)", count)
		},
	},
	{
		id:        "permission-denied",
		severity:  SeverityInfo,
		sourceSet: sources(SourceJournal, SourceDocker, SourceKernel),
		pattern:   regexp.MustCompile(`(?i)permission denied|\bEACCES\b`),
		hint:      "Check file ownership, modes, and whether the service user can reach the path.",
		title: func(_ string, count int) string {
			return fmt.Sprintf("Permission denied (%d×)", count)
		},
	},
}

// Match classifies parsed lines into findings. Signatures decide; samples are redacted.
func Match(in MatchInput) MatchResult {
	type agg struct {
		sig         signature
		count       int
		first, last time.Time
		approx      bool
		sources     map[string]struct{}
		samples     []string
		name        string // first safe name seen
		containers  map[string]struct{}
	}
	byID := map[string]*agg{}
	matched := make([]bool, len(in.Lines))

	for i, line := range in.Lines {
		if line.Source == SourceSSHD {
			continue // auth handled via AuthBuckets only
		}
		for _, sig := range catalog {
			if len(sig.sourceSet) > 0 {
				if _, ok := sig.sourceSet[line.Source]; !ok {
					continue
				}
			}
			if !sig.pattern.MatchString(line.Text) {
				continue
			}
			matched[i] = true
			a := byID[sig.id]
			if a == nil {
				a = &agg{
					sig:        sig,
					sources:    map[string]struct{}{},
					containers: map[string]struct{}{},
				}
				byID[sig.id] = a
			}
			a.count++
			if line.Source != "" {
				a.sources[line.Source] = struct{}{}
			}
			if line.Container != "" {
				a.containers[line.Container] = struct{}{}
			}
			if !line.Time.IsZero() {
				if a.first.IsZero() || line.Time.Before(a.first) {
					a.first = line.Time
				}
				if a.last.IsZero() || line.Time.After(a.last) {
					a.last = line.Time
				}
				if line.TimeApprox {
					a.approx = true
				}
			}
			if a.name == "" && sig.safeName != nil {
				a.name = sig.safeName(line.Text)
			}
			if len(a.samples) < MaxSamplesPerFinding {
				a.samples = append(a.samples, Redact(line.Text))
			}
			break // one signature per line
		}
	}

	// restart-loop from docker RestartCount and/or repeated start lines
	startCounts := map[string]int{}
	startFirst := map[string]time.Time{}
	startLast := map[string]time.Time{}
	startSamples := map[string][]string{}
	for i, line := range in.Lines {
		if line.Source != SourceDocker || line.Container == "" {
			continue
		}
		name := safeToken(line.Container)
		if name == "" {
			continue
		}
		isRestartText := reRestarting.MatchString(line.Text)
		isStart := reStartLine.MatchString(line.Text)
		if !isRestartText && !isStart {
			continue
		}
		matched[i] = true
		startCounts[name]++
		if !line.Time.IsZero() {
			if t, ok := startFirst[name]; !ok || line.Time.Before(t) {
				startFirst[name] = line.Time
			}
			if t, ok := startLast[name]; !ok || line.Time.After(t) {
				startLast[name] = line.Time
			}
		}
		if len(startSamples[name]) < MaxSamplesPerFinding {
			startSamples[name] = append(startSamples[name], Redact(line.Text))
		}
	}

	restartCountsSafe := map[string]int{}
	for name, n := range in.RestartCounts {
		if safe := safeToken(name); safe != "" {
			restartCountsSafe[safe] = n
		}
	}
	restartTriggered := map[string]struct{}{}
	for name, n := range restartCountsSafe {
		if n >= RestartCountThreshold {
			restartTriggered[name] = struct{}{}
		}
	}
	for name, n := range startCounts {
		if n >= StartLineThreshold {
			restartTriggered[name] = struct{}{}
		}
	}

	if len(restartTriggered) > 0 {
		a := &agg{
			sig: signature{
				id:       "restart-loop",
				severity: SeverityWarn,
				hint:     "Container is restarting repeatedly; check docker logs and recent image/config changes.",
				title: func(name string, count int) string {
					if name != "" {
						return fmt.Sprintf("Container %s appears stuck in a restart loop", name)
					}
					return fmt.Sprintf("Container restart loop signals (%d)", count)
				},
			},
			sources:    map[string]struct{}{SourceDocker: {}},
			containers: map[string]struct{}{},
		}
		names := make([]string, 0, len(restartTriggered))
		for name := range restartTriggered {
			names = append(names, name)
			a.containers[name] = struct{}{}
			if c := restartCountsSafe[name]; c > a.count {
				a.count = c
			}
			if c := startCounts[name]; c > a.count {
				a.count = c
			}
			if t, ok := startFirst[name]; ok {
				if a.first.IsZero() || t.Before(a.first) {
					a.first = t
				}
			}
			if t, ok := startLast[name]; ok {
				if a.last.IsZero() || t.After(a.last) {
					a.last = t
				}
			}
			for _, s := range startSamples[name] {
				if len(a.samples) >= MaxSamplesPerFinding {
					break
				}
				a.samples = append(a.samples, s)
			}
		}
		sort.Strings(names)
		a.name = names[0]
		if a.count == 0 {
			a.count = len(names)
		}
		byID["restart-loop"] = a
	}

	findings := make([]Finding, 0, len(byID)+1)
	for _, a := range byID {
		name := a.name
		if name == "" && len(a.containers) == 1 {
			for c := range a.containers {
				name = c
			}
		}
		f := Finding{
			ID:         a.sig.id,
			Severity:   a.sig.severity,
			Title:      a.sig.title(name, a.count),
			Count:      a.count,
			TimeApprox: a.approx,
			Hint:       a.sig.hint,
			Samples:    a.samples,
		}
		if a.sig.id == "unit-failed" && name != "" {
			f.Unit = name
		}
		if !a.first.IsZero() {
			t := a.first
			f.FirstSeen = &t
		}
		if !a.last.IsZero() {
			t := a.last
			f.LastSeen = &t
		}
		f.Sources = sortedKeys(a.sources)
		findings = append(findings, f)
	}
	if f := authFailureFinding(in.AuthBuckets); f != nil {
		findings = append(findings, *f)
	}
	findings = append(findings, inventoryLogFindings(in, matched)...)
	findings = append(findings, silentUnitFindings(in)...)

	sort.SliceStable(findings, func(i, j int) bool {
		fi, fj := findings[i].FirstSeen, findings[j].FirstSeen
		switch {
		case fi == nil && fj == nil:
			return findings[i].ID < findings[j].ID
		case fi == nil:
			return false
		case fj == nil:
			return true
		case fi.Equal(*fj):
			return findings[i].ID < findings[j].ID
		default:
			return fi.Before(*fj)
		}
	})

	return MatchResult{
		Findings:      findings,
		OtherWarnings: otherWarnings(in.Lines, matched),
	}
}

func inventoryLogFindings(in MatchInput, matched []bool) []Finding {
	if len(in.InventoryRules) == 0 {
		return nil
	}
	type invAgg struct {
		unit        string
		prefix      string
		count       int
		first, last time.Time
		approx      bool
		sources     map[string]struct{}
		samples     []string
	}
	// Aggregate per unit+prefix so titles stay readable.
	byKey := map[string]*invAgg{}

	for i, line := range in.Lines {
		if line.Source == SourceSSHD {
			continue
		}
		for _, rule := range in.InventoryRules {
			prefix, ok := matchInventoryRule(line, rule)
			if !ok {
				continue
			}
			if i < len(matched) {
				matched[i] = true
			}
			key := rule.Unit + "\x00" + prefix
			a := byKey[key]
			if a == nil {
				a = &invAgg{
					unit:    rule.Unit,
					prefix:  prefix,
					sources: map[string]struct{}{},
				}
				byKey[key] = a
			}
			a.count++
			if line.Source != "" {
				a.sources[line.Source] = struct{}{}
			}
			if !line.Time.IsZero() {
				if a.first.IsZero() || line.Time.Before(a.first) {
					a.first = line.Time
				}
				if a.last.IsZero() || line.Time.After(a.last) {
					a.last = line.Time
				}
				if line.TimeApprox {
					a.approx = true
				}
			}
			if len(a.samples) < MaxSamplesPerFinding {
				a.samples = append(a.samples, Redact(line.Text))
			}
			break // one inventory rule hit per line
		}
	}

	out := make([]Finding, 0, len(byKey))
	for _, a := range byKey {
		titlePrefix := a.prefix
		if titlePrefix == "" {
			titlePrefix = "inventory pattern"
		}
		unitLabel := a.unit
		if unitLabel == "" {
			unitLabel = "declared unit"
		}
		f := Finding{
			ID:         "inventory-log-match",
			Severity:   SeverityWarn,
			Title:      fmt.Sprintf("%s matched %s (%d×)", unitLabel, titlePrefix, a.count),
			Count:      a.count,
			TimeApprox: a.approx,
			Sources:    sortedKeys(a.sources),
			Samples:    a.samples,
			Hint:       "Inventory-declared log prefix/hint hit; inspect the unit journal and consider a restart if the process looks wedged.",
			Unit:       a.unit,
		}
		if !a.first.IsZero() {
			t := a.first
			f.FirstSeen = &t
		}
		if !a.last.IsZero() {
			t := a.last
			f.LastSeen = &t
		}
		out = append(out, f)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Title < out[j].Title
	})
	return out
}

func matchInventoryRule(line LogLine, rule InventoryLogRule) (matchedPrefix string, ok bool) {
	if rule.Unit != "" {
		switch {
		case line.Unit != "":
			if !strings.EqualFold(line.Unit, rule.Unit) {
				return "", false
			}
		case !strings.Contains(line.Text, rule.Unit):
			return "", false
		}
	}
	text := line.Text
	prefixHit := ""
	if len(rule.Prefixes) == 0 {
		prefixHit = ""
	} else {
		for _, p := range rule.Prefixes {
			if p != "" && strings.Contains(text, p) {
				prefixHit = p
				break
			}
		}
		if prefixHit == "" {
			return "", false
		}
	}

	if len(rule.ErrorHints) == 0 {
		// Prefix-only rules still elevate (operator declared them for diagnose).
		if len(rule.Prefixes) == 0 {
			return "", false
		}
		return prefixHit, true
	}

	hintHit := false
	for _, h := range rule.ErrorHints {
		if h != "" && strings.Contains(strings.ToLower(text), strings.ToLower(h)) {
			hintHit = true
			break
		}
	}
	if !hintHit {
		return "", false
	}
	if prefixHit == "" && len(rule.Prefixes) == 0 {
		return rule.ErrorHints[0], true
	}
	return prefixHit, true
}

func silentUnitFindings(in MatchInput) []Finding {
	if len(in.SilentUnits) == 0 {
		return nil
	}
	out := make([]Finding, 0)
	for _, probe := range in.SilentUnits {
		unit := strings.TrimSpace(probe.Unit)
		if unit == "" || len(probe.Prefixes) == 0 {
			continue
		}
		hit := false
		for _, line := range in.Lines {
			if line.Source == SourceSSHD {
				continue
			}
			if line.Unit != "" && !strings.EqualFold(line.Unit, unit) {
				continue
			}
			// Prefer unit-scoped lines; also accept global journal lines that name the unit.
			if line.Unit == "" && !strings.Contains(line.Text, unit) {
				continue
			}
			for _, p := range probe.Prefixes {
				if p != "" && strings.Contains(line.Text, p) {
					hit = true
					break
				}
			}
			if hit {
				break
			}
		}
		if hit {
			continue
		}
		out = append(out, Finding{
			ID:       "unit-active-silent",
			Severity: SeverityWarn,
			Title:    fmt.Sprintf("Unit %s is active but silent in the diagnose window", unit),
			Count:    1,
			Sources:  []string{SourceJournal},
			Hint:     "Treat as a possibly wedged process; prefer systemctl restart after checking journalctl -u.",
			Unit:     unit,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Title < out[j].Title
	})
	return out
}

func authFailureFinding(buckets []AuthBucket) *Finding {
	total := 0
	var firstHour, lastHour string
	for _, b := range buckets {
		if b.Count <= 0 {
			continue
		}
		total += b.Count
		if firstHour == "" || b.Hour < firstHour {
			firstHour = b.Hour
		}
		if lastHour == "" || b.Hour > lastHour {
			lastHour = b.Hour
		}
	}
	if total == 0 {
		return nil
	}
	f := &Finding{
		ID:       "auth-failure",
		Severity: SeverityWarn,
		Title:    fmt.Sprintf("SSH authentication failures (%d×)", total),
		Count:    total,
		Sources:  []string{SourceSSHD},
		Hint:     "Repeated SSH auth failures; check for brute-force attempts and harden sshd or fail2ban.",
	}
	if t, ok := parseHourBucket(firstHour); ok {
		f.FirstSeen = &t
	}
	if t, ok := parseHourBucket(lastHour); ok {
		f.LastSeen = &t
	}
	return f
}

func parseHourBucket(hour string) (time.Time, bool) {
	hour = strings.TrimSpace(hour)
	if hour == "" {
		return time.Time{}, false
	}
	// journalctl short-iso prefix cut to 13 chars: 2006-01-02T15
	if t, err := time.Parse("2006-01-02T15", hour); err == nil {
		return t, true
	}
	if t, err := time.Parse(time.RFC3339, hour); err == nil {
		return t, true
	}
	return time.Time{}, false
}

func otherWarnings(lines []LogLine, matched []bool) OtherWarnings {
	counts := map[string]int{}
	total := 0
	for i, line := range lines {
		if i < len(matched) && matched[i] {
			continue
		}
		if line.Source == SourceSSHD {
			continue
		}
		total++
		key := line.Unit
		if key == "" {
			key = line.Container
		}
		if key == "" {
			key = line.Source
		}
		if key == "" {
			key = "unknown"
		}
		if safe := safeToken(key); safe != "" {
			key = safe
		} else {
			key = "unknown"
		}
		counts[key]++
	}
	type pair struct {
		name  string
		count int
	}
	pairs := make([]pair, 0, len(counts))
	for n, c := range counts {
		pairs = append(pairs, pair{n, c})
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].count != pairs[j].count {
			return pairs[i].count > pairs[j].count
		}
		return pairs[i].name < pairs[j].name
	})
	top := make([]NameCount, 0, 5)
	for i, p := range pairs {
		if i >= 5 {
			break
		}
		top = append(top, NameCount{Name: p.name, Count: p.count})
	}
	return OtherWarnings{Count: total, Top: top}
}

func sortedKeys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
