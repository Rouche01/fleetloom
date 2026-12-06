package beszel

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Rouche01/fleetloom/internal/inventory"
)

const (
	EnvURL      = "FLEETLOOM_BESZEL_URL"
	EnvEmail    = "FLEETLOOM_BESZEL_EMAIL"
	EnvPassword = "FLEETLOOM_BESZEL_PASSWORD"

	credsFileName = "telemetry.beszel.json"
)

// ErrCredsNotFound means no creds file exists at the expected path.
var ErrCredsNotFound = errors.New("beszel telemetry creds not found")

// Creds are Hub connection secrets for Beszel (never stored in servers.json).
type Creds struct {
	Provider string `json:"provider"`
	URL      string `json:"url"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// CredsStore loads and saves the Beszel Hub creds file under the Fleetloom config dir.
type CredsStore struct {
	// Dir overrides ~/.config/fleetloom when set (tests).
	Dir string
	// LookupEnv overrides os.LookupEnv when set (tests).
	LookupEnv func(key string) (string, bool)
}

// Path returns the absolute creds file path.
func (s CredsStore) Path() (string, error) {
	dir := strings.TrimSpace(s.Dir)
	if dir == "" {
		var err error
		dir, err = inventory.DefaultConfigDir()
		if err != nil {
			return "", err
		}
	}
	return filepath.Join(dir, credsFileName), nil
}

// Load reads the creds file. Returns ErrCredsNotFound when missing.
func (s CredsStore) Load() (Creds, error) {
	path, err := s.Path()
	if err != nil {
		return Creds{}, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Creds{}, ErrCredsNotFound
		}
		return Creds{}, fmt.Errorf("read beszel creds: %w", err)
	}
	var c Creds
	if err := json.Unmarshal(raw, &c); err != nil {
		return Creds{}, fmt.Errorf("parse beszel creds: %w", err)
	}
	c.normalize()
	if c.Provider == "" {
		c.Provider = inventory.TelemetryProviderBeszel
	}
	return c, nil
}

// Save writes creds with mode 0600 (dirs 0700).
func (s CredsStore) Save(c Creds) (string, error) {
	c.normalize()
	if c.Provider == "" {
		c.Provider = inventory.TelemetryProviderBeszel
	}
	if c.URL == "" || c.Email == "" || c.Password == "" {
		return "", fmt.Errorf("beszel creds require url, email, and password")
	}
	path, err := s.Path()
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create config dir: %w", err)
	}
	raw, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return "", err
	}
	raw = append(raw, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return "", fmt.Errorf("write beszel creds: %w", err)
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("chmod beszel creds: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("finalize beszel creds: %w", err)
	}
	_ = os.Chmod(path, 0o600)
	return path, nil
}

// Clear removes the creds file. No-op if missing.
func (s CredsStore) Clear() error {
	path, err := s.Path()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove beszel creds: %w", err)
	}
	return nil
}

// Resolve merges file creds with env overrides (env wins per field).
// ok is true when a Hub URL is present after merge (telemetry enabled for Beszel).
func (s CredsStore) Resolve() (Creds, bool, error) {
	var c Creds
	loaded, err := s.Load()
	if err == nil {
		c = loaded
	} else if !errors.Is(err, ErrCredsNotFound) {
		return Creds{}, false, err
	}

	lookup := s.LookupEnv
	if lookup == nil {
		lookup = os.LookupEnv
	}
	if v, ok := lookup(EnvURL); ok && strings.TrimSpace(v) != "" {
		c.URL = strings.TrimSpace(v)
	}
	if v, ok := lookup(EnvEmail); ok && strings.TrimSpace(v) != "" {
		c.Email = strings.TrimSpace(v)
	}
	if v, ok := lookup(EnvPassword); ok && strings.TrimSpace(v) != "" {
		c.Password = strings.TrimSpace(v)
	}
	c.normalize()
	if c.Provider == "" {
		c.Provider = inventory.TelemetryProviderBeszel
	}
	if c.URL == "" {
		return c, false, nil
	}
	return c, true, nil
}

func (c *Creds) normalize() {
	c.Provider = strings.TrimSpace(c.Provider)
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.Email = strings.TrimSpace(c.Email)
	// password: trim only leading/trailing whitespace users paste by accident
	c.Password = strings.TrimSpace(c.Password)
}
