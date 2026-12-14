package diagnose

import (
	"bufio"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Rouche01/fleetloom/internal/model"
)

// Diagnose issue codes (component.topic).
const (
	codeTruncatedEnd      = "diagnose.truncated.end"
	codeTruncatedJournal  = "diagnose.truncated.journal"
	codeTruncatedKernel   = "diagnose.truncated.kernel"
	codeTruncatedDocker   = "diagnose.truncated.docker"
	codeTruncatedUnit     = "diagnose.truncated.unit"
	codeJournalMissing    = "diagnose.journal.missing"
	codeJournalPermission = "diagnose.journal.permission"
	codeKernelPermission  = "diagnose.kernel.permission"
	codeDockerUnavailable = "diagnose.docker.unavailable"
	codeUnitJournalFailed = "diagnose.unit.journal_failed"
)

// ParseResult is the structured output of one diagnose pull.
type ParseResult struct {
	Lines         []LogLine
	AuthBuckets   []AuthBucket
	RestartCounts map[string]int
	Issues        []model.CollectionIssue
	EndSeen       bool
}

// MatchInput converts a parse result into signature-engine input.
func (p ParseResult) MatchInput() MatchInput {
	return MatchInput{
		Lines:         p.Lines,
		AuthBuckets:   p.AuthBuckets,
		RestartCounts: p.RestartCounts,
	}
}

var (
	reShortISO    = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:[.,]\d+)?(?:Z|[+-]\d{2}:?\d{2})?)\s+(\S+)\s+(.*)$`)
	reDmesgT      = regexp.MustCompile(`^\[([^\]]+)\]\s*(.*)$`)
	reDockerTS    = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?)\s+(.*)$`)
	reRestart     = regexp.MustCompile(`(?i)^restartCount=(\d+)\s*$`)
	reAuthBucket  = regexp.MustCompile(`^\s*(\d+)\s+(\d{4}-\d{2}-\d{2}T\d{2})\s*$`)
	reJournalUnit = regexp.MustCompile(`(?i)\b([a-zA-Z0-9:_.@\\-]+\.service)\b`)
)

// Parse turns diagnose script stdout into lines, auth buckets, restart counts, and issues.
func Parse(raw string) ParseResult {
	sections, endSeen, order := splitDiagnoseSections(raw)
	out := ParseResult{
		RestartCounts: map[string]int{},
		EndSeen:       endSeen,
	}

	if !endSeen {
		out.Issues = append(out.Issues, model.NewCollectionIssue(
			codeTruncatedEnd, model.CollectionSeverityWarn,
			"diagnose pull missing end marker",
			"log window may be incomplete; finding counts are lower bounds",
			"Re-run diagnose; if it keeps happening, lower --since or check SSH stability",
			"",
		))
	}

	for _, key := range order {
		body := sections[key]
		switch {
		case key == MarkerJournal:
			parseJournalSection(&out, body)
		case key == MarkerSSHD:
			parseSSHDSection(&out, body)
		case key == MarkerKernel:
			parseKernelSection(&out, body)
		case strings.HasPrefix(key, MarkerDocker+" "):
			name := strings.TrimSpace(strings.TrimPrefix(key, MarkerDocker+" "))
			parseDockerSection(&out, name, body)
		case strings.HasPrefix(key, MarkerUnit+" "):
			name := strings.TrimSpace(strings.TrimPrefix(key, MarkerUnit+" "))
			parseUnitSection(&out, name, body)
		}
	}

	return out
}

