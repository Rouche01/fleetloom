package beszel

import (
	"fmt"

	"github.com/Rouche01/fleetloom/internal/telemetry"
)

// ProviderFromConfig builds a Beszel Provider when Hub URL is available from
// the local creds file and/or FLEETLOOM_BESZEL_* env overrides.
// ok is false when telemetry should stay off (no Hub URL).
func ProviderFromConfig(store CredsStore) (telemetry.Provider, bool, error) {
	creds, enabled, err := store.Resolve()
	if err != nil {
		return nil, false, fmt.Errorf("beszel creds: %w", err)
	}
	if !enabled {
		return nil, false, nil
	}
	if creds.Email == "" || creds.Password == "" {
		return nil, false, fmt.Errorf("beszel Hub URL is set but email/password are missing (run fleetloom telemetry login or set %s / %s)", EnvEmail, EnvPassword)
	}
	client, err := NewClient(creds.URL, creds.Email, creds.Password, Options{})
	if err != nil {
		return nil, false, fmt.Errorf("beszel client: %w", err)
	}
	return &Provider{Client: client}, true, nil
}

// ProvidersFromConfig returns the v1 provider list (zero or one Beszel Hub).
func ProvidersFromConfig() ([]telemetry.Provider, error) {
	p, ok, err := ProviderFromConfig(CredsStore{})
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	return []telemetry.Provider{p}, nil
}
