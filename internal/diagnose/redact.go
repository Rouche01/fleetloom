package diagnose

import (
	"regexp"
	"strings"
)

// Redaction kinds used in [redacted:<kind>] placeholders.
const (
	RedactToken         = "token"
	RedactSecret        = "secret"
	RedactAuthorization = "authorization"
	RedactCookie        = "cookie"
	RedactURLCreds      = "url-creds"
	RedactJWT           = "jwt"
	RedactAWSKey        = "aws-key"
	RedactPrivateKey    = "private-key"
	RedactEmail         = "email"
	RedactIPv4          = "ipv4"
	RedactIPv6          = "ipv6"
	RedactUsername      = "username"
)

func marker(kind string) string {
	return "[redacted:" + kind + "]"
}

// Ordered so specific / longer patterns win before broader ones.
var redactRules = []struct {
	re   *regexp.Regexp
	repl string
}{
	// PEM private key blocks (single-line dumps or BEGIN/END alone).
	{
		regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z0-9 ]*PRIVATE KEY-----`),
		marker(RedactPrivateKey),
	},
	{
		regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----`),
		marker(RedactPrivateKey),
	},
	// JWT (header.payload.signature); header and payload both start with eyJ.
	{
		regexp.MustCompile(`\beyJ[A-Za-z0-9_-]+\.eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\b`),
		marker(RedactJWT),
	},
	// HTTP Authorization header values (Bearer and others).
	{
		regexp.MustCompile(`(?i)\bAuthorization:\s*\S.*`),
		"Authorization: " + marker(RedactAuthorization),
	},
	// Cookie / Set-Cookie header values.
	{
		regexp.MustCompile(`(?i)\b((?:Set-)?Cookie):\s*\S.*`),
		"${1}: " + marker(RedactCookie),
	},
	// Standalone Bearer tokens not already caught by Authorization:.
	{
		regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._\-+/=]{8,}`),
		"Bearer " + marker(RedactToken),
	},
	// URL / DSN userinfo: scheme://user:pass@host
	{
		regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://)[^/\s:@]+:[^/\s@]+@`),
		"${1}" + marker(RedactURLCreds) + "@",
	},
	// AWS access key IDs.
	{
		regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`),
		marker(RedactAWSKey),
	},
	// Common key=value / key: value secret assignments.
	{
		regexp.MustCompile(`(?i)\b((?:password|passwd|pwd|secret|token|api[_-]?key|access[_-]?key|auth[_-]?token|client[_-]?secret|private[_-]?key))\s*([:=])\s*(?:"[^"]*"|'[^']*'|\S+)`),
		"${1}${2}" + marker(RedactSecret),
	},
	// sshd usernames (defense in depth; auth samples should not ship).
	{
		regexp.MustCompile(`(?i)\b(Invalid user)\s+\S+`),
		"${1} " + marker(RedactUsername),
	},
	{
		regexp.MustCompile(`(?i)\b(Failed password for(?:\s+invalid user)?)\s+\S+`),
		"${1} " + marker(RedactUsername),
	},
	{
		regexp.MustCompile(`(?i)\b(Accepted (?:password|publickey) for)\s+\S+`),
		"${1} " + marker(RedactUsername),
	},
	// Email addresses.
	{
		regexp.MustCompile(`\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b`),
		marker(RedactEmail),
	},
	// IPv6 before IPv4 so compressed forms aren't partially eaten.
	// Covers full and compressed forms with at least two colons (avoids lone hex).
	{
		regexp.MustCompile(`(?i)(?:[0-9a-f]{1,4}:){7}[0-9a-f]{1,4}|(?:[0-9a-f]{1,4}:){1,7}:[0-9a-f]{0,4}|:(?::[0-9a-f]{1,4}){1,7}`),
		marker(RedactIPv6),
	},
	// IPv4 (four octets; avoids version triples like 1.2.3).
	{
		regexp.MustCompile(`\b(?:(?:25[0-5]|2[0-4]\d|[01]?\d?\d)\.){3}(?:25[0-5]|2[0-4]\d|[01]?\d?\d)\b`),
		marker(RedactIPv4),
	},
}

// Redact masks secrets in a log sample line. Always-on for diagnose findings.
// Matching for signatures should run on the raw line; store only Redact(line).
func Redact(line string) string {
	out := line
	for _, rule := range redactRules {
		out = rule.re.ReplaceAllString(out, rule.repl)
	}
	return out
}

// RedactAll applies Redact to each line.
func RedactAll(lines []string) []string {
	if len(lines) == 0 {
		return nil
	}
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = Redact(line)
	}
	return out
}

// ContainsRedaction reports whether s still holds a redaction marker.
// Useful in tests asserting titles/hints never embed raw captures.
func ContainsRedaction(s string) bool {
	return strings.Contains(s, "[redacted:")
}
