package beszel_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/telemetry"
	"github.com/Rouche01/fleetloom/internal/telemetry/beszel"
)

func TestProviderPatchesHappyPath(t *testing.T) {
	t.Parallel()

	authBody := mustRead(t, "auth_ok.json")
	systemsBody := mustRead(t, "systems_list.json")
	statsBody := mustRead(t, "system_stats_1m.json")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.Path, "auth-with-password"):
			_, _ = w.Write(authBody)
		case strings.Contains(r.URL.Path, "/systems/"):
			_, _ = w.Write(systemsBody)
		case strings.Contains(r.URL.Path, "/system_stats/"):
			_, _ = w.Write(statsBody)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client, err := beszel.NewClient(srv.URL, "ops@example.com", "secret", beszel.Options{HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	p := &beszel.Provider{Client: client}

	servers := []inventory.ResolvedServer{{
		ID:   "home",
		Name: "home",
		Telemetry: &inventory.TelemetryConfig{
			Provider: "beszel",
			System:   "home",
		},
	}}
	hosts := []model.HostFacts{{ServerID: "home", Reachable: true}}

	patches, issues, err := p.Patches(context.Background(), servers, hosts)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 0 {
		t.Fatalf("issues = %#v", issues)
	}
	patch, ok := patches["home"]
	if !ok || patch.Samples != 3 || patch.Load5 == nil {
		t.Fatalf("patch = %#v", patch)
	}
}

func TestProviderUnmapIssue(t *testing.T) {
	t.Parallel()

	authBody := mustRead(t, "auth_ok.json")
	systemsBody := mustRead(t, "systems_list.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "auth-with-password") {
			_, _ = w.Write(authBody)
			return
		}
		_, _ = w.Write(systemsBody)
	}))
	t.Cleanup(srv.Close)

	client, err := beszel.NewClient(srv.URL, "ops@example.com", "secret", beszel.Options{HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	p := &beszel.Provider{Client: client}
	servers := []inventory.ResolvedServer{{ID: "missing", Name: "missing"}}
	hosts := []model.HostFacts{{ServerID: "missing", Reachable: true}}

	patches, issues, err := p.Patches(context.Background(), servers, hosts)
	if err != nil {
		t.Fatal(err)
	}
	if len(patches) != 0 {
		t.Fatalf("patches = %#v", patches)
	}
	if len(issues) != 1 || issues[0].Issue.Code != telemetry.CodeUnmap {
		t.Fatalf("issues = %#v", issues)
	}
}

func TestProviderConflictIssue(t *testing.T) {
	t.Parallel()

	authBody := mustRead(t, "auth_ok.json")
	systemsBody := mustRead(t, "systems_list.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "auth-with-password") {
			_, _ = w.Write(authBody)
			return
		}
		_, _ = w.Write(systemsBody)
	}))
	t.Cleanup(srv.Close)

	client, err := beszel.NewClient(srv.URL, "ops@example.com", "secret", beszel.Options{HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	p := &beszel.Provider{
		Client:      client,
		ResolveHost: func(string) string { return "" },
	}
	// Both auto-match Hub system "home" by name → conflict, no patches.
	servers := []inventory.ResolvedServer{
		{ID: "home", Name: "lab-a"},
		{ID: "lab-b", Name: "home"},
	}
	hosts := []model.HostFacts{
		{ServerID: "home", Reachable: true},
		{ServerID: "lab-b", Reachable: true},
	}

	patches, issues, err := p.Patches(context.Background(), servers, hosts)
	if err != nil {
		t.Fatal(err)
	}
	if len(patches) != 0 {
		t.Fatalf("patches = %#v", patches)
	}
	if len(issues) != 2 {
		t.Fatalf("issues = %#v", issues)
	}
	for _, hi := range issues {
		if hi.Issue.Code != telemetry.CodeConflict {
			t.Fatalf("issues = %#v", issues)
		}
	}
}

func TestProviderExplicitWinsOverAutoConflict(t *testing.T) {
	t.Parallel()

	authBody := mustRead(t, "auth_ok.json")
	systemsBody := mustRead(t, "systems_list.json")
	statsBody := mustRead(t, "system_stats_1m.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.Path, "auth-with-password"):
			_, _ = w.Write(authBody)
		case strings.Contains(r.URL.Path, "/systems/"):
			_, _ = w.Write(systemsBody)
		case strings.Contains(r.URL.Path, "/system_stats/"):
			_, _ = w.Write(statsBody)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client, err := beszel.NewClient(srv.URL, "ops@example.com", "secret", beszel.Options{HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	p := &beszel.Provider{
		Client:      client,
		ResolveHost: func(string) string { return "" },
	}
	servers := []inventory.ResolvedServer{
		{
			ID: "pinned",
			Telemetry: &inventory.TelemetryConfig{
				Provider: "beszel",
				System:   "home",
			},
		},
		{ID: "home", Name: "also-home"},
		{ID: "lab-b", Name: "home"},
	}
	hosts := []model.HostFacts{
		{ServerID: "pinned", Reachable: true},
		{ServerID: "home", Reachable: true},
		{ServerID: "lab-b", Reachable: true},
	}

	patches, issues, err := p.Patches(context.Background(), servers, hosts)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := patches["pinned"]; !ok {
		t.Fatalf("expected explicit host enriched, patches=%#v issues=%#v", patches, issues)
	}
	if _, ok := patches["home"]; ok {
		t.Fatalf("auto host should not enrich on conflict: %#v", patches)
	}
	var conflicts int
	for _, hi := range issues {
		if hi.Issue.Code == telemetry.CodeConflict {
			conflicts++
		}
	}
	if conflicts != 2 {
		t.Fatalf("expected 2 conflicts, issues=%#v", issues)
	}
}

func TestProviderExplicitClaimBlocksSingleAutoMatch(t *testing.T) {
	t.Parallel()

	authBody := mustRead(t, "auth_ok.json")
	systemsBody := mustRead(t, "systems_list.json")
	statsBody := mustRead(t, "system_stats_1m.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.Path, "auth-with-password"):
			_, _ = w.Write(authBody)
		case strings.Contains(r.URL.Path, "/systems/"):
			_, _ = w.Write(systemsBody)
		case strings.Contains(r.URL.Path, "/system_stats/"):
			_, _ = w.Write(statsBody)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client, err := beszel.NewClient(srv.URL, "ops@example.com", "secret", beszel.Options{HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	p := &beszel.Provider{
		Client:      client,
		ResolveHost: func(string) string { return "" },
	}
	servers := []inventory.ResolvedServer{
		{
			ID:        "pinned",
			Telemetry: &inventory.TelemetryConfig{Provider: "beszel", System: "home"},
		},
		{ID: "home", Name: "also-home"},
	}
	hosts := []model.HostFacts{
		{ServerID: "pinned", Reachable: true},
		{ServerID: "home", Reachable: true},
	}

	patches, issues, err := p.Patches(context.Background(), servers, hosts)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := patches["pinned"]; !ok {
		t.Fatalf("expected explicit host enriched, patches=%#v issues=%#v", patches, issues)
	}
	if _, ok := patches["home"]; ok {
		t.Fatalf("auto host must not reuse an explicitly claimed system: %#v", patches)
	}
	if len(issues) != 1 || issues[0].ServerID != "home" || issues[0].Issue.Code != telemetry.CodeConflict {
		t.Fatalf("expected one conflict on home, issues=%#v", issues)
	}
}

func TestProviderFromConfigDisabled(t *testing.T) {
	t.Parallel()
	store := beszel.CredsStore{Dir: t.TempDir()}
	_, ok, err := beszel.ProviderFromConfig(store)
	if err != nil || ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

func TestProviderFromConfigEnabled(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store := beszel.CredsStore{Dir: dir}
	if _, err := store.Save(beszel.Creds{
		URL:      "https://hub.example",
		Email:    "a@b.c",
		Password: "x",
	}); err != nil {
		t.Fatal(err)
	}
	p, ok, err := beszel.ProviderFromConfig(store)
	if err != nil || !ok || p == nil {
		t.Fatalf("ok=%v err=%v p=%v", ok, err, p)
	}
	if p.Name() != "beszel" {
		t.Fatalf("name = %q", p.Name())
	}
}

func TestProvidersFromConfigEmpty(t *testing.T) {
	t.Parallel()
	// Uses real home config dir — may pick up user creds; only assert type shape via disabled store path.
	// Covered by ProviderFromConfigDisabled; keep a JSON round-trip sanity check for fixtures.
	var page struct {
		Items []beszel.StatRecord `json:"items"`
	}
	if err := json.Unmarshal(mustRead(t, "system_stats_1m.json"), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) == 0 {
		t.Fatal("expected fixture items")
	}
}
