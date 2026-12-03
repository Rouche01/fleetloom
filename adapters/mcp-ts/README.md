# @fleetloom/mcp

Thin [MCP](https://modelcontextprotocol.io) adapter for [Fleetloom](https://fleetloom.theemate.com). Any MCP client talks to this process over stdio; the adapter shells out to the `fleetloom` CLI.

The server advertises Fleetloom brand icons via MCP `serverInfo.icons` (embedded PNGs in `assets/` plus site URL fallbacks).

## Prerequisites

Install the CLI separately (Homebrew recommended):

```bash
brew install --cask Rouche01/fleetloom/fleetloom
fleetloom init
```

See [docs/install.md](https://github.com/Rouche01/fleetloom/blob/main/docs/install.md).

## Configure your MCP client

Full snippets for **Cursor**, **Claude Desktop**, **Claude Code**, **VS Code**, and **Windsurf**, plus `spawn npx ENOENT` troubleshooting: [docs/mcp.md](https://github.com/Rouche01/fleetloom/blob/main/docs/mcp.md).

Cursor one-click:

[![Add to Cursor](https://cursor.com/deeplink/mcp-install-dark.svg)](cursor://anysphere.cursor-deeplink/mcp/install?name=fleetloom&config=eyJjb21tYW5kIjoibnB4IiwiYXJncyI6WyIteSIsIkBmbGVldGxvb20vbWNwQDAuMi4zIl0sImVudiI6eyJGTEVFVExPT01fQklOIjoiZmxlZXRsb29tIiwiRkxFRVRMT09NX0lOVkVOVE9SWSI6In4vLmNvbmZpZy9mbGVldGxvb20vc2VydmVycy5qc29uIn19)

Shared server entry (wrap under `mcpServers` or VS Code `servers` + `"type": "stdio"` as documented in mcp.md):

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

GUI apps often omit Homebrew / nvm from `PATH`. Prefer an absolute `FLEETLOOM_BIN`, and if you see `spawn npx ENOENT` set `command` to the absolute path from `which npx`.

| Variable | Default | Meaning |
| --- | --- | --- |
| `FLEETLOOM_BIN` | `fleetloom` (resolved via PATH + Homebrew dirs) | Go CLI binary |
| `FLEETLOOM_INVENTORY` | Go CLI default | Inventory JSON path |

## Develop from source

```bash
npm install
npm run build
npm start
```
