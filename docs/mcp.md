# Fleetloom Cursor MCP

Thin TypeScript adapter ([`@fleetloom/mcp`](https://www.npmjs.com/package/@fleetloom/mcp)). Cursor’s model infers structured placement requirements; the Go CLI does scoring against your SSH-reachable inventory (Tailscale optional).

Shared concepts (`WorkloadRequest`, host facts, drift, headroom, …): [ontology.md](ontology.md).

`place_service` / `advise_deploy` / `place_workloads` workload fields match [`schemas/workload-request-v1.json`](../schemas/workload-request-v1.json). Tool-only options (`composePath`, `explain`, `advise`, pinned `serverId`) are not part of `WorkloadRequest`.

The MCP process advertises Fleetloom brand icons in `serverInfo.icons` (packaged PNGs + `https://fleetloom.theemate.com/assets/…` fallbacks). **Cursor’s MCP settings UI currently ignores custom `serverInfo.icons` and shows a letter avatar** (Cursor staff confirmed this client gap; MCP Inspector can show the logo when Cursor does not). Keep shipping icons for clients that render them; don’t treat the letter “F” in Cursor as a packaging failure.

```text
project/chat → Cursor LLM → place_service(WorkloadRequest)
                              ↓
                     fleetloom place --json
                              ↓
                     ranked hosts + summary
```

## Tools

| Tool | Maps to | Purpose |
| --- | --- | --- |
| `fleet_status` | `fleetloom status --json` | Fleet health summary + host facts (`collectionIssues` on degraded hosts); optional `teach` → `teachNotes` |
| `list_servers` | `fleetloom list-servers --json` | Configured hosts (optional `--live`) |
| `fleet_doctor` | `fleetloom doctor --json` | Inventory/SSH/tools/Docker diagnostics (incl. ps/stats format probes) |
| `fleet_maintenance` | `fleetloom maintenance --json` | Pending reboot/kernel/failed units/needrestart (read-only) |
| `fleet_headroom` | `fleetloom headroom --json` | Usable capacity above constraints + next-server sizing |
| `suggest_rebalance` | `fleetloom rebalance --json` | One advisory move to relieve pressure |
| `place_service` | `fleetloom place --request-file … --json` | Placement from structured infra requirements; optional `teach` |
| `place_workloads` | `fleetloom place --plan … --json` | Sequential what-if multi-workload plan |
| `advise_deploy` | `fleetloom advise-deploy --json` | Host-grounded deploy brief (proxy/network/stack/checklist); optional `teach` |
| `explain_host` | `fleetloom host <id> --json` | Deep-dive one host; optional `teach` → `teachNotes` |
| `find_service` | `fleetloom find <query> --json` | Locate services across hosts |
| `compare_hosts` | `fleetloom compare <id>… --json` | Side-by-side host comparison |

## Resources

| URI | Maps to | Purpose |
| --- | --- | --- |
| `fleetloom://inventory` | `fleetloom inventory --json` | Sanitized inventory (no identity file paths) |
| `fleetloom://snapshot/latest` | `fleetloom status --json` | Latest snapshot (disk TTL cache when fresh) |
| `fleetloom://ontology/context` | static | JSON-LD `@context` for Fleetloom JSON field names ([`schemas/fleetloom-context.jsonld`](../schemas/fleetloom-context.jsonld)) |

## Prompts (NL → structured tools)

Use these so Cursor translates chat intent into Fleetloom tool calls **without inventing hosts**:

| Prompt | Use when |
| --- | --- |
| `fleet_health_review` | “How’s my fleet?” / pressure & drift review |
| `fleet_maintenance_review` | “What maintenance is pending?” / reboot & units |
| `placement_check` | “Where should I deploy X?” → `place_service` |
| `capacity_planning` | Headroom / compare hosts for planning |
| (follow-up) | After placement: `advise_deploy` for proxy/stack/memory checklist |

When `fleet_status` marks a host **degraded**, read `snapshot.hosts[].collectionIssues` (code / impact / hint) before guessing. Use `fleet_doctor` for the same Docker format ladder probes. See [inventory.md — Degraded collection](inventory.md#degraded-collection--collectionissues).

### Natural-language placement examples

Ask Cursor things like:

- “What maintenance is pending on my fleet?” / “Does home-thinkpad need a reboot?”
- “Where should I put a stateful Postgres that needs 2 GiB RAM and shouldn’t sit next to Nextcloud?”
- “Place this Compose stack (`./docker-compose.yml`) on the fleet.”
- “Use the `jellyfin` preset and forbid `internal-only` hosts.”

Expected model behavior:

1. Infer a `WorkloadRequest` per [`schemas/workload-request-v1.json`](../schemas/workload-request-v1.json) (`name`, `tags`, `requiredTags` / `forbiddenTags`, `antiAffinityServices`, `minMemoryFreeMb`, `minDiskFreeGb`, `stateful`, ports/GPU as needed)
2. Call `place_service` (or `place_workloads` for several services)
3. Optionally call `advise_deploy` (same workload, optional `serverId`) for networking/stack/memory checklist grounded in that host
4. **Never invent `recommendedServerId` or host topology** — Fleetloom decides placement and reports live proxy/Compose conventions

Example structured args after NL inference (WorkloadRequest fields only):

```json
{
  "name": "nextcloud",
  "tags": ["storage-heavy", "memory-heavy", "public-apps"],
  "forbiddenTags": ["internal-only"],
  "minMemoryFreeMb": 4096,
  "minDiskFreeGb": 50,
  "stateful": true,
  "notes": "Photo sync with DB sidecars"
}
```

## Setup

No Fleetloom git clone required. Install the CLI, then point Cursor at the published MCP package.

### 1. Install the Go CLI

```bash
brew install --cask Rouche01/fleetloom/fleetloom
fleetloom init   # ~/.config/fleetloom/servers.json — edit your hosts
```

Or install from [GitHub Releases](https://github.com/Rouche01/fleetloom/releases) / `go install` and put `fleetloom` on your `PATH`. Full options: [install.md](install.md).

### 2. Add to Cursor (one click)

Ensure `fleetloom` is on your `PATH`, then click:

[![Add to Cursor](https://cursor.com/deeplink/mcp-install-dark.svg)](cursor://anysphere.cursor-deeplink/mcp/install?name=fleetloom&config=eyJjb21tYW5kIjoibnB4IiwiYXJncyI6WyIteSIsIkBmbGVldGxvb20vbWNwQDAuMi4zIl0sImVudiI6eyJGTEVFVExPT01fQklOIjoiZmxlZXRsb29tIiwiRkxFRVRMT09NX0lOVkVOVE9SWSI6In4vLmNvbmZpZy9mbGVldGxvb20vc2VydmVycy5qc29uIn19)

That uses the `cursor://` deeplink (opens Cursor directly—no flash-close browser tab). If the OS does not handle the protocol, use the [web install fallback](https://cursor.com/en/install-mcp?name=fleetloom&config=eyJjb21tYW5kIjoibnB4IiwiYXJncyI6WyIteSIsIkBmbGVldGxvb20vbWNwQDAuMi4zIl0sImVudiI6eyJGTEVFVExPT01fQklOIjoiZmxlZXRsb29tIiwiRkxFRVRMT09NX0lOVkVOVE9SWSI6In4vLmNvbmZpZy9mbGVldGxvb20vc2VydmVycy5qc29uIn19).

Config: `npx -y @fleetloom/mcp@0.2.3`, `FLEETLOOM_BIN=fleetloom` (adapter resolves Homebrew paths), and `FLEETLOOM_INVENTORY=~/.config/fleetloom/servers.json` (`~` is expanded by the adapter).

### 3. Or wire Cursor manually (`~/.cursor/mcp.json`)

**Published (pin the version — avoid unpinned `npx @fleetloom/mcp`):**

```json
"fleetloom": {
  "command": "npx",
  "args": ["-y", "@fleetloom/mcp@0.2.3"],
  "env": {
    "FLEETLOOM_BIN": "/opt/homebrew/bin/fleetloom",
    "FLEETLOOM_INVENTORY": "~/.config/fleetloom/servers.json"
  }
}
```

On Intel Homebrew use `/usr/local/bin/fleetloom`. See [adapters/mcp-ts/mcp.example.json](../adapters/mcp-ts/mcp.example.json).

**Local checkout (recommended while developing MCP tools):**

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

Notes:

- Cursor’s MCP process often has a **minimal PATH** (no Homebrew). The adapter resolves common locations (`/opt/homebrew/bin`, `/usr/local/bin`), but if start still fails set `FLEETLOOM_BIN` to an absolute path: `$(brew --prefix)/bin/fleetloom`.
- After changing MCP config or publishing a new tool set: toggle the server off/on (or quit Cursor), then **start a new Agent chat**. Open chats can keep an old tool catalog even when disk/npm already has the new package.

### Environment

| Variable | Default | Meaning |
| --- | --- | --- |
| `FLEETLOOM_BIN` | `fleetloom` on `PATH` | Go binary to execute |
| `FLEETLOOM_INVENTORY` | Go CLI default (`~/.config/fleetloom/servers.json` when present) | Inventory file |

Each tool also accepts an optional `inventory` argument to override the path for one call.

## Smoke test without Cursor

```bash
fleetloom place -i ~/.config/fleetloom/servers.json --json \
  --name nextcloud --tag storage-heavy --tag memory-heavy \
  --min-ram-mb 4096 --min-disk-gb 50 --stateful

fleetloom host sovg-1 --json
fleetloom maintenance --json
fleetloom maintenance --server home-thinkpad --format table
fleetloom find nextcloud --json
fleetloom compare sovg-1 home-thinkpad --format table
```

Or start the MCP process (stdio; Ctrl+C after it stays up cleanly):

```bash
FLEETLOOM_BIN="$(brew --prefix)/bin/fleetloom" \
FLEETLOOM_INVENTORY="$HOME/.config/fleetloom/servers.json" \
npx -y @fleetloom/mcp@0.2.3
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

Point Cursor at `node` + the absolute path to `dist/index.js` instead of `npx` while iterating.

If you are also hacking on the Go CLI:

```bash
mkdir -p bin
go build -o bin/fleetloom ./cmd/fleetloom
# set FLEETLOOM_BIN to that absolute path
```
