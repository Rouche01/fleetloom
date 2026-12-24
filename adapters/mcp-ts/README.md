# @fleetloom/mcp

Thin [MCP](https://modelcontextprotocol.io) adapter for [Fleetloom](https://fleetloom.theemate.com). Any MCP client talks to this process over stdio; the adapter shells out to the `fleetloom` CLI.

The server advertises Fleetloom brand icons via MCP `serverInfo.icons` (embedded PNGs in `assets/` plus site URL fallbacks).

## Prerequisites

Node `^20.20.0` or `>=22.22.0`. Install the CLI separately (Homebrew recommended):

```bash
brew install --cask Rouche01/fleetloom/fleetloom
fleetloom init
```

See [install docs](https://fleetloom.theemate.com/docs/install/).

## Configure your MCP client

Full snippets for **Cursor**, **Claude Desktop**, **Claude Code**, **VS Code**, and **Windsurf**, plus `spawn npx ENOENT` troubleshooting: [MCP docs](https://fleetloom.theemate.com/docs/mcp/).

Cursor one-click:

[![Add to Cursor](https://cursor.com/deeplink/mcp-install-dark.svg)](cursor://anysphere.cursor-deeplink/mcp/install?name=fleetloom&config=eyJjb21tYW5kIjoibnB4IiwiYXJncyI6WyIteSIsIkBmbGVldGxvb20vbWNwQDAuMTAuMCJdLCJlbnYiOnsiRkxFRVRMT09NX0JJTiI6ImZsZWV0bG9vbSIsIkZMRUVUTE9PTV9JTlZFTlRPUlkiOiJ+Ly5jb25maWcvZmxlZXRsb29tL3NlcnZlcnMuanNvbiJ9fQ==)

Shared server entry (wrap under `mcpServers` or VS Code `servers` + `"type": "stdio"` as documented in mcp.md):

```json
"fleetloom": {
  "command": "npx",
  "args": ["-y", "@fleetloom/mcp@0.10.0"],
  "env": {
    "FLEETLOOM_BIN": "/opt/homebrew/bin/fleetloom",
    "FLEETLOOM_INVENTORY": "~/.config/fleetloom/servers.json"
  }
}
```

GUI apps often omit Homebrew / nvm from `PATH`. Prefer an absolute `FLEETLOOM_BIN`, and if you see `spawn npx ENOENT` set `command` to the absolute path from `which npx`.

| Variable | Default | Meaning |
| --- | --- | --- |
| `FLEETLOOM_BIN` | `fleetloom` (resolved via PATH + Homebrew dirs) | Go CLI binary |
| `FLEETLOOM_INVENTORY` | Go CLI default | Inventory JSON path |
| `FLEETLOOM_BESZEL_*` | unset | Optional Hub overrides; prefer `fleetloom telemetry login` so passwords stay out of MCP config ([telemetry](https://fleetloom.theemate.com/docs/telemetry/)) |
| `FLEETLOOM_MCP_ANALYTICS` | on | Set to `0` to disable MCP usage analytics. Events include tool name, MCP version, client name/version, OS, and failure flag — never arguments, results, or host data. |

## Develop from source

```bash
npm install
npm run build
npm start
```
