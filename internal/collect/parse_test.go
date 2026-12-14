package collect_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Rouche01/fleetloom/internal/collect"
	"github.com/Rouche01/fleetloom/internal/inventory"
)

func TestParseRemoteOutputOK(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample", "remote_ok.txt"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	server := inventory.ResolvedServer{
		ID:   "sovg-1",
		Name: "Sovg-1",
		Tags: []string{"public-apps"},
		SSH:  inventory.SSHTarget{Host: "sovg-1"},
	}
	now := time.Date(2026, 11, 29, 15, 0, 0, 0, time.UTC)
	facts := collect.ParseRemoteOutput(server, string(raw), now)

	if !facts.Reachable {
		t.Fatal("expected reachable")
	}
	if facts.Hostname != "sovg-1" {
		t.Fatalf("hostname = %q", facts.Hostname)
	}
	if facts.CPUCores != 4 {
		t.Fatalf("cpuCores = %d, want 4", facts.CPUCores)
	}
	if facts.Load1 != 0.42 {
		t.Fatalf("load1 = %v, want 0.42", facts.Load1)
	}
	if facts.MemoryTotalMB != 15700 { // 16461922304 / 1024 / 1024
		// allow exact integer division
		want := int64(16461922304 / (1024 * 1024))
		if facts.MemoryTotalMB != want {
			t.Fatalf("memoryTotalMb = %d, want %d", facts.MemoryTotalMB, want)
		}
	}
	wantAvail := int64(6789123456 / (1024 * 1024))
	if facts.MemoryAvailMB != wantAvail {
		t.Fatalf("memoryAvailMb = %d, want %d", facts.MemoryAvailMB, wantAvail)
	}
	if facts.MemoryPSI == nil {
		t.Fatal("expected memory PSI")
	}
	if facts.MemoryPSI.SomeAvg10 != 0 || facts.MemoryPSI.FullAvg10 != 0 {
		t.Fatalf("memoryPSI = %#v", facts.MemoryPSI)
	}
	if facts.KernelRunning != "6.8.0-40-generic" {
		t.Fatalf("kernelRunning = %q", facts.KernelRunning)
	}
	if facts.KernelUpdatePending {
		t.Fatal("expected no kernel update pending when running matches latest")
	}
	if facts.DiskUsedPercent != 53 {
		t.Fatalf("diskUsedPercent = %v, want 53", facts.DiskUsedPercent)
	}
	if len(facts.Mounts) != 2 {
		t.Fatalf("mounts = %d, want 2", len(facts.Mounts))
	}
	if facts.UptimeSeconds < 1045781 || facts.UptimeSeconds > 1045782 {
		t.Fatalf("uptimeSeconds = %v", facts.UptimeSeconds)
	}
	if len(facts.ListeningPorts) != 2 {
		t.Fatalf("listeningPorts = %#v, want 22 and 443", facts.ListeningPorts)
	}
	if len(facts.Containers) != 3 {
		t.Fatalf("containers = %d, want 3", len(facts.Containers))
	}
	if facts.DockerPSFormat != "rich" {
		t.Fatalf("dockerPsFormat = %q, want rich", facts.DockerPSFormat)
	}

	byName := map[string]float64{}
	byState := map[string]string{}
	byCompose := map[string]string{}
	for _, c := range facts.Containers {
		byName[c.Name] = c.CPUPercent
		byState[c.Name] = c.State
		byCompose[c.Name] = c.ComposeProject
	}
	if byName["vaultwarden"] != 1.2 {
		t.Fatalf("vaultwarden cpu = %v, want 1.2", byName["vaultwarden"])
	}
	if byName["nextcloud"] != 8.4 {
		t.Fatalf("nextcloud cpu = %v, want 8.4", byName["nextcloud"])
	}
	if byState["vaultwarden"] != "running" || byState["nextcloud"] != "running" {
		t.Fatalf("states = %#v", byState)
	}
	if byCompose["nextcloud"] != "nextcloud" {
		t.Fatalf("nextcloud compose project = %q", byCompose["nextcloud"])
	}
	if len(facts.DockerNetworks) != 2 {
		t.Fatalf("dockerNetworks = %#v", facts.DockerNetworks)
	}
	if len(facts.ComposeStackDirs) != 1 || facts.ComposeStackDirs[0].Path != "/opt/stacks/nextcloud" {
		t.Fatalf("composeStackDirs = %#v", facts.ComposeStackDirs)
	}
	if len(facts.Proxies) != 1 || facts.Proxies[0].Kind != "caddy" {
		t.Fatalf("proxies = %#v", facts.Proxies)
	}
	if len(facts.Proxies[0].Networks) != 1 || facts.Proxies[0].Networks[0] != "proxy" {
		t.Fatalf("proxy networks = %#v", facts.Proxies[0].Networks)
	}
}

