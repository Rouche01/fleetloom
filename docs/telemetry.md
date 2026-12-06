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

Ambiguous or missing matches skip that host (`telemetry.unmap`, info) and keep SSH facts. See [inventory](inventory.md#telemetry).

## What enrichment changes

After each successful SSH poll, Fleetloom may overwrite load / memory / (root) disk fields from recent Hub `1m` samples (~15 minutes). Scoring helpers (`SustainedLoadPerCore`, placement rank, headroom) then use those values automatically.

Text surfaces mention provenance, e.g. `load5 from beszel 15m avg` on `host` / place reasons, and a short Hub note on `status` when any host was enriched.

## Fail-soft

| Situation | Behavior |
| --- | --- |
| No login / no Hub URL | Identical SSH-only behavior |
| Hub down / bad auth | SSH facts kept; soft `telemetry.hub` on reachable hosts |
| Unmapped host | SSH facts kept; soft `telemetry.unmap` |
| Dedicated `storageMount` (not `/`) | Disk fields stay from SSH; load/memory may still enrich |

Secrets never appear in snapshot cache or JSON provenance—only non-secret `provider` / `systemId` / window / sample count.

## Observed provenance

When enrichment succeeds, `HostFacts.telemetry` records `{ provider, systemId, window, samples }`.

See also [safety](safety.md) and [data model](data-model.md).
