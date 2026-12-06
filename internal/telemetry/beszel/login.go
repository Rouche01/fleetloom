package beszel

import (
	"context"
	"fmt"
)

// LoginOptions configure Hub auth during login.
type LoginOptions struct {
	Options // HTTP client etc.
}

// Login authenticates against the Hub and persists creds (0600) on success.
func Login(ctx context.Context, store CredsStore, c Creds, opts LoginOptions) (string, error) {
	client, err := NewClient(c.URL, c.Email, c.Password, opts.Options)
	if err != nil {
		return "", err
	}
	if err := client.Authenticate(ctx); err != nil {
		return "", fmt.Errorf("beszel login failed: %w", err)
	}
	path, err := store.Save(c)
	if err != nil {
		return "", err
	}
	return path, nil
}
