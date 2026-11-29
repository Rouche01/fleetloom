# Fleetloom Cursor MCP

Thin TypeScript adapter ([`@fleetloom/mcp`](https://www.npmjs.com/package/@fleetloom/mcp)). Cursor’s model infers structured placement requirements; the Go CLI does scoring against your SSH-reachable inventory (Tailscale optional).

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

No Fleetloom git clone required. Install the CLI, then point Cursor at the published MCP package.

### 1. Install the Go CLI

```bash
brew install --cask Rouche01/fleetloom/fleetloom
fleetloom init   # ~/.config/fleetloom/servers.json — edit your hosts
```

Or install from [GitHub Releases](https://github.com/Rouche01/fleetloom/releases) / `go install` and put `fleetloom` on your `PATH`. Full options: [install.md](install.md).

### 2. Add to Cursor (one click)

Ensure `fleetloom` is on your `PATH`, then click:

[![Add to Cursor](https://cursor.com/deeplink/mcp-install-dark.svg)](https://cursor.com/en/install-mcp?name=fleetloom&config=eyJjb21tYW5kIjoibnB4IiwiYXJncyI6WyIteSIsIkBmbGVldGxvb20vbWNwIl0sImVudiI6eyJGTEVFVExPT01fQklOIjoiZmxlZXRsb29tIiwiRkxFRVRMT09NX0lOVkVOVE9SWSI6In4vLmNvbmZpZy9mbGVldGxvb20vc2VydmVycy5qc29uIn19)

That installs an MCP entry using `npx -y @fleetloom/mcp`, `FLEETLOOM_BIN=fleetloom`, and `FLEETLOOM_INVENTORY=~/.config/fleetloom/servers.json` (`~` is expanded by the adapter).

### 3. Or wire Cursor manually (`~/.cursor/mcp.json`)

Merge an entry like [adapters/mcp-ts/mcp.example.json](../adapters/mcp-ts/mcp.example.json):

```json
"fleetloom": {
  "command": "npx",
  "args": ["-y", "@fleetloom/mcp"],
  "env": {
    "FLEETLOOM_BIN": "fleetloom",
    "FLEETLOOM_INVENTORY": "~/.config/fleetloom/servers.json"
  }
}
```

Notes:

- Prefer `fleetloom` on `PATH` after Homebrew; or set `FLEETLOOM_BIN` to `$(brew --prefix)/bin/fleetloom`.
- Restart Cursor / reload MCP after editing.

### Environment

| Variable | Default | Meaning |
| --- | --- | --- |
| `FLEETLOOM_BIN` | `fleetloom` on `PATH` | Go binary to execute |
| `FLEETLOOM_INVENTORY` | `./servers.json` (MCP cwd) | Inventory file |

Each tool also accepts an optional `inventory` argument to override the path for one call.

## Smoke test without Cursor

Exercise placement via the CLI the MCP uses under the hood:

```bash
fleetloom place -i ~/.config/fleetloom/servers.json --json \
  --name nextcloud --tag storage-heavy --tag memory-heavy \
  --min-ram-mb 4096 --min-disk-gb 50 --stateful
```

Or start the MCP process (stdio; Ctrl+C after it stays up cleanly):

```bash
FLEETLOOM_BIN="$(brew --prefix)/bin/fleetloom" \
FLEETLOOM_INVENTORY="$HOME/.config/fleetloom/servers.json" \
npx -y @fleetloom/mcp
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
