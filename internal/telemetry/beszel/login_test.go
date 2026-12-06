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

func TestLoginPersistsCredsAfterAuth(t *testing.T) {
	t.Parallel()

	authBody := mustRead(t, "auth_ok.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/auth-with-password") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(authBody)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	store := beszel.CredsStore{Dir: dir}
	path, err := beszel.Login(context.Background(), store, beszel.Creds{
		URL:      srv.URL,
		Email:    "ops@example.com",
		Password: "secret",
	}, beszel.LoginOptions{Options: beszel.Options{HTTPClient: srv.Client()}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Email != "ops@example.com" || loaded.Password != "secret" {
		t.Fatalf("loaded = %#v", loaded)
	}
}

func TestLoginDoesNotPersistOnAuthFailure(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"bad"}`, http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	store := beszel.CredsStore{Dir: dir}
	_, err := beszel.Login(context.Background(), store, beszel.Creds{
		URL:      srv.URL,
		Email:    "ops@example.com",
		Password: "bad",
	}, beszel.LoginOptions{Options: beszel.Options{HTTPClient: srv.Client()}})
	if err == nil {
		t.Fatal("expected error")
	}
	if _, err := os.Stat(filepath.Join(dir, "telemetry.beszel.json")); !os.IsNotExist(err) {
		t.Fatalf("creds file should not exist, stat err=%v", err)
	}
}
