# Data model

Shared meaning for the CLI, MCP tools, JSON payloads, and humans. You may also see this called Fleetloom's *ontology*: the named concepts, slugs, and relations below. For a shorter tour first, see [how it works](how-it-works.md).

The canonical runtime definition lives in Go (`internal/model`, `internal/inventory`). This document names those concepts so contributors and agents use one vocabulary. It is **not** an OWL/RDF runtime and does not change placement math.

## Purpose

- Answer “what is a Host vs a Workload vs Drift?” without reading the whole codebase.
- Give stable **concept slugs** for `--teach` notes (`internal/teach`) and docs cross-links.
- Keep natural language at the edge: agents fill structured fields; Fleetloom decides hosts.

## Declared vs observed

| Layer | What it is | Where |
| --- | --- | --- |
| **Declared** | Operator intent you write ahead of time | Inventory `servers.json` (`ServerConfig`, policies, constraints, tags, `expectedServices`, `expectedUnits` + optional liveness/diagnose, `deployProfile`, optional `telemetry`) |
| **Observed** | Facts from one live SSH poll (optionally enriched) | `HostFacts` inside a `FleetSnapshot` |
| **Derived** | Deterministic analysis over declared + observed | Drift, policy findings, placement scores, headroom, maintenance, deploy briefs |

Declared data does not replace live Docker/CPU/RAM/disk. Observed data does not invent tags or expected services. Placement and advice always combine both.

```diagram
Inventory (declared) ──► collect (SSH)
            │
            ▼
FleetSnapshot (observed) ◄── WorkloadRequest
            │
            ▼
place / analyze / advise ──► summaries + JSON
```

## Entity catalog

| Concept | Slug | Go type | Meaning |
| --- | --- | --- | --- |
| Inventory | `inventory` | `inventory.Inventory` | Versioned fleet declaration: defaults, policies, servers. |
| Host (declared) | `host-config` | `inventory.ServerConfig` / `ResolvedServer` | One SSH-reachable machine: id, ssh target, tags, expected services, constraints, optional deploy profile / telemetry mapping. |
| Host (observed) | `host` | `model.HostFacts` | Normalized capacity and service state for one server after a poll (reachable, CPU/RAM/disk, optional `memoryPsi` / `cpuPsi`, containers, issues; optional `telemetry` provenance). |
| Telemetry mapping | `telemetry-config` | `inventory.TelemetryConfig` | Declared Hub provider + system id (no secrets). See [telemetry](telemetry.md). |
| Telemetry provenance | `telemetry` | `model.TelemetryProvenance` | Non-secret enrichment metadata on observed facts (`provider`, `systemId`, window, samples). |
| Fleet snapshot | `fleet-snapshot` | `model.FleetSnapshot` | Parallel poll across inventory at one `collectedAt`, plus optional drift findings. |
| Container | `container` | `model.ContainerFacts` | One Docker container: name/image/state, CPU/memory stats, optional Compose project. |
| Mount | `mount` | `model.MountFacts` | One real filesystem from `df` (size, free, used %). |
| GPU | `gpu` | `model.GPUFacts` | Optional NVIDIA GPU capacity (`nvidia-smi`, fail-soft). |
| Proxy | `proxy` | `model.ProxyFacts` | Detected reverse-proxy endpoint (Caddy, Traefik, nginx, Tailscale Serve, …). |
| Compose stack dir | `compose-stack` | `model.ComposeStackDir` | Compose project working directory inferred from container labels. |
| Workload | `workload` | `model.WorkloadRequest` | **Only** input the placement scorer accepts. NL must reduce to these fields first (including optional `expectedCpuCores` for demand projection and optional `runtime`: omit/`docker` default, or `systemd` opt-in). Docker preferred; systemd place is advisory → install yourself → declare `expectedUnits` to observe. |
| Placement decision | `placement` | `model.PlacementDecision` | Ranked hosts, eligibility, score breakdown, optional `needsNewServer`. |
| Drift finding | `drift` | `model.DriftFinding` | Expected-services / expected-units mismatch vs live containers or unitStatuses on a host. |
| Policy finding | `policy-finding` | `model.PolicyFinding` | Deterministic fleet policy audit issue (tag conflict, anti-affinity). |
| Collection issue | `collection-issue` | `model.CollectionIssue` | Structured poll/parse gap (`code`, severity, impact, hint). |
| Headroom | `headroom` | `model.HostHeadroom` / `HeadroomReport` | Usable capacity above configured constraints; may include next-server advice. |
| Maintenance | `maintenance` | `model.MaintenanceReport` | Read-only reboot/kernel/failed-unit / restart suggestions. |
| Diagnose | `diagnose` | `model.DiagnoseReport` | On-demand redacted log findings for one host (signatures + context). |
| Deployment brief | `deployment-brief` | `model.DeploymentBrief` | Host-grounded deploy advice (topology, networking, checklist) after placement. For `runtime=systemd`: `suggestedUnit`, `suggestedExpectedUnits`, advisory checklist (no remote systemctl). |
| Doctor check | `doctor-check` | `model.DoctorCheck` | Structured diagnostic with remediation hint (inventory/SSH/tools/Docker). |

