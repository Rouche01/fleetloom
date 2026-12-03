# What Fleetloom runs on your hosts

Fleetloom is **read-only** on remote hosts. It never installs packages, never uploads binaries or configs, never reboots, and never starts/stops containers or systemd units. Placement, rebalance, advise-deploy, and maintenance are **advisory** — they print recommendations; you apply changes yourself.

## How it connects

- Runs on **your machine** (CLI or `@fleetloom/mcp`).
- Reaches hosts with the system **`ssh`** binary (`BatchMode`, short connect timeout), so your `~/.ssh/config`, keys, VPN, and Tailscale setup apply.
- Inventory can name an SSH alias or user@host; identity files stay local (sanitized inventory never echoes key paths).

## What a poll executes

Each capacity poll is typically **one SSH session** that runs a fail-soft shell script (`internal/collect/script.go`). Commands are probes only. Roughly:

| Area | Examples (remote) |
| --- | --- |
| Identity / load | `hostname`, `uptime`, `nproc`, `cat /proc/uptime` |
| Memory / disk | `free -b`, `cat /proc/pressure/memory`, `df -P` (excluding tmpfs/overlay/…) |
| Maintenance signals | `/var/run/reboot-required` (+ `.pkgs`), `uname -r`, `/boot/vmlinuz-*`, `needrestart -b` if present, `systemctl --failed` |
| Ports / GPU | `ss -tlnH`, optional `nvidia-smi` query |
| Docker (optional) | `docker ps`, `docker stats --no-stream`, `docker network ls`, light `docker inspect` for networks / Compose labels |
| Tailscale (optional) | `tailscale serve status` (presence only) |

`fleetloom doctor` uses a smaller probe (`free`/`df`/`nproc`/`docker` availability and format checks). Missing tools degrade collection; they are not installed.

Source of truth for the exact remote script: [`internal/collect/script.go`](../internal/collect/script.go).

## What never happens over SSH

- No `apt`/`dnf`/`brew` installs
- No file uploads (`scp`/`rsync` of Fleetloom itself)
- No `docker run` / `compose up` / restarts
- No `systemctl start|stop|restart` or reboots
- No writes under `/etc`, stack dirs, or data volumes

## What stays on your machine

- **No telemetry.** Fleetloom does not phone home, and the CLI makes no network calls of its own. The only outbound connections are the SSH sessions you configured.
- **Local files only.** Your inventory lives in `~/.config/fleetloom/` (or wherever you point `-i`). A short-lived snapshot cache lives in `~/.cache/fleetloom/` (files are `0600`, 30-second TTL, keyed by your host list). Pass `--no-cache` to skip it, or delete the folder any time. See [snapshot caching](how-it-works.md#snapshot-caching).
- **Nothing is installed remotely.** The probe script is sent as the SSH command itself and writes no files on the host.

## What the LLM can and can't see

When you use the [MCP adapter](mcp.md), your AI client sees the tool results Fleetloom returns: host IDs, tags, capacity numbers, container and service names. SSH key paths and credentials are never included. The model only fills in a placement request; the CLI decides the host. See [how LLMs fit](how-it-works.md#where-llms-fit).

If container or host names are sensitive, review which MCP client and model you connect, as you would for any tool that returns infrastructure details.

## Limiting what Fleetloom can do

Since it uses plain `ssh`, you can enforce limits on the server side too:

- Create a dedicated user for Fleetloom with only the access the probes need (read `/proc`, `df`, and optionally Docker socket access).
- Add `restrict` and `from="..."` options to that user's `authorized_keys` entry to block forwarding and limit where the key can be used from.
- Read the [probe script](../internal/collect/script.go) before first use. It is short, and every command in it is a read.

Host keys: Fleetloom connects with `StrictHostKeyChecking=accept-new`, so the first connection to an unknown host trusts and records its key, and later changes are rejected. Pre-populate `~/.ssh/known_hosts` if you want to verify keys yourself before the first poll.

## Trust checklist

1. Prefer least-privilege SSH users that can still read the facts you care about (often root or a docker-capable user on homelab boxes).
2. Use `fleetloom doctor` to see reachability and tooling gaps before relying on placement.
3. Treat CLI/MCP output as advice — review before you change a host.

See also: [inventory](inventory.md), [install](install.md), [MCP](mcp.md).
