package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rouche01/fleetloom/internal/telemetry/beszel"
)

func TestTelemetryLoginLogoutStatus(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	// macOS UserHomeDir may ignore HOME when in sandbox; also set USERPROFILE for portability.
	t.Setenv("USERPROFILE", home)

	authBody := []byte(`{"token":"t","record":{"id":"u1"}}`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(authBody)
	}))
	t.Cleanup(srv.Close)

	root := newRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{
		"telemetry", "login",
		"--url", srv.URL,
		"--email", "ops@example.com",
		"--password", "secret",
	})
	if err := root.Execute(); err != nil {
		t.Fatalf("login: %v\n%s", err, out.String())
	}
	credsPath := ""
	_ = filepath.Walk(home, func(path string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() && info.Name() == "telemetry.beszel.json" {
			credsPath = path
		}
		return nil
	})
	if credsPath == "" {
		t.Fatalf("creds missing under HOME=%s\n%s", home, out.String())
	}

	out.Reset()
	root = newRootCmd()
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"telemetry", "status"})
	if err := root.Execute(); err != nil {
		t.Fatalf("status: %v", err)
	}
	if !strings.Contains(out.String(), "configured") {
		t.Fatalf("status output: %s", out.String())
	}

	out.Reset()
	root = newRootCmd()
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"telemetry", "logout"})
	if err := root.Execute(); err != nil {
		t.Fatalf("logout: %v", err)
	}
	if _, err := os.Stat(credsPath); !os.IsNotExist(err) {
		t.Fatalf("expected creds removed, stat=%v", err)
	}
}

func TestTelemetryLoginUnknownProvider(t *testing.T) {
	root := newRootCmd()
	root.SetArgs([]string{"telemetry", "login", "--provider", "netdata", "--url", "http://x", "--email", "a", "--password", "b"})
	err := root.Execute()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "netdata") {
		t.Fatalf("error = %v", err)
	}
}

func TestTelemetryMapJSON(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("FLEETLOOM_BESZEL_URL", "")
	t.Setenv("FLEETLOOM_BESZEL_EMAIL", "")
	t.Setenv("FLEETLOOM_BESZEL_PASSWORD", "")

	authBody := []byte(`{"token":"t","record":{"id":"u1"}}`)
	systemsBody := []byte(`{
		"page":1,"perPage":200,"totalItems":2,"totalPages":1,
		"items":[
			{"id":"w3fn","name":"home-server","host":"/beszel_socket/beszel.sock","status":"up"},
			{"id":"qn7f","name":"sovg-server","host":"sovg-server.tail988bc1.ts.net","status":"up"}
		]
	}`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.Path, "auth-with-password"):
			_, _ = w.Write(authBody)
		case strings.Contains(r.URL.Path, "/systems/"):
			_, _ = w.Write(systemsBody)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	t.Setenv("FLEETLOOM_BESZEL_URL", srv.URL)
	t.Setenv("FLEETLOOM_BESZEL_EMAIL", "ops@example.com")
	t.Setenv("FLEETLOOM_BESZEL_PASSWORD", "secret")

	invPath := filepath.Join(t.TempDir(), "servers.json")
	inv := `{
		"version": 1,
		"servers": [
			{"id":"sovg-server","name":"sovg-server","ssh":{"host":"sovg-server"},"enabled":true},
			{"id":"home-thinkpad","name":"richard-ThinkPad-E480","ssh":{"host":"thinkpad"},"enabled":true}
		]
	}`
	if err := os.WriteFile(invPath, []byte(inv), 0o600); err != nil {
		t.Fatal(err)
	}

	root := newRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"telemetry", "map", "--json", "--inventory", invPath})
	if err := root.Execute(); err != nil {
		t.Fatalf("map: %v\n%s", err, out.String())
	}

	var report beszel.MappingReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	if !report.Configured || len(report.Systems) != 2 {
		t.Fatalf("report=%#v", report)
	}
	byID := map[string]beszel.MappedHost{}
	for _, h := range report.Hosts {
		byID[h.ServerID] = h
	}
	if byID["sovg-server"].State != beszel.StateMapped {
		t.Fatalf("sovg=%#v", byID["sovg-server"])
	}
	tp := byID["home-thinkpad"]
	if tp.State != beszel.StateUnmapped || tp.Suggestion == "" {
		t.Fatalf("thinkpad=%#v", tp)
	}
	if !strings.Contains(tp.Suggestion, "home-server") {
		t.Fatalf("suggestion=%q", tp.Suggestion)
	}
}