func splitDiagnoseSections(raw string) (map[string]string, bool, []string) {
	out := map[string]string{}
	order := make([]string, 0, 8)
	endSeen := false
	current := ""
	var b strings.Builder

	flush := func() {
		if current == "" {
			return
		}
		out[current] = b.String()
		b.Reset()
	}

	scanner := bufio.NewScanner(strings.NewReader(raw))
	// Allow long / truncated section lines (journal cap is 1 MiB).
	scanner.Buffer(make([]byte, 0, 64*1024), CapJournalBytes+64*1024)

	for scanner.Scan() {
		line := scanner.Text()
		if line == MarkerEnd {
			flush()
			current = ""
			endSeen = true
			continue
		}
		if line == MarkerJournal || line == MarkerSSHD || line == MarkerKernel {
			flush()
			current = line
			order = append(order, current)
			continue
		}
		if strings.HasPrefix(line, MarkerDocker+" ") {
			flush()
			name := strings.TrimSpace(strings.TrimPrefix(line, MarkerDocker+" "))
			if !ValidContainerName(name) {
				current = ""
				continue
			}
			current = MarkerDocker + " " + name
			order = append(order, current)
			continue
		}
		if strings.HasPrefix(line, MarkerUnit+" ") {
			flush()
			name := strings.TrimSpace(strings.TrimPrefix(line, MarkerUnit+" "))
			if !ValidUnitName(name) {
				current = ""
				continue
			}
			current = MarkerUnit + " " + name
			order = append(order, current)
			continue
		}
		if current == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(line)
	}
	flush()
	_ = scanner.Err() // oversize lines are treated as truncation via missing end / caps
	return out, endSeen, order
}

func parseJournalSection(out *ParseResult, body string) {
	trim := strings.TrimSpace(body)
	if trim == "" {
		return
	}
	if looksLikeJournalMissing(trim) {
		out.Issues = append(out.Issues, model.NewCollectionIssue(
			codeJournalMissing, model.CollectionSeverityWarn,
			"journalctl unavailable or empty",
			"host journal warnings were not collected",
			"Install systemd-journald / ensure journalctl is on PATH for the SSH user",
			firstLine(trim),
		))
		return
	}
	if looksLikeJournalPermission(trim) {
		out.Issues = append(out.Issues, model.NewCollectionIssue(
			codeJournalPermission, model.CollectionSeverityWarn,
			"insufficient journal permissions",
			"only a partial journal may be visible",
			"Add the SSH user to the systemd-journal or adm group, or run probes as root",
			firstLine(trim),
		))
		// Still try to parse any real lines that follow.
	}
	if len(body) >= CapJournalBytes {
		out.Issues = append(out.Issues, truncatedIssue(codeTruncatedJournal, "journal"))
	}
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if isJournalNoise(line) {
			continue
		}
		if ll, ok := parseShortISOLine(line, SourceJournal); ok {
			out.Lines = append(out.Lines, ll)
		}
	}
}

func parseSSHDSection(out *ParseResult, body string) {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimRight(line, "\r")
		m := reAuthBucket.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil || n <= 0 {
			continue
		}
		out.AuthBuckets = append(out.AuthBuckets, AuthBucket{Hour: m[2], Count: n})
	}
}

func parseKernelSection(out *ParseResult, body string) {
	trim := strings.TrimSpace(body)
	if trim == "" {
		return
	}
	if looksLikeDmesgPermission(trim) {
		out.Issues = append(out.Issues, model.NewCollectionIssue(
			codeKernelPermission, model.CollectionSeverityInfo,
			"kernel log unavailable",
			"dmesg/journal kernel warnings were not collected",
			"journalctl -k may need privileges; dmesg is often blocked by kernel.dmesg_restrict=1",
			firstLine(trim),
		))
		return
	}
	if len(body) >= CapKernelBytes {
		out.Issues = append(out.Issues, truncatedIssue(codeTruncatedKernel, "kernel"))
	}
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if isJournalNoise(line) {
			continue
		}
		if ll, ok := parseShortISOLine(line, SourceKernel); ok {
			out.Lines = append(out.Lines, ll)
			continue
		}
		if ll, ok := parseDmesgTLine(line); ok {
			out.Lines = append(out.Lines, ll)
		}
	}
}

