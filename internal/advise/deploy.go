package advise

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
	"github.com/Rouche01/fleetloom/internal/place"
)

// DeployOptions controls host selection for a deployment brief.
type DeployOptions struct {
	HostID    string // optional pin; when empty, placement picks the host
	Request   model.WorkloadRequest
	PlaceOpts place.Options
}

// BuildDeploymentBrief combines placement (or an explicit host), live topology,
// and optional deployProfile into a read-only deploy brief.
func BuildDeploymentBrief(servers []inventory.ResolvedServer, snap *model.FleetSnapshot, opts DeployOptions) (model.DeploymentBrief, error) {
	req := opts.Request
	if strings.TrimSpace(req.Name) == "" {
		return model.DeploymentBrief{}, fmt.Errorf("workload name is required")
	}

	byID := map[string]inventory.ResolvedServer{}
	for _, s := range servers {
		byID[s.ID] = s
	}
	factsByID := map[string]model.HostFacts{}
	if snap != nil {
		for _, h := range snap.Hosts {
			factsByID[h.ServerID] = h
		}
	}

	var (
		server    inventory.ResolvedServer
		placement *model.PlacementDecision
		ok        bool
	)

	hostID := strings.TrimSpace(opts.HostID)
	if hostID != "" {
		server, ok = findServerCI(servers, hostID)
		if !ok {
			return model.DeploymentBrief{}, fmt.Errorf("unknown host %q", hostID)
		}
	} else {
		dec := place.Score(req, servers, snap, opts.PlaceOpts)
		placement = &dec
		if strings.TrimSpace(dec.RecommendedServerID) == "" {
			checklist := []string{
				"No eligible host — review placement rejects or add capacity before drafting deploy files",
			}
			if model.IsSystemdRuntime(req) {
				checklist = []string{
					"No eligible host for this systemd workload — review anti-affinity (systemd) rejects or add capacity before writing a unit file",
				}
			}
			brief := model.DeploymentBrief{
				Workload:         req,
				PlacementSummary: dec.Summary,
				Checklist:        checklist,
			}
			if dec.NeedsNewServer {
				brief.Notes = append(brief.Notes, "Placement recommends adding a new server")
			}
			if model.IsSystemdRuntime(req) {
				brief.Notes = append(brief.Notes, "Fleetloom will not systemctl enable/start/restart over SSH")
			}
			brief.Summary = "No eligible host for deploy advice; fix placement first."
			return brief, nil
		}
		server, ok = byID[dec.RecommendedServerID]
		if !ok {
			return model.DeploymentBrief{}, fmt.Errorf("placement recommended unknown host %q", dec.RecommendedServerID)
		}
	}

	facts := factsByID[server.ID]
	if facts.ServerID == "" {
		facts = model.HostFacts{
			ServerID:  server.ID,
			Name:      server.Name,
			Tags:      server.Tags,
			Reachable: false,
		}
	}

	topology := resolveTopology(server, facts)
	headroom := HostHeadroom(facts, server.Constraints)

	if model.IsSystemdRuntime(req) {
		unit := suggestUnitName(req.Name)
		networking := networkingAdviceSystemd(server, facts, req)
		storageTarget := suggestStorageTarget(server, facts, req)
		checklist := buildSystemdChecklist(server, facts, networking, req, unit, storageTarget)
		brief := model.DeploymentBrief{
			ServerID:            server.ID,
			HostName:            server.Name,
			Workload:            req,
			RecommendedServerID: server.ID,
			Topology:            topology,
			Networking:          networking,
			StorageTarget:       storageTarget,
			SuggestedUnit:       unit,
			SuggestedExpectedUnits: []model.SuggestedExpectedUnit{
				{Unit: unit},
			},
			Headroom:  headroom,
			Checklist: checklist,
			Notes: []string{
				"Fleetloom will not systemctl enable/start/restart over SSH — apply the unit on the host yourself, then declare expectedUnits for observe/drift.",
			},
		}
		if placement != nil {
			brief.PlacementSummary = placement.Summary
		}
		brief.Summary = summarizeSystemdDeployBrief(brief)
		return brief, nil
	}

	networking := networkingAdvice(server, facts, topology, req)
	stackPath := suggestStackPath(topology, req.Name)
	storageTarget := suggestStorageTarget(server, facts, req)
	memLimit := suggestMemoryLimit(req, headroom)
	checklist := buildChecklist(server, facts, topology, networking, req, memLimit)

	brief := model.DeploymentBrief{
		ServerID:               server.ID,
		HostName:               server.Name,
		Workload:               req,
		RecommendedServerID:    server.ID,
		Topology:               topology,
		Networking:             networking,
		StackPath:              stackPath,
		StorageTarget:          storageTarget,
		SuggestedMemoryLimitMB: memLimit,
		Headroom:               headroom,
		Checklist:              checklist,
	}
	if placement != nil {
		brief.PlacementSummary = placement.Summary
	}
	brief.Summary = summarizeDeployBrief(brief)
	return brief, nil
}

