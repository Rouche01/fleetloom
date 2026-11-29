package inventory

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
)

//go:embed embed/servers.starter.json
var starterInventoryJSON []byte

// StarterInventoryJSON returns the embedded packaged-CLI starter template.
func StarterInventoryJSON() []byte {
	out := make([]byte, len(starterInventoryJSON))
	copy(out, starterInventoryJSON)
	return out
}

// DefaultConfigDir returns ~/.config/fleetloom.
func DefaultConfigDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home dir: %w", err)
	}
	return filepath.Join(home, ".config", "fleetloom"), nil
}

// DefaultConfigInventoryPath returns ~/.config/fleetloom/servers.json.
func DefaultConfigInventoryPath() (string, error) {
	dir, err := DefaultConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "servers.json"), nil
}

// ResolveDefaultInventoryPath prefers an existing config inventory, else ./servers.json.
func ResolveDefaultInventoryPath() string {
	if cfg, err := DefaultConfigInventoryPath(); err == nil {
		if _, err := os.Stat(cfg); err == nil {
			return cfg
		}
	}
	return "servers.json"
}
