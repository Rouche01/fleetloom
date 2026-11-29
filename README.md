# Fleetloom

Plain-English fleet awareness for SSH-reachable servers.

Fleetloom polls your hosts, summarizes health in human language, and recommends where to place new services — or whether you need another machine.

**Requirements:** hosts you can reach with local `ssh`, ideally running Docker (for container inventory/stats). **Tailscale is optional** — great for access + `discover`, but not required for `status` / `place`.

## Stack

- **Core / CLI:** Go (`cmd/fleetloom`, `internal/…`)
- **Cursor MCP:** thin TypeScript wrapper around the Go CLI’s `--json` output
- Placement stays **deterministic**; natural-language intent may later fill a structured `WorkloadRequest`, but never picks the host

## Status

Go core + CLI + Cursor MCP adapter are in place. See [docs/mcp.md](docs/mcp.md) and [`.cursor/plans/go-first_fleetloom_03423d2a.plan.md`](.cursor/plans/go-first_fleetloom_03423d2a.plan.md).

## Quick start

Requires **Go 1.22+**.

```bash
go test ./...
go run ./cmd/fleetloom version

# Packaged-style inventory bootstrap
go run ./cmd/fleetloom init                 # ~/.config/fleetloom/servers.json
# or in-repo: cp servers.example.json servers.json

# Poll fleet (needs working SSH)
go run ./cmd/fleetloom status -i servers.json
go run ./cmd/fleetloom status --json

# Placement from structured fields
go run ./cmd/fleetloom place -i servers.json \
  --name batch-worker \
  --tag cpu-heavy --tag internal-only \
  --min-ram-mb 2048 --min-disk-gb 20

go run ./cmd/fleetloom list-servers -i servers.json
go run ./cmd/fleetloom list-servers -i servers.json --live --json

# Optional: draft inventory from Tailscale (review before adopting)
go run ./cmd/fleetloom discover
go run ./cmd/fleetloom discover --write discovered.servers.json
```

## Server inventory

Fleetloom reads a typed JSON inventory of SSH hosts (`servers.json`).

Full field-by-field guide: [docs/inventory.md](docs/inventory.md).

## Interfaces

- **CLI:** `fleetloom status`, `fleetloom place`, `fleetloom list-servers`, `discover`, `init`
- **Cursor MCP:** `fleet_status`, `place_service`, `list_servers` — setup in [docs/mcp.md](docs/mcp.md)

## Design principles

- Central controller over SSH first (no agent on every host yet); Tailscale optional
- Deterministic capacity/placement rules first; optional natural-language inference only at the edge
- Thin product: do not reinvent Beszel/Netdata
