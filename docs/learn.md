# Learn with `--teach`

Fleetloom can explain the infrastructure concepts behind its own output, right when they matter. Add `--teach` and each answer ends with short notes about the signals that showed up in *that* run: load per core, swap, anti-affinity, reverse-proxy ports, and so on.

You don't need to know any of this up front. Run the command, read the note, and the number in front of you makes sense.

## Try it in 30 seconds

No servers needed. `--demo` uses the bundled sample fleet:

```bash
fleetloom status --demo --teach
```

```text
Home server and Public VPS are healthy; nextcloud is the heaviest running service (8.4% CPU); no host is under immediate pressure.
  - Home server (ok): memAvail=23841MiB diskFree=160.2GiB load1=0.90 cores=8 containers=3
  - Public VPS (ok): memAvail=6474MiB diskFree=45.0GiB load1=0.42 cores=4 containers=3
Teach:
  - [proxy-ports] Public VPS proxy/ports in use on common HTTP ports
    If a reverse proxy already owns 80/443, attach new apps to its Docker network instead of publishing those ports again on the host.
```

The `Teach:` block is the addition. Each note has three parts:

| Part | Meaning |
| --- | --- |
| `[proxy-ports]` | The concept, as a stable slug (full list [below](#concepts-and-when-they-appear)) |
| Trigger line | The exact fact in your run that caused the note |
| Explanation | A two-sentence plain-English explainer |

Notes only appear when something relevant happened, so a healthy, boring fleet produces few or none.

## Try a placement

Ask where a database should go, and tell Fleetloom it is stateful and must avoid hosts running nextcloud:

```bash
fleetloom place --demo --name db --stateful --anti-affinity nextcloud --teach
```

```text
Teach:
  - [stateful-workload] workload "db" marked stateful
    Stateful apps (databases, photo libraries) need RAM headroom and careful co-location. Prefer storage-heavy hosts and anti-affinity from other heavy services.
  - [anti-affinity] anti-affinity: nextcloud
    Anti-affinity rejects hosts already running named services so replicas or noisy neighbors do not share fate or memory pressure.
```

Or ask for more than the fleet has, and see why Fleetloom says "add a server":

```bash
fleetloom place --demo --name huge --min-ram-mb 65536 --teach
```

```text
Teach:
  - [needs-new-server] no eligible host for "huge"
    When every eligible host fails capacity or policy checks, Fleetloom sets needsNewServer. That is a sizing signal — not a failure of the scorer.
  - [memory-available] available memory 23841 MiB below required 65536 MiB
    Prefer MemAvailable over MemUsed. Much of “used” RAM is reclaimable page cache; MemAvailable is what apps can still get without heavy reclaim.
```

Changing a flag and watching which notes appear is the fastest way to learn what each concept means.

## Where it works

| Surface | How |
| --- | --- |
| CLI | `--teach` on `status`, `place`, `host`, and `advise-deploy` |
| MCP | `teach: true` on `fleet_status`, `place_service`, `advise_deploy`, and `explain_host` |
| JSON | `teachNotes[]` is added to the output when teach is on (see [below](#json-shape)) |

`--demo` is available on `status`, `place`, and `headroom`. For `host` and `advise-deploy`, point `--teach` at your real fleet.

With an AI client you can simply ask: *“Explain the fleet status, with teaching notes.”* The model passes `teach: true` and weaves the notes into its answer. The notes themselves are fixed text, not generated, so they say the same thing every time.

## Concepts and when they appear

Each concept shows at most **once per run**, however many hosts trigger it. Unreachable hosts are skipped.

| Slug | Appears when | The idea |
| --- | --- | --- |
| `load-per-core` | A host's 1- or 5-minute load per core is 0.85 or higher, or a placement is rejected for load (including projected load when `expectedCpuCores` is set) | Load average counts queued work (CPU *and* I/O wait), so divide by cores. Near 1.0 per core means the box is queueing. Demand projection adds `expectedCpuCores/cores` before reject/rank. |
| `cpu-psi` | Load and `/proc/pressure/cpu` disagree (high load with low PSI, or calm load with elevated PSI), or placement notes CPU PSI | CPU PSI is time tasks waited for CPU. High load with low PSI often means disk/NFS wait; high PSI with calm load points to short CPU bursts. |
| `memory-available` | A host has low available memory, or a placement is rejected for memory | Trust `MemAvailable`, not "used". Much of used RAM is reclaimable cache. |
| `swap-pressure` | Memory pressure (PSI) is elevated, or swap is occupied | Swap sitting full after reclaim is often harmless. Real pressure shows as low available memory or high PSI. |
| `storage-mount` | A host has a dedicated storage mount, disk use is high, a placement is rejected for disk, or a deploy targets a non-root path | When `/` fills, Docker and logs break first. Put bulk data on its own mount. |
| `headroom` | A host or deploy plan has under 512 MiB RAM or 5 GiB disk of headroom above your floors | Headroom is spare capacity above your minimums. Tiny headroom means the next big service may not fit. |
| `stateful-workload` | You mark a workload `--stateful` | Databases and photo libraries need RAM headroom and careful neighbours. |
| `anti-affinity` | A workload asks for it, or a policy or rejection involves it | Keep named services apart so they don't share fate or memory pressure. |
| `trust-boundary` | `public-apps` or `internal-only` tags are involved, or a tag policy fires | Tags encode exposure intent. Policies can keep public apps off internal-only hosts. |
| `proxy-ports` | A reverse proxy is detected, ports 80/443 are in use, or a deploy plan involves a proxy | If a proxy owns 80/443, attach new apps to its Docker network rather than publishing the ports again. |
| `drift` | Any expected service/unit is missing, unhealthy, inactive, or unexpected | `expectedServices` / `expectedUnits` are intent; containers and unitStatuses are observed. Drift is the gap. |
| `collection-degraded` | A host has warn or error collection issues | Some facts are missing. Read the hint (and run `fleetloom doctor`) before trusting placement there. |
| `needs-new-server` | Every eligible host fails capacity or policy checks | A sizing signal that the fleet is full, not a scorer failure. |

These slugs are stable and are the same ones used in the [data model](data-model.md#concept-slugs-for-teach--docs).

## JSON shape

```bash
fleetloom place --demo --name db --stateful --teach --json
```

adds a `teachNotes` array to the normal output:

```json
{
  "teachNotes": [
    {
      "topic": "stateful-workload",
      "trigger": "workload \"db\" marked stateful",
      "explanation": "Stateful apps (databases, photo libraries) need RAM headroom and careful co-location. Prefer storage-heavy hosts and anti-affinity from other heavy services."
    }
  ]
}
```

`topic` is always one of the slugs above, so scripts and clients can filter or link on it.

## What it doesn't do

- It never changes placement or scoring. With or without `--teach`, the same host wins.
- It never calls a model. Notes are fixed text chosen by rules in the Go code.
- It doesn't touch your servers. Notes are computed from data Fleetloom already collected.

## Next

- [How it works](how-it-works.md): the full tour of commands and caching
- [Data model](data-model.md): the vocabulary behind each slug
- [Inventory](inventory.md): set tags, policies and constraints, which are what many of these notes react to