func TestParseRemoteOutputNoDocker(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample", "remote_no_docker.txt"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	server := inventory.ResolvedServer{ID: "lab-cpu", Name: "Lab CPU box"}
	facts := collect.ParseRemoteOutput(server, string(raw), time.Now().UTC())

	if facts.CPUCores != 8 {
		t.Fatalf("cpuCores = %d, want 8", facts.CPUCores)
	}
	if len(facts.Containers) != 0 {
		t.Fatalf("containers = %d, want 0", len(facts.Containers))
	}
	if len(facts.CollectionErrors) == 0 {
		t.Fatal("expected docker collection error")
	}
	if facts.DockerPSFormat != "none" {
		t.Fatalf("dockerPsFormat = %q, want none", facts.DockerPSFormat)
	}
	if !facts.KernelUpdatePending {
		t.Fatal("expected kernel update pending when latest differs from running")
	}
	if len(facts.ServiceRestartsSuggested) != 1 || facts.ServiceRestartsSuggested[0] != "docker.service" {
		t.Fatalf("serviceRestartsSuggested = %#v", facts.ServiceRestartsSuggested)
	}
}

func TestParseRemoteOutputStorageMount(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample", "remote_ok.txt"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	server := inventory.ResolvedServer{
		ID:           "sovg-1",
		Name:         "Sovg-1",
		StorageMount: "/mnt/data",
		SSH:          inventory.SSHTarget{Host: "sovg-1"},
	}
	facts := collect.ParseRemoteOutput(server, string(raw), time.Now().UTC())
	if facts.StorageMount != "/mnt/data" {
		t.Fatalf("storageMount = %q", facts.StorageMount)
	}
	if facts.DiskUsedPercent != 27 {
		t.Fatalf("diskUsedPercent = %v, want 27 (from /mnt/data)", facts.DiskUsedPercent)
	}
	wantFree := float64(146800640) / (1024 * 1024)
	if facts.DiskFreeGB != wantFree {
		t.Fatalf("diskFreeGb = %v, want %v", facts.DiskFreeGB, wantFree)
	}
}

func TestParseRemoteOutputIssuesStorageMount(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample", "remote_ok.txt"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	facts := collect.ParseRemoteOutput(
		inventory.ResolvedServer{
			ID:           "sovg-1",
			Name:         "Sovg-1",
			StorageMount: "/mnt/does-not-exist",
			SSH:          inventory.SSHTarget{Host: "sovg-1"},
		},
		string(raw),
		time.Now().UTC(),
	)
	if !facts.CollectionDegraded() {
		t.Fatal("missing storageMount should warn/degrade")
	}
	found := false
	for _, issue := range facts.CollectionIssues {
		if issue.Code == "storageMount.not_found" && issue.Severity == "warn" && issue.Hint != "" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected storageMount.not_found, got %#v", facts.CollectionIssues)
	}
	// Still picks a usable fallback mount (not empty disk facts).
	if facts.DiskFreeGB <= 0 {
		t.Fatalf("expected fallback disk facts, got free=%v", facts.DiskFreeGB)
	}
}

func TestParseRemoteOutputIssuesDockerUnavailable(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample", "remote_no_docker.txt"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	facts := collect.ParseRemoteOutput(
		inventory.ResolvedServer{ID: "lab-cpu", Name: "Lab CPU box"},
		string(raw),
		time.Now().UTC(),
	)
	if !facts.CollectionDegraded() {
		t.Fatal("expected degraded for docker unavailable")
	}
	found := false
	for _, issue := range facts.CollectionIssues {
		if issue.Code == "docker.unavailable" && issue.Severity == "error" && issue.Hint != "" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected docker.unavailable issue, got %#v", facts.CollectionIssues)
	}
}

