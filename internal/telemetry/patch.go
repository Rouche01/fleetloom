package telemetry

// Patch is a provider-neutral set of host metric overrides.
// Nil pointer fields mean "not provided by this sample window".
// Enrichment applies present fields onto HostFacts and records provenance separately.
type Patch struct {
	Load1  *float64
	Load5  *float64
	Load15 *float64

	MemoryTotalMB *int64
	MemoryUsedMB  *int64
	MemoryAvailMB *int64

	DiskFreeGB      *float64
	DiskUsedPercent *float64

	// Samples is how many raw points contributed to averages (provenance).
	Samples int
	// Window is a human-readable window label (e.g. "15m").
	Window string
	// SystemID is the provider-native system identifier used for the fetch.
	SystemID string
}
