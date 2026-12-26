# Fleetloom

**Ask your AI assistant where a service should run, or why a server is broken. Fleetloom checks your real hosts over SSH and answers with facts, not guesses.**

<p align="center">
  <img src="site/public/assets/demo/hero.gif" alt="Asking Cursor where to deploy a project; Fleetloom answers with a named host and the reasons" width="720">
</p>

<p align="center">
  <a href="site/public/assets/demo/demo.mp4">Watch the 46s demo</a> ·
  <a href="https://fleetloom.theemate.com">Website</a> ·
  <a href="https://fleetloom.theemate.com/docs/">Docs</a> ·
  <a href="https://github.com/Rouche01/fleetloom/discussions/1">Feedback</a>
</p>

**AI explains. Fleetloom calculates.** The model never picks the host or reads your raw logs. Fleetloom polls your servers read-only, runs deterministic checks in Go, and hands the model the result to put into words. If nothing fits, it tells you that you need another machine.

## Try it in 30 seconds (no servers, no SSH)

```bash
brew install --cask Rouche01/fleetloom/fleetloom

fleetloom status --demo            # a sample 2-host fleet
fleetloom place --demo             # where should a sample workload run?
fleetloom diagnose vps-1 --demo    # why is the sample VPS unhappy?
```

## What it answers

You have a handful of boxes (a homelab, a few VPSes, some machines on Tailscale) and you keep asking:

| Question | Command | What you get |
| --- | --- | --- |
| *Where should this new service run?* | `fleetloom place` | A ranked host with reasons, rejected hosts with why, or "you need another server" |
| *Do I have room for one more Postgres?* | `fleetloom headroom` | Capacity above your floors, per host and per tag, plus next-server sizing when tight |
| *Why does this host look broken?* | `fleetloom diagnose <host>` | Redacted findings from recent logs: OOM kills, full disks, restart loops, expired TLS, and more |
| *What's actually running where?* | `fleetloom status` | Pressure, drift from what you declared, and policy violations across the fleet |

All of these work from the terminal or from your AI assistant over MCP.

## Diagnose: "why is this host broken?"

When a service falls over, you usually SSH in and work through `journalctl`, `dmesg` and `docker logs` by hand. `fleetloom diagnose` does that pass for you:

```bash
fleetloom diagnose vps-1               # last 6h
fleetloom diagnose vps-1 --since 12h   # up to 72h
```

- **Pulls a capped, time-boxed slice** of the journal, kernel log, unhealthy containers' logs and your declared systemd units
- **Matches a fixed signature catalog** in Go: `oom-kill`, `disk-full`, `restart-loop`, `tls-error`, `conn-refused`, `segfault`, `auth-failure`, and others
- **Redacts secrets** before anything leaves the command. There is no flag to turn redaction off.
- **Suggests fixes** like a copy-pasteable `systemctl restart …`, but never runs them

In the demo, a single run on `vps-1` shows that Postgres was OOM-killed, Docker ran out of disk, the Postgres container restarted 9 times, and Caddy's TLS certificate had expired. Ask *"why is vps-1 unhealthy?"* in Cursor and the assistant explains those findings without ever seeing a raw log line.

Empty findings mean no known signature matched. They don't mean the host is healthy. [Diagnose docs](https://fleetloom.theemate.com/docs/diagnose/)

## Why you can trust the answers