func findServerCI(servers []inventory.ResolvedServer, id string) (inventory.ResolvedServer, bool) {
	needle := strings.ToLower(strings.TrimSpace(id))
	for _, s := range servers {
		if strings.ToLower(s.ID) == needle {
			return s, true
		}
	}
	return inventory.ResolvedServer{}, false
}

func resolveTopology(server inventory.ResolvedServer, facts model.HostFacts) model.ResolvedDeployTopology {
	t := model.ResolvedDeployTopology{
		StorageMount:     strings.TrimSpace(server.StorageMount),
		DockerNetworks:   append([]string(nil), facts.DockerNetworks...),
		ComposeStackDirs: append([]model.ComposeStackDir(nil), facts.ComposeStackDirs...),
		DetectedProxies:  append([]model.ProxyFacts(nil), facts.Proxies...),
	}
	if t.StorageMount == "" {
		t.StorageMount = "/"
	}

	if profile := server.DeployProfile; profile != nil {
		t.ProfileNotes = profile.Notes
		if profile.StacksDir != "" {
			t.StacksDir = profile.StacksDir
		}
		if profile.Proxy != "" {
			t.Proxy = strings.ToLower(profile.Proxy)
			t.ProxySource = "deployProfile"
		}
		if profile.ProxyNetwork != "" {
			t.ProxyNetwork = profile.ProxyNetwork
		}
		if profile.DomainSuffix != "" {
			t.DomainSuffix = profile.DomainSuffix
		}
	}

	if t.StacksDir == "" {
		t.StacksDir = inferStacksDir(facts.ComposeStackDirs)
	}

	if t.Proxy == "" {
		if p, ok := preferredProxy(facts.Proxies); ok {
			t.Proxy = p.Kind
			t.ProxySource = "detected"
			if t.ProxyNetwork == "" && len(p.Networks) > 0 {
				t.ProxyNetwork = pickProxyNetwork(p.Networks)
			}
		}
	}
	if t.ProxyNetwork == "" && t.Proxy != "" {
		for _, p := range facts.Proxies {
			if strings.EqualFold(p.Kind, t.Proxy) && len(p.Networks) > 0 {
				t.ProxyNetwork = pickProxyNetwork(p.Networks)
				break
			}
		}
	}
	return t
}

func preferredProxy(proxies []model.ProxyFacts) (model.ProxyFacts, bool) {
	priority := []string{"caddy", "traefik", "nginx-proxy-manager", "nginx", "tailscale-serve"}
	byKind := map[string]model.ProxyFacts{}
	for _, p := range proxies {
		if _, ok := byKind[p.Kind]; !ok {
			byKind[p.Kind] = p
		}
	}
	for _, kind := range priority {
		if p, ok := byKind[kind]; ok {
			return p, true
		}
	}
	return model.ProxyFacts{}, false
}

