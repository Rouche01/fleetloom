# How Fleetloom works

Fleetloom answers one question for the servers you already reach with `ssh`: **“Where should this run, and do I need another box?”**

It polls your hosts (read-only), compares what it sees to what you declared, and gives a plain-English answer plus JSON. It does **not** install agents, deploy anything, or let a chat model pick the host.

## Try it in 30 seconds (no servers needed)

```bash
fleetloom status --demo           # sample 2-host fleet, no SSH
fleetloom place --demo            # recommends a host for a sample workload
fleetloom headroom --demo         # capacity above your floors
fleetloom diagnose vps-1 --demo   # redacted log findings for the sample VPS
```

Install first if you haven’t: [install](install.md).

## Get started on your own fleet

1. **Install** the CLI — [install](install.md)
2. **Create an inventory**

   ```bash
   fleetloom init
   ```

   Edit `~/.config/fleetloom/servers.json`: set each host’s `ssh.host` (your SSH config alias or Tailscale name), a few **tags**, and optional `expectedServices`. Field guide: [inventory](inventory.md).

   On Tailscale? `fleetloom discover --write discovered.servers.json` drafts hosts for you to review.

3. **Check connectivity**

   ```bash
   fleetloom doctor
   ```

   Fix anything it flags (SSH access, missing tools, Docker permissions).

4. **See your fleet**

   ```bash
   fleetloom status
   ```

5. **Optional: ground with a metrics Hub** — if you already run Beszel, `fleetloom telemetry login` lets each poll enrich SSH facts with short historical load/memory windows. Skip this and behavior stays SSH-only. Details: [telemetry](telemetry.md).

6. **Ask where something should go**

   ```bash
   fleetloom place --name my-app --tag internal-only --min-ram-mb 1024 --min-disk-gb 10
   # or start from a preset:
   fleetloom place --preset nextcloud
   ```