func TestParseRemoteOutputIssuesDockerPSStatsOnly(t *testing.T) {
	t.Parallel()

	raw := `__FLEETLOOM_HOSTNAME__
host-b
__FLEETLOOM_UPTIME__
 12:00:00 up 1 day,  1 user,  load average: 0.10, 0.20, 0.30
__FLEETLOOM_UPTIME_SEC__
86400.00 86000.00
__FLEETLOOM_NPROC__
2
__FLEETLOOM_FREE__
              total        used        free      shared  buff/cache   available
Mem:     2147483648   536870912   536870912           0  1073741824  1610612736
Swap:             0           0           0
__FLEETLOOM_MEMORY_PSI__
__FLEETLOOM_DF__
Filesystem     1024-blocks      Used Available Capacity Mounted on
/dev/sda1         10485760   5242880   5242880      50% /
__FLEETLOOM_REBOOT__
no
__FLEETLOOM_REBOOT_PKGS__
__FLEETLOOM_KERNEL__
6.8.0
__FLEETLOOM_KERNEL_LATEST__
6.8.0
__FLEETLOOM_NEEDRESTART__
__FLEETLOOM_FAILED_UNITS__
__FLEETLOOM_PORTS__
__FLEETLOOM_GPU__
__FLEETLOOM_DOCKER_PS__
__FLEETLOOM_DOCKER_PS_FMT__
none
__FLEETLOOM_DOCKER_STATS__
aaa111bbb222	webapp	2.50%	64MiB / 512MiB	12.50%
__FLEETLOOM_DOCKER_NETWORKS__
__FLEETLOOM_COMPOSE_DIRS__
__FLEETLOOM_CONTAINER_NETWORKS__
__FLEETLOOM_TAILSCALE_SERVE__
no
__FLEETLOOM_END__
`
	facts := collect.ParseRemoteOutput(
		inventory.ResolvedServer{ID: "host-b", Name: "Host B"},
		raw,
		time.Now().UTC(),
	)
	if !facts.CollectionDegraded() {
		t.Fatal("stats-only should warn/degrade")
	}
	if len(facts.Containers) != 1 {
		t.Fatalf("containers = %d, want 1 from stats", len(facts.Containers))
	}
	found := false
	for _, issue := range facts.CollectionIssues {
		if issue.Code == "docker.ps" && issue.Severity == "warn" && issue.Impact != "" && issue.Hint != "" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected docker.ps warn issue, got %#v", facts.CollectionIssues)
	}
}

func TestParseRemoteOutputIssuesDockerEmptyInfo(t *testing.T) {
	t.Parallel()

	raw := `__FLEETLOOM_HOSTNAME__
host-c
__FLEETLOOM_UPTIME__
 12:00:00 up 1 day,  1 user,  load average: 0.10, 0.20, 0.30
__FLEETLOOM_UPTIME_SEC__
86400.00 86000.00
__FLEETLOOM_NPROC__
2
__FLEETLOOM_FREE__
              total        used        free      shared  buff/cache   available
Mem:     2147483648   536870912   536870912           0  1073741824  1610612736
Swap:             0           0           0
__FLEETLOOM_MEMORY_PSI__
__FLEETLOOM_DF__
Filesystem     1024-blocks      Used Available Capacity Mounted on
/dev/sda1         10485760   5242880   5242880      50% /
__FLEETLOOM_REBOOT__
no
__FLEETLOOM_REBOOT_PKGS__
__FLEETLOOM_KERNEL__
6.8.0
__FLEETLOOM_KERNEL_LATEST__
6.8.0
__FLEETLOOM_NEEDRESTART__
__FLEETLOOM_FAILED_UNITS__
__FLEETLOOM_PORTS__
__FLEETLOOM_GPU__
__FLEETLOOM_DOCKER_PS__
__FLEETLOOM_DOCKER_PS_FMT__
rich
__FLEETLOOM_DOCKER_STATS__
__FLEETLOOM_DOCKER_NETWORKS__
__FLEETLOOM_COMPOSE_DIRS__
__FLEETLOOM_CONTAINER_NETWORKS__
__FLEETLOOM_TAILSCALE_SERVE__
no
__FLEETLOOM_END__
`
	facts := collect.ParseRemoteOutput(
		inventory.ResolvedServer{ID: "host-c", Name: "Host C"},
		raw,
		time.Now().UTC(),
	)
	if facts.CollectionDegraded() {
		t.Fatalf("empty docker with successful format should not degrade, issues=%#v", facts.CollectionIssues)
	}
	found := false
	for _, issue := range facts.CollectionIssues {
		if issue.Code == "docker.empty" && issue.Severity == "info" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected docker.empty info, got %#v", facts.CollectionIssues)
	}
}

