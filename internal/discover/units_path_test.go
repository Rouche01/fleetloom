package discover

import "testing"

func TestIsDistroUnitPath(t *testing.T) {
	t.Parallel()
	if !isDistroUnitPath("/usr/lib/systemd/system/ssh.service") {
		t.Fatal("expected usr/lib distro")
	}
	if !isDistroUnitPath("/lib/systemd/system/cron.service") {
		t.Fatal("expected lib distro")
	}
	if isDistroUnitPath("/etc/systemd/system/app.service") {
		t.Fatal("etc should not be distro")
	}
	if isDistroUnitPath("/opt/relay-os/relay-os-scheduler.service") {
		t.Fatal("opt should not be distro")
	}
	if isDistroUnitPath("") {
		t.Fatal("empty path is unknown, not distro")
	}
}