func pickProxyNetwork(nets []string) string {
	for _, n := range nets {
		l := strings.ToLower(n)
		if l == "bridge" || l == "host" || l == "none" || l == "ingress" {
			continue
		}
		return n
	}
	if len(nets) > 0 {
		return nets[0]
	}
	return ""
}

func inferStacksDir(dirs []model.ComposeStackDir) string {
	if len(dirs) == 0 {
		return ""
	}
	counts := map[string]int{}
	for _, d := range dirs {
		parent := path.Dir(strings.TrimRight(d.Path, "/"))
		if parent == "." || parent == "/" {
			parent = d.Path
		}
		counts[parent]++
	}
	best := ""
	bestN := 0
	for dir, n := range counts {
		if n > bestN || (n == bestN && dir < best) {
			best = dir
			bestN = n
		}
	}
	return best
}

func networkingAdviceSystemd(server inventory.ResolvedServer, facts model.HostFacts, req model.WorkloadRequest) model.NetworkingAdvice {
	occupied := occupiedPorts(facts)
	avoid := intersectPorts(req.RequiredPorts, occupied)
	advice := model.NetworkingAdvice{
		AvoidHostPorts: avoid,
	}
	switch {
	case len(req.RequiredPorts) > 0:
		advice.Strategy = "host_ports"
		free := differencePorts(req.RequiredPorts, occupied)
		advice.SuggestedPorts = free
		if len(avoid) > 0 {
			advice.Detail = fmt.Sprintf("Requested ports in use on host: %v — pick free ports in the unit ListenStream/ExecStart and firewall before enable", avoid)
			advice.SuggestedPorts = suggestFreePorts(occupied, nil, firstOr(req.RequiredPorts, 8080))
		} else {
			advice.Detail = fmt.Sprintf("Requested ports appear free on the host: %v — bind them from the unit (not Docker publish)", req.RequiredPorts)
		}
	default:
		advice.Strategy = "bind_free_port"
		advice.SuggestedPorts = suggestFreePorts(occupied, nil, 8080)
		advice.Detail = "No required ports declared — if the service listens, choose a free host port and document it in the unit"
	}
	if hasTag(server.Tags, "internal-only") || hasTag(req.Tags, "internal-only") {
		advice.Detail += "; host is internal-only — prefer Tailscale/private bind over public exposure"
	}
	return advice
}

func networkingAdvice(server inventory.ResolvedServer, facts model.HostFacts, topology model.ResolvedDeployTopology, req model.WorkloadRequest) model.NetworkingAdvice {
	occupied := occupiedPorts(facts)
	avoid := intersectPorts(req.RequiredPorts, occupied)
	public := hasTag(server.Tags, "public-apps") || hasTag(req.Tags, "public-apps")
	internal := hasTag(server.Tags, "internal-only") || hasTag(req.Tags, "internal-only")

	advice := model.NetworkingAdvice{
		AvoidHostPorts: avoid,
	}
	if topology.DomainSuffix != "" && req.Name != "" {
		advice.DomainHint = sanitizeDNSLabel(req.Name) + "." + strings.TrimPrefix(topology.DomainSuffix, ".")
	}

	switch {
	case topology.Proxy != "" && topology.Proxy != "tailscale-serve" && topology.ProxyNetwork != "":
		advice.Strategy = "proxy_network"
		advice.AttachNetwork = topology.ProxyNetwork
		advice.Detail = fmt.Sprintf("Attach the service to external Docker network %q and route via %s; avoid binding occupied host ports 80/443 on this host",
			topology.ProxyNetwork, topology.Proxy)
		if containsPort(occupied, 80) || containsPort(occupied, 443) {
			advice.AvoidHostPorts = uniqueInts(append(advice.AvoidHostPorts, 80, 443))
		}
	case topology.Proxy == "tailscale-serve" || (internal && facts.TailscaleServe):
		advice.Strategy = "tailscale_serve"
		advice.Detail = "Host is internal / Tailscale Serve capable — publish on a free container port and expose with Tailscale Serve instead of public 80/443"
		advice.SuggestedPorts = suggestFreePorts(occupied, req.RequiredPorts, 8080)
	case public && (containsPort(occupied, 80) || containsPort(occupied, 443)):
		advice.Strategy = "bind_free_port"
		advice.SuggestedPorts = suggestFreePorts(occupied, req.RequiredPorts, 8080)
		advice.Detail = "Ports 80/443 are occupied and no proxy network was resolved — bind a free high port and front with the existing reverse proxy manually"
		advice.AvoidHostPorts = uniqueInts(append(advice.AvoidHostPorts, 80, 443))
	case len(req.RequiredPorts) > 0:
		advice.Strategy = "host_ports"
		free := differencePorts(req.RequiredPorts, occupied)
		advice.SuggestedPorts = free
		if len(avoid) > 0 {
			advice.Detail = fmt.Sprintf("Requested ports in use on host: %v — pick free alternatives before publishing", avoid)
			advice.SuggestedPorts = suggestFreePorts(occupied, nil, firstOr(req.RequiredPorts, 8080))
		} else {
			advice.Detail = fmt.Sprintf("Requested ports appear free on the host: %v", req.RequiredPorts)
		}
	default:
		advice.Strategy = "bind_free_port"
		advice.SuggestedPorts = suggestFreePorts(occupied, nil, 8080)
		advice.Detail = "No reverse-proxy network detected — bind a free container/host port and document exposure yourself"
	}
	return advice
}

