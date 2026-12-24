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

## Discover units (on-demand listing)

`fleetloom discover units` / MCP `list_host_units` opens a **separate** SSH session when you ask. It lists enabled/running units via `systemctl list-unit-files` / `list-units` plus `systemctl show` for `FragmentPath`, `Description`, and `Documentation` (read-only). Default scope prefers operator/custom paths; `--scope system` is observation only. MCP never runs `--apply`; only the CLI merges suggested units into local `servers.json` after review. Discovery does not create status drift by itself — only inventory `expectedUnits` do.

## Diagnose (on-demand logs)

`fleetloom diagnose` / MCP `diagnose_host` opens a **second**, separate SSH session only when you ask. It does not run on every `status` poll.

| Area | Remote commands (approx.) |
| --- | --- |
| Journal | `journalctl --no-pager -q -o short-iso -p warning --since …` (size-capped) |
| SSH auth | `journalctl … -u ssh -u sshd -p info` → **counts per hour only** (no password/username samples) |
| Kernel | `journalctl -k` or `dmesg -T --level=err,warn` fallback (size-capped) |
| Docker | For unhealthy containers only: `docker inspect` (`RestartCount`) + `docker logs --since … --timestamps` (size-capped) |
| Expected units | Inventory `expectedUnits` only: `journalctl -u <unit>` (size-capped per unit) |

Caps (order of magnitude): journal ~1 MiB, kernel ~256 KiB, ~64 KiB per container/unit; Go also caps total stdout (~3 MiB). Window default **6h**, max **72h**. Up to **10** containers and **10** units.

**Redaction** is always on before CLI JSON or MCP output leaves Go: tokens, `password=`/`secret=`/API keys, `Authorization`/`Cookie` headers, URL/DSN credentials, JWTs, AWS keys, PEM private keys, emails, IPs, and sshd usernames. The model sees **findings** (titles, counts, hints, redacted samples) and advisory **actions** (e.g. copy-pasteable `systemctl restart …`) — not raw logs. Fleetloom never runs those restarts over SSH.

**Never stored:** diagnose log pulls are not written under `~/.cache/fleetloom` (that cache is for capacity snapshots only).

Source of truth: [`internal/diagnose/script.go`](../internal/diagnose/script.go). User guide: [diagnose](diagnose.md).

## What never happens over SSH

- No `apt`/`dnf`/`brew` installs
- No file uploads (`scp`/`rsync` of Fleetloom itself)
- No `docker run` / `compose up` / restarts
- No `systemctl start|stop|restart|enable|disable` or reboots
- No writing or uploading unit files / drop-ins
- No writes under `/etc`, stack dirs, or data volumes

### Systemd placement is advisory only

`place` / `advise-deploy` with `runtime=systemd` ranks hosts and prints a checklist (suggested unit name, ports, `expectedUnits` snippet). Docker remains the **default** placement path. Fleetloom does **not** install binaries, write unit files, or enable units remotely. After you install on the host yourself, declare the unit in inventory `expectedUnits` so status/drift/liveness/diagnose can observe it — same confirm-before-write posture as `discover units --apply`.

## What stays on your machine

- **CLI stays local.** The Go CLI does not report usage. Outbound connections from the CLI are the SSH sessions you configured, plus an **optional** read-only HTTP call to a metrics Hub you configure (Beszel) for historical enrichment. If Hub env/login is unset, CLI behavior stays SSH-only. See [telemetry](telemetry.md).
- **MCP usage counts.** `@fleetloom/mcp` sends PostHog a `$mcp_tool_call` event with the tool name, MCP package version, MCP client name/version, OS platform, and whether the call failed. That shows how often each tool is used and from which client. It does **not** send tool arguments, results, inventory, host names, logs, IP-based location, or conversation text. Opt out with `FLEETLOOM_MCP_ANALYTICS=0`. See [MCP](mcp.md).
- **Local files only.** Your inventory lives in `~/.config/fleetloom/` (or wherever you point `-i`). Optional Hub credentials from `fleetloom telemetry login` live there too (`telemetry.beszel.json`, mode `0600`)—never in `servers.json`. A short-lived snapshot cache lives in `~/.cache/fleetloom/` (files are `0600`, 30-second TTL, keyed by your host list; no Hub passwords). Pass `--no-cache` to skip it, or delete the folder any time. See [snapshot caching](how-it-works.md#snapshot-caching).
- **Nothing is installed remotely.** The probe script is sent as the SSH command itself and writes no files on the host. Fleetloom never talks to Beszel agents on hosts—only the Hub API you point at.

## What the LLM can and can't see

When you use the [MCP adapter](mcp.md), your AI client sees the tool results Fleetloom returns: host IDs, tags, capacity numbers, container and service names, and (for `diagnose_host`) **redacted** log findings. SSH key paths, credentials, and raw log streams are never included. The model only fills in a placement request or narrates diagnose findings; the CLI decides hosts and signatures. See [how LLMs fit](how-it-works.md#where-llms-fit).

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

See also: [diagnose](diagnose.md), [telemetry](telemetry.md), [inventory](inventory.md), [install](install.md), [MCP](mcp.md).
