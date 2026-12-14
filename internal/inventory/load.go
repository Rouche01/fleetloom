package inventory

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Error wraps inventory load/validation failures.
type Error struct {
	Msg string
}

func (e *Error) Error() string {
	return e.Msg
}

func inventoryErrorf(format string, args ...any) error {
	return &Error{Msg: fmt.Sprintf(format, args...)}
}

// inventoryWire is used so omitted "enabled" defaults to true.
type inventoryWire struct {
	Version  int                `json:"version"`
	Defaults *InventoryDefaults `json:"defaults,omitempty"`
	Policies []PolicyRule       `json:"policies,omitempty"`
	Servers  []serverWire       `json:"servers"`
}

type serverWire struct {
	ID               string              `json:"id"`
	Name             string              `json:"name,omitempty"`
	SSH              SSHTarget           `json:"ssh"`
	Tags             []string            `json:"tags,omitempty"`
	ExpectedServices []string            `json:"expectedServices,omitempty"`
	ExpectedUnits    []ExpectedUnit      `json:"expectedUnits,omitempty"`
	StorageMount     string              `json:"storageMount,omitempty"`
	DeployProfile    *DeployProfile      `json:"deployProfile,omitempty"`
	Telemetry        *TelemetryConfig    `json:"telemetry,omitempty"`
	Constraints      ResourceConstraints `json:"constraints,omitempty"`
	Notes            string              `json:"notes,omitempty"`
	Enabled          *bool               `json:"enabled"`
}

// Parse validates inventory JSON from bytes.
func Parse(raw []byte) (*Inventory, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()

	var wire inventoryWire
	if err := dec.Decode(&wire); err != nil {
		msg := err.Error()
		if _, ok := err.(*json.SyntaxError); ok ||
			strings.Contains(msg, "invalid character") ||
			strings.Contains(msg, "unexpected end") {
			return nil, inventoryErrorf("invalid JSON: %v", err)
		}
		return nil, inventoryErrorf("invalid inventory: %v", err)
	}

	inv := &Inventory{
		Version:  wire.Version,
		Defaults: wire.Defaults,
		Policies: append([]PolicyRule(nil), wire.Policies...),
		Servers:  make([]ServerConfig, 0, len(wire.Servers)),
	}
	for _, w := range wire.Servers {
		enabled := true
		if w.Enabled != nil {
			enabled = *w.Enabled
		}
		tags := w.Tags
		if tags == nil {
			tags = []string{}
		}
		services := w.ExpectedServices
		if services == nil {
			services = []string{}
		}
		units := make([]ExpectedUnit, 0, len(w.ExpectedUnits))
		for _, u := range w.ExpectedUnits {
			eu := ExpectedUnit{Unit: strings.TrimSpace(u.Unit)}
			if u.Liveness != nil {
				eu.Liveness = cloneUnitLiveness(u.Liveness)
			}
			if u.Diagnose != nil {
				eu.Diagnose = cloneUnitDiagnose(u.Diagnose)
			}
			units = append(units, eu)
		}
		inv.Servers = append(inv.Servers, ServerConfig{
			ID:               w.ID,
			Name:             w.Name,
			SSH:              w.SSH,
			Tags:             tags,
			ExpectedServices: services,
			ExpectedUnits:    units,
			StorageMount:     w.StorageMount,
			DeployProfile:    w.DeployProfile,
			Telemetry:        w.Telemetry,
			Constraints:      w.Constraints,
			Notes:            w.Notes,
			Enabled:          enabled,
		})
	}

	if err := validate(inv); err != nil {
		return nil, err
	}
	return inv, nil
}

// Load reads, parses, and validates an inventory file from disk.
func Load(path string) (*Inventory, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, inventoryErrorf("failed to resolve inventory path %s: %v", path, err)
	}
	raw, err := os.ReadFile(absolute)
	if err != nil {
		return nil, inventoryErrorf("failed to read inventory at %s: %v", absolute, err)
	}
	return Parse(raw)
}
