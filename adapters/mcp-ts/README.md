# @fleetloom/mcp

Thin Cursor [MCP](https://modelcontextprotocol.io) adapter for [Fleetloom](https://github.com/Rouche01/fleetloom). Cursor talks to this process over stdio; the adapter shells out to the `fleetloom` CLI.

## Prerequisites

Install the CLI separately (Homebrew recommended):

```bash
brew install --cask Rouche01/fleetloom/fleetloom
fleetloom init
```

See [docs/install.md](https://github.com/Rouche01/fleetloom/blob/main/docs/install.md).

## Cursor config

```json
"fleetloom": {
  "command": "npx",
  "args": ["-y", "@fleetloom/mcp"],
  "env": {
    "FLEETLOOM_BIN": "/opt/homebrew/bin/fleetloom",
    "FLEETLOOM_INVENTORY": "/Users/YOU/.config/fleetloom/servers.json"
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