func parseUnitSection(out *ParseResult, unit, body string) {
	trim := strings.TrimSpace(body)
	if trim == "" {
		return
	}
	if looksLikeJournalMissing(trim) || looksLikeUnitJournalFailed(trim) {
		out.Issues = append(out.Issues, model.NewCollectionIssue(
			codeUnitJournalFailed, model.CollectionSeverityInfo,
			fmt.Sprintf("unit journal unavailable for %s", unit),
			"unit-scoped log lines were not collected",
			"Ensure journalctl -u works for the SSH user and the unit exists",
			firstLine(trim),
		))
		return
	}
	if looksLikeJournalPermission(trim) {
		out.Issues = append(out.Issues, model.NewCollectionIssue(
			codeJournalPermission, model.CollectionSeverityWarn,
			fmt.Sprintf("insufficient journal permissions for %s", unit),
			"only a partial unit journal may be visible",
			"Add the SSH user to the systemd-journal or adm group, or run probes as root",
			firstLine(trim),
		))
	}
	if len(body) >= CapUnitBytes {
		out.Issues = append(out.Issues, truncatedIssue(codeTruncatedUnit, "unit:"+unit))
	}
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if isJournalNoise(line) {
			continue
		}
		if ll, ok := parseShortISOLine(line, SourceJournal); ok {
			ll.Unit = unit
			out.Lines = append(out.Lines, ll)
		}
	}
}

func looksLikeUnitJournalFailed(s string) bool {
	l := strings.ToLower(s)
	return (strings.Contains(l, "unit ") && strings.Contains(l, "could not be found")) ||
		strings.Contains(l, "failed to get data:")
}

func parseDockerSection(out *ParseResult, name, body string) {
	trim := strings.TrimSpace(body)
	if looksLikeDockerUnavailable(trim) {
		out.Issues = append(out.Issues, model.NewCollectionIssue(
			codeDockerUnavailable, model.CollectionSeverityWarn,
			fmt.Sprintf("docker unavailable for container %s", name),
			"container logs and restart count were not collected",
			"Ensure the SSH user can run docker inspect/logs (docker group or root)",
			firstLine(trim),
		))
		return
	}

	lines := strings.Split(body, "\n")
	logStart := 0
	if len(lines) > 0 {
		if m := reRestart.FindStringSubmatch(strings.TrimSpace(lines[0])); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil {
				out.RestartCounts[name] = n
			}
			logStart = 1
		}
	}

	logBody := strings.Join(lines[logStart:], "\n")
	if len(logBody) >= CapDockerBytes {
		out.Issues = append(out.Issues, truncatedIssue(codeTruncatedDocker, "docker:"+name))
	}

	for _, line := range lines[logStart:] {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if looksLikeDockerUnavailable(line) {
			out.Issues = append(out.Issues, model.NewCollectionIssue(
				codeDockerUnavailable, model.CollectionSeverityWarn,
				fmt.Sprintf("docker logs failed for %s", name),
				"container log lines may be missing",
				"Ensure the SSH user can run docker logs",
				line,
			))
			continue
		}
		ll := LogLine{Source: SourceDocker, Container: name, Text: line}
		if m := reDockerTS.FindStringSubmatch(line); m != nil {
			if t, ok := parseFlexibleTime(m[1]); ok {
				ll.Time = t
				ll.Text = m[2]
			}
		}
		out.Lines = append(out.Lines, ll)
	}
}

func parseShortISOLine(line, source string) (LogLine, bool) {
	m := reShortISO.FindStringSubmatch(line)
	if m == nil {
		return LogLine{}, false
	}
	t, ok := parseFlexibleTime(m[1])
	if !ok {
		return LogLine{}, false
	}
	msg := m[3]
	ll := LogLine{
		Source: source,
		Time:   t,
		Text:   msg,
		Unit:   extractUnit(msg),
	}
	return ll, true
}

