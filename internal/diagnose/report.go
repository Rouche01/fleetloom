package diagnose

import (
	"time"

	"github.com/Rouche01/fleetloom/internal/model"
)

// ReportInput is everything needed to assemble a DiagnoseReport.
type ReportInput struct {
	ServerID      string
	HostName      string
	Since         time.Duration
	Facts         model.HostFacts
	Parse         ParseResult
	Match         MatchResult
	Selected      []string // containers included in the pull
	SelectedUnits []string // expected units included in the pull
}

// BuildReport assembles the JSON-facing diagnose report from parse/match + snapshot facts.
func BuildReport(in ReportInput) model.DiagnoseReport {
	since := NormalizeSince(in.Since)
	_, sinceLabel := FormatSinceArgs(since)

	findings := make([]model.DiagnoseFinding, 0, len(in.Match.Findings))
	for _, f := range in.Match.Findings {
		findings = append(findings, model.DiagnoseFinding{
			ID:         f.ID,
			Severity:   f.Severity,
			Title:      f.Title,
			Count:      f.Count,
			FirstSeen:  f.FirstSeen,
			LastSeen:   f.LastSeen,
			TimeApprox: f.TimeApprox,
			Sources:    append([]string(nil), f.Sources...),
			Samples:    append([]string(nil), f.Samples...),
			Hint:       f.Hint,
			Unit:       f.Unit,
		})
	}

	top := make([]model.DiagnoseNameCount, 0, len(in.Match.OtherWarnings.Top))
	for _, n := range in.Match.OtherWarnings.Top {
		top = append(top, model.DiagnoseNameCount{Name: n.Name, Count: n.Count})
	}

	issues := append([]model.CollectionIssue(nil), in.Parse.Issues...)

	ctx := model.DiagnoseContext{
		Reachable:           in.Facts.Reachable,
		MemoryAvailMB:       in.Facts.MemoryAvailMB,
		DiskFreeGB:          in.Facts.DiskFreeGB,
		FailedUnits:         append([]string(nil), in.Facts.FailedUnits...),
		SnapshotAt:          in.Facts.CollectedAt,
		ContainersDiagnosed: append([]string(nil), in.Selected...),
		UnitsDiagnosed:      append([]string(nil), in.SelectedUnits...),
	}
	if in.Facts.CPUCores > 0 || in.Facts.Load1 > 0 || in.Facts.Load5 > 0 {
		ctx.Load1PerCore = in.Facts.LoadPerCore()
		ctx.Load5PerCore = in.Facts.Load5PerCore()
		ctx.SustainedLoadPerCore = in.Facts.SustainedLoadPerCore()
		ctx.SustainedLoadWindow = in.Facts.SustainedLoadWindow()
	}

	name := in.HostName
	if name == "" {
		name = in.Facts.Name
	}
	if name == "" {
		name = in.ServerID
	}

	return model.DiagnoseReport{
		ServerID: in.ServerID,
		HostName: name,
		Since:    sinceLabel,
		Findings: findings,
		OtherWarnings: model.DiagnoseOtherWarnings{
			Count: in.Match.OtherWarnings.Count,
			Top:   top,
		},
		Issues:  issues,
		Actions: RemediationActions(in.Match.Findings, in.Facts),
		Context: ctx,
	}
}

// HasTruncation reports whether any issue indicates incomplete log data.
func HasTruncation(issues []model.CollectionIssue) bool {
	for _, iss := range issues {
		switch iss.Code {
		case codeTruncatedEnd, codeTruncatedJournal, codeTruncatedKernel, codeTruncatedDocker, codeTruncatedUnit, codeTruncatedOutput:
			return true
		}
	}
	return false
}
