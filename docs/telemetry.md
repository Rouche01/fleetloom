# Optional telemetry enrichment

Fleetloom stays **agentless by default**: SSH polls are enough. When a metrics Hub is configured, Fleetloom can **enrich** the same live `HostFacts` used by `place` / headroom with short historical windows (load, memory, disk)—without talking to host agents directly.

## Enable a Hub (login)

Preferred path (Homebrew / everyday CLI):

```bash
fleetloom telemetry login
# optional: --provider beszel  (v1 has only Beszel; no chooser when only one provider)
# optional: --url --email --password for non-interactive use
```

This verifies Hub auth and writes `~/.config/fleetloom/telemetry.beszel.json` with mode **0600**.

```bash
fleetloom telemetry status   # configured or off (never prints the password)
fleetloom telemetry logout   # delete the creds file
```

**MCP:** the Go CLI reads the same creds file — you do **not** need the Hub password in `mcp.json`. Optional env overrides still work for CI.

| Env override | Role |
| --- | --- |
| `FLEETLOOM_BESZEL_URL` | Hub base URL |
| `FLEETLOOM_BESZEL_EMAIL` | PocketBase user email |
| `FLEETLOOM_BESZEL_PASSWORD` | PocketBase user password |

Env wins over the file per field. If no URL is available from file or env, telemetry stays off (SSH-only behavior unchanged).

## Inventory mapping (declared)

Per host, optional provider-tagged block (no secrets):

```json
"telemetry": { "provider": "beszel", "system": "home" }
```

| Field | Meaning |
| --- | --- |
| `provider` | Metrics backend id. v1 accepts `beszel` only. |
| `system` | Provider-native system id or name. Optional; when omitted, a configured Hub may auto-match inventory `id` / `name`. |

See also [inventory](inventory.md#telemetry) and [safety](safety.md).

## Observed provenance

When enrichment succeeds, `HostFacts.telemetry` records non-secret provenance (`provider`, `systemId`, window, sample count). Unreachable Hub or unmapped hosts keep SSH facts and may add a soft `collectionIssues` entry.

Enrichment merge into `status` / `place` lands in a follow-up step; login + creds are enough to configure the Hub today.
