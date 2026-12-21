# Agent Guidance for Fleetloom

## What Fleetloom is

Fleetloom is a **deterministic, read-only fleet intelligence CLI** for people who run a few servers (homelab, VPSes, Tailscale machines).

- **No LLM picks hosts or diagnoses failures.** The Go core polls your servers over plain SSH, runs deterministic checks against live facts, and hands the model a structured result to summarize. The same fleet and request always produce the same answer.
- **Read-only probes.** Fleetloom never installs agents, uploads files, restarts services, mutates configuration, or runs shell commands that change state. Every remote command is visible in the source code in `internal/collect/`, `internal/discover/`, etc.
- **Two layers:**
  1. A Go CLI in `cmd/fleetloom/` and `internal/` that does all the real work.
  2. A thin TypeScript MCP wrapper in `adapters/mcp-ts/` that invokes the CLI and streams `--json` output to an AI assistant.
- **Tailscale optional.** SSH aliases from your SSH config are used directly; Tailscale discovery is just a helper for drafting `servers.json`.

## Repository layout

```
.
├── cmd/fleetloom/          # Cobra CLI entrypoints and command wiring
│   ├── main.go             # Tiny bootstrap; calls execute() and exits
│   ├── root.go             # Root command, flags, logging, inventory loading
│   ├── status.go           # Fleet-wide status view
│   ├── place.go            # Workload placement / ranking
│   ├── diagnose.go         # Log signature diagnosis
│   ├── headroom.go         # Capacity headroom
│   ├── host.go             # Single-host deep-dive
│   ├── compare.go          # Compare hosts side-by-side
│   ├── find.go             # Find services/containers
│   ├── maintenance.go      # Reboots, kernel updates, failed units
│   ├── rebalance.go        # Relieve stressed host (advisory only)
│   ├── telemetry.go        # Optional Beszel Hub enrichment
│   ├── discover.go         # Tailscale / SSH config discovery
│   └── *_test.go           # Command-level tests
├── internal/               # Core business logic; no external consumers
│   ├── app/                # Application use cases and queries
│   ├── advise/             # Deployment advisory rules
│   ├── analyze/            # Capacity and drift analysis
│   ├── collect/            # SSH probe execution, parsing, caching
│   ├── compose/            # Compose project parsing
│   ├── demo/               # Built-in demo fleet and sample outputs
│   ├── diagnose/           # Log signature catalog and redaction
│   ├── discover/           # Inventory discovery, unit probing, Tailscale
│   ├── inventory/          # Inventory model and persistence
│   ├── jsonld/             # JSON-LD context helpers
│   ├── model/              # Shared fleet/workload data model
│   ├── place/              # Placement scoring and ranking
│   ├── summarize/          # Human-readable summary generation
│   ├── teach/              # Learning-mode / onboarding helpers
│   ├── telemetry/          # Beszel Hub API client
│   └── ui/                 # Terminal styling helpers
├── adapters/mcp-ts/        # TypeScript MCP server wrapper around the CLI
│   ├── src/index.ts        # MCP server / tool definitions
│   ├── src/cli.ts          # Spawning `fleetloom --json` and parsing output
│   ├── src/runtime.ts      # Runtime/version detection
│   └── *.test.ts           # Vitest/Mocha tests for the wrapper
├── site/                   # Static docs site (cloudflare workers / wrangler)
│   ├── public/             # HTML, CSS, schemas copies, assets
│   ├── scripts/            # Site build scripts
│   └── package.json        # Node deps; separate from mcp-ts
├── schemas/                # JSON Schema + JSON-LD vocabulary
│   ├── inventory-v1.json
│   ├── workload-request-v1.json
│   └── fleetloom-context.jsonld
├── testdata/               # Sample remote command output and fixtures
│   └── sample/
├── docs/                   # Long-form documentation
├── scripts/                # Helper scripts
└── README.md
```

## Coding rules

### After every Go change

Run the full Go validation set before finishing any PR, commit, or task:

```bash
gofmt -l . && go vet ./... && go test ./...
```

- Fix any `gofmt` drift before committing.
- Fix any `go vet` warnings before committing.
- Fix or adjust any failing tests before committing. Do not disable tests to make this pass.
- Treat test regressions as blockers.

### Tests and fixtures

- Add or update tests for new behavior in the matching `*_test.go` file.
- Capture realistic remote command output in `testdata/sample/` when it helps tests stay deterministic.
- Keep tests fast and independent of live SSH connections.

### TypeScript wrapper (`adapters/mcp-ts`)

When changing the MCP adapter:

```bash
cd adapters/mcp-ts && npm test
```

Keep the wrapper thin: it should parse the CLI's `--json` output and call tools, never reimplement fleet logic.

### Determinism and safety

- Do not introduce nondeterminism (timestamps seeded from real time in logic, random tiebreakers, unbounded log reads).
- Do not add write probes or remote mutation commands to the SSH probe set.
- Redaction happens before any text is returned to the assistant; there is no flag to bypass it.

### Documentation and schemas

If you change the data model, workload request format, or inventory format, keep the matching files in `schemas/` and `site/public/schemas/` in sync and update `docs/data-model.md` or the relevant doc.
