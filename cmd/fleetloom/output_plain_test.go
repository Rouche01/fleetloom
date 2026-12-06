package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Rouche01/fleetloom/internal/demo"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/teach"
)

func assertNoANSI(t *testing.T, label string, out string) {
	t.Helper()
	if strings.Contains(out, "\x1b[") {
		t.Fatalf("%s: unexpected ANSI escape in output:\n%s", label, out)
	}
}

func withTextFormat(t *testing.T) {
	t.Helper()
	prevFormat := outputFormat
	prevJSON := jsonOutput
	outputFormat = "text"
	jsonOutput = false
	t.Cleanup(func() {
		outputFormat = prevFormat
		jsonOutput = prevJSON
	})
}

func TestHumanWriters_plainOnNonTTY(t *testing.T) {
	withTextFormat(t)
	t.Setenv("NO_COLOR", "")
	t.Setenv("FORCE_COLOR", "")

	a, err := demo.NewApp()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	status, err := a.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	status.TeachNotes = teach.ForStatus(*status)
	var statusBuf bytes.Buffer
	if err := writeStatus(&statusBuf, status); err != nil {
		t.Fatal(err)
	}
	assertNoANSI(t, "status", statusBuf.String())
	if !strings.Contains(statusBuf.String(), "memAvail=") {
		t.Fatalf("status missing host lines: %q", statusBuf.String())
	}

	decision, err := a.Place(ctx, demo.SampleWorkload())
	if err != nil {
		t.Fatal(err)
	}
	decision.TeachNotes = teach.ForPlacement(*decision)
	var placeBuf bytes.Buffer
	writeHumanSummary(&placeBuf, decision.Summary)
	printCandidates(&placeBuf, *decision, true)
	writeTeachNotes(&placeBuf, decision.TeachNotes)
	if decision.NeedsNewServer {
		placeBuf.WriteString("  recommendation: add a new server\n")
	}
	assertNoANSI(t, "place", placeBuf.String())
	if !strings.Contains(placeBuf.String(), "score=") {
		t.Fatalf("place missing candidates: %q", placeBuf.String())
	}

	report, err := a.Diagnose(ctx, "vps-1", 6*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	var diagBuf bytes.Buffer
	if err := writeDiagnose(&diagBuf, report); err != nil {
		t.Fatal(err)
	}
	assertNoANSI(t, "diagnose", diagBuf.String())
	if !strings.Contains(diagBuf.String(), "host=") {
		t.Fatalf("diagnose missing host line: %q", diagBuf.String())
	}
}

func TestHumanWriters_plainWithNO_COLOR(t *testing.T) {
	withTextFormat(t)
	t.Setenv("NO_COLOR", "1")

	// Non-file writers are already plain; NO_COLOR must not introduce escapes either.
	var buf bytes.Buffer
	writeHumanSummary(&buf, "Fleet looks fine.")
	writeTeachNotes(&buf, []model.TeachNote{{
		Topic:       "load-per-core",
		Trigger:     "load high",
		Explanation: "detail",
	}})
	writeCollectionIssues(&buf, []model.HostFacts{{
		Name:     "vps-1",
		ServerID: "vps-1",
		CollectionIssues: []model.CollectionIssue{
			model.NewCollectionIssue("docker.ps", model.CollectionSeverityWarn, "ps empty", "stats only", "check format", ""),
		},
	}})
	assertNoANSI(t, "NO_COLOR shared writers", buf.String())
}

func TestHumanWriters_markdownStaysPlain(t *testing.T) {
	prevFormat := outputFormat
	prevJSON := jsonOutput
	outputFormat = "markdown"
	jsonOutput = false
	t.Cleanup(func() {
		outputFormat = prevFormat
		jsonOutput = prevJSON
	})
	t.Setenv("NO_COLOR", "")

	a, err := demo.NewApp()
	if err != nil {
		t.Fatal(err)
	}
	status, err := a.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := writeStatus(&buf, status); err != nil {
		t.Fatal(err)
	}
	assertNoANSI(t, "markdown status", buf.String())
	if !strings.Contains(buf.String(), "## Summary") {
		t.Fatalf("expected markdown summary heading, got %q", buf.String())
	}
}