func suggestStackPath(topology model.ResolvedDeployTopology, workloadName string) string {
	name := sanitizePathSegment(workloadName)
	if name == "" {
		name = "app"
	}
	if topology.StacksDir != "" {
		return path.Join(topology.StacksDir, name)
	}
	return path.Join("/opt/stacks", name)
}

func suggestStorageTarget(server inventory.ResolvedServer, facts model.HostFacts, req model.WorkloadRequest) string {
	mount := strings.TrimSpace(server.StorageMount)
	if mount == "" {
		mount = strings.TrimSpace(facts.StorageMount)
	}
	if mount == "" || mount == "/" {
		if req.Stateful || hasTag(req.Tags, "storage-heavy") {
			return path.Join("/var/lib", sanitizePathSegment(req.Name))
		}
		return ""
	}
	return path.Join(mount, sanitizePathSegment(req.Name))
}

func suggestMemoryLimit(req model.WorkloadRequest, headroom model.HostHeadroom) int64 {
	// Leave at least the constraint floor; suggest using at most half of usable headroom.
	budget := headroom.MemoryAboveMinMB / 2
	if budget < 256 {
		if headroom.MemoryAboveMinMB > 0 {
			budget = headroom.MemoryAboveMinMB
		} else {
			budget = 0
		}
	}
	if req.MinMemoryFreeMB > 0 {
		// Workload asked for headroom roughly equal to its working set + spare;
		// suggest a limit near the requested floor when budget allows.
		want := req.MinMemoryFreeMB
		if budget <= 0 {
			return want
		}
		if want < budget {
			return want
		}
		return budget
	}
	if budget <= 0 {
		return 0
	}
	// Round down to a common Compose-friendly step.
	if budget > 512 {
		return (budget / 256) * 256
	}
	return budget
}

func suggestUnitName(workloadName string) string {
	name := strings.TrimSpace(workloadName)
	if inventory.ValidExpectedUnitName(name) {
		return name
	}
	base := sanitizePathSegment(name)
	if base == "" {
		base = "app"
	}
	// Strip a mistaken non-unit suffix before adding .service.
	for _, suf := range []string{".service", ".timer", ".socket"} {
		if strings.HasSuffix(base, suf) {
			base = strings.TrimSuffix(base, suf)
			break
		}
	}
	candidate := base + ".service"
	if inventory.ValidExpectedUnitName(candidate) {
		return candidate
	}
	return candidate
}