func TestParseRemoteOutputDockerPSSimpleLadder(t *testing.T) {
	t.Parallel()

	// Simulates rich format failing and simple (no compose label) winning.
	raw := `__FLEETLOOM_HOSTNAME__
host-a
__FLEETLOOM_UPTIME__
 12:00:00 up 1 day,  1 user,  load average: 0.10, 0.20, 0.30
__FLEETLOOM_UPTIME_SEC__
86400.00 86000.00
__FLEETLOOM_NPROC__
2
__FLEETLOOM_FREE__
              total        used        free      shared  buff/cache   available
Mem:     2147483648   536870912   536870912           0  1073741824  1610612736
Swap:             0           0           0
__FLEETLOOM_MEMORY_PSI__
__FLEETLOOM_DF__
Filesystem     1024-blocks      Used Available Capacity Mounted on
/dev/sda1         10485760   5242880   5242880      50% /
__FLEETLOOM_REBOOT__
no
__FLEETLOOM_REBOOT_PKGS__
__FLEETLOOM_KERNEL__
6.8.0
__FLEETLOOM_KERNEL_LATEST__
6.8.0
__FLEETLOOM_NEEDRESTART__
__FLEETLOOM_FAILED_UNITS__
__FLEETLOOM_PORTS__
__FLEETLOOM_GPU__
__FLEETLOOM_DOCKER_PS__
aaa111bbb222	webapp	nginx:latest	running	Up 3 hours	0.0.0.0:8080->80/tcp
__FLEETLOOM_DOCKER_PS_FMT__
simple
__FLEETLOOM_DOCKER_STATS__
aaa111bbb222	webapp	2.50%	64MiB / 512MiB	12.50%
__FLEETLOOM_DOCKER_NETWORKS__
bridge	bridge
__FLEETLOOM_COMPOSE_DIRS__
__FLEETLOOM_CONTAINER_NETWORKS__
/webapp	bridge
__FLEETLOOM_TAILSCALE_SERVE__
no
__FLEETLOOM_END__
`
	facts := collect.ParseRemoteOutput(
		inventory.ResolvedServer{ID: "host-a", Name: "Host A"},
		raw,
		time.Now().UTC(),
	)
	if facts.DockerPSFormat != "simple" {
		t.Fatalf("dockerPsFormat = %q, want simple", facts.DockerPSFormat)
	}
	if len(facts.Containers) != 1 {
		t.Fatalf("containers = %d, want 1", len(facts.Containers))
	}
	c := facts.Containers[0]
	if c.Name != "webapp" || c.Image != "nginx:latest" || c.State != "running" {
		t.Fatalf("container = %#v", c)
	}
	if c.Ports != "0.0.0.0:8080->80/tcp" {
		t.Fatalf("ports = %q", c.Ports)
	}
	if c.ComposeProject != "" {
		t.Fatalf("composeProject = %q, want empty for simple ladder", c.ComposeProject)
	}
	if c.CPUPercent != 2.5 {
		t.Fatalf("cpuPercent = %v, want 2.5", c.CPUPercent)
	}
	foundFmt := false
	for _, issue := range facts.CollectionIssues {
		if issue.Code == "docker.ps.format" && issue.Severity == "info" {
			foundFmt = true
			break
		}
	}
	if !foundFmt {
		t.Fatalf("expected docker.ps.format info for simple ladder, got %#v", facts.CollectionIssues)
	}
	if facts.CollectionDegraded() {
		t.Fatal("simple format info should not degrade host")
	}
}

