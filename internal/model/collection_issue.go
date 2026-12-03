package model

import "strings"

// Collection issue severities for live-poll / parse gaps.
const (
	CollectionSeverityInfo  CollectionIssueSeverity = "info"
	CollectionSeverityWarn  CollectionIssueSeverity = "warn"
	CollectionSeverityError CollectionIssueSeverity = "error"
)

// CollectionIssueSeverity is info | warn | error.
type CollectionIssueSeverity string

// CollectionIssue is one structured collection gap with user-facing impact and hint.
// Codes use component.topic (e.g. docker.ps.format). Presentation layers should
// iterate this list generically; new failures only need a new code + copy.
type CollectionIssue struct {
	Code      string                  `json:"code"`
	Severity  CollectionIssueSeverity `json:"severity"`
	Component string                  `json:"component,omitempty"`
	Message   string                  `json:"message"`
	Impact    string                  `json:"impact,omitempty"`
	Hint      string                  `json:"hint,omitempty"`
	Detail    string                  `json:"detail,omitempty"`
}

// NewCollectionIssue builds an issue, defaulting component from the code prefix
// when component is empty (e.g. "docker.ps" → "docker").
func NewCollectionIssue(code string, severity CollectionIssueSeverity, message, impact, hint, detail string) CollectionIssue {
	component := ""
	if code != "" {
		if i := strings.IndexByte(code, '.'); i > 0 {
			component = code[:i]
		} else {
			component = code
		}
	}
	return CollectionIssue{
		Code:      strings.TrimSpace(code),
		Severity:  severity,
		Component: component,
		Message:   strings.TrimSpace(message),
		Impact:    strings.TrimSpace(impact),
		Hint:      strings.TrimSpace(hint),
		Detail:    strings.TrimSpace(detail),
	}
}

// CollectionErrorLine is the compatibility string for collectionErrors.
// Prefer "code: message" when both are set.
func (i CollectionIssue) CollectionErrorLine() string {
	code := strings.TrimSpace(i.Code)
	msg := strings.TrimSpace(i.Message)
	switch {
	case code != "" && msg != "":
		return code + ": " + msg
	case msg != "":
		return msg
	case code != "":
		return code
	default:
		return ""
	}
}

// DeriveCollectionErrors builds legacy collectionErrors strings from issues.
func DeriveCollectionErrors(issues []CollectionIssue) []string {
	if len(issues) == 0 {
		return nil
	}
	out := make([]string, 0, len(issues))
	for _, issue := range issues {
		if line := issue.CollectionErrorLine(); line != "" {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// SyncCollectionErrors refreshes HostFacts.CollectionErrors from CollectionIssues.
func (h *HostFacts) SyncCollectionErrors() {
	if h == nil {
		return
	}
	h.CollectionErrors = DeriveCollectionErrors(h.CollectionIssues)
}

// AppendCollectionIssue records a structured issue and refreshes collectionErrors.
func (h *HostFacts) AppendCollectionIssue(issue CollectionIssue) {
	if h == nil {
		return
	}
	h.CollectionIssues = append(h.CollectionIssues, issue)
	h.SyncCollectionErrors()
}

// CollectionDegraded is true when any issue is warn or error (info alone does not degrade).
func (h HostFacts) CollectionDegraded() bool {
	for _, issue := range h.CollectionIssues {
		switch issue.Severity {
		case CollectionSeverityWarn, CollectionSeverityError:
			return true
		}
	}
	// Compat: callers that only set CollectionErrors still count as degraded.
	return len(h.CollectionIssues) == 0 && len(h.CollectionErrors) > 0
}
