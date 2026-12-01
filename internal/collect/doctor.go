package collect

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
)

// DoctorProbe is the parsed result of a single-host doctor SSH script.
type DoctorProbe struct {
	ToolsOK       map[string]bool
	DockerOK      bool
	DockerPresent bool
	RawError      string
	LatencyMS     int64
}

// ProbeDoctor runs the lightweight doctor script against one host.
func (c *Collector) ProbeDoctor(ctx context.Context, server inventory.ResolvedServer) DoctorProbe {
	runner := c.Runner
	if runner == nil {
		runner = &SystemSSH{Timeout: c.Timeout}
	}
	start := time.Now()
	out, err := runner.Run(ctx, server.SSH, doctorScript)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return DoctorProbe{
			ToolsOK:   map[string]bool{},
			RawError:  err.Error(),
			LatencyMS: latency,
		}
	}
	probe := parseDoctorOutput(out)
	probe.LatencyMS = latency
	return probe
}

func parseDoctorOutput(raw string) DoctorProbe {
	sections := splitSections(raw)
	probe := DoctorProbe{
		ToolsOK: map[string]bool{},
	}
	tools := strings.TrimSpace(sections[markerDoctorTools])
	for _, line := range strings.Split(tools, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		name := strings.TrimSpace(parts[0])
		ok := strings.TrimSpace(parts[1]) == "ok"
		probe.ToolsOK[name] = ok
		if name == "docker" {
			probe.DockerPresent = ok
		}
	}
	docker := strings.ToLower(strings.TrimSpace(firstLine(sections[markerDoctorDocker])))
	probe.DockerOK = docker == "ok"
	return probe
}

// HostDoctorChecks turns a probe into structured pass/warn/fail checks.
func HostDoctorChecks(server inventory.ResolvedServer, probe DoctorProbe) []model.DoctorCheck {
	label := server.Name
	if label == "" {
		label = server.ID
	}
	var checks []model.DoctorCheck

	if probe.RawError != "" {
		checks = append(checks, model.DoctorCheck{
			ID:        "ssh",
			ServerID:  server.ID,
			Status:    model.DoctorFail,
			Message:   fmt.Sprintf("%s SSH failed: %s", label, probe.RawError),
			Hint:      "Check Tailscale/SSH alias, user, IdentityFile, and that BatchMode SSH works without a password prompt.",
			LatencyMS: probe.LatencyMS,
		})
		return checks
	}

	checks = append(checks, model.DoctorCheck{
		ID:        "ssh",
		ServerID:  server.ID,
		Status:    model.DoctorPass,
		Message:   fmt.Sprintf("%s SSH reachable", label),
		LatencyMS: probe.LatencyMS,
	})

	for _, tool := range []string{"free", "df", "nproc"} {
		if ok := probe.ToolsOK[tool]; ok {
			checks = append(checks, model.DoctorCheck{
				ID:       "tool-" + tool,
				ServerID: server.ID,
				Status:   model.DoctorPass,
				Message:  fmt.Sprintf("%s has %s", label, tool),
			})
			continue
		}
		checks = append(checks, model.DoctorCheck{
			ID:       "tool-" + tool,
			ServerID: server.ID,
			Status:   model.DoctorFail,
			Message:  fmt.Sprintf("%s is missing required tool %s", label, tool),
			Hint:     fmt.Sprintf("Install %s on the host (usually via procps / coreutils) so Fleetloom can collect capacity facts.", tool),
		})
	}

	if !probe.DockerPresent {
		checks = append(checks, model.DoctorCheck{
			ID:       "docker-binary",
			ServerID: server.ID,
			Status:   model.DoctorWarn,
			Message:  fmt.Sprintf("%s has no docker binary in PATH", label),
			Hint:     "Install Docker or ensure the SSH user can run docker if you expect container facts.",
		})
		return checks
	}
	checks = append(checks, model.DoctorCheck{
		ID:       "docker-binary",
		ServerID: server.ID,
		Status:   model.DoctorPass,
		Message:  fmt.Sprintf("%s has docker binary", label),
	})
	if probe.DockerOK {
		checks = append(checks, model.DoctorCheck{
			ID:       "docker-daemon",
			ServerID: server.ID,
			Status:   model.DoctorPass,
			Message:  fmt.Sprintf("%s Docker daemon is accessible", label),
		})
	} else {
		checks = append(checks, model.DoctorCheck{
			ID:       "docker-daemon",
			ServerID: server.ID,
			Status:   model.DoctorFail,
			Message:  fmt.Sprintf("%s Docker daemon is not accessible", label),
			Hint:     "Start dockerd or add the SSH user to the docker group (then re-login).",
		})
	}
	return checks
}
