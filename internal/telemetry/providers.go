package telemetry

import (
	"fmt"
	"strings"

	"github.com/Rouche01/fleetloom/internal/inventory"
)

// RegisteredLoginProviders are backends that support `fleetloom telemetry login`.
// v1: Beszel only. When this grows past one entry, login prompts (or requires --provider).
var RegisteredLoginProviders = []string{
	inventory.TelemetryProviderBeszel,
}

// ResolveLoginProvider picks the login backend.
// Empty flag: if exactly one registered provider, use it; otherwise error asking for --provider.
// Non-empty flag: must be a registered login provider.
func ResolveLoginProvider(flag string) (string, error) {
	flag = strings.ToLower(strings.TrimSpace(flag))
	if flag == "" {
		if len(RegisteredLoginProviders) == 1 {
			return RegisteredLoginProviders[0], nil
		}
		if len(RegisteredLoginProviders) == 0 {
			return "", fmt.Errorf("no telemetry providers are registered for login")
		}
		return "", fmt.Errorf("multiple telemetry providers available; pass --provider (%s)", strings.Join(RegisteredLoginProviders, ", "))
	}
	for _, p := range RegisteredLoginProviders {
		if flag == p {
			return p, nil
		}
	}
	return "", fmt.Errorf("unknown or unsupported telemetry provider %q (supported: %s)", flag, strings.Join(RegisteredLoginProviders, ", "))
}
