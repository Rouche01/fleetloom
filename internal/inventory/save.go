package inventory

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Save validates and writes inventory JSON to path (pretty-printed, trailing newline).
func Save(path string, inv *Inventory) error {
	if inv == nil {
		return inventoryErrorf("inventory is nil")
	}
	if err := validate(inv); err != nil {
		return err
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return inventoryErrorf("failed to resolve inventory path %s: %v", path, err)
	}
	raw, err := json.MarshalIndent(inv, "", "  ")
	if err != nil {
		return inventoryErrorf("failed to encode inventory: %v", err)
	}
	raw = append(raw, '\n')

	dir := filepath.Dir(absolute)
	if dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return inventoryErrorf("failed to create inventory dir %s: %v", dir, err)
		}
	}
	if err := os.WriteFile(absolute, raw, 0o644); err != nil {
		return inventoryErrorf("failed to write inventory at %s: %v", absolute, err)
	}
	return nil
}