7. **Optional: ask from your editor** — add the MCP server so Cursor, Claude, VS Code, etc. can call the same commands. See [where LLMs fit](#where-llms-fit) and [MCP](mcp.md).

## The loop

```diagram
Inventory (declared) ──► collect (SSH)
            │                 │
            │                 └── optional Hub enrich (Beszel)
            ▼
FleetSnapshot (observed) ◄── WorkloadRequest
            │
            ▼
place / analyze / advise ──► summaries + JSON
```

| Piece | What it is |
| --- | --- |
| **Inventory** | Your intent: hosts, tags, expected services, capacity floors |
| **Snapshot** | Evidence: one live poll of every enabled host (optionally Hub-enriched) |
| **WorkloadRequest** | What you want to run (RAM/disk needs, tags, ports, GPU, …) |
| **Result** | A named host with reasons — or “you need another server” |

Declared intent never replaces live facts, and live facts never invent your tags. Every answer combines both. Vocabulary in depth: [data model](data-model.md).

## What you declare

- **Hosts** — id plus SSH target (`~/.ssh/config` alias works best)
- **Tags** — `public-apps`, `internal-only`, `storage-heavy`, `memory-heavy`, `cpu-heavy`, `gpu` (soft preferences when placing)
- **`expectedServices`** — Docker apps you expect (`nextcloud`, `vaultwarden`); powers drift hints
- **`expectedUnits`** — systemd units for drift/liveness/diagnose (optional `liveness` / `diagnose` blocks)
- **Constraints** — minimum free RAM/disk, max load per core, max disk used %; fleet-wide in `defaults`, overridable per host
- **Optional** `deployProfile` (proxy, network, stacks dir) and fleet `policies` (e.g. keep `public-apps` workloads off `internal-only` hosts)

## What a poll collects

Each enabled host gets read-only probes over your system `ssh`: uptime/load, memory, disk, failed units, listening ports, optional GPU, and Docker (containers, stats, networks, Compose dirs) when available. Nothing is installed, uploaded, restarted, or rebooted — exact commands in [safety](safety.md).

If you configured a Hub (`fleetloom telemetry login`), Fleetloom may enrich those same facts with short historical windows from the Hub API—still no host agents, and SSH facts stay authoritative if the Hub is down. See [telemetry](telemetry.md).

If something is missing (no Docker access, a bad `storageMount`, …), the host shows as **degraded** with a reason and fix hint instead of silently looking healthy.

### Snapshot caching

Polling every host for every question would be slow and noisy, so Fleetloom reuses a recent snapshot:

- **30 seconds by default.** Run `status`, then `place`, then `headroom` and they all answer from the same snapshot, so the answers agree with each other. An assistant chaining several tools works the same way.
- **Shared across processes.** The snapshot is kept in memory and in `~/.cache/fleetloom/`, so separate CLI runs and the MCP server reuse it. It holds the same host facts a poll returns and no secrets. Deleting the folder is always safe.
- **Tied to your host list.** Add, remove, or re-point a host in the inventory and the next question polls fresh.
- **Easy to bypass.** `--no-cache` (or `--cache-ttl 0`) polls every time, and `--watch` always polls fresh. Use these right after you change something on a server, since a cached answer can be up to 30s old.

`--cache-ttl 2m` stretches the window if you want fewer SSH connections.

## Commands at a glance

| You want to… | Run | Notes |
| --- | --- | --- |
| Check connectivity / why a poll is degraded | `fleetloom doctor` | SSH, tools, Docker + setup recommendations (`required` / `recommended` / `optional`) |
| Inspect Beszel Hub ↔ inventory mapping | `fleetloom telemetry map` | No SSH; optional `--apply` writes suggestion-only telemetry blocks ([telemetry](telemetry.md)) |
| See fleet health | `fleetloom status` | Pressure, drift, policies; `--watch 10s` to refresh |
| List configured hosts | `fleetloom list-servers` | `--live` adds a capacity poll |
| Deep-dive one host | `fleetloom host <id>` | Mounts, containers by stack, headroom |
| Find a service | `fleetloom find <query>` | Name, image, Compose project, or port |
| Compare hosts | `fleetloom compare a b …` | Capacity, headroom, tags, stacks |
| Pick a host for a workload | `fleetloom place …` | Ranked hosts + reject reasons; `--explain` for score factors. Docker default; `--runtime systemd` opt-in |
| Plan several workloads | `fleetloom place --plan file.json` | Sequential what-if (each placement uses up capacity; systemd reserves units, not fake containers) |
| Get a deploy brief | `fleetloom advise-deploy …` | Docker: proxy/stack/mem checklist. Systemd: unit name + `expectedUnits` snippet (no remote enable); `--host <id>` to pin |
| Capacity above floors | `fleetloom headroom` | Per host and per tag; next-server sizing when tight |
| Relieve a stressed host | `fleetloom rebalance` | One advisory move; never executes it |
| Pending reboots / kernel / failed units | `fleetloom maintenance` | Read-only (`--server <id>`) |
| Why does this host look broken? | `fleetloom diagnose <id>` | On-demand redacted log findings ([diagnose](diagnose.md)) |
| Optional Beszel Hub login / status / map | `fleetloom telemetry …` | Enrich polls with history; map inventory to Hub systems ([telemetry](telemetry.md)) |
| Show inventory as JSON | `fleetloom inventory` | Secrets paths stripped |
| Draft inventory from Tailscale | `fleetloom discover` | Review before using |
| Explain concepts in output | add `--teach` | On status/place/host/advise-deploy; see [learn](learn.md) |

Handy flags on most commands: `--json` (machine output), `--format text|table|markdown|json`, `-i path/to/servers.json`.

TTY terminals get light severity colors on human `text`/`table` output (ok / warn / error). Set `NO_COLOR=1` (or `FORCE_COLOR=0`) to keep plain text. JSON, markdown, and MCP tool payloads are never colored.

### Describing a workload for `place` / `advise-deploy`

Any mix of:

- **Flags** — `--name`, `--runtime docker|systemd`, `--tag`, `--min-ram-mb`, `--min-disk-gb`, `--min-cpu-cores`, `--expected-cpu-cores`, `--require-port`, `--needs-gpu`, `--stateful`, `--anti-affinity`, …
- **Presets** — `postgres`, `redis`, `nextcloud`, `jellyfin`, `web-api` (explicit flags win; presets also set default `expectedCpuCores`; Docker-only — not with `--runtime systemd`)
- **Compose file** — `--from-compose docker-compose.yml` (sums Compose CPU reservations/limits into `expectedCpuCores` when present; Docker-only)
- **JSON** — `--request-file workload.json` ([schema](../schemas/workload-request-v1.json))

`minCpuCores` is a host size floor. `expectedCpuCores` is steady-state demand used to project post-placement load (see [data model](data-model.md#workload-cpu-floor-vs-demand)).

**Docker is the default.** Omit `runtime` (or set `docker`) for Compose/container placement. Set `--runtime systemd` only when placing a host unit: scoring uses capacity/tags/ports plus unit anti-affinity (`expectedUnits` / active units); `advise-deploy` returns a checklist and suggested `expectedUnits` — you install and `systemctl enable --now` on the host yourself ([safety](safety.md)).

**Place vs observe:** place/advise → install yourself → declare `expectedUnits` in inventory → status/drift/liveness/diagnose. Undeclared units are not silent placement inventory; use `discover units` → review → `--apply` for observe.

## Where LLMs fit

Fleetloom works fine with no AI at all. If you use an assistant (Cursor, Claude, VS Code, …), it sits **in front of** Fleetloom through the MCP server. It never replaces the scoring.

The chain is fixed: **SSH (read-only facts) → CLI → MCP tool results → your assistant.** Fleetloom gathers current host facts over SSH; MCP carries those results into the chat so the model can give placement and ops advisory (where to run something, what looks wrong, what to do next) without changing anything on the hosts.

```diagram
You: "Where should I deploy this project?"
            │
            ▼
Assistant reads your repo / Compose file
and fills in a WorkloadRequest
            │
            ▼
Fleetloom polls hosts over SSH and scores them
(deterministic, no model involved)
            │
            ▼
Named host + reasons ──► MCP ──► assistant explains it
```

| The assistant does | Fleetloom does |
| --- | --- |
| Reads your project and turns it into structured needs (RAM, disk, CPU demand, tags, ports) | Polls your hosts over SSH |
| Calls the right tool (`place_service`, `fleet_status`, `advise_deploy`, …) | Rejects hosts that don't fit and ranks the rest |
| Explains the result in your words | Picks the host: only the scorer sets `recommendedServerId` |

Why it's built this way:

- **Same facts in, same host out.** The model can describe the workload but can't choose the server, so it can't invent one.
- **Every rejection has a reason**, so you can check the answer instead of trusting it.
- **Read-only.** Tools only observe and advise. Nothing deploys, moves, or restarts, even if the model asks.
- **Fleetloom never calls a model itself.** The adapter runs on your machine; your assistant sees the tool results, as with any MCP tool.

The MCP adapter exposes the CLI as tools (`fleet_status`, `place_service`, `place_workloads`, `advise_deploy`, `fleet_headroom`, `fleet_doctor`, `telemetry_map`, `fleet_maintenance`, `diagnose_host`, `suggest_rebalance`, `explain_host`, `find_service`, `compare_hosts`, `list_servers`), an inventory resource, and starter prompts (including `diagnose_review` and `setup_review`). Setup and the full tool list: [MCP](mcp.md).

## What Fleetloom won’t do

- Install agents or software on your servers
- Deploy, move, restart, or reboot anything (rebalance/maintenance/advise are advisory)
- Replace Beszel/Netdata-style dashboards — it turns capacity into a placement decision (optional Hub enrichment only; see [telemetry](telemetry.md))
- Let natural language choose a host

## Mental model in one line

**Inventory is intent. The snapshot is evidence. Placement is deterministic scoring over both.**
