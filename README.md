# Fleetloom

Plain-English fleet awareness for your Tailscale-connected servers.

Fleetloom polls your hosts, summarizes health in human language, and recommends where to place new services — or whether you need another machine.

## Planned interfaces

- **CLI:** `fleetloom status`, `fleetloom place "..."`
- **Cursor MCP:** `fleet_status`, `place_service`, `list_servers`

## Status

Early planning. See [`.cursor/plans/fleetloom.plan.md`](.cursor/plans/fleetloom.plan.md).

## Design principles

- Central controller over Tailscale + SSH first (no agent on every host yet)
- Deterministic capacity/placement rules first; optional LLM phrasing later
- Thin product: do not reinvent Beszel/Netdata
