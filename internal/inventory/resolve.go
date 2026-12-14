package inventory

import "strings"

// ResolveServer applies fleet defaults to one server entry.
func ResolveServer(server ServerConfig, inv *Inventory) ResolvedServer {
	name := server.Name
	if name == "" {
		name = server.ID
	}

	ssh := server.SSH
	constraints := server.Constraints
	if inv.Defaults != nil {
		if ssh.User == "" {
			ssh.User = inv.Defaults.SSHUser
		}
		if ssh.Port == nil {
			ssh.Port = inv.Defaults.SSHPort
		}
		constraints = mergeConstraints(inv.Defaults.Constraints, server.Constraints)
	}

	tags := append([]string(nil), server.Tags...)
	services := append([]string(nil), server.ExpectedServices...)
	units := make([]ExpectedUnit, 0, len(server.ExpectedUnits))
	for _, u := range server.ExpectedUnits {
		eu := ExpectedUnit{Unit: strings.TrimSpace(u.Unit)}
		if u.Liveness != nil {
			eu.Liveness = cloneUnitLiveness(u.Liveness)
		}
		if u.Diagnose != nil {
			eu.Diagnose = cloneUnitDiagnose(u.Diagnose)
		}
		units = append(units, eu)
	}

	var profile *DeployProfile
	if server.DeployProfile != nil {
		cp := *server.DeployProfile
		cp.StacksDir = strings.TrimSpace(cp.StacksDir)
		cp.Proxy = strings.TrimSpace(cp.Proxy)
		cp.ProxyNetwork = strings.TrimSpace(cp.ProxyNetwork)
		cp.DomainSuffix = strings.TrimSpace(cp.DomainSuffix)
		cp.Notes = strings.TrimSpace(cp.Notes)
		profile = &cp
	}

	var telemetry *TelemetryConfig
	if server.Telemetry != nil {
		cp := *server.Telemetry
		cp.Provider = strings.TrimSpace(cp.Provider)
		cp.System = strings.TrimSpace(cp.System)
		telemetry = &cp
	}

	return ResolvedServer{
		ID:               server.ID,
		Name:             name,
		SSH:              ssh,
		Tags:             tags,
		ExpectedServices: services,
		ExpectedUnits:    units,
		StorageMount:     strings.TrimSpace(server.StorageMount),
		DeployProfile:    profile,
		Telemetry:        telemetry,
		Constraints:      constraints,
		Notes:            server.Notes,
		Enabled:          server.Enabled,
	}
}

// ResolveServers resolves all servers, including disabled ones.
func ResolveServers(inv *Inventory) []ResolvedServer {
	out := make([]ResolvedServer, 0, len(inv.Servers))
	for _, server := range inv.Servers {
		out = append(out, ResolveServer(server, inv))
	}
	return out
}

// ResolveEnabledServers resolves only enabled servers for collectors.
func ResolveEnabledServers(inv *Inventory) []ResolvedServer {
	all := ResolveServers(inv)
	out := make([]ResolvedServer, 0, len(all))
	for _, server := range all {
		if server.Enabled {
			out = append(out, server)
		}
	}
	return out
}

// FindServer looks up a resolved server by id (case-insensitive).
func FindServer(inv *Inventory, id string) (ResolvedServer, bool) {
	needle := strings.ToLower(id)
	for _, server := range inv.Servers {
		if strings.ToLower(server.ID) == needle {
			return ResolveServer(server, inv), true
		}
	}
	return ResolvedServer{}, false
}

func cloneUnitDiagnose(d *UnitDiagnose) *UnitDiagnose {
	if d == nil {
		return nil
	}
	return &UnitDiagnose{
		Prefixes:   append([]string(nil), d.Prefixes...),
		ErrorHints: append([]string(nil), d.ErrorHints...),
	}
}

func cloneUnitLiveness(l *UnitLiveness) *UnitLiveness {
	if l == nil {
		return nil
	}
	out := &UnitLiveness{
		JournalUnit:     strings.TrimSpace(l.JournalUnit),
		MustMatchWithin: strings.TrimSpace(l.MustMatchWithin),
		Prefixes:        append([]string(nil), l.Prefixes...),
		Patterns:        append([]string(nil), l.Patterns...),
		Profile:         strings.TrimSpace(l.Profile),
	}
	if l.Listen != nil {
		out.Listen = &UnitListenProbe{
			Host: strings.TrimSpace(l.Listen.Host),
			Port: l.Listen.Port,
		}
	}
	return out
}

func mergeConstraints(defaults, overrides ResourceConstraints) ResourceConstraints {
	out := defaults
	if overrides.MinDiskFreeGb != nil {
		out.MinDiskFreeGb = overrides.MinDiskFreeGb
	}
	if overrides.MinMemoryFreeMb != nil {
		out.MinMemoryFreeMb = overrides.MinMemoryFreeMb
	}
	if overrides.MaxCpuLoadPerCore != nil {
		out.MaxCpuLoadPerCore = overrides.MaxCpuLoadPerCore
	}
	if overrides.MaxDiskUsedPercent != nil {
		out.MaxDiskUsedPercent = overrides.MaxDiskUsedPercent
	}
	return out
}