func TestParseRemoteOutputCPUPSI(t *testing.T) {
	t.Parallel()

	base := func(cpuPSISection string) string {
		return `__FLEETLOOM_HOSTNAME__
host-psi
__FLEETLOOM_UPTIME__
 12:00:00 up 1 day,  1 user,  load average: 0.50, 0.40, 0.30
__FLEETLOOM_UPTIME_SEC__
86400.00 86000.00
__FLEETLOOM_NPROC__
4
__FLEETLOOM_FREE__
              total        used        free      shared  buff/cache   available
Mem:     4294967296  1073741824  1073741824           0  2147483648  3221225472
Swap:             0           0           0
__FLEETLOOM_MEMORY_PSI__
some avg10=0.00 avg60=0.00 avg300=0.00 total=0
full avg10=0.00 avg60=0.00 avg300=0.00 total=0
` + cpuPSISection + `__FLEETLOOM_DF__
Filesystem     1024-blocks      Used Available Capacity Mounted on
/dev/sda1         10485760   5242880   5242880      50% /
__FLEETLOOM_REBOOT__
no
__FLEETLOOM_DOCKER_PS__
__FLEETLOOM_DOCKER_PS_FMT__
rich
__FLEETLOOM_DOCKER_STATS__
__FLEETLOOM_END__
`
	}

	server := inventory.ResolvedServer{ID: "host-psi", Name: "Host PSI"}
	now := time.Now().UTC()

	t.Run("some-only", func(t *testing.T) {
		raw := base("__FLEETLOOM_CPU_PSI__\nsome avg10=12.50 avg60=26.75 avg300=8.10 total=987654\n")
		facts := collect.ParseRemoteOutput(server, raw, now)
		if facts.CPUPSI == nil {
			t.Fatal("expected CPUPSI to be populated")
		}
		if facts.CPUPSI.SomeAvg10 != 12.50 || facts.CPUPSI.SomeAvg60 != 26.75 || facts.CPUPSI.SomeAvg300 != 8.10 {
			t.Fatalf("CPUPSI some = %#v", facts.CPUPSI)
		}
		if facts.CPUPSI.FullAvg10 != 0 || facts.CPUPSI.FullAvg60 != 0 || facts.CPUPSI.FullAvg300 != 0 {
			t.Fatalf("CPUPSI full = %#v, want zeros", facts.CPUPSI)
		}
		for _, issue := range facts.CollectionIssues {
			if issue.Code == "cpu.psi.parse" {
				t.Fatalf("unexpected cpu.psi.parse issue: %#v", issue)
			}
		}
	})

	t.Run("some+full", func(t *testing.T) {
		raw := base("__FLEETLOOM_CPU_PSI__\nsome avg10=4.20 avg60=3.10 avg300=1.05 total=100\nfull avg10=0.10 avg60=0.05 avg300=0.00 total=5\n")
		facts := collect.ParseRemoteOutput(server, raw, now)
		if facts.CPUPSI == nil {
			t.Fatal("expected CPUPSI to be populated")
		}
		if facts.CPUPSI.SomeAvg10 != 4.20 || facts.CPUPSI.SomeAvg60 != 3.10 || facts.CPUPSI.SomeAvg300 != 1.05 {
			t.Fatalf("CPUPSI some = %#v", facts.CPUPSI)
		}
		if facts.CPUPSI.FullAvg10 != 0.10 || facts.CPUPSI.FullAvg60 != 0.05 || facts.CPUPSI.FullAvg300 != 0 {
			t.Fatalf("CPUPSI full = %#v", facts.CPUPSI)
		}
	})

	t.Run("garbage", func(t *testing.T) {
		for _, payload := range []string{
			"not psi at all\n",
			"some avg10=oops avg60=1.0\n",
			"some nonsense without keyvals\n",
		} {
			raw := base("__FLEETLOOM_CPU_PSI__\n" + payload)
			facts := collect.ParseRemoteOutput(server, raw, now)
			if facts.CPUPSI != nil {
				t.Fatalf("payload %q: expected nil CPUPSI, got %#v", payload, facts.CPUPSI)
			}
			found := false
			for _, issue := range facts.CollectionIssues {
				if issue.Code == "cpu.psi.parse" && issue.Severity == "info" {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("payload %q: expected cpu.psi.parse info issue, got %#v", payload, facts.CollectionIssues)
			}
			if facts.CollectionDegraded() {
				t.Fatalf("payload %q: cpu.psi.parse info issue must not degrade host", payload)
			}
		}
	})

	t.Run("empty-section", func(t *testing.T) {
		raw := base("__FLEETLOOM_CPU_PSI__\n")
		facts := collect.ParseRemoteOutput(server, raw, now)
		if facts.CPUPSI != nil {
			t.Fatalf("expected nil CPUPSI for empty section, got %#v", facts.CPUPSI)
		}
		for _, issue := range facts.CollectionIssues {
			if issue.Code == "cpu.psi.parse" {
				t.Fatalf("unexpected cpu.psi.parse issue for empty section: %#v", issue)
			}
		}
	})

	t.Run("missing-section", func(t *testing.T) {
		raw := base("")
		facts := collect.ParseRemoteOutput(server, raw, now)
		if facts.CPUPSI != nil {
			t.Fatalf("expected nil CPUPSI for missing section, got %#v", facts.CPUPSI)
		}
		for _, issue := range facts.CollectionIssues {
			if issue.Code == "cpu.psi.parse" {
				t.Fatalf("unexpected cpu.psi.parse issue for missing section: %#v", issue)
			}
		}
	})
}

func TestParseRemoteOutputUnitStatuses(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample", "remote_ok.txt"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	unitSection := `
__FLEETLOOM_UNIT_STATUSES__
UNIT relay-os-scheduler.service
Id=relay-os-scheduler.service
LoadState=loaded
ActiveState=active
SubState=running
MainPID=4242
NRestarts=3
ActiveEnterTimestamp=Mon 2026-12-13 10:00:00 CET

UNIT missing.service
Id=missing.service
LoadState=not-found
ActiveState=inactive
SubState=dead
MainPID=0
NRestarts=0
ActiveEnterTimestamp=
`
	// Insert unit section before END marker.
	text := string(raw)
	text = strings.Replace(text, "__FLEETLOOM_END__", strings.TrimPrefix(unitSection, "\n")+"__FLEETLOOM_END__", 1)

	server := inventory.ResolvedServer{
		ID:   "home",
		Name: "Home",
		ExpectedUnits: []inventory.ExpectedUnit{
			{Unit: "relay-os-scheduler.service"},
			{Unit: "missing.service"},
		},
	}
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	facts := collect.ParseRemoteOutput(server, text, now)

	if len(facts.ExpectedUnits) != 2 {
		t.Fatalf("expectedUnits = %#v", facts.ExpectedUnits)
	}
	if len(facts.UnitStatuses) != 2 {
		t.Fatalf("unitStatuses = %#v", facts.UnitStatuses)
	}
	got := facts.UnitStatuses[0]
	if got.Unit != "relay-os-scheduler.service" || got.ActiveState != "active" || got.MainPID != 4242 || got.NRestarts != 3 {
		t.Fatalf("first unit = %#v", got)
	}
	if !strings.Contains(got.ActiveEnterTimestamp, "2026-12-13") {
		t.Fatalf("ActiveEnterTimestamp = %q", got.ActiveEnterTimestamp)
	}
	miss := facts.UnitStatuses[1]
	if miss.LoadState != "not-found" || miss.ActiveState != "inactive" {
		t.Fatalf("missing unit = %#v", miss)
	}
}

func TestParseRemoteOutputUnitStatusesMissingSection(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample", "remote_ok.txt"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	server := inventory.ResolvedServer{
		ID:            "home",
		Name:          "Home",
		ExpectedUnits: []inventory.ExpectedUnit{{Unit: "app.service"}},
	}
	facts := collect.ParseRemoteOutput(server, string(raw), time.Now().UTC())
	found := false
	for _, issue := range facts.CollectionIssues {
		if issue.Code == "unit.statuses.missing" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected unit.statuses.missing, got %#v", facts.CollectionIssues)
	}
}