Field-level inventory reference: [inventory](inventory.md). MCP tool mapping: [MCP](mcp.md).

## Relations (concept map)

| Subject | Relation | Object | Notes |
| --- | --- | --- | --- |
| Inventory | `includes` | Host (declared) | `servers[]` |
| Host (declared) | `has-tag` | Tag | Controlled vocabulary (+ optional `customTags`) |
| Host (declared) | `expects` | Expected service | Name string; not a live container |
| Host (declared) | `constrains` | Resource thresholds | Merged defaults + per-host |
| Host (declared) | `profiles` | Deploy profile | Optional pin for stacks/proxy/domain |
| Host (declared) | `maps-telemetry` | Telemetry mapping | Optional Hub provider + system id |
| Host (observed) | `enriched-by` | Telemetry provenance | Optional after Hub enrich; SSH remains primary |
| Host (observed) | `runs` | Container | From Docker poll |
| Host (observed) | `has-mount` | Mount | From `df` |
| Host (observed) | `has-gpu` | GPU | Optional |
| Host (observed) | `exposes-proxy` | Proxy | Fail-soft detection |
| Host (observed) | `reports` | Collection issue | Degrades host when severity is warn/error |
| Fleet snapshot | `aggregates` | Host (observed) | One poll |
| Expected service | `drifts-from` | Container state | Yields `drift` kinds |
| Workload | `requires-tag` / `forbids-tag` | Tag | Hard filters via required/forbidden |
| Workload | `prefers-tag` | Tag | Soft affinity (`tags` on the request) |
| Workload | `anti-affines` | Service name | Avoid hosts already running those services |
| Workload | `scored-on` | Host (observed + declared) | Deterministic place engine |
| Policy rule | `audits` | Host / workload pair | `forbid_host_tags`, `anti_affinity` |
| Placement | `recommends` | Host | Never invented by an LLM as authority |

## Workload CPU: floor vs demand

Two different request fields; do not mix them up.

| Field | Meaning | Effect when set |
| --- | --- | --- |
| `minCpuCores` | Host **size floor** | Reject hosts with fewer cores than this integer |
| `expectedCpuCores` | Steady-state **demand** (cores kept busy, e.g. `0.5`, `2`) | Project post-placement load; omit or `0` → no projection (legacy behavior) |

**Projection** (with host cores known and demand `d > 0`):

- `projectedSustained = sustainedLoadPerCore + d/cores` (sustained prefers load5)
- `projectedPlacement = placementLoadPerCore + d/cores` (placement ranks on the higher of load1/load5 per core)
- Hard reject when `projectedSustained >= maxCpuLoadPerCore` (inventory or request)
- Soft CPU score / `cpu-heavy` bonuses use `projectedPlacement`
- `d > cores` → reject (`expected N cores exceeds host's M cores`)

Assumption: one busy thread adds roughly `1.0` to load average, so cores and load/core share a unit.

**Where demand comes from** (later sources win overlays; explicit request/CLI wins over compose/preset):

1. CLI `--expected-cpu-cores` / MCP `expectedCpuCores` / request JSON
2. Compose: sum `deploy.resources.reservations.cpus`, else limits, else top-level `cpus` across services
3. Presets: `postgres`/`nextcloud` `1`, `redis` `0.25`, `jellyfin` `2`, `web-api` `0.5`

Batch placement (`place --plan` / `place_workloads`) adds `expectedCpuCores` to the virtual host’s `Load1`/`Load5` after each step so later workloads cannot unrealistically stack CPU-heavy asks on one machine.

Observed `cpuPsi` (Phase 1) remains advisory soft signal only; `maxCpuLoadPerCore` stays the sole hard CPU gate. See [inventory](inventory.md).

## Controlled terms

### Host tags (`KnownServerTags`)

| Tag | Meaning |
| --- | --- |
| `public-apps` | Internet-facing / public personal services. |
| `internal-only` | Private / LAN-or-Tailscale-only workloads. |
| `storage-heavy` | Disk headroom or bulky data role. |
| `memory-heavy` | RAM headroom or RAM-sensitive role. |
| `cpu-heavy` | Strong CPU / batch compute. |
| `gpu` | GPU-capable host. |

