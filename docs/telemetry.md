# Optional telemetry enrichment

Fleetloom stays **agentless by default**: SSH polls are enough. When a metrics Hub is configured, Fleetloom can **enrich** the same live `HostFacts` used by `place` / headroom with short historical windows (load, memory, disk)—without talking to host agents directly.

## Status

This page is a stub for the Beszel Hub enrichment track. Full enablement (env vars, mapping rules, fail-soft behavior) lands with the enrichment client and app wire-up.

## Inventory mapping (declared)

Per host, optional provider-tagged block (no secrets):

```json
"telemetry": { "provider": "beszel", "system": "home" }
```

| Field | Meaning |
| --- | --- |
| `provider` | Metrics backend id. v1 accepts `beszel` only. |
| `system` | Provider-native system id or name. Optional; when omitted, a configured Hub may auto-match inventory `id` / `name`. |

Hub URL and credentials stay in environment variables (never in `servers.json`). See also [inventory](inventory.md#telemetry) and [safety](safety.md).

## Observed provenance

When enrichment succeeds, `HostFacts.telemetry` records non-secret provenance (`provider`, `systemId`, window, sample count). Unreachable Hub or unmapped hosts keep SSH facts and may add a soft `collectionIssues` entry.
