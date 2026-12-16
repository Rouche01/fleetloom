# Fleetloom

Your AI assistant knows your code. Now it knows your servers.

**Website:** [fleetloom.theemate.com](https://fleetloom.theemate.com) · **Docs:** [how it works](https://fleetloom.theemate.com/docs/how-it-works/) · [all docs](https://fleetloom.theemate.com/docs/) · **Feedback:** [Discussions](https://github.com/Rouche01/fleetloom/discussions/1)

Fleetloom is an MCP server and CLI. Ask Cursor, Claude, or any MCP client where a service should run, and Fleetloom checks your real hosts over SSH and answers with a named host and the reasons — or tells you that you need another machine. It also works on its own from the terminal. **AI explains. Fleetloom calculates:** the model never picks the host; recommendations come from deterministic checks, and the model only puts them into words.

**Requirements:** hosts you can reach with local `ssh`, ideally running Docker (**preferred** for placement and container stats). Opt-in **`runtime=systemd`** placement ranks hosts for host units (advisory checklist only — no remote `systemctl`). **Systemd `expectedUnits`** cover observe (drift, liveness, diagnose) after you install. **Tailscale is optional** — great for access + `discover`, but not required for `status` / `place`.

**Safety:** remote access is **read-only** (probe commands over `ssh`; nothing installed or uploaded). Details: [safety](https://fleetloom.theemate.com/docs/safety/).

### Demo

`fleetloom status` → ask Cursor where to deploy a real project (TokenLedger) → deterministic placement on the fleet:

<video src="site/public/assets/demo/demo.mp4" controls poster="site/public/assets/demo/demo-poster.jpg" width="720"></video>

[Watch the demo](site/public/assets/demo/demo.mp4) · [stills](site/public/assets/demo/)

## Stack

- **Core / CLI:** Go (`cmd/fleetloom`, `internal/…`)
- **MCP server:** thin TypeScript wrapper (`@fleetloom/mcp`) around the Go CLI’s `--json` output — works in Cursor, Claude Desktop/Code, VS Code, Windsurf, and other MCP clients
- Placement stays **deterministic**; natural-language intent may later fill a structured `WorkloadRequest`, but never picks the host

## Status

Go core + CLI + MCP adapter (`@fleetloom/mcp` on npm) are in place. Packaging: GitHub Releases, Homebrew, and npx. Site: [fleetloom.theemate.com](https://fleetloom.theemate.com). See [install](https://fleetloom.theemate.com/docs/install/) and [MCP](https://fleetloom.theemate.com/docs/mcp/). Maintainer release checklist: [docs/release.md](docs/release.md).

## Install

Full options (Homebrew, Release binary, `go install`): [install docs](https://fleetloom.theemate.com/docs/install/).

```bash
brew install --cask Rouche01/fleetloom/fleetloom
fleetloom status --demo   # bundled sample fleet, no SSH
fleetloom init            # ~/.config/fleetloom/servers.json — edit your hosts
fleetloom status          # needs working SSH to inventory hosts
```

### MCP server

Works with any MCP client. Fastest path in Cursor:

1. Install the CLI (above) and ensure `fleetloom` is on your `PATH`
2. Click **Add to Cursor**:

[![Add to Cursor](https://cursor.com/deeplink/mcp-install-dark.svg)](cursor://anysphere.cursor-deeplink/mcp/install?name=fleetloom&config=eyJjb21tYW5kIjoibnB4IiwiYXJncyI6WyIteSIsIkBmbGVldGxvb20vbWNwQDAuOC4wIl0sImVudiI6eyJGTEVFVExPT01fQklOIjoiZmxlZXRsb29tIiwiRkxFRVRMT09NX0lOVkVOVE9SWSI6In4vLmNvbmZpZy9mbGVldGxvb20vc2VydmVycy5qc29uIn19)

Claude Desktop, Claude Code, VS Code, Windsurf, and troubleshooting (`spawn npx ENOENT`): [MCP docs](https://fleetloom.theemate.com/docs/mcp/).

### Listings

[![Rouche01/fleetloom MCP server](https://glama.ai/mcp/servers/Rouche01/fleetloom/badges/score.svg)](https://glama.ai/mcp/servers/Rouche01/fleetloom)
[![Fleetloom MCP on mcprush](https://mcprush.com/badge/fleetloom-mcp/score.svg)](https://mcprush.com/to/fleetloom-mcp?ref=badge)
[![Fleetloom — listed on Serverdex](https://serverdex.io/brand/badge.svg)](https://serverdex.io/server/io-github-rouche01-fleetloom?utm_source=badge)

Browse tools and scores on [Glama](https://glama.ai/mcp/servers/Rouche01/fleetloom), [mcprush](https://mcprush.com/to/fleetloom-mcp), and [Serverdex](https://serverdex.io/server/io-github-rouche01-fleetloom), or try the server online with [MCP Inspector](https://glama.ai/mcp/inspector).

## Quick start

```bash
fleetloom init
# edit ~/.config/fleetloom/servers.json

fleetloom status
fleetloom status --json

fleetloom place \
  --name batch-worker \
  --tag cpu-heavy --tag internal-only \
  --min-ram-mb 2048 --min-disk-gb 20

# Opt-in systemd placement (demo fleet; no SSH / no remote enable)
# home-box has jobsync.service → anti-affinity + required internal-only may need a new host
fleetloom place --demo \
  --runtime systemd \
  --name relay-os-worker \
  --required-tag internal-only \
  --min-ram-mb 512 \
  --anti-affinity jobsync \
  --advise

fleetloom list-servers
fleetloom list-servers --live --json

# Optional: draft inventory from Tailscale (review before adopting)
fleetloom discover
fleetloom discover --write discovered.servers.json
```

From a repo checkout (dev):

```bash
go test ./...
go run ./cmd/fleetloom version
go run ./cmd/fleetloom init
go run ./cmd/fleetloom status -i servers.json
```

## Server inventory

Fleetloom reads a typed JSON inventory of SSH hosts (`servers.json`).

Full field-by-field guide: [inventory](https://fleetloom.theemate.com/docs/inventory/).

## Interfaces

- **CLI:** `fleetloom status`, `fleetloom place`, `fleetloom list-servers`, `discover`, `init` — [install](https://fleetloom.theemate.com/docs/install/)
- **MCP:** `npx -y @fleetloom/mcp@0.8.0` → status/place/doctor/maintenance/headroom/rebalance/advise-deploy and more — [MCP docs](https://fleetloom.theemate.com/docs/mcp/)

## Design principles

- Central controller over SSH first (no agent on every host yet); Tailscale optional
- Read-only remote probes — see [safety](https://fleetloom.theemate.com/docs/safety/)
- Deterministic capacity/placement rules first; optional natural-language inference only at the edge
- Thin product: do not reinvent Beszel/Netdata — optional Hub enrichment via `fleetloom telemetry login` ([telemetry](https://fleetloom.theemate.com/docs/telemetry/))
- Shared vocabulary: host, workload, drift, and related concepts are named in the [data model](https://fleetloom.theemate.com/docs/data-model/) (Go types remain the source of truth); JSON Schema + optional JSON-LD context in [`schemas/`](schemas/)
