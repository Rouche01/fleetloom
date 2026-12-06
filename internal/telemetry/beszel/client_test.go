package beszel_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rouche01/fleetloom/internal/telemetry/beszel"
)

func TestClientAuthListAndStats(t *testing.T) {
	t.Parallel()

	authBody := mustRead(t, "auth_ok.json")
	systemsBody := mustRead(t, "systems_list.json")
	statsBody := mustRead(t, "system_stats_1m.json")

	var authCalls, systemsCalls, statsCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/api/collections/users/auth-with-password"):
			authCalls++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(authBody)
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/api/collections/systems/records"):
			systemsCalls++
			if got := r.Header.Get("Authorization"); !strings.HasPrefix(got, "Bearer test-token-abc") {
				t.Errorf("systems auth = %q", got)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(systemsBody)
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/api/collections/system_stats/records"):
			statsCalls++
			q := r.URL.Query()
			if !strings.Contains(q.Get("filter"), "system='sys_home'") {
				t.Errorf("filter = %q, want system='sys_home'", q.Get("filter"))
			}
			if !strings.Contains(q.Get("filter"), "type='1m'") {
				t.Errorf("filter = %q, want type='1m'", q.Get("filter"))
			}
			if q.Get("sort") != "-created" {
				t.Errorf("sort = %q, want -created", q.Get("sort"))
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(statsBody)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client, err := beszel.NewClient(srv.URL, "ops@example.com", "secret", beszel.Options{
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	ctx := context.Background()
	if err := client.Authenticate(ctx); err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	systems, err := client.ListSystems(ctx)
	if err != nil {
		t.Fatalf("ListSystems: %v", err)
	}
	if len(systems) != 2 || systems[0].ID != "sys_home" || systems[0].Name != "home" {
		t.Fatalf("systems = %#v", systems)
	}

	stats, err := client.FetchSystemStats(ctx, "sys_home", beszel.StatsQuery{})
	if err != nil {
		t.Fatalf("FetchSystemStats: %v", err)
	}
	if len(stats) != 3 {
		t.Fatalf("stats len = %d, want 3", len(stats))
	}
	if authCalls != 1 || systemsCalls != 1 || statsCalls != 1 {
		t.Fatalf("calls auth=%d systems=%d stats=%d", authCalls, systemsCalls, statsCalls)
	}
}

func TestClientAuthFailure(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"Failed to authenticate."}`, http.StatusBadRequest)
	}))
	t.Cleanup(srv.Close)

	client, err := beszel.NewClient(srv.URL, "ops@example.com", "bad", beszel.Options{
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	err = client.Authenticate(context.Background())
	if err == nil {
		t.Fatal("expected auth error")
	}
	if !strings.Contains(err.Error(), "400") {
		t.Fatalf("error = %q, want HTTP 400", err.Error())
	}
}

func TestNewClientRequiresURL(t *testing.T) {
	t.Parallel()
	if _, err := beszel.NewClient("", "a", "b", beszel.Options{}); err == nil {
		t.Fatal("expected error")
	}
}

func mustRead(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
