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
