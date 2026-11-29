# Fleetloom

Plain-English fleet awareness for your Tailscale-connected servers.

Fleetloom polls your hosts, summarizes health in human language, and recommends where to place new services — or whether you need another machine.

## Stack

- **Core / CLI:** Go (`cmd/fleetloom`, `internal/…`)
- **Cursor MCP (later):** thin TypeScript wrapper around the Go CLI’s `--json` output
- Placement stays **deterministic**; natural-language intent may later fill a structured `WorkloadRequest`, but never picks the host

## Status

Go core + CLI are in place. Cursor MCP wrapper is next. See [`.cursor/plans/go-first_fleetloom_03423d2a.plan.md`](.cursor/plans/go-first_fleetloom_03423d2a.plan.md).

## Quick start

Requires **Go 1.22+**.

```bash
cp servers.example.json servers.json   # edit hosts / SSH aliases
go test ./...
go run ./cmd/fleetloom version

# Poll fleet (needs working SSH aliases)
go run ./cmd/fleetloom status --inventory servers.json
go run ./cmd/fleetloom status --json

# Placement from structured fields
go run ./cmd/fleetloom place \
  --name batch-worker \
  --tag cpu-heavy --tag internal-only \
  --min-ram-mb 2048 --min-disk-gb 20

go run ./cmd/fleetloom list-servers
go run ./cmd/fleetloom list-servers --live --json
```

## Server inventory

Fleetloom reads a typed JSON inventory of Tailscale/SSH hosts. Load/validate with `inventory.Load` / `inventory.Parse` in `internal/inventory`.

| Field | Purpose |
| --- | --- |
| `defaults.sshUser` / `defaults.sshPort` | Applied when a server omits them |
| `defaults.constraints` | Fleet-wide headroom thresholds |
| `servers[].id` | Stable id (often the SSH alias) |
| `servers[].ssh.host` | SSH config Host / Tailscale name — prefer aliases over IPs |
| `servers[].tags` | `storage-heavy`, `cpu-heavy`, `memory-heavy`, `public-apps`, `internal-only` |
| `servers[].expectedServices` | Known apps for placement hints (not live discovery) |
| `servers[].constraints` | Per-host overrides of defaults |
| `servers[].enabled` | Set `false` to skip polling |

## Planned interfaces

- **CLI:** `fleetloom status`, `fleetloom place`, `fleetloom list-servers`
- **Cursor MCP:** `fleet_status`, `place_service`, `list_servers`

## Design principles

- Central controller over Tailscale + SSH first (no agent on every host yet)
- Deterministic capacity/placement rules first; optional natural-language inference only at the edge
- Thin product: do not reinvent Beszel/Netdata