func buildSystemdChecklist(server inventory.ResolvedServer, facts model.HostFacts, net model.NetworkingAdvice, req model.WorkloadRequest, unit, storageTarget string) []string {
	var out []string
	if !facts.Reachable {
		out = append(out, "Host was unreachable on last poll — re-run advise-deploy after connectivity is restored")
	}
	out = append(out, fmt.Sprintf("Install the binary/config on %s (Fleetloom does not upload files over SSH)", server.Name))
	out = append(out, fmt.Sprintf("Write unit file /etc/systemd/system/%s (or a drop-in) — Fleetloom does not invent full unit contents", unit))
	if storageTarget != "" {
		out = append(out, fmt.Sprintf("Point WorkingDirectory/StateDirectory or data paths at %s if the service is stateful", storageTarget))
	}
	if len(net.AvoidHostPorts) > 0 {
		out = append(out, fmt.Sprintf("Resolve port conflicts before enable: %v", net.AvoidHostPorts))
	} else if len(net.SuggestedPorts) > 0 && len(req.RequiredPorts) == 0 {
		out = append(out, fmt.Sprintf("If the service listens, consider port %v (appears free on last poll)", net.SuggestedPorts))
	} else if len(req.RequiredPorts) > 0 {
		out = append(out, fmt.Sprintf("Confirm the unit binds required ports %v", req.RequiredPorts))
	}
	out = append(out, fmt.Sprintf("On the host (not via Fleetloom): systemctl daemon-reload && systemctl enable --now %s", unit))
	out = append(out, fmt.Sprintf("After install, merge suggestedExpectedUnits into inventory for %s so status/drift/liveness/diagnose can observe the unit", server.ID))
	out = append(out, "Optional: add liveness/diagnose blocks on the expectedUnits entry once you know journal patterns")
	out = append(out, "Keep secrets out of the unit file when possible — use EnvironmentFile= with mode 0600 or a secret store")
	if strings.TrimSpace(server.Notes) != "" {
		out = append(out, "Host note: "+strings.TrimSpace(server.Notes))
	}
	return out
}

func buildChecklist(server inventory.ResolvedServer, facts model.HostFacts, topology model.ResolvedDeployTopology, net model.NetworkingAdvice, req model.WorkloadRequest, memLimit int64) []string {
	var out []string
	if !facts.Reachable {
		out = append(out, "Host was unreachable on last poll — re-run advise-deploy after connectivity is restored")
	}
	if len(net.AvoidHostPorts) > 0 {
		out = append(out, fmt.Sprintf("Resolve port conflicts before publish: %v", net.AvoidHostPorts))
	}
	if net.AttachNetwork != "" {
		out = append(out, fmt.Sprintf("Declare external network %q in Compose and attach the app service", net.AttachNetwork))
	}
	if topology.Proxy != "" && topology.Proxy != "tailscale-serve" {
		out = append(out, fmt.Sprintf("Add reverse-proxy route for this service on %s and reload/restart the proxy if required", topology.Proxy))
	}
	if net.Strategy == "tailscale_serve" {
		out = append(out, "Configure Tailscale Serve (or Funnel) for the chosen port after the container is up")
	}
	if req.Stateful || hasTag(req.Tags, "storage-heavy") {
		out = append(out, "Stateful workload — confirm backup/restore for persistent volumes before cutover")
	}
	if memLimit > 0 {
		out = append(out, fmt.Sprintf("Set mem_limit / deploy.resources.limits.memory to about %d MiB so neighbors keep their constraint floors", memLimit))
	}
	out = append(out, "Keep secrets in env files or a secret store — do not commit credentials into the stack directory")
	if topology.ProfileNotes != "" {
		out = append(out, "Operator note: "+topology.ProfileNotes)
	} else if strings.TrimSpace(server.Notes) != "" {
		out = append(out, "Host note: "+strings.TrimSpace(server.Notes))
	}
	return out
}

