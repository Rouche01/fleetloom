package model

import (
	"reflect"
	"testing"
)

func TestNewCollectionIssueDefaultsComponent(t *testing.T) {
	issue := NewCollectionIssue(
		"docker.ps.format",
		CollectionSeverityWarn,
		"docker ps format failed",
		"container identity may be incomplete",
		"Run fleetloom doctor",
		"rich format empty",
	)
	if issue.Component != "docker" {
		t.Fatalf("component=%q want docker", issue.Component)
	}
	if issue.Code != "docker.ps.format" || issue.Severity != CollectionSeverityWarn {
		t.Fatalf("unexpected issue: %+v", issue)
	}
}

func TestDeriveCollectionErrors(t *testing.T) {
	issues := []CollectionIssue{
		NewCollectionIssue("docker.ps", CollectionSeverityWarn, "ps section empty", "stats only", "check CLI format", ""),
		{Message: "legacy bare message"},
		{Code: "disk.df"},
	}
	got := DeriveCollectionErrors(issues)
	want := []string{
		"docker.ps: ps section empty",
		"legacy bare message",
		"disk.df",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("DeriveCollectionErrors=%v want %v", got, want)
	}
}

func TestHostFactsAppendAndDegraded(t *testing.T) {
	var h HostFacts
	h.AppendCollectionIssue(NewCollectionIssue(
		"memory.psi",
		CollectionSeverityInfo,
		"PSI unavailable",
		"pressure uses MemAvailable only",
		"",
		"",
	))
	if h.CollectionDegraded() {
		t.Fatal("info-only should not degrade")
	}
	if len(h.CollectionErrors) != 1 || h.CollectionErrors[0] != "memory.psi: PSI unavailable" {
		t.Fatalf("errors=%v", h.CollectionErrors)
	}

	h.AppendCollectionIssue(NewCollectionIssue(
		"docker.stats",
		CollectionSeverityWarn,
		"docker stats missing",
		"no live CPU/mem per container",
		"Ensure docker stats works for the SSH user",
		"",
	))
	if !h.CollectionDegraded() {
		t.Fatal("warn should degrade")
	}
	if len(h.CollectionIssues) != 2 || len(h.CollectionErrors) != 2 {
		t.Fatalf("issues=%d errors=%d", len(h.CollectionIssues), len(h.CollectionErrors))
	}
}

func TestCollectionDegradedCompatErrorsOnly(t *testing.T) {
	h := HostFacts{CollectionErrors: []string{"uptime: missing"}}
	if !h.CollectionDegraded() {
		t.Fatal("legacy collectionErrors-only should still degrade")
	}
}