func TestTelemetryMapApplyDryRunAndWrite(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	authBody := []byte(`{"token":"t","record":{"id":"u1"}}`)
	systemsBody := []byte(`{
		"page":1,"perPage":200,"totalItems":2,"totalPages":1,
		"items":[
			{"id":"w3fn","name":"home-server","host":"/beszel_socket/beszel.sock","status":"up"},
			{"id":"qn7f","name":"sovg-server","host":"sovg-server.tail988bc1.ts.net","status":"up"}
		]
	}`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.Path, "auth-with-password"):
			_, _ = w.Write(authBody)
		case strings.Contains(r.URL.Path, "/systems/"):
			_, _ = w.Write(systemsBody)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	t.Setenv("FLEETLOOM_BESZEL_URL", srv.URL)
	t.Setenv("FLEETLOOM_BESZEL_EMAIL", "ops@example.com")
	t.Setenv("FLEETLOOM_BESZEL_PASSWORD", "secret")

	invPath := filepath.Join(t.TempDir(), "servers.json")
	inv := `{
		"version": 1,
		"servers": [
			{"id":"sovg-server","name":"sovg-server","ssh":{"host":"sovg-server"},"enabled":true},
			{"id":"home-thinkpad","name":"richard-ThinkPad-E480","ssh":{"host":"thinkpad"},"enabled":true}
		]
	}`
	if err := os.WriteFile(invPath, []byte(inv), 0o600); err != nil {
		t.Fatal(err)
	}

	root := newRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"telemetry", "map", "--apply", "--dry-run", "--inventory", invPath})
	if err := root.Execute(); err != nil {
		t.Fatalf("dry-run: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "dry-run") || !strings.Contains(out.String(), "home-thinkpad") {
		t.Fatalf("dry-run output=%s", out.String())
	}
	raw, err := os.ReadFile(invPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "home-server") {
		t.Fatalf("dry-run must not write inventory: %s", raw)
	}

	out.Reset()
	root = newRootCmd()
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"telemetry", "map", "--apply", "--inventory", invPath})
	if err := root.Execute(); err != nil {
		t.Fatalf("apply: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "Applied:") {
		t.Fatalf("apply output=%s", out.String())
	}
	loaded, err := os.ReadFile(invPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(loaded), `"system": "home-server"`) {
		t.Fatalf("inventory after apply: %s", loaded)
	}

	out.Reset()
	root = newRootCmd()
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"telemetry", "map", "--json", "--inventory", invPath})
	if err := root.Execute(); err != nil {
		t.Fatalf("remap: %v\n%s", err, out.String())
	}
	var report beszel.MappingReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	byID := map[string]beszel.MappedHost{}
	for _, h := range report.Hosts {
		byID[h.ServerID] = h
	}
	if byID["home-thinkpad"].State != beszel.StateMapped || byID["home-thinkpad"].Match != string(beszel.MatchExplicit) {
		t.Fatalf("after apply thinkpad=%#v", byID["home-thinkpad"])
	}
}

func TestTelemetryMapHubOff(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("FLEETLOOM_BESZEL_URL", "")
	t.Setenv("FLEETLOOM_BESZEL_EMAIL", "")
	t.Setenv("FLEETLOOM_BESZEL_PASSWORD", "")

	invPath := filepath.Join(t.TempDir(), "servers.json")
	inv := `{"version":1,"servers":[{"id":"home","ssh":{"host":"home"},"enabled":true}]}`
	if err := os.WriteFile(invPath, []byte(inv), 0o600); err != nil {
		t.Fatal(err)
	}

	root := newRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"telemetry", "map", "--inventory", invPath})
	if err := root.Execute(); err != nil {
		t.Fatalf("map: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "off") {
		t.Fatalf("output=%s", out.String())
	}
	if !strings.Contains(out.String(), "hub_unavailable") {
		t.Fatalf("output=%s", out.String())
	}
}