func parseDmesgTLine(line string) (LogLine, bool) {
	m := reDmesgT.FindStringSubmatch(line)
	if m == nil {
		return LogLine{}, false
	}
	t, ok := parseDmesgTime(m[1])
	msg := m[2]
	ll := LogLine{
		Source:     SourceKernel,
		Text:       msg,
		TimeApprox: true,
		Unit:       extractUnit(msg),
	}
	if ok {
		ll.Time = t
	}
	return ll, true
}

func parseFlexibleTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	s = strings.Replace(s, ",", ".", 1)
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02T15:04:05-0700",
		"2006-01-02T15:04:05+0700",
		"2006-01-02T15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	// +0000 without colon
	if len(s) >= 5 {
		alt := s
		// 2006-01-02T15:04:05+0000 → +00:00
		if idx := strings.LastIndexAny(s, "+-"); idx > 10 && len(s)-idx == 5 {
			alt = s[:idx+3] + ":" + s[idx+3:]
			if t, err := time.Parse(time.RFC3339Nano, alt); err == nil {
				return t.UTC(), true
			}
			if t, err := time.Parse(time.RFC3339, alt); err == nil {
				return t.UTC(), true
			}
		}
	}
	return time.Time{}, false
}

func parseDmesgTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	// dmesg -T: "Fri Dec  5 14:22:01 2026" (day may be space-padded)
	layouts := []string{
		"Mon Jan  2 15:04:05 2006",
		"Mon Jan 2 15:04:05 2006",
		"Mon Jan _2 15:04:05 2006",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func extractUnit(msg string) string {
	if m := reJournalUnit.FindStringSubmatch(msg); len(m) == 2 {
		return m[1]
	}
	return ""
}

func truncatedIssue(code, section string) model.CollectionIssue {
	return model.NewCollectionIssue(
		code, model.CollectionSeverityInfo,
		fmt.Sprintf("%s section truncated", section),
		"finding counts from this section are lower bounds",
		"Re-run with a shorter --since window",
		"",
	)
}

func looksLikeJournalMissing(s string) bool {
	l := strings.ToLower(s)
	return strings.Contains(l, "command not found") ||
		strings.Contains(l, "no such file") && strings.Contains(l, "journalctl") ||
		strings.Contains(l, "no journal files were found")
}

func looksLikeJournalPermission(s string) bool {
	l := strings.ToLower(s)
	return strings.Contains(l, "not seeing messages from other users") ||
		strings.Contains(l, "failed to open journal") ||
		strings.Contains(l, "permission denied") && strings.Contains(l, "journal")
}

func looksLikeDmesgPermission(s string) bool {
	l := strings.ToLower(s)
	if strings.Contains(l, "operation not permitted") ||
		strings.Contains(l, "read kernel buffer failed") ||
		strings.Contains(l, "permission denied") {
		// Avoid flagging a real kernel "permission denied" log line as a tool error:
		// tool errors are short and usually lack a short-iso / dmesg timestamp prefix.
		if reShortISO.MatchString(strings.Split(s, "\n")[0]) || reDmesgT.MatchString(strings.Split(s, "\n")[0]) {
			return false
		}
		return true
	}
	return false
}

func looksLikeDockerUnavailable(s string) bool {
	l := strings.ToLower(s)
	return strings.Contains(l, "cannot connect to the docker daemon") ||
		strings.Contains(l, "permission denied while trying to connect") ||
		strings.Contains(l, "is the docker daemon running") ||
		strings.Contains(l, "docker: command not found") ||
		strings.Contains(l, "error response from daemon") && strings.Contains(l, "no such container")
}

func isJournalNoise(line string) bool {
	l := strings.ToLower(strings.TrimSpace(line))
	if l == "" {
		return true
	}
	if strings.HasPrefix(l, "hint:") {
		return true
	}
	if strings.Contains(l, "not seeing messages from other users") {
		return true
	}
	return false
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimRightFunc(s, unicode.IsSpace)
	if len(s) > 200 {
		return s[:200]
	}
	return s
}
