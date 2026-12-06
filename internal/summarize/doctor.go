package summarize

import (
	"fmt"
	"strings"

	"github.com/Rouche01/fleetloom/internal/model"
)

// Doctor builds a plain-English diagnostics summary.
// Recommended/optional warnings never count as hard failures.
func Doctor(checks []model.DoctorCheck) string {
	if len(checks) == 0 {
		return "No doctor checks were run."
	}
	var reqPass, reqWarn, reqFail int
	var recWarn, optWarn int
	var failMsgs []string
	for _, c := range checks {
		level := c.EffectiveLevel()
		switch level {
		case model.DoctorLevelRecommended:
			if c.Status == model.DoctorWarn {
				recWarn++
			}
		case model.DoctorLevelOptional:
			if c.Status == model.DoctorWarn {
				optWarn++
			}
		default:
			switch c.Status {
			case model.DoctorPass:
				reqPass++
			case model.DoctorWarn:
				reqWarn++
			case model.DoctorFail:
				reqFail++
				if c.Message != "" && len(failMsgs) < 3 {
					failMsgs = append(failMsgs, c.Message)
				}
			}
		}
	}

	parts := []string{fmt.Sprintf("%d pass, %d warn, %d fail", reqPass, reqWarn, reqFail)}
	switch {
	case reqFail > 0:
		parts = append(parts, "fix: "+strings.Join(failMsgs, "; "))
	case reqWarn > 0:
		parts = append(parts, "no hard failures, but review warnings")
		parts = append(parts, setupAdvice(recWarn, optWarn))
	case recWarn > 0 || optWarn > 0:
		parts = append(parts, "setup works")
		parts = append(parts, setupAdvice(recWarn, optWarn))
	default:
		parts = append(parts, "fleet diagnostics look good")
	}
	return capitalize(strings.Join(filterEmpty(parts), "; ")) + "."
}

func setupAdvice(recWarn, optWarn int) string {
	var bits []string
	if recWarn > 0 {
		bits = append(bits, fmt.Sprintf("%d recommendation%s", recWarn, plural(recWarn)))
	}
	if optWarn > 0 {
		bits = append(bits, fmt.Sprintf("%d nice-to-have", optWarn))
	}
	if len(bits) == 0 {
		return ""
	}
	return strings.Join(bits, ", ")
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func filterEmpty(parts []string) []string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return out
}
