# Diagnose: on-demand log insights

Fleetloom answers *what* (capacity, drift, placement). **Diagnose** answers *why* for one host: an OOM kill, a full disk, a restart loop, TLS failures, and similar.

It pulls a **capped, time-boxed** slice of logs over SSH, matches a fixed signature catalog in Go, **redacts** secrets, and returns compact findings. The LLM (via MCP) can explain those findings — it never gets a raw log dump.

```bash
fleetloom diagnose vps-1
fleetloom diagnose vps-1 --since 12h --json
fleetloom diagnose vps-1 --demo    # bundled fixture, no SSH
```

MCP: `diagnose_host` (tool) and `diagnose_review` (prompt). Requires CLI **≥ v0.3.0**.

## What it pulls

A **separate** SSH session from the normal status poll (`internal/diagnose`, not the capacity script):

| Section | Source |
| --- | --- |
| Journal | `journalctl -o short-iso -p warning --since …` (capped) |
| SSH auth counts | `journalctl -u ssh/sshd -p info` → hour buckets only (no samples) |
| Kernel | `journalctl -k` or `dmesg -T` fallback (capped) |
| Docker | For unhealthy containers only: `RestartCount` + `docker logs --timestamps` (capped per container) |
| Expected units | For inventory `expectedUnits` only: `journalctl -u <unit>` (capped per unit) |

Defaults: **6h** window (max **72h**), up to **10** unhealthy containers and **10** declared units. Names are validated before they enter the script. The remote script always ends with `exit 0`.

Exact builder: [`internal/diagnose/script.go`](../internal/diagnose/script.go). Safety notes: [safety](safety.md#diagnose-on-demand-logs).

## What you get

- **Findings** — id, severity, title, count, first/last seen, sources, up to 3 **redacted** samples, hint (optional `unit`)
- **Actions** — advisory `restart-unit` rows with copy-pasteable `systemctl restart …` when findings/drift warrant it (never executed remotely)
- **Other warnings** — unmatched lines as counts (top units/containers), no raw text
- **Issues** — permissions, missing tools, truncation (counts are then lower bounds)
- **Context** — snapshot capacity: memory, disk, sustained load + load1/load5 per core, failed units, containers/units diagnosed

Signatures in v1 include: `oom-kill`, `disk-full`, `io-error`, `segfault`, `restart-loop`, `unit-failed`, `tls-error`, `conn-refused`, `conn-reset`, `permission-denied`, `auth-failure`, plus inventory-driven `inventory-log-match` / `unit-active-silent` (generic ids only — declare app log prefixes on `expectedUnits[].diagnose`, not app-named catalog entries).

Empty findings mean **no signature matched**, not “the host is healthy.” Liveness drift may still show on `status`/`host` even when diagnose is empty. Use `fleetloom host` / `status` / `maintenance` for capacity and maintenance.

## What it never does

- Continuous listening or a log store (`~/.cache/fleetloom` is never used for logs)
- Raw-log output or a flag to disable redaction
- Fleet-wide diagnose (planned later)
- Arbitrary units, paths, or LLM-scaffolded remote commands

## Related

- [Safety](safety.md) — what runs over SSH
- [MCP](mcp.md) — `diagnose_host` / `diagnose_review`
- [How it works](how-it-works.md) — command table
