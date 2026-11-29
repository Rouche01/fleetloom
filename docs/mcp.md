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

The MCP adapter still builds from this repo (`adapters/mcp-ts`). The Go CLI should be a **released/installed binary** — you do not need `go build` for normal use. CLI install options: [install.md](install.md).

### 1. Install the Go CLI

```bash
brew install --cask Rouche01/fleetloom/fleetloom
fleetloom init   # ~/.config/fleetloom/servers.json — edit your hosts
```

Or install from [GitHub Releases](https://github.com/Rouche01/fleetloom/releases) / `go install` and put `fleetloom` on your `PATH`.

Resolve the binary path for Cursor env:

```bash
# Homebrew
echo "$(brew --prefix)/bin/fleetloom"

# Manual / go install (examples)
which fleetloom
```

### 2. Build the MCP adapter

Still from a checkout of this repo (npm publish is not required yet):

```bash
git clone https://github.com/Rouche01/fleetloom.git
cd fleetloom/adapters/mcp-ts
npm install
npm run build
```

### 3. Wire Cursor (`~/.cursor/mcp.json`)

Merge an entry like [adapters/mcp-ts/mcp.example.json](../adapters/mcp-ts/mcp.example.json). Packaged-CLI example (Apple Silicon Homebrew paths):

```json
"fleetloom": {
  "command": "node",
  "args": ["/ABSOLUTE/PATH/TO/fleetloom/adapters/mcp-ts/dist/index.js"],
  "env": {
    "FLEETLOOM_BIN": "/opt/homebrew/bin/fleetloom",
    "FLEETLOOM_INVENTORY": "/Users/YOU/.config/fleetloom/servers.json"
  }
}
```

Notes:

- Use **absolute** paths. Expand `YOU` and the MCP `dist/index.js` path for your machine.
- Intel Mac Homebrew is often `/usr/local/bin/fleetloom`; Linuxbrew varies — prefer `$(brew --prefix)/bin/fleetloom`.
- Manual installs commonly use `/usr/local/bin/fleetloom`.
- Restart Cursor / reload MCP after editing.

### Environment

| Variable | Default | Meaning |
| --- | --- | --- |
| `FLEETLOOM_BIN` | `fleetloom` on `PATH` | Go binary to execute |
| `FLEETLOOM_INVENTORY` | `./servers.json` (MCP cwd) | Inventory file |

Each tool also accepts an optional `inventory` argument to override the path for one call.

### Develop from a repo checkout

If you are hacking on the CLI itself:

```bash
mkdir -p bin
go build -o bin/fleetloom ./cmd/fleetloom
# then set FLEETLOOM_BIN to that absolute path
```

## Smoke test without Cursor

```bash
export FLEETLOOM_BIN="$(brew --prefix)/bin/fleetloom"   # or which fleetloom
export FLEETLOOM_INVENTORY="$HOME/.config/fleetloom/servers.json"
# From adapters/mcp-ts after build:
node -e '
import { loadConfig, runFleetloom } from "./dist/cli.js";
const cfg = loadConfig();
console.log(JSON.stringify(await runFleetloom(cfg, ["list-servers"]), null, 2));
'
```

Or exercise placement via the CLI the MCP uses under the hood:

```bash
fleetloom place -i ~/.config/fleetloom/servers.json --json \
  --name nextcloud --tag storage-heavy --tag memory-heavy \
  --min-ram-mb 4096 --min-disk-gb 50 --stateful
```
