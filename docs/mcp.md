# Fleetloom MCP

Ask your editor or chat app where something should run, and let it call Fleetloom. This is a thin TypeScript adapter ([`@fleetloom/mcp`](https://www.npmjs.com/package/@fleetloom/mcp)) that exposes the Fleetloom CLI to any [Model Context Protocol](https://modelcontextprotocol.io) client: Cursor, Claude Desktop, Claude Code, VS Code, Windsurf, and more.

**How facts reach the chat:** the Go CLI gathers read-only host facts over SSH; MCP is the transport that returns those results to your assistant. The model turns them into contextual advisory (placement, doctor, maintenance, and so on). It never picks the host — the CLI scores the inventory. See [how LLMs fit](how-it-works.md#where-llms-fit).

**Quick path:** install the CLI and run `fleetloom init` ([setup step 1](#1-install-the-go-cli)), add the server to your client ([Cursor one-click](#3-cursor) or [other clients](#2-shared-server-block)), then ask “Where should I deploy this project?”.

Shared concepts (`WorkloadRequest`, host facts, drift, headroom, …): [data model](data-model.md).

`place_service` / `advise_deploy` / `place_workloads` workload fields match [`schemas/workload-request-v1.json`](../schemas/workload-request-v1.json). Tool-only options (`composePath`, `explain`, `advise`, pinned `serverId`) are not part of `WorkloadRequest`.

```diagram
project / chat ──► MCP host LLM
            │
            ▼
 place_service(WorkloadRequest)
            │
            ▼
fleetloom place --json
(SSH polls → ranked hosts + summary)
            │
            ▼
MCP tool result ──► assistant explains / advises
```

## Setup

No Fleetloom git clone required. Install the Go CLI, then register `@fleetloom/mcp` in your MCP client.

### 1. Install the Go CLI

```bash
brew install --cask Rouche01/fleetloom/fleetloom
fleetloom init   # ~/.config/fleetloom/servers.json — edit your hosts
```

Or install from [GitHub Releases](https://github.com/Rouche01/fleetloom/releases) / `go install` and put `fleetloom` on your `PATH`. Full options: [install](install.md).

### 2. Shared server block

Pin a version (avoid unpinned `npx @fleetloom/mcp`). The adapter needs Node `^20.20.0` or `>=22.22.0`. `env` is optional: the adapter expands `~` in `FLEETLOOM_INVENTORY` and probes Homebrew folders for `fleetloom`.

```json
"fleetloom": {
  "command": "npx",
  "args": ["-y", "@fleetloom/mcp@0.10.0"],
  "env": {
    "FLEETLOOM_BIN": "fleetloom",
    "FLEETLOOM_INVENTORY": "~/.config/fleetloom/servers.json"
  }
}
```

Shared examples keep `"FLEETLOOM_BIN": "fleetloom"` on purpose (portable). If your client’s PATH is thin and tools fail to find the CLI, pin an **absolute** path in *your* local MCP config only — see [troubleshooting](#troubleshooting).

Only the **config file** and **top-level key** differ by client:

| Client | Config file | Top-level key | Notes |
| --- | --- | --- | --- |
| Cursor | `~/.cursor/mcp.json` | `mcpServers` | One-click deeplink below |
| Claude Desktop | `claude_desktop_config.json` | `mcpServers` | Same JSON shape as Cursor |
| Claude Code | CLI | n/a | `claude mcp add …` |
| VS Code | `.vscode/mcp.json` or user MCP settings | `servers` | Requires `"type": "stdio"` |
| Windsurf | `~/.codeium/windsurf/mcp_config.json` | `mcpServers` | Same JSON shape as Cursor |

### 3. Cursor

[![Add to Cursor](https://cursor.com/deeplink/mcp-install-dark.svg)](cursor://anysphere.cursor-deeplink/mcp/install?name=fleetloom&config=eyJjb21tYW5kIjoibnB4IiwiYXJncyI6WyIteSIsIkBmbGVldGxvb20vbWNwQDAuMTAuMCJdLCJlbnYiOnsiRkxFRVRMT09NX0JJTiI6ImZsZWV0bG9vbSIsIkZMRUVUTE9PTV9JTlZFTlRPUlkiOiJ+Ly5jb25maWcvZmxlZXRsb29tL3NlcnZlcnMuanNvbiJ9fQ==)

If the OS does not handle `cursor://`, use the [web install fallback](https://cursor.com/en/install-mcp?name=fleetloom&config=eyJjb21tYW5kIjoibnB4IiwiYXJncyI6WyIteSIsIkBmbGVldGxvb20vbWNwQDAuMTAuMCJdLCJlbnYiOnsiRkxFRVRMT09NX0JJTiI6ImZsZWV0bG9vbSIsIkZMRUVUTE9PTV9JTlZFTlRPUlkiOiJ+Ly5jb25maWcvZmxlZXRsb29tL3NlcnZlcnMuanNvbiJ9fQ==).

Manual `~/.cursor/mcp.json`:

```json
{
  "mcpServers": {
    "fleetloom": {
      "command": "npx",
      "args": ["-y", "@fleetloom/mcp@0.10.0"],
      "env": {
        "FLEETLOOM_BIN": "fleetloom",
        "FLEETLOOM_INVENTORY": "~/.config/fleetloom/servers.json"
      }
    }
  }
}
```

See [adapters/mcp-ts/mcp.example.json](../adapters/mcp-ts/mcp.example.json).

#### Cursor plugin (logo + MCP)

This repo ships a Cursor plugin manifest at [`.cursor-plugin/plugin.json`](../.cursor-plugin/plugin.json) with logo `assets/icon.png` and root [`mcp.json`](../mcp.json) (npx `@fleetloom/mcp@0.10.0`, optional `_meta.ideToolIconPath` → `assets/icon-white.png`).

To try it from a clone:

1. Cursor chat: `/add-plugin` and point at this repository.
2. **Cursor Settings → Tools & MCP** — confirm Fleetloom appears with the brand mark.
3. Ensure the Go CLI is installed (`fleetloom` on PATH or set `FLEETLOOM_BIN`).

For a local marketplace-style install, copy the plugin files into `~/.cursor/plugins/local/fleetloom` (`.cursor-plugin/plugin.json`, `mcp.json`, and `assets/icon.png`), then reload Cursor. The official Marketplace listing is submitted separately; until it is approved, the logo appears for plugin installs, not for a bare `mcp.json` or deeplink install.

### 4. Claude Desktop

Edit `claude_desktop_config.json` (macOS: `~/Library/Application Support/Claude/claude_desktop_config.json`) and use the same `mcpServers.fleetloom` object as Cursor above. Restart Claude Desktop after saving.

### 5. Claude Code

```bash
claude mcp add fleetloom -- npx -y @fleetloom/mcp@0.10.0
```

Set env vars in your shell or Claude Code MCP settings if you need a non-default inventory / binary path (`FLEETLOOM_INVENTORY`, `FLEETLOOM_BIN`).

### 6. VS Code

Project file `.vscode/mcp.json` (or user MCP settings). VS Code uses a `servers` key and requires `"type": "stdio"`:

```json
{
  "servers": {
    "fleetloom": {
      "type": "stdio",
      "command": "npx",
      "args": ["-y", "@fleetloom/mcp@0.10.0"],
      "env": {
        "FLEETLOOM_BIN": "fleetloom",
        "FLEETLOOM_INVENTORY": "~/.config/fleetloom/servers.json"
      }
    }
  }
}
```

Optional install link (VS Code builds that support it):

[Add Fleetloom MCP in VS Code](vscode:mcp/install?%7B%22name%22%3A%22fleetloom%22%2C%22command%22%3A%22npx%22%2C%22args%22%3A%5B%22-y%22%2C%22%40fleetloom%2Fmcp%400.10.0%22%5D%2C%22env%22%3A%7B%22FLEETLOOM_BIN%22%3A%22fleetloom%22%2C%22FLEETLOOM_INVENTORY%22%3A%22~%2F.config%2Ffleetloom%2Fservers.json%22%7D%7D)

### 7. Windsurf

Edit `~/.codeium/windsurf/mcp_config.json` with the same `mcpServers.fleetloom` object as Cursor. Restart Windsurf after saving.

### Local checkout (developing the adapter)

```json
"fleetloom": {
  "command": "node",
  "args": ["/ABS/PATH/TO/fleetloom/adapters/mcp-ts/dist/index.js"],
  "env": {
    "FLEETLOOM_BIN": "/opt/homebrew/bin/fleetloom",
    "FLEETLOOM_INVENTORY": "~/.config/fleetloom/servers.json"
  }
}
```

Run `npm run build` in `adapters/mcp-ts` after adapter changes. See [adapters/mcp-ts/mcp.local.example.json](../adapters/mcp-ts/mcp.local.example.json).

### Troubleshooting

**`spawn npx ENOENT` (common on macOS GUI apps)**  
Desktop clients often do **not** load your shell `PATH`. If Node came from nvm/fnm/asdf, `npx` is missing. Fix: set `command` to the absolute path from `which npx` (example: `/Users/you/.nvm/versions/node/v22.11.0/bin/npx`), and keep the same `args`.

**`fleetloom` not found / wrong binary**  
Desktop MCP hosts often skip your shell `PATH`, so `"FLEETLOOM_BIN": "fleetloom"` can fail even when the terminal works. Keep shipped examples as `fleetloom`; in **your** client config, set `FLEETLOOM_BIN` to the absolute binary:

1. In a normal terminal: `which fleetloom` (or `brew --prefix` → append `/bin/fleetloom`).
2. Paste that full path into MCP `env` (JSON does **not** expand `$(brew --prefix)`).
3. Typical Homebrew: Apple Silicon `/opt/homebrew/bin/fleetloom`, Intel `/usr/local/bin/fleetloom`.
4. Restart/toggle the MCP server, then confirm with a tool call (or `fleetloom version` via that path).

When `FLEETLOOM_BIN=fleetloom`, the adapter also probes `/opt/homebrew/bin` and `/usr/local/bin`. An absolute path that exists wins; if that path is **missing** (stale local `go build -o bin/…`), the adapter falls back to PATH / Homebrew instead of failing with ENOENT.

**Cursor shows a letter “F” instead of the logo**  
The server advertises Fleetloom icons in `serverInfo.icons` (packaged PNGs plus `https://fleetloom.theemate.com/assets/…` fallbacks), but Cursor’s MCP settings UI currently ignores them and shows a letter avatar. Other clients, such as MCP Inspector, may render the logo. It is not a packaging failure.

**Stale tools after upgrade**  
Toggle the MCP server off/on (or quit the client), then start a **new** chat. Open chats can keep an old tool catalog.

### Environment

| Variable | Default | Meaning |
| --- | --- | --- |
| `FLEETLOOM_BIN` | `fleetloom` on `PATH` (+ Homebrew probes) | Go binary to execute; use an absolute path locally if the client can’t resolve `fleetloom` ([troubleshooting](#troubleshooting)) |
| `FLEETLOOM_INVENTORY` | Go CLI default (`~/.config/fleetloom/servers.json` when present) | Inventory file |
| `FLEETLOOM_BESZEL_URL` | unset | Optional Beszel Hub URL override (see [telemetry](telemetry.md)) |
| `FLEETLOOM_BESZEL_EMAIL` | unset | Optional Hub email override |
| `FLEETLOOM_BESZEL_PASSWORD` | unset | Optional Hub password override (prefer `fleetloom telemetry login`) |
| `FLEETLOOM_MCP_ANALYTICS` | on | Set to `0` to disable MCP usage analytics. Events include the tool name, MCP package version, MCP client name/version, OS platform, and whether the call failed. They never include arguments, results, inventory, or host data. |

**Optional Hub enrichment:** prefer `fleetloom telemetry login` so Hub credentials live in `~/.config/fleetloom/telemetry.beszel.json` (0600). The MCP adapter does **not** need those secrets in `mcp.json`—the CLI reads the same file. The three `FLEETLOOM_BESZEL_*` vars are overrides for CI / one-offs only.

Each tool also accepts an optional `inventory` argument to override the path for one call.

## Tools

Tools marked with an optional `teach` flag can add plain-English concept notes; see [learn](learn.md).

| Tool | Maps to | Purpose |
| --- | --- | --- |
| `fleet_status` | `fleetloom status --json` | Fleet health summary + host facts (`collectionIssues` on degraded hosts); optional `teach` → `teachNotes` |
| `list_servers` | `fleetloom list-servers --json` | Configured hosts (optional `--live`) |
| `fleet_doctor` | `fleetloom doctor --json` | Inventory/SSH/tools/Docker + setup recommendations (`level`: required / recommended / optional) |
| `telemetry_map` | `fleetloom telemetry map --json` | Inventory ↔ Beszel Hub mapping + suggested `telemetry` snippets (no SSH; read-only — CLI `telemetry map --apply` writes suggestions) |
| `list_host_units` | `fleetloom discover units --json` | Enabled/running systemd units (scope/pattern); Description facts for narration (CLI ≥ v0.8.0; `@fleetloom/mcp@0.9.0`; read-only — never applies; CLI `--apply` only) |
| `fleet_maintenance` | `fleetloom maintenance --json` | Pending reboot/kernel/failed units/needrestart (read-only) |
| `diagnose_host` | `fleetloom diagnose <id> --json` | On-demand redacted log findings for one host (CLI ≥ v0.3.0); see [diagnose](diagnose.md) |
| `fleet_headroom` | `fleetloom headroom --json` | Usable capacity above constraints + next-server sizing |
| `suggest_rebalance` | `fleetloom rebalance --json` | One advisory move to relieve pressure |
| `place_service` | `fleetloom place --request-file … --json` | Placement from structured infra requirements (Docker default; `runtime=systemd` opt-in); optional `teach` |
| `place_workloads` | `fleetloom place --plan … --json` | Sequential what-if multi-workload plan (systemd reserves units, not fake containers) |
| `advise_deploy` | `fleetloom advise-deploy --json` | Deploy brief: Compose/proxy checklist (Docker) or unit/`expectedUnits` checklist (systemd); optional `teach` |
| `explain_host` | `fleetloom host <id> --json` | Deep-dive one host; optional `teach` → `teachNotes` |
| `find_service` | `fleetloom find <query> --json` | Locate services across hosts |
| `compare_hosts` | `fleetloom compare <id>… --json` | Side-by-side host comparison |

## Resources

| URI | Maps to | Purpose |
| --- | --- | --- |
| `fleetloom://inventory` | `fleetloom inventory --json` | Sanitized inventory (no identity file paths) |
| `fleetloom://snapshot/latest` | `fleetloom status --json` | Latest snapshot (reused for 30s; see [snapshot caching](how-it-works.md#snapshot-caching)) |
| `fleetloom://ontology/context` | static | JSON-LD `@context` for Fleetloom JSON field names ([`schemas/fleetloom-context.jsonld`](../schemas/fleetloom-context.jsonld)) |

## Prompts (NL → structured tools)

Use these so the host model translates chat intent into Fleetloom tool calls **without inventing hosts**:

| Prompt | Use when |
| --- | --- |
| `fleet_health_review` | “How’s my fleet?” / pressure & drift review |
| `setup_review` | “Is my setup good?” / improve inventory & Beszel mapping → `fleet_doctor` + `telemetry_map` (ask before editing `servers.json`) |
| `host_units_review` | “What units are on this box?” → `list_host_units`; narrate Description facts; observe ≠ `expectedUnits` |
| `fleet_maintenance_review` | “What maintenance is pending?” / reboot & units |
| `diagnose_review` | “Why is this host broken?” → call `diagnose_host`, explain findings only (no raw logs) |
| `placement_check` | “Where should I deploy X?” → `place_service` |
| `capacity_planning` | Headroom / compare hosts for planning |
| (follow-up) | After placement: `advise_deploy` for Compose checklist or systemd unit/`expectedUnits` snippet |

When `fleet_status` marks a host **degraded**, read `snapshot.hosts[].collectionIssues` (code / impact / hint) before guessing. Use `fleet_doctor` for the same Docker format ladder probes. See [inventory — Degraded collection](inventory.md#degraded-collection--collectionissues).

### Natural-language placement examples

Ask your MCP client things like:

- “What maintenance is pending on my fleet?” / “Does my-server need a reboot?”
- “Why did vps-1 look broken overnight?” / “Check logs on home-box for OOM or restart loops.”
- “Where should I put a stateful Postgres that needs 2 GiB RAM and shouldn’t sit next to Nextcloud?”
- “Place this Compose stack (`./docker-compose.yml`) on the fleet.”
- “Use the `jellyfin` preset and forbid `internal-only` hosts.”
- “Where should a new `relay-os-worker.service` run (systemd), ~512 MiB free, not next to `jobsync`?”

Expected model behavior:

1. Infer a `WorkloadRequest` per [`schemas/workload-request-v1.json`](../schemas/workload-request-v1.json) (`name`, optional `runtime` `docker`|`systemd`, `tags`, `requiredTags` / `forbiddenTags`, `antiAffinityServices`, `minMemoryFreeMb`, `minDiskFreeGb`, `expectedCpuCores` when CPU demand is known, `stateful`, ports/GPU as needed)
2. Call `place_service` (or `place_workloads` for several services)
3. Optionally call `advise_deploy` (same workload, optional `serverId`) for networking/stack/memory checklist grounded in that host
4. **Never invent `recommendedServerId` or host topology** — Fleetloom decides placement and reports live proxy/Compose conventions

`expectedCpuCores` is optional demand (steady-state cores kept busy). Agents may infer it from the user’s wording, a preset, or Compose CPU reservations. It requires **CLI ≥ v0.6.0**; if the field is sent and the CLI does not echo it, the adapter returns an upgrade error. Distinct from `minCpuCores` (host size floor). Details: [data model](data-model.md#workload-cpu-floor-vs-demand).

`runtime` defaults to Docker when omitted. Set `runtime: "systemd"` only for host-unit placement (opt-in). Do not combine `systemd` with `composePath` / `--from-compose` or Docker presets. Explicit `runtime` requires **CLI ≥ v0.9.0** (echo check); older CLIs drop the field.

Example structured args after NL inference (WorkloadRequest fields only):

```json
{
  "name": "nextcloud",
  "tags": ["storage-heavy", "memory-heavy", "public-apps"],
  "forbiddenTags": ["internal-only"],
  "minMemoryFreeMb": 4096,
  "minDiskFreeGb": 50,
  "expectedCpuCores": 1,
  "stateful": true,
  "notes": "Photo sync with DB sidecars"
}
```

Systemd opt-in example (then `advise_deploy` for unit checklist + `suggestedExpectedUnits`):

```json
{
  "name": "relay-os-worker",
  "runtime": "systemd",
  "tags": ["internal-only"],
  "requiredTags": ["internal-only"],
  "antiAffinityServices": ["jobsync"],
  "minMemoryFreeMb": 512,
  "notes": "Host unit — operator installs; declare expectedUnits after"
}
```

Offline demo without inventory: `fleetloom place --demo --runtime systemd --name relay-os-worker --required-tag internal-only --min-ram-mb 512 --anti-affinity jobsync --advise` (bundled `home-box` already has `jobsync` — expect anti-affinity / needs-new-server).

## Smoke test without an MCP client

No fleet yet? `fleetloom status --demo --json` shows the output shape without SSH. With an inventory:

```bash
fleetloom place -i ~/.config/fleetloom/servers.json --json \
  --name nextcloud --tag storage-heavy --tag memory-heavy \
  --min-ram-mb 4096 --min-disk-gb 50 --stateful

fleetloom host my-server --json
fleetloom maintenance --json
fleetloom maintenance --server my-server --format table
fleetloom find nextcloud --json
fleetloom compare my-server other-server --format table
```

Or start the MCP process (stdio; Ctrl+C after it stays up cleanly):

```bash
FLEETLOOM_BIN="$(brew --prefix)/bin/fleetloom" \
FLEETLOOM_INVENTORY="$HOME/.config/fleetloom/servers.json" \
npx -y @fleetloom/mcp@0.10.0
```

## Develop the adapter from source

For contributors hacking on `adapters/mcp-ts`:

```bash
git clone https://github.com/Rouche01/fleetloom.git
cd fleetloom/adapters/mcp-ts
npm install
npm run build
npm start
```

Point your MCP client at `node` + the absolute path to `dist/index.js` instead of `npx` while iterating.

If you are also hacking on the Go CLI:

```bash
mkdir -p bin
go build -o bin/fleetloom ./cmd/fleetloom
# set FLEETLOOM_BIN to that absolute path
```
