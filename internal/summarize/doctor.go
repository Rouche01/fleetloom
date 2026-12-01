package summarize

import (
	"fmt"
	"strings"

	"github.com/Rouche01/fleetloom/internal/model"
)

// Doctor builds a plain-English diagnostics summary.
func Doctor(checks []model.DoctorCheck) string {
	if len(checks) == 0 {
		return "No doctor checks were run."
	}
	var pass, warn, fail int
	var failMsgs []string
	for _, c := range checks {
		switch c.Status {
		case model.DoctorPass:
			pass++
		case model.DoctorWarn:
			warn++
		case model.DoctorFail:
			fail++
			if c.Message != "" && len(failMsgs) < 3 {
				failMsgs = append(failMsgs, c.Message)
			}
		}
	}
	parts := []string{fmt.Sprintf("%d pass, %d warn, %d fail", pass, warn, fail)}
	if fail == 0 && warn == 0 {
		parts = append(parts, "fleet diagnostics look good")
	} else if fail > 0 {
		parts = append(parts, "fix: "+strings.Join(failMsgs, "; "))
	} else {
		parts = append(parts, "no hard failures, but review warnings")
	}
	return capitalize(strings.Join(parts, "; ")) + "."
}