func summarizeDeployBrief(b model.DeploymentBrief) string {
	if b.ServerID == "" {
		return b.Summary
	}
	parts := []string{fmt.Sprintf("Deploy %s on %s", b.Workload.Name, b.HostName)}
	if b.Networking.Strategy != "" {
		parts = append(parts, "networking="+b.Networking.Strategy)
	}
	if b.StackPath != "" {
		parts = append(parts, "stack="+b.StackPath)
	}
	if b.SuggestedMemoryLimitMB > 0 {
		parts = append(parts, fmt.Sprintf("mem_limit≈%dMiB", b.SuggestedMemoryLimitMB))
	}
	return strings.Join(parts, "; ") + "."
}

func summarizeSystemdDeployBrief(b model.DeploymentBrief) string {
	if b.ServerID == "" {
		return b.Summary
	}
	unit := b.SuggestedUnit
	if unit == "" {
		unit = b.Workload.Name
	}
	parts := []string{fmt.Sprintf("Place systemd unit %s on %s (advisory only)", unit, b.HostName)}
	if b.Networking.Strategy != "" {
		parts = append(parts, "networking="+b.Networking.Strategy)
	}
	parts = append(parts, "no remote systemctl")
	return strings.Join(parts, "; ") + "."
}

func occupiedPorts(facts model.HostFacts) []int {
	seen := map[int]struct{}{}
	var out []int
	add := func(p int) {
		if p <= 0 {
			return
		}
		if _, ok := seen[p]; ok {
			return
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	for _, p := range facts.ListeningPorts {
		add(p)
	}
	for _, c := range facts.Containers {
		for _, p := range parsePublishedPorts(c.Ports) {
			add(p)
		}
	}
	sort.Ints(out)
	return out
}

func parsePublishedPorts(ports string) []int {
	// docker ps Ports examples: 0.0.0.0:8080->80/tcp, :::443->443/tcp
	var out []int
	for _, chunk := range strings.Split(ports, ",") {
		chunk = strings.TrimSpace(chunk)
		if chunk == "" || !strings.Contains(chunk, "->") {
			continue
		}
		left := strings.SplitN(chunk, "->", 2)[0]
		if i := strings.LastIndex(left, ":"); i >= 0 && i+1 < len(left) {
			var p int
			if _, err := fmt.Sscanf(left[i+1:], "%d", &p); err == nil {
				out = append(out, p)
			}
		}
	}
	return out
}

func intersectPorts(want, occupied []int) []int {
	if len(want) == 0 {
		return nil
	}
	set := map[int]struct{}{}
	for _, p := range occupied {
		set[p] = struct{}{}
	}
	var out []int
	for _, p := range want {
		if _, ok := set[p]; ok {
			out = append(out, p)
		}
	}
	return out
}

func differencePorts(want, occupied []int) []int {
	set := map[int]struct{}{}
	for _, p := range occupied {
		set[p] = struct{}{}
	}
	var out []int
	for _, p := range want {
		if _, ok := set[p]; !ok {
			out = append(out, p)
		}
	}
	return out
}

func containsPort(ports []int, want int) bool {
	for _, p := range ports {
		if p == want {
			return true
		}
	}
	return false
}

func suggestFreePorts(occupied, preferred []int, fallback int) []int {
	for _, p := range preferred {
		if p > 0 && !containsPort(occupied, p) {
			return []int{p}
		}
	}
	start := fallback
	if start <= 0 {
		start = 8080
	}
	for p := start; p < start+50; p++ {
		if !containsPort(occupied, p) {
			return []int{p}
		}
	}
	return []int{start}
}

func uniqueInts(in []int) []int {
	seen := map[int]struct{}{}
	var out []int
	for _, p := range in {
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	sort.Ints(out)
	return out
}

func firstOr(ports []int, fallback int) int {
	if len(ports) > 0 && ports[0] > 0 {
		return ports[0]
	}
	return fallback
}

func sanitizePathSegment(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-' || r == '_' || r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-.")
	if out == "" {
		return "app"
	}
	return out
}

func sanitizeDNSLabel(s string) string {
	s = sanitizePathSegment(s)
	s = strings.ReplaceAll(s, "_", "-")
	return strings.Trim(s, "-")
}
