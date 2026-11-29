package discover_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/richardemate/fleetloom/internal/discover"
)

func TestParseAndBuildDraftFiltersNonLinuxAndOffline(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample", "tailscale_status.json"))
	if err != nil {
		t.Fatal(err)
	}
	peers, err := discover.ParseStatusJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(peers) != 5 {
		t.Fatalf("peers = %d, want 5", len(peers))
	}

	result := discover.BuildDraft(peers, discover.DefaultOptions())
	if len(result.Included) != 2 {
		t.Fatalf("included = %d, want 2; skipped=%#v", len(result.Included), result.Skipped)
	}

	ids := map[string]string{}
	for _, c := range result.Included {
		ids[c.ServerID] = c.SSHHost
	}
	if ids["sovg-server"] != "sovg-server" {
		t.Fatalf("sovg-server candidate = %#v", ids)
	}
	if ids["home-thinkpad"] != "home-thinkpad" {
		t.Fatalf("expected MagicDNS short name home-thinkpad, got %#v", ids)
	}
	if result.Draft.Version != 1 || len(result.Draft.Servers) != 2 {
		t.Fatalf("draft unexpected: %#v", result.Draft)
	}
}

func TestSanitizeAndSkipSelf(t *testing.T) {
	t.Parallel()

	peers := []discover.Peer{
		{HostName: "me", DNSName: "me.ts.net", OS: "linux", Online: true, Self: true},
		{HostName: "box", DNSName: "box.ts.net", OS: "linux", Online: true},
	}
	result := discover.BuildDraft(peers, discover.DefaultOptions())
	if len(result.Included) != 1 || result.Included[0].ServerID != "box" {
		t.Fatalf("included=%#v skipped=%#v", result.Included, result.Skipped)
	}
}
