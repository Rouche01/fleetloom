---
name: Fleetloom
overview: Build Fleetloom, a central core that polls Tailscale-connected servers, summarizes fleet health in plain language, and recommends placement for new workloads. Expose it first as a CLI, then as a Cursor MCP so the agent can call the same tools in chat.
todos:
  - id: inventory-model
    content: Define a server inventory/config format using Tailscale/SSH aliases, tags, and optional resource constraints.
    status: completed
  - id: status-collector
    content: Build an SSH-based collector that gathers host facts and Docker stats from each server in parallel.
    status: pending
  - id: placement-engine
    content: Implement a rules-based scorer that ranks servers for a proposed workload and explains the decision.
    status: pending
  - id: core-api
    content: Extract shared core functions for fleet status and placement so both CLI and MCP can call the same logic.
    status: pending
  - id: cli-summary
    content: Add a small `fleetloom` CLI with `status` and `place` commands that outputs concise human-readable summaries.
    status: pending
  - id: mcp-server
    content: Add a Cursor MCP server that exposes tools like fleet_status, place_service, and list_servers over the same core.
    status: pending
  - id: future-llm-layer
    content: Optionally add an LLM summarization layer later, fed by structured facts rather than raw shell output.
    status: pending
isProject: false
---

# Build Fleetloom

## Goal
Create **Fleetloom**, a small central service that can:
- collect resource and service status from all your Tailscale-connected servers
- produce a plain-English "state of affairs" summary
- answer placement questions like "where should I deploy X?"
- tell you when your current fleet likely needs another machine
- be usable both from a CLI and from Cursor via MCP

## Existing Alternatives
Pieces of this already exist, but not as one small Tailscale-native advisor for a personal Compose fleet.

Closest categories:
- **Monitoring dashboards**: Beszel, Netdata, Homarr, Grafana. Great for metrics and alerts. Weak at “where should I put this new service?” in plain English.
- **Self-host PaaS / orchestrators**: Coolify, CapRover, Portainer, Docker Swarm placement. Good at deploying or scheduling. Weak at conversational capacity advice across independent servers.
- **Capacity planners**: Servel (Swarm-focused), Kubernetes advisors like Wave / GKE Compute Advisor. Closest to the recommendation logic, but aimed at clusters, not a few independent VPS hosts with Compose apps.
- **Homelab MCP stacks**: Homelab MCP, Proxmox MCP, Tailscale MCP, Netdata MCP, Swarm Fleet MCP. Useful for agents to query infra. Rarely include a placement recommender that says “put X on server B, or buy a new box.”

What appears missing as a single product:
- poll a small Tailscale fleet of independent Docker hosts
- explain the fleet in plain language
- recommend the best host for a proposed workload
- say when you likely need another machine
- expose that as both CLI and Cursor MCP

Conclusion: build Fleetloom thin. Reuse Beszel/metrics where possible later; do not reinvent a full monitoring platform.

## Recommended First Version
Start with a **central controller** that runs from one place and connects to each server over Tailscale + SSH.

Why this first:
- no daemon to install on every server
- uses the access pattern you already have (`ssh` / `scp` / Tailscale hostnames)
- easier to debug and safer than pushing agents everywhere immediately
- can grow into per-server agents later if needed

## Interfaces
Yes, Fleetloom can also be an MCP. Best design is one shared core with two thin adapters:

1. **CLI** (`fleetloom`) for direct terminal use
2. **MCP server** for Cursor chat / agent tooling

Recommended MCP tools:
- `fleet_status` — return a plain-English fleet summary plus structured facts
- `place_service` — recommend the best server for a described workload
- `list_servers` — list known servers, tags, and last-known capacity
- optional later: `server_detail`, `needs_new_server`

Recommended order:
1. build collector + analyzer + summarizer core
2. expose CLI first so you can validate results quickly
3. wrap the same core as an MCP so Cursor can call it in chat

