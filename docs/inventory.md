# Fleetloom inventory guide

You declare the hosts Fleetloom may poll in a JSON inventory file. For how inventory relates to live facts, workloads, drift, and tags as a shared vocabulary, see the [data model](data-model.md). Machine-readable shape: [`schemas/inventory-v1.json`](../schemas/inventory-v1.json) (Go `internal/inventory` validation remains authoritative).

## Quick start

```bash
fleetloom init
# writes ~/.config/fleetloom/servers.json

# optional Tailscale draft, then merge:
fleetloom discover --write discovered.servers.json

fleetloom doctor    # verify SSH + tools
fleetloom status
```

If `~/.config/fleetloom/servers.json` exists, commands default to it; otherwise they use `./servers.json`. Use `-i path/to/servers.json` to point at another file.

### Smallest useful inventory

One host is enough to start:

```json
{
  "version": 1,
  "servers": [
    { "id": "my-server", "ssh": { "host": "my-server" } }
  ]
}
```

Add `tags`, `expectedServices`, and `constraints` as you go; everything below is optional detail.

## What counts as a Fleetloom host?

A useful host is one that is:

1. **SSH-reachable** from the machine running Fleetloom — `ssh <host>` works (alias, MagicDNS name, VPN hostname, or IP via `~/.ssh/config`)
2. Preferably a **Docker host** — Fleetloom collects `docker ps` / `docker stats` for service-level advice (with a format fallback ladder for older CLIs). Hosts without Docker still get CPU/RAM/disk facts; container details will be missing/degraded

Tailscale is **not required**. WireGuard, LAN SSH, jump hosts, and public VPS SSH all work if `ssh` can reach them. Tailscale is only special for the optional `discover` command.

### `fleetloom discover` (Tailscale-only helper)

Reads `tailscale status --json`, keeps likely workload hosts (online Linux peers by default), and emits a **reviewable draft**. It never silently overwrites `servers.json` (that path requires `--force`).

```bash
fleetloom discover
fleetloom discover --probe-ssh
fleetloom discover --write discovered.servers.json
fleetloom discover --json
```

You still add tags, `expectedServices`, and constraints before trusting the draft for placement. Without Tailscale, skip `discover` and edit inventory by hand (or start from `fleetloom init`).

## How Fleetloom reaches a host

1. Read `servers[].ssh` (+ `defaults`)
2. Run the system `ssh` binary (so your `~/.ssh/config`, VPN, and Tailscale setup apply)
3. Collect `uptime` / `free` / `df` / Docker facts
4. Score hosts for `place` using those live facts + your tags/constraints

Prefer **SSH Host aliases** (or stable VPN/MagicDNS names) over raw IPs.

Example `~/.ssh/config` entry:

```sshconfig
Host my-vps
  HostName vps.example.com
  User root
  IdentityFile ~/.ssh/id_ed25519
```

Then inventory only needs `"ssh": { "host": "my-vps" }`.

For hosts without an SSH config entry, a MagicDNS name plus default user also works, e.g. `root@my-homeserver`.

Before adding a host to inventory, verify:

```bash
ssh -o BatchMode=yes <alias-or-name> 'hostname && uptime'
```

## Top-level shape

```json
{
  "version": 1,
  "defaults": { ... },
  "servers": [ ... ]
}
```

| Field | Required | What it does |
| --- | --- | --- |
| `version` | yes | Inventory schema version. Must be `1`. |
| `defaults` | no | Shared SSH user/port and capacity thresholds applied to every server unless overridden. |
| `servers` | yes | One or more host entries. At least one is required. |

## `defaults`

```json
"defaults": {
  "sshUser": "root",
  "sshPort": 22,
  "constraints": {
    "minDiskFreeGb": 15,
    "minMemoryFreeMb": 1024,
    "maxCpuLoadPerCore": 0.85,
    "maxDiskUsedPercent": 85
  }
}
```

