package collect_test

import (
	"os"
	"path/filepath"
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
