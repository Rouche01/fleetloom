# @fleetloom/mcp

Thin Cursor [MCP](https://modelcontextprotocol.io) adapter for [Fleetloom](https://fleetloom.theemate.com). Cursor talks to this process over stdio; the adapter shells out to the `fleetloom` CLI.

The server advertises Fleetloom brand icons via MCP `serverInfo.icons` (embedded PNGs in `assets/` plus site URL fallbacks).

## Prerequisites

Install the CLI separately (Homebrew recommended):

```bash
brew install --cask Rouche01/fleetloom/fleetloom
fleetloom init
```

See [docs/install.md](https://github.com/Rouche01/fleetloom/blob/main/docs/install.md).

## Cursor config

[![Add to Cursor](https://cursor.com/deeplink/mcp-install-dark.svg)](https://cursor.com/en/install-mcp?name=fleetloom&config=eyJjb21tYW5kIjoibnB4IiwiYXJncyI6WyIteSIsIkBmbGVldGxvb20vbWNwQDAuMi4xIl0sImVudiI6eyJGTEVFVExPT01fQklOIjoiZmxlZXRsb29tIiwiRkxFRVRMT09NX0lOVkVOVE9SWSI6In4vLmNvbmZpZy9mbGVldGxvb20vc2VydmVycy5qc29uIn19)

Or add manually:

```json
"fleetloom": {
  "command": "npx",
      "args": ["-y", "@fleetloom/mcp@0.2.1"],
  "env": {
    "FLEETLOOM_BIN": "fleetloom",
    "FLEETLOOM_INVENTORY": "~/.config/fleetloom/servers.json"
  }
}
```

| Variable | Default | Meaning |
| --- | --- | --- |
| `FLEETLOOM_BIN` | `fleetloom` on `PATH` | Go CLI binary |
| `FLEETLOOM_INVENTORY` | `./servers.json` | Inventory JSON path |

## Develop from source

```bash
npm install
npm run build
npm start
```
