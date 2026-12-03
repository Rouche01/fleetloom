# Fleetloom inventory guide

You declare the hosts Fleetloom may poll in a JSON inventory file. For how inventory relates to live facts, workloads, drift, and tags as a shared vocabulary, see [ontology.md](ontology.md). Machine-readable shape: [`schemas/inventory-v1.json`](../schemas/inventory-v1.json) (Go `internal/inventory` validation remains authoritative).

Packaged CLI users typically start with:

```bash
fleetloom init
# writes ~/.config/fleetloom/servers.json

# optional Tailscale draft, then merge:
fleetloom discover --write discovered.servers.json

fleetloom status -i ~/.config/fleetloom/servers.json
```

From a repo checkout you can also:

```bash
cp servers.example.json servers.json
go run ./cmd/fleetloom status -i servers.json
```

If `~/.config/fleetloom/servers.json` exists, commands default to it; otherwise they use `./servers.json`.

Local `servers.json` in this repo is gitignored so machine-specific details stay out of git.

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

Example that already works in this setup:

```sshconfig
Host sovg-1
  HostName sovg-server
  User root
  IdentityFile ~/.ssh/id_ed25519_hetzner
```

Then inventory only needs `"ssh": { "host": "sovg-1" }`.

For hosts without an SSH config entry, MagicDNS + default user also works, e.g. `root@home-thinkpad`.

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

### Constraint fields

These are used by the placement engine as **hard rejects** when live facts miss the bar:

| Field | Meaning |
| --- | --- |
| `minDiskFreeGb` | Reject if free disk on `/` is below this many GiB. |
| `minMemoryFreeMb` | Reject if available memory is below this many MiB. |
| `maxCpuLoadPerCore` | Reject if `load1 / cpuCores` is above this ratio. |
| `maxDiskUsedPercent` | Reject if disk used percent is above this. |

Workload `place` flags (for example `--min-ram-mb`) are combined with these: the **stricter** of request vs host constraints wins.

## `servers[]` entries

```json
{
  "id": "sovg-1",
  "name": "Sovg-1",
  "ssh": {
    "host": "sovg-1",
    "user": "root",
    "port": 22,
    "identityFile": "~/.ssh/id_ed25519_hetzner"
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
| `expectedServices` | no | Apps you expect on the host. Used for placement penalties/explanations (not a substitute for live `docker ps`). |
| `storageMount` | no | Absolute path of the filesystem used for storage-heavy scoring (e.g. `/mnt/data`). Defaults to `/`. |
| `deployProfile` | no | Optional pinned deploy conventions when auto-detect is ambiguous (`stacksDir`, `proxy`, `proxyNetwork`, `domainSuffix`, `notes`). |
| `constraints` | no | Per-host overrides of `defaults.constraints`. |
| `notes` | no | Free-form operator notes. Shown in list/detail style output. |
| `enabled` | no | Default `true`. Set `false` to skip polling and placement for this host. |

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

`place --tag ...` uses these for soft affinity (bonus/penalty), not as a hard filter unless capacity rules reject the host.

## `expectedServices` vs live Docker

- **`expectedServices`**: your declared intent (“this box runs Nextcloud”). Helps scoring even if naming differs slightly.
- **Live Docker facts**: collected each poll (`docker ps` / `docker stats`). Drive status summaries and current CPU/mem pressure.
- **Memory pressure vs swap**: “under pressure” uses MemAvailable floors and recent `/proc/pressure/memory` PSI (`some`/`full` **avg10** with floors). Swap occupancy alone (cold pages left after reclaim) is informational only.
- **Disk / load hardening**: high disk used% only counts with scarce free GiB; CPU pressure prefers sustained **load5**/core so brief load1 spikes do not flag the host.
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

## Current Tailscale-aligned example

From this machine’s Tailscale net and working SSH:

| Inventory id | Reach via | Role |
| --- | --- | --- |
| `sovg-1` | SSH alias `sovg-1` → `sovg-server` | Public apps VPS (Vaultwarden, Nextcloud, Stirling PDF, Beszel agent) |
| `home-thinkpad` | MagicDNS `home-thinkpad` as `root` | Home linux box for internal apps (Beszel, Jobsync, Directus, …) |

Not inventory hosts: this MacBook, phones, or other devices you do not SSH into as Docker/workload targets.

## CLI cheat sheet

```bash
# Inventory only (no SSH)
go run ./cmd/fleetloom list-servers -i servers.json

# Live capacity enrichment
go run ./cmd/fleetloom list-servers -i servers.json --live

# Fleet summary
go run ./cmd/fleetloom status -i servers.json
go run ./cmd/fleetloom status -i servers.json --json

# Placement from structured request fields
go run ./cmd/fleetloom place -i servers.json \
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

## Suggested SSH config for new Tailscale hosts

```sshconfig
Host home-thinkpad
  HostName home-thinkpad
  User root
  # IdentityFile ~/.ssh/id_ed25519   # if not using Tailscale SSH auth
```

After that, inventory can keep `"ssh": { "host": "home-thinkpad" }` and inherit `defaults.sshUser` or omit user entirely if the SSH config sets it.
