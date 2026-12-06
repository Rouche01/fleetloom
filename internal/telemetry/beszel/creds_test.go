package beszel_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Rouche01/fleetloom/internal/telemetry/beszel"
)

func TestCredsStoreSaveLoadClearMode(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store := beszel.CredsStore{Dir: dir}

	path, err := store.Save(beszel.Creds{
		URL:      "https://beszel.example:8090",
		Email:    "ops@example.com",
		Password: "secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	wantPath := filepath.Join(dir, "telemetry.beszel.json")
	if path != wantPath {
		t.Fatalf("path = %q, want %q", path, wantPath)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 0600", info.Mode().Perm())
	}

	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.URL != "https://beszel.example:8090" || loaded.Email != "ops@example.com" || loaded.Password != "secret" {
		t.Fatalf("loaded = %#v", loaded)
	}
	if loaded.Provider != "beszel" {
		t.Fatalf("provider = %q", loaded.Provider)
	}

	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}
	_, err = store.Load()
	if !errors.Is(err, beszel.ErrCredsNotFound) {
		t.Fatalf("after clear: %v", err)
	}
}

func TestCredsResolveEnvOverridesFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store := beszel.CredsStore{Dir: dir}
	if _, err := store.Save(beszel.Creds{
		URL:      "https://file.example",
		Email:    "file@example.com",
		Password: "filepass",
	}); err != nil {
		t.Fatal(err)
	}

	env := map[string]string{
		beszel.EnvURL:      "https://env.example",
		beszel.EnvPassword: "envpass",
	}
	store.LookupEnv = func(key string) (string, bool) {
		v, ok := env[key]
		return v, ok
	}

	got, ok, err := store.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected enabled")
	}
	if got.URL != "https://env.example" {
		t.Fatalf("url = %q", got.URL)
	}
	if got.Email != "file@example.com" {
		t.Fatalf("email = %q (file should remain when env unset)", got.Email)
	}
	if got.Password != "envpass" {
		t.Fatalf("password = %q", got.Password)
	}
}

func TestCredsResolveEnvOnly(t *testing.T) {
	t.Parallel()
	store := beszel.CredsStore{
		Dir: t.TempDir(),
		LookupEnv: func(key string) (string, bool) {
			switch key {
			case beszel.EnvURL:
				return "https://hub.example", true
			case beszel.EnvEmail:
				return "a@b.c", true
			case beszel.EnvPassword:
				return "x", true
			default:
				return "", false
			}
		},
	}
	got, ok, err := store.Resolve()
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if got.URL != "https://hub.example" {
		t.Fatalf("url = %q", got.URL)
	}
}

func TestCredsResolveDisabledWhenNoURL(t *testing.T) {
	t.Parallel()
	store := beszel.CredsStore{Dir: t.TempDir()}
	_, ok, err := store.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("expected disabled")
	}
}
