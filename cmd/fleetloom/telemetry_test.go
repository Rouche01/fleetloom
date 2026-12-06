package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
