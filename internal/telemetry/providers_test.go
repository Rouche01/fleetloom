package telemetry_test

import (
	"strings"
	"testing"

	"github.com/Rouche01/fleetloom/internal/telemetry"
)

func TestResolveLoginProviderSingleDefault(t *testing.T) {
	t.Parallel()
	got, err := telemetry.ResolveLoginProvider("")
	if err != nil {
		t.Fatal(err)
	}
	if got != "beszel" {
		t.Fatalf("got %q, want beszel", got)
	}
}

func TestResolveLoginProviderExplicit(t *testing.T) {
	t.Parallel()
	got, err := telemetry.ResolveLoginProvider("Beszel")
	if err != nil {
		t.Fatal(err)
	}
	if got != "beszel" {
		t.Fatalf("got %q", got)
	}
}

func TestResolveLoginProviderUnknown(t *testing.T) {
	t.Parallel()
	_, err := telemetry.ResolveLoginProvider("netdata")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "unsupported") && !strings.Contains(err.Error(), "unknown") {
		t.Fatalf("error = %q", err.Error())
	}
}
