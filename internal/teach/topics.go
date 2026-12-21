package teach

// Ontology concept slugs — must stay aligned with docs/data-model.md.
const (
	TopicLoadPerCore        = "load-per-core"
	TopicCPUPSI             = "cpu-psi"
	TopicMemoryAvailable    = "memory-available"
	TopicSwapPressure       = "swap-pressure"
	TopicStorageMount       = "storage-mount"
	TopicHeadroom           = "headroom"
	TopicStatefulWorkload   = "stateful-workload"
	TopicAntiAffinity       = "anti-affinity"
	TopicTrustBoundary      = "trust-boundary"
	TopicProxyPorts         = "proxy-ports"
	TopicDrift              = "drift"
	TopicCollectionDegraded = "collection-degraded"
	TopicNeedsNewServer     = "needs-new-server"
)

// AllTopics is the stable slug set for contract tests and docs.
func AllTopics() []string {
	return []string{
		TopicLoadPerCore,
		TopicCPUPSI,
		TopicMemoryAvailable,
		TopicSwapPressure,
		TopicStorageMount,
		TopicHeadroom,
		TopicStatefulWorkload,
		TopicAntiAffinity,
		TopicTrustBoundary,
		TopicProxyPorts,
		TopicDrift,
		TopicCollectionDegraded,
		TopicNeedsNewServer,
	}
}

var explanations = map[string]string{
	TopicLoadPerCore: "Linux load average counts runnable + uninterruptible tasks, not bare CPU %. " +
		"Divide by core count: sustained load/core near or above 1.0 means the box is queueing work.",
	TopicCPUPSI: "CPU PSI is the share of time tasks waited for CPU; Linux load average also counts I/O waits. " +
		"High load with low PSI points to I/O wait, while high PSI with calm load points to short CPU bursts.",
	TopicMemoryAvailable: "Prefer MemAvailable over MemUsed. Much of “used” RAM is reclaimable page cache; " +
		"MemAvailable is what apps can still get without heavy reclaim.",
	TopicSwapPressure: "Swap pages sitting after reclaim are common and often harmless. " +
		"Treat active pressure via low MemAvailable and/or elevated memory PSI (some/full avg10), not swap occupancy alone.",
	TopicStorageMount: "When `/` fills, Docker and logs break first. Put bulky data on a dedicated mount " +
		"and set storageMount so placement scores that filesystem.",
	TopicHeadroom: "Headroom is free capacity above your inventory floors (min RAM/disk and load ceilings). " +
		"Negative or tiny headroom means the next stateful service may not fit.",
	TopicStatefulWorkload: "Stateful apps (databases, photo libraries) need RAM headroom and careful co-location. " +
		"Prefer storage-heavy hosts and anti-affinity from other heavy services.",
	TopicAntiAffinity: "Anti-affinity rejects hosts already running named services so replicas or noisy neighbors " +
		"do not share fate or memory pressure.",
	TopicTrustBoundary: "`public-apps` vs `internal-only` encode exposure intent. " +
		"Policies can forbid public workloads on internal-only hosts — keep trust boundaries explicit in tags.",
	TopicProxyPorts: "If a reverse proxy already owns 80/443, attach new apps to its Docker network " +
		"instead of publishing those ports again on the host.",
	TopicDrift: "expectedServices (Docker) and expectedUnits (systemd) are declared intent; " +
		"live containers and unitStatuses are observed. Drift means they disagree — " +
		"missing, unhealthy, inactive, or unexpected workloads.",
	TopicCollectionDegraded: "Warn/error collectionIssues mean some facts are missing or partial. " +
		"Read impact + hint (and fleetloom doctor) before trusting placement on that host.",
	TopicNeedsNewServer: "When every eligible host fails capacity or policy checks, Fleetloom sets needsNewServer. " +
		"That is a sizing signal — not a failure of the scorer.",
}
