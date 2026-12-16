package model_test

import (
	"strings"
	"testing"

	"github.com/Rouche01/fleetloom/internal/model"
)

func TestCanonicalRuntime(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", "", false},
		{"  ", "", false},
		{"docker", model.RuntimeDocker, false},
		{"Docker", model.RuntimeDocker, false},
		{"systemd", model.RuntimeSystemd, false},
		{"SYSTEMD", model.RuntimeSystemd, false},
		{"podman", "", true},
		{"k8s", "", true},
	}
	for _, tc := range cases {
		got, err := model.CanonicalRuntime(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("CanonicalRuntime(%q) expected error", tc.in)
			}
			continue
		}
		if err != nil {
			t.Fatalf("CanonicalRuntime(%q): %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("CanonicalRuntime(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestEffectiveRuntimeDefaultsDocker(t *testing.T) {
	t.Parallel()

	if got := model.EffectiveRuntime(model.WorkloadRequest{}); got != model.RuntimeDocker {
		t.Fatalf("got %q", got)
	}
	if got := model.EffectiveRuntime(model.WorkloadRequest{Runtime: "docker"}); got != model.RuntimeDocker {
		t.Fatalf("got %q", got)
	}
	if !model.IsSystemdRuntime(model.WorkloadRequest{Runtime: "systemd"}) {
		t.Fatal("expected systemd")
	}
	if model.IsSystemdRuntime(model.WorkloadRequest{}) {
		t.Fatal("empty should not be systemd")
	}
}

func TestValidateWorkloadRequestAcceptsDockerDefault(t *testing.T) {
	t.Parallel()

	req := model.WorkloadRequest{Name: "api", Preset: "web-api"}
	if err := model.ValidateWorkloadRequest(&req, model.WorkloadSourceOpts{}); err != nil {
		t.Fatal(err)
	}
	if req.Runtime != "" {
		t.Fatalf("runtime = %q, want empty default", req.Runtime)
	}

	req = model.WorkloadRequest{Name: "api", Runtime: "Docker"}
	if err := model.ValidateWorkloadRequest(&req, model.WorkloadSourceOpts{FromCompose: true}); err != nil {
		t.Fatal(err)
	}
	if req.Runtime != model.RuntimeDocker {
		t.Fatalf("runtime = %q", req.Runtime)
	}
}

func TestValidateWorkloadRequestSystemdCombos(t *testing.T) {
	t.Parallel()

	req := model.WorkloadRequest{Name: "worker", Runtime: "systemd"}
	if err := model.ValidateWorkloadRequest(&req, model.WorkloadSourceOpts{}); err != nil {
		t.Fatal(err)
	}
	if req.Runtime != model.RuntimeSystemd {
		t.Fatalf("runtime = %q", req.Runtime)
	}

	req = model.WorkloadRequest{Name: "worker", Runtime: "systemd"}
	err := model.ValidateWorkloadRequest(&req, model.WorkloadSourceOpts{FromCompose: true})
	if err == nil || !strings.Contains(err.Error(), "compose") {
		t.Fatalf("expected compose error, got %v", err)
	}

	req = model.WorkloadRequest{Name: "worker", Runtime: "systemd", Preset: "postgres"}
	err = model.ValidateWorkloadRequest(&req, model.WorkloadSourceOpts{})
	if err == nil || !strings.Contains(err.Error(), "preset") {
		t.Fatalf("expected preset error, got %v", err)
	}
}

func TestValidateWorkloadRequestInvalidRuntime(t *testing.T) {
	t.Parallel()

	req := model.WorkloadRequest{Name: "x", Runtime: "podman"}
	err := model.ValidateWorkloadRequest(&req, model.WorkloadSourceOpts{})
	if err == nil || !strings.Contains(err.Error(), "runtime must be") {
		t.Fatalf("expected enum error, got %v", err)
	}
}