| Field | What it does |
| --- | --- |
| `sshUser` | Default SSH username when a server omits `ssh.user`. |
| `sshPort` | Default SSH port when a server omits `ssh.port`. |
| `constraints` | Fleet-wide placement headroom rules. Merged with per-server `constraints` (server wins on conflicting keys). |
| `customTags` | Extra tag names you may use on servers, beyond the built-in list (see [Tags](#tags)). |
| `memoryHeavyServices` | Service names to treat as memory-sensitive when scoring and suggesting moves. Replaces the built-in list when set. |

### Constraint fields

These are used by the placement engine as **hard rejects** when live facts miss the bar:

| Field | Meaning |
| --- | --- |
| `minDiskFreeGb` | Reject if free disk on `/` is below this many GiB. |
| `minMemoryFreeMb` | Reject if available memory is below this many MiB. |
| `maxCpuLoadPerCore` | Reject if sustained load per core (`load5 / cpuCores`, falling back to `load1` when load5 is missing) is at or above this ratio. Same threshold `headroom` and `rebalance` use for CPU pressure. **This is the only hard CPU gate.** Optional `/proc/pressure/cpu` (`cpuPsi`) is advisory: it soft-penalizes placement and can flag pressure when sustained, but never hard-rejects by itself. |
| `maxDiskUsedPercent` | Reject if disk used percent is above this. |

Workload `place` flags (for example `--min-ram-mb`) are combined with these: the **stricter** of request vs host constraints wins.

## `servers[]` entries

```json
{
  "id": "vps-1",
  "name": "Public VPS",
  "ssh": {
    "host": "vps-1",
    "user": "root",
    "port": 22,
    "identityFile": "~/.ssh/id_ed25519"
  },
  "tags": ["public-apps", "storage-heavy"],
  "expectedServices": ["vaultwarden", "nextcloud"],
  "constraints": { "minMemoryFreeMb": 2048 },
  "notes": "Optional human note",
  "enabled": true
}
```

| Field | Required | What it does |
| --- | --- | --- |
| `id` | yes | Stable id in CLI/MCP output. Letters, numbers, `.`, `_`, `-`. Often matches the SSH alias. |
| `name` | no | Display name in summaries. Defaults to `id`. |
| `ssh.host` | yes | SSH destination: config `Host` alias or Tailscale MagicDNS name. |
| `ssh.user` | no | Overrides `defaults.sshUser`. |
| `ssh.port` | no | Overrides `defaults.sshPort`. |
| `ssh.identityFile` | no | Optional key path. Prefer putting this in `~/.ssh/config` instead. |
| `tags` | no | Role hints for placement scoring. See tag list below. |
| `expectedServices` | no | Docker apps you expect on the host. Used for placement penalties/explanations (not a substitute for live `docker ps`). |
| `expectedUnits` | no | Systemd units (`.service` / `.timer` / `.socket`) for drift, optional liveness, and diagnose. Separate from Docker `expectedServices`. |
| `storageMount` | no | Absolute path of the filesystem used for storage-heavy scoring (e.g. `/mnt/data`). Defaults to `/`. |
| `deployProfile` | no | Optional pinned deploy conventions when auto-detect is ambiguous (`stacksDir`, `proxy`, `proxyNetwork`, `domainSuffix`, `notes`). |
| `telemetry` | no | Optional mapping to an external metrics Hub (`provider` + optional `system`). Secrets stay in env. See [telemetry](telemetry.md). |
| `constraints` | no | Per-host overrides of `defaults.constraints`. |
| `notes` | no | Free-form operator notes. Shown in list/detail style output. |
| `enabled` | no | Default `true`. Set `false` to skip polling and placement for this host. |

### `telemetry`

Optional provider-tagged block for historical metric enrichment after SSH collect. v1 provider: `beszel`.

```json
"telemetry": { "provider": "beszel", "system": "home" }
```

| Field | Required | What it does |
| --- | --- | --- |
| `provider` | yes (when `telemetry` is set) | Metrics provider id (`beszel` in v1). |
| `system` | no | Provider-native system id/name. When omitted, a configured Hub may auto-match (exact then case-insensitive name, then unique SSH/host rules). Prefer an explicit value when Hub and inventory names differ. |

Hub URL/credentials are **not** inventory fields — use `fleetloom telemetry login` (or env overrides). Inspect links with `fleetloom telemetry map` / MCP `telemetry_map`. Details: [telemetry](telemetry.md).

### `deployProfile`

Used by `fleetloom advise-deploy` / MCP `advise_deploy` to ground Compose/proxy advice:

```json
"deployProfile": {
  "stacksDir": "/opt/stacks",
  "proxy": "caddy",
  "proxyNetwork": "proxy",
  "domainSuffix": "example.com",
  "notes": "Caddyfile lives in /opt/stacks/caddy"
}
```

When omitted, Fleetloom infers proxy kind/networks and Compose working directories from the live SSH poll.

## Policies

Optional fleet-wide rules, applied when placing and audited in `fleetloom status`:

```json
"policies": [
  {
    "id": "no-public-on-internal",
    "type": "forbid_host_tags",
    "whenWorkloadTags": ["public-apps"],
    "forbidHostTags": ["internal-only"]
  },
  {
    "id": "keep-databases-apart",
    "type": "anti_affinity",
    "whenWorkloadTags": ["memory-heavy"],
    "antiAffinityServices": ["postgres"]
  }
]
```

| Type | What it does |
| --- | --- |
| `forbid_host_tags` | When the workload has any of `whenWorkloadTags` (or always, if omitted), reject hosts carrying any of `forbidHostTags`. |
| `anti_affinity` | When the workload has any of `whenWorkloadTags` (or always, if omitted), reject hosts already running any of `antiAffinityServices`. |

`forbid_host_tags` needs `forbidHostTags`; `anti_affinity` needs `antiAffinityServices`. `id` is optional but makes findings easier to read.

## Tags

Allowed values:

| Tag | Intended meaning |
| --- | --- |
| `public-apps` | Hosts internet-facing / personal public services. |
| `internal-only` | Prefer for private / LAN-or-Tailscale-only workloads. |
| `storage-heavy` | Good disk headroom or intended for bulky data. |
| `memory-heavy` | Good RAM headroom or intended for RAM-sensitive apps. |
| `cpu-heavy` | Strong CPU / good for batch compute. |
| `gpu` | GPU-capable host. |

`place --tag ...` uses these for soft affinity (bonus/penalty), not as a hard filter unless capacity rules reject the host. Use `--required-tag` / `--forbidden-tag` when a tag must be a hard rule.

Need a tag that isn't listed (for example `arm64`)? Add it under `defaults.customTags`; unknown tags are otherwise rejected at load time.

## `expectedServices` vs live Docker

- **`expectedServices`**: your declared Docker intent (“this box runs Nextcloud”). Helps scoring even if naming differs slightly.
- **Live Docker facts**: collected each poll (`docker ps` / `docker stats`). Drive status summaries and current CPU/mem pressure.

## `expectedUnits` (systemd)

Declare units you care about for **drift**, **liveness**, and **diagnose** — never invents drift for undeclared units. Discover candidates with `fleetloom discover units` (default `--scope operator`: prefer `/etc` or `/opt`, not distro `/usr/lib`). Narrow with repeatable/comma `--pattern` (OR match, e.g. `--pattern relay-os --pattern directus`). Use `--scope system` to **observe** distro units (Description facts; never `--apply`). MCP `list_host_units` is the same listing, read-only. Review the draft, then CLI `--apply` into inventory.

**Placement bridge:** `fleetloom place --runtime systemd` / MCP `place_service` with `runtime: "systemd"` recommends a host and (via `advise-deploy`) a suggested unit + `expectedUnits` snippet. That does **not** mutate inventory or the host. After you install the unit yourself, merge the snippet (or discover → `--apply`) so observe/drift/liveness work. Docker placement stays the default.

```json
"expectedUnits": [{
  "unit": "relay-os-scheduler.service",
  "liveness": {
    "mustMatchWithin": "15m",
    "prefixes": ["[ops]", "[telegram-adapter]"],
    "listen": { "host": "127.0.0.1", "port": 8787 }
  },
  "diagnose": {
    "prefixes": ["[telegram-adapter]"],
    "errorHints": ["ECONNRESET", "poll error"]
  }
}]
```

| Field | What it does |
| --- | --- |
| `unit` | Required. Validated `*.service` / `*.timer` / `*.socket` name. |
| `liveness` | Optional. Journal freshness (`prefixes` / `patterns` / `profile` + `mustMatchWithin`) and/or listen probe. Stale-active → `unit_liveness_stale`; missing port → `unit_liveness_listen`. |
| `diagnose` | Optional. Log `prefixes` / `errorHints` for generic `inventory-log-match` findings (no app-named catalog IDs). |

Status polls only probe inventory-declared units (capped). Diagnose pulls unit-scoped journals for the same set. Maintenance/diagnose may emit advisory `restart-unit` actions with `systemctl restart …` — Fleetloom never runs them over SSH.

### ThinkPad dogfood checklist

After shipping expected-units support on a real host (e.g. `home-thinkpad`):

1. Discover or hand-declare `relay-os-scheduler.service` (+ admin if needed) with liveness/diagnose prefixes.
2. `fleetloom status` / `find_service relay-os` show the unit without ad hoc SSH.
3. With a wedged/silent process: status flags `unit_liveness_stale` (or listen miss); `diagnose` returns generic/`inventory-log-match` / `unit-active-silent` plus a copy-pasteable restart action.
4. Confirm no remote `systemctl restart` was performed by Fleetloom.
- **Memory pressure vs swap**: “under pressure” uses MemAvailable floors and recent `/proc/pressure/memory` PSI (`some`/`full` **avg10** with floors). Swap occupancy alone (cold pages left after reclaim) is informational only.
- **Disk / load hardening**: high disk used% only counts with scarce free GiB; CPU pressure prefers sustained **load5**/core so brief load1 spikes do not flag the host. Placement rejects on the same sustained value, but ranks on the higher of load1 and load5 per core, so a quiet minute on a busy host or a short spike both lower its score without flipping eligibility. When present, `cpuPsi` (from `/proc/pressure/cpu`) soft-scores true CPU wait and can mark under pressure when sustained; it does not replace `maxCpuLoadPerCore`.
- **Maintenance vs capacity**: use `fleetloom maintenance` / `fleet_maintenance` for reboot packages, kernel drift, failed units, and needrestart hints. Keep `status`/`headroom` for live fitness — do not treat stale swap as reboot-required.

## Degraded collection & `collectionIssues`

When a poll partially fails (missing tool, Docker format gap, bad `storageMount`, etc.), hosts may show as **`degraded`** in `fleetloom status` instead of looking fully healthy.

- Structured field: `collectionIssues[]` on each host (`code`, `severity`, `message`, `impact`, `hint`, optional `detail`)
- Compatibility: `collectionErrors[]` is derived from those issues for older consumers
- **Severity**: `info` does not degrade the host; `warn` / `error` do
- Human status lists warn/error issues with **impact** + **hint**; the fleet summary mentions degraded hosts in plain English
- Codes use `component.topic` (e.g. `docker.ps`, `disk.df.missing`) so new failures do not need new UI paths
- Run **`fleetloom doctor`** / **`fleet_doctor`** for the same Docker format/stats probes and aligned hints

```bash
fleetloom status --json   # inspect snapshot.hosts[].collectionIssues
fleetloom doctor          # SSH/tools/Docker format ladder
```

Keep `expectedServices` short and human-meaningful (`nextcloud`, `vaultwarden`), not every sidecar container.

## Complete example

The same shape `fleetloom status --demo` uses:

```json
{
  "version": 1,
  "defaults": {
    "sshUser": "root",
    "constraints": {
      "minDiskFreeGb": 15,
      "minMemoryFreeMb": 1024,
      "maxCpuLoadPerCore": 0.85,
      "maxDiskUsedPercent": 85
    }
  },
  "policies": [
    {
      "id": "no-public-on-internal",
      "type": "forbid_host_tags",
      "whenWorkloadTags": ["public-apps"],
      "forbidHostTags": ["internal-only"]
    }
  ],
  "servers": [
    {
      "id": "vps-1",
      "name": "Public VPS",
      "ssh": { "host": "vps-1" },
      "tags": ["public-apps", "storage-heavy", "memory-heavy"],
      "expectedServices": ["vaultwarden", "nextcloud", "caddy"],
      "storageMount": "/",
      "deployProfile": {
        "stacksDir": "/opt/stacks",
        "proxy": "caddy",
        "proxyNetwork": "proxy",
        "domainSuffix": "example.com"
      }
    },
    {
      "id": "home-box",
      "name": "Home server",
      "ssh": { "host": "home-box" },
      "tags": ["internal-only", "cpu-heavy"],
      "expectedServices": ["beszel", "jobsync", "directus"],
      "expectedUnits": [{
        "unit": "jobsync.service",
        "liveness": { "mustMatchWithin": "30m", "prefixes": ["[jobsync]"] },
        "diagnose": { "prefixes": ["[jobsync]"], "errorHints": ["ECONNRESET"] }
      }],
      "constraints": { "minMemoryFreeMb": 1536 }
    }
  ]
}
```

Only add hosts you SSH into as workload targets. Laptops and phones on your tailnet don't belong here.

## CLI cheat sheet

```bash
# Inventory only (no SSH)
fleetloom list-servers -i servers.json

# Live capacity enrichment
fleetloom list-servers -i servers.json --live

# Fleet summary
fleetloom status -i servers.json
fleetloom status -i servers.json --json

# Placement from structured request fields
fleetloom place -i servers.json \
  --name 'photo-backup-worker' \
  --tag storage-heavy --tag internal-only \
  --min-ram-mb 2048 --min-disk-gb 40 --stateful
```

## Validation rules worth knowing

- Duplicate server `id`s (case-insensitive) are rejected.
- Unknown tags are rejected (unless listed in `defaults.customTags`).
- Unknown JSON keys are rejected (strict decode; mirrors `additionalProperties: false` in [`schemas/inventory-v1.json`](../schemas/inventory-v1.json)).
- Omitted `enabled` defaults to `true`.
- Omitted `tags` / `expectedServices` default to empty lists.

## SSH config tip for Tailscale hosts

```sshconfig
Host home-box
  HostName home-box
  User root
  # IdentityFile ~/.ssh/id_ed25519   # if not using Tailscale SSH auth
```

After that, inventory can keep `"ssh": { "host": "home-box" }` and inherit `defaults.sshUser` or omit the user if the SSH config sets it.

## Working from a repo checkout

Contributors can start from the sample file instead of `init`:

```bash
cp servers.example.json servers.json
go run ./cmd/fleetloom status -i servers.json
```

A local `servers.json` in the repo is gitignored so machine-specific details stay out of git.
