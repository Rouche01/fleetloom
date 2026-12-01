package place

import "github.com/Rouche01/fleetloom/internal/inventory"

// Options tunes placement scoring with fleet-wide inventory settings.
type Options struct {
	Policies            []inventory.PolicyRule
	MemoryHeavyServices []string
}

// OptionsFromInventory builds scorer options from a loaded inventory.
func OptionsFromInventory(inv *inventory.Inventory) Options {
	if inv == nil {
		return Options{}
	}
	return Options{
		Policies:            append([]inventory.PolicyRule(nil), inv.Policies...),
		MemoryHeavyServices: inv.MemoryHeavyServices(),
	}
}