## Architecture
```mermaid
flowchart LR
  user[UserCLI] --> cliAdapter[FleetloomCLI]
  cursor[CursorChat] --> mcpAdapter[FleetloomMCP]
  cliAdapter --> core[FleetloomCore]
  mcpAdapter --> core
  core --> inventory[ServerInventory]
  core --> collector[StatusCollector]
  core --> analyzer[CapacityAnalyzer]
  core --> summarizer[SummaryEngine]
  inventory --> sovg1[sovg-1]
  inventory --> server2[OtherServers]
  collector --> sshExec[SSHOverTailscale]
  sshExec --> sovg1
  sshExec --> server2
  collector --> metrics[DockerStatsAndSystemFacts]
  metrics --> analyzer
  analyzer --> summarizer
```

## Data The Service Should Gather
For each server:
- hostname / Tailscale name
- CPU load and core count
- total / used / available memory
- swap status
- disk total / free / percent used
- Docker container list
- per-container CPU / memory stats
- public service inventory you care about (Vaultwarden, Nextcloud, Stirling PDF, Beszel, etc.)
- optional tags: `storage-heavy`, `cpu-heavy`, `public-apps`, `internal-only`

Use lightweight SSH commands first, for example:
- `free -h`
- `df -h`
- `docker ps`
- `docker stats --no-stream`
- `uptime`
- optional `tailscale status --json` if available on the controller or targets

## Recommendation Logic
Implement a simple rules engine first, not an LLM-first system.

Examples:
- reject a server if disk free is below a threshold
- penalize servers already running memory-heavy apps like Nextcloud or Stirling PDF
- prefer servers with the most available RAM for stateful apps
- prefer servers with the most free disk for storage-heavy apps
- mark a new server as advisable when no machine meets minimum headroom thresholds

This should output:
- a ranked list of candidate servers
- a short explanation in plain English
- a confidence / constraints note

## Human Summary Output
Support two high-value commands / MCP tools first:
- `fleetloom status` / `fleet_status`
  - returns a short fleet summary like "Sovg-1 is healthy, memory headroom is comfortable, Stirling PDF is the heaviest service, no host is under immediate pressure."
- `fleetloom place` / `place_service`
  - returns a recommendation like "Deploy Nextcloud to server B, not sovg-1, because sovg-1 already hosts two memory-sensitive apps and has less disk headroom."

## Repo Decision
Fleetloom lives in its own repo (`fleetloom`), separate from the `private-tools` ops monorepo.

Why separate:
- `private-tools` is an ops/deploy repo for your personal stacks (`vault`, `pdfs`, `cloud`, `beszel-agent`)
- Fleetloom is a reusable product: CLI + MCP + placement logic
- cleaner release/versioning, MCP packaging, and possible open-sourcing later
- avoids mixing secrets-heavy compose configs with a general-purpose tool

Why not start here permanently:
- this repo already contains `.env`, runtime data patterns, and host-specific deploy paths
- Fleetloom should take a server inventory config, not assume it lives beside your apps

This repository is the home for Fleetloom.

Recommended layout (Go-first):
- `cmd/fleetloom/` CLI entrypoint
- `internal/inventory|collect|place|summarize|app/` shared core
- `adapters/mcp-ts/` thin Cursor MCP wrapper later
- `servers.example.json` / `testdata/`
- `README.md` with Tailscale/SSH setup and Cursor MCP wiring

## Implementation Notes
- Use a typed config file listing servers, SSH host aliases, and server tags.
- Reuse your existing SSH aliases like `sovg-1` instead of hardcoding IPs.
- Cache one poll result briefly so repeated questions do not hammer servers.
- Start with deterministic summaries; add LLM phrasing later only as a presentation layer.
- Keep secrets out of git; use env vars for any model/API integration.
- MCP should return both structured JSON and a short human summary so Cursor can reason and still speak plainly.
- Wire the MCP into Cursor via `~/.cursor/mcp.json` or project MCP config once the server is stable.

## Stretch Goals Later
- web dashboard
- historical trend snapshots
- deploy readiness score per server
- "what changed since yesterday" summaries
- optional local server-side mini-agent for richer metrics
- integration with compose folders in this repo to understand expected app footprints
