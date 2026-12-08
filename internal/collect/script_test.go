package collect

import (
	"strings"
	"testing"
)

func TestRemoteScriptDockerPSLadder(t *testing.T) {
	t.Parallel()

	if !strings.Contains(remoteScript, markerDockerPSFmt) {
		t.Fatal("remoteScript missing DOCKER_PS_FMT marker")
	}
	for _, needle := range []string{
		markerMemoryPSI,
		markerCPUPSI,
		`cat /proc/pressure/cpu 2>/dev/null`,
		`_fl_ps_fmt=rich`,
		`_fl_ps_fmt=simple`,
		`_fl_ps_fmt=minimal`,
		`{{index .Labels "com.docker.compose.project"}}`,
		`{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.State}}\t{{.Status}}\t{{.Ports}}`,
		`{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.State}}\t{{.Status}}`,
	} {
		if !strings.Contains(remoteScript, needle) {
			t.Fatalf("remoteScript missing ladder piece %q", needle)
		}
	}
}

func TestDoctorScriptDockerFormatProbes(t *testing.T) {
	t.Parallel()

	for _, needle := range []string{
		markerDoctorDockerPSFmt,
		markerDoctorDockerStats,
		`_fl_doc_ps_fmt=rich`,
		`_fl_doc_ps_fmt=simple`,
		`_fl_doc_ps_fmt=minimal`,
		`docker stats --no-stream --format`,
	} {
		if !strings.Contains(doctorScript, needle) {
			t.Fatalf("doctorScript missing %q", needle)
		}
	}
}
