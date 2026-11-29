package inventory

import (
	"fmt"
	"os"
	"path/filepath"
)

// InitOptions controls writing a starter inventory file.
type InitOptions struct {
	Path  string
	Force bool
}

// WriteStarterInventory writes the embedded starter template to path.
// It refuses to overwrite an existing file unless Force is true.
func WriteStarterInventory(opts InitOptions) (string, error) {
	path := opts.Path
	if path == "" {
		var err error
		path, err = DefaultConfigInventoryPath()
		if err != nil {
			return "", err
		}
	}
	clean := filepath.Clean(path)

	if _, err := os.Stat(clean); err == nil {
		if !opts.Force {
			return "", fmt.Errorf("refusing to overwrite existing file %s without --force", clean)
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}

	dir := filepath.Dir(clean)
	if dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", fmt.Errorf("create config dir: %w", err)
		}
	}

	raw := StarterInventoryJSON()
	// Validate the embedded template stays loadable.
	if _, err := Parse(raw); err != nil {
		return "", fmt.Errorf("embedded starter inventory is invalid: %w", err)
	}

	if err := os.WriteFile(clean, raw, 0o644); err != nil {
		return "", err
	}
	return clean, nil
}