Inventory may allow extra tags via `defaults.customTags`. Unknown tags are rejected at load time.

### Drift kinds

| Kind | Meaning |
| --- | --- |
| `missing_expected` | Declared expected service not found among running containers. |
| `unhealthy_container` | Container present but not healthy/running as expected. |
| `unexpected_running` | Running container outside expected set (when that check applies). |
| `missing_expected_unit` | Declared expected systemd unit missing or `LoadState=not-found`. |
| `unit_not_active` | Declared unit present but `ActiveState` is not `active`/`activating`. |
| `unit_liveness_stale` | Unit is active but journal lacks declared prefixes/patterns within `mustMatchWithin`. |
| `unit_liveness_listen` | Declared listen port is not present in `ss` listening ports. |

### Policy rule types / finding kinds

| Type / kind | Meaning |
| --- | --- |
| `forbid_host_tags` / `host_tag_conflict` | Workload context forbids hosts that carry certain tags. |
| `anti_affinity` / `anti_affinity_violation` | Workload must not co-locate with named services already on the host. |

### Collection issue codes

Pattern: `component.topic` (e.g. `docker.ps.format`, `ssh.unreachable`, `disk.df.missing`).

| Severity | Effect |
| --- | --- |
| `info` | Recorded; does **not** mark the host degraded. |
| `warn` / `error` | Host treated as degraded in status summaries. |

Presentation layers iterate `collectionIssues` generically; new failures need a new code + copy, not new UI plumbing. Compatibility: `collectionErrors` is derived from issues.

### Concept slugs for teach / docs

Stable IDs used by `fleetloom … --teach` and MCP `teach: true`. `TeachNote.topic` is always one of these slugs (`internal/teach`); notes emit only when a matching signal appears in that run.

| Slug | Trigger / topic |
| --- | --- |
| `load-per-core` | `load1` and `load5` relative to CPU cores (place rejects on sustained load5, ranks on the higher of the two) |
| `cpu-psi` | `/proc/pressure/cpu` vs load average: high load with low PSI often means I/O wait; high PSI with calm load means short CPU bursts |
| `memory-available` | MemAvailable vs “used” (page cache vs truly free) |
| `swap-pressure` | When swap occupancy is informational vs real pressure (PSI) |
| `storage-mount` | Why bulk data belongs on a dedicated mount vs `/` |
| `headroom` | Capacity above min RAM/disk and load ceilings |
| `stateful-workload` | Stateful placement and co-location caution |
| `anti-affinity` | Keep named services apart |
| `trust-boundary` | `public-apps` vs `internal-only` |
| `proxy-ports` | Reverse-proxy networks vs binding 80/443 on the host |
| `drift` | Expected services/units vs live containers and unitStatuses |
| `collection-degraded` | Partial poll facts; trust impact + hints |
| `needs-new-server` | Fleet too tight for the request |

```bash
fleetloom status --teach
fleetloom place --name db --stateful --teach --json
# teachNotes[] included in JSON
```

## Inference boundary (non-goals)

| Layer | Owner |
| --- | --- |
| Optional NL → `WorkloadRequest` | Agent / future infer step |
| Eligibility, scoring, drift, policies, headroom, deploy brief | Go (`internal/place`, `internal/analyze`, `internal/advise`, …) |
| Chosen `recommendedServerId` | **Only** Fleetloom scorer output |

This document does **not** introduce:

- An OWL/RDF reasoner or triple store
- SPARQL as a query API
- LLM authority over host choice or invented topology

## Machine contracts (JSON Schema)

Versioned schemas export this vocabulary for editors and agents. Go validation remains authoritative.

| Document | Schema |
| --- | --- |
| Inventory (`servers.json`) | [`schemas/inventory-v1.json`](../schemas/inventory-v1.json) |
| `WorkloadRequest` | [`schemas/workload-request-v1.json`](../schemas/workload-request-v1.json) |

## JSON-LD context (optional interop)

[`schemas/fleetloom-context.jsonld`](../schemas/fleetloom-context.jsonld) maps the **same camelCase JSON keys** Go already emits to stable IRIs under `https://fleetloom.theemate.com/ns/v1#`. Default `--json` is unchanged.

```bash
fleetloom status --json --jsonld
# same fields, plus @context → /schemas/fleetloom-context.jsonld
```

Clients can also wrap any existing Fleetloom JSON object themselves:

```json
{
  "@context": "https://fleetloom.theemate.com/schemas/fleetloom-context.jsonld",
  "summary": "…",
  "snapshot": { }
}
```

Go types remain the write path; JSON-LD is a view/export, not storage or a reasoner.