- **Deterministic:** the same fleet and the same request give the same answer. No LLM picks anything.
- **Read-only:** probe commands run over your existing `ssh`. Nothing is installed, uploaded, restarted or changed. [Exactly what runs](https://fleetloom.theemate.com/docs/safety/)
- **No agents:** one CLI on your machine plus your SSH config. Tailscale is optional.
- **Honest about gaps:** if a probe fails (no Docker access, a bad mount), the host shows as *degraded* with a fix hint instead of looking healthy.

## Use it from your AI assistant

Works with Cursor, Claude Desktop, Claude Code, VS Code, Windsurf and any other MCP client.

1. Install the CLI (above) and make sure `fleetloom` is on your `PATH`
2. In Cursor, click:

[![Add to Cursor](https://cursor.com/deeplink/mcp-install-dark.svg)](cursor://anysphere.cursor-deeplink/mcp/install?name=fleetloom&config=eyJjb21tYW5kIjoibnB4IiwiYXJncyI6WyIteSIsIkBmbGVldGxvb20vbWNwQDAuMTAuMCJdLCJlbnYiOnsiRkxFRVRMT09NX0JJTiI6ImZsZWV0bG9vbSIsIkZMRUVUTE9PTV9JTlZFTlRPUlkiOiJ+Ly5jb25maWcvZmxlZXRsb29tL3NlcnZlcnMuanNvbiJ9fQ==)

Or add it manually:

```bash
npx -y @fleetloom/mcp@0.10.0
```

Then ask things like *"Where should I deploy this project?"*, *"Do I have headroom for another Postgres?"* or *"Why is vps-1 unhealthy?"*

Cursor plugin packaging lives in [`.cursor-plugin/plugin.json`](.cursor-plugin/plugin.json) and root [`mcp.json`](mcp.json). The plugin starts `@fleetloom/mcp@0.10.0`; the Go CLI must already be installed. MCP usage counts are on by default and send only tool name, adapter version, client name/version, OS, and a failure flag. Opt out with `FLEETLOOM_MCP_ANALYTICS=0`. The CLI does not report usage.

Other clients and troubleshooting (`spawn npx ENOENT`): [MCP docs](https://fleetloom.theemate.com/docs/mcp/)

## Use your own servers

```bash
fleetloom init       # creates ~/.config/fleetloom/servers.json
                     # add each host's SSH alias, a few tags, expected services
fleetloom doctor     # checks SSH, tools and Docker permissions
fleetloom status     # live inventory
```

On Tailscale? `fleetloom discover --write discovered.servers.json` drafts the inventory for you to review.

Then place a workload:

```bash
fleetloom place --name batch-worker --min-ram-mb 2048 --min-disk-gb 20 --tag internal-only
fleetloom place --preset nextcloud
```

Field-by-field guide: [inventory](https://fleetloom.theemate.com/docs/inventory/) · Other install options (release binary, `go install`): [install](https://fleetloom.theemate.com/docs/install/)

## Already run Beszel? Use its history (optional)

An SSH poll is one moment in time. If you run a [Beszel](https://beszel.dev) Hub, Fleetloom can replace load, memory and disk readings with roughly 15-minute averages from the Hub, so `place` and `headroom` aren't thrown off by a momentary spike.

```bash
fleetloom telemetry login    # verifies the Hub, stores creds locally (0600)
fleetloom telemetry map      # matches your inventory to Hub systems
fleetloom place --preset nextcloud
# → reasons show provenance, e.g. "load5 from beszel 15m avg"
```

- **Off by default.** Without a Hub, behavior is identical (SSH only).
- **Talks only to the Hub API**, never to Beszel agents on your hosts.
- **Fails soft.** If the Hub is down or a host is unmapped, Fleetloom keeps its SSH readings and tells you.
- **Works over MCP** with the same login; no Hub password goes in `mcp.json`.

Beszel is the first provider. [Telemetry docs](https://fleetloom.theemate.com/docs/telemetry/)

## More commands

| You want to… | Run |
| --- | --- |
| Deep-dive one host | `fleetloom host <id>` |
| Find a service by name, image, Compose project or port | `fleetloom find <query>` |
| Compare hosts side by side | `fleetloom compare a b …` |
| Plan several workloads at once | `fleetloom place --plan file.json` |
| Get a deploy checklist (proxy, stack, memory) | `fleetloom advise-deploy …` |
| Relieve a stressed host (advisory only) | `fleetloom rebalance` |
| Pending reboots, kernel updates, failed units | `fleetloom maintenance` |
| Enrich polls with Beszel history (optional) | `fleetloom telemetry login` |

Docker is the default runtime. systemd placement is opt-in with `--runtime systemd`. Full table: [how it works](https://fleetloom.theemate.com/docs/how-it-works/)

## Listings

[![Rouche01/fleetloom MCP server](https://glama.ai/mcp/servers/Rouche01/fleetloom/badges/score.svg)](https://glama.ai/mcp/servers/Rouche01/fleetloom)
[![Fleetloom MCP on mcprush](https://mcprush.com/badge/fleetloom-mcp/score.svg)](https://mcprush.com/to/fleetloom-mcp?ref=badge)
[![Fleetloom — listed on Serverdex](https://serverdex.io/brand/badge.svg)](https://serverdex.io/server/io-github-rouche01-fleetloom?utm_source=badge)

## Design principles

- Central CLI over SSH first, with no agent on every host; Tailscale optional
- Read-only remote probes ([safety](https://fleetloom.theemate.com/docs/safety/))
- Deterministic rules first; natural language only at the edges
- Thin product: doesn't reinvent Beszel or Netdata, and can optionally enrich from a Beszel Hub ([telemetry](https://fleetloom.theemate.com/docs/telemetry/))
- Shared vocabulary for hosts, workloads and drift in the [data model](https://fleetloom.theemate.com/docs/data-model/); JSON Schema and JSON-LD in [`schemas/`](schemas/)

## Contributing

Go core (`cmd/fleetloom`, `internal/…`) with a thin TypeScript MCP wrapper (`adapters/mcp-ts`) around the CLI's `--json` output.

```bash
go test ./...
go run ./cmd/fleetloom status --demo
```

Ideas, bugs and "it didn't work on my setup" reports are all welcome in [Discussions](https://github.com/Rouche01/fleetloom/discussions/1). Maintainer release checklist: [docs/release.md](docs/release.md)

MIT licensed.