# Fleetloom Cursor MCP

Thin TypeScript adapter. Cursor’s model infers structured placement requirements; the Go CLI does scoring against your SSH-reachable inventory (Tailscale optional).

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
| `fleet_status` | `fleetloom status --json` | Fleet health summary + host facts |
| `list_servers` | `fleetloom list-servers --json` | Configured hosts (optional `--live`) |
| `place_service` | `fleetloom place --request-file … --json` | Placement from structured infra requirements |

### `place_service` contract

The model should **not** choose the host. It should infer fields like:

```json
{
  "name": "nextcloud",
  "tags": ["storage-heavy", "memory-heavy", "public-apps"],
  "minMemoryFreeMb": 4096,
  "minDiskFreeGb": 50,
  "stateful": true,
  "notes": "Photo sync with DB sidecars"
}
```

Typical workflow in a deployable project:

1. Open the app repo in Cursor
2. Ask: “Where should I deploy this on my fleet?”
3. Cursor inspects Compose/README/context, fills `place_service` args
4. Fleetloom returns the recommendation summary + ranked candidates

## Setup

### 1. Build the Go CLI

```bash
cd /path/to/fleetloom
mkdir -p bin
go build -o bin/fleetloom ./cmd/fleetloom
```

### 2. Build the MCP adapter

```bash
cd adapters/mcp-ts
npm install
npm run build
```

### 3. Wire Cursor (`~/.cursor/mcp.json`)

Merge an entry like [adapters/mcp-ts/mcp.example.json](../adapters/mcp-ts/mcp.example.json):

```json
"fleetloom": {
  "command": "node",
  "args": ["/ABSOLUTE/PATH/TO/fleetloom/adapters/mcp-ts/dist/index.js"],
  "env": {
    "FLEETLOOM_BIN": "/ABSOLUTE/PATH/TO/fleetloom/bin/fleetloom",
    "FLEETLOOM_INVENTORY": "/ABSOLUTE/PATH/TO/fleetloom/servers.json"
  }
}
```

Use absolute paths. Restart Cursor / reload MCP after editing.

Packaged CLI users can create an inventory with `fleetloom init` (default `~/.config/fleetloom/servers.json`) and point `FLEETLOOM_INVENTORY` at that path.

### Environment

| Variable | Default | Meaning |
| --- | --- | --- |
| `FLEETLOOM_BIN` | `fleetloom` on `PATH` | Go binary to execute |
| `FLEETLOOM_INVENTORY` | `./servers.json` (MCP cwd) | Inventory file |

Each tool also accepts an optional `inventory` argument to override the path for one call.

## Smoke test without Cursor

```bash
export FLEETLOOM_BIN="$PWD/bin/fleetloom"
export FLEETLOOM_INVENTORY="$PWD/servers.json"
# From adapters/mcp-ts after build, or use tsx during dev:
node -e '
import { loadConfig, runFleetloom } from "./adapters/mcp-ts/dist/cli.js";
const cfg = loadConfig();
console.log(JSON.stringify(await runFleetloom(cfg, ["list-servers"]), null, 2));
'
```

Or exercise placement via the CLI the MCP uses under the hood:

```bash
./bin/fleetloom place -i servers.json --json \
  --name nextcloud --tag storage-heavy --tag memory-heavy \
  --min-ram-mb 4096 --min-disk-gb 50 --stateful
```
